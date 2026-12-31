#!/usr/bin/env python3
"""Preview a Unison .prf profile with upstream Unison and Ubiquity, then diff the two plans.

Each engine runs the profile's real roots with its own empty state directory, prints
its proposed changes in the text UI, and is stopped at the "Proceed with propagating
updates?" prompt. The script never answers y or g, and removes repeat, daemon, batch,
silent and auto from the profile copy so neither engine can run unattended. Upstream
also gets -ignorearchives, since its remote host keeps archives from your real syncs.
"""

import argparse
import contextlib
import os
import re
import shlex
import shutil
import signal
import subprocess
import sys
import tempfile
import time
from pathlib import Path

import pexpect
from common import ANSI, DECISION, ROOT
from pexpect.popen_spawn import PopenSpawn

FINAL_PROMPT = re.compile(r"Proceed with propagating updates\? \[[a-z<>]*\] $")
CONTINUE_PROMPT = re.compile(r"Press return to continue\.?\[[a-z<>]*\] $")
ITEM_PROMPT = re.compile(r"\[[a-z<>]*\] $")
PROMPT_TAIL = re.compile(r"\s*\[[a-z<>]*\]\s*$")
# prefs.ml: a directive starts the line; its argument is split like Util.splitIntoWords,
# where only spaces separate words and a backslash escapes the next character.
INCLUDE = re.compile(r"^(?:include|source)\??( .*)$", re.MULTILINE)
WORD = re.compile(r"(?:\\.|[^ \\])+")
# These make an engine run without asking (repeat and daemon imply batch), so they are
# removed from the copied profile. Without them the only way to propagate is answering y.
UNATTENDED = re.compile(r"^\s*(?:repeat|daemon|batch|silent|auto)\s*=.*$", re.MULTILINE)
UNATTENDED_FLAG = re.compile(r"^-{1,2}(?:repeat|daemon|batch|silent|auto)\b")
RAN_UNATTENDED = re.compile(r"Synchronization (?:complete|incomplete)")


def install_profile(profile, state):
    """Copy the profile and its include/source files into a state directory without unattended-run settings.

    Returns the removed lines.
    """
    removed = []
    pending = [profile.name]
    seen = set()
    while pending:
        name = pending.pop()
        if name in seen:
            continue
        seen.add(name)
        # Both engines join the name to their state directory, even when it is absolute.
        relative = name.lstrip("/")
        found = next(
            (
                candidate
                for candidate in (relative, relative + ".prf")
                if (profile.parent / candidate).is_file()
            ),
            None,
        )
        if found is None:
            continue  # the engine reports the missing file itself
        target = Path(os.path.abspath(state / found))
        if not target.is_relative_to(state.parent.absolute()):
            raise ValueError(f"include {name!r} resolves outside {state.parent}")
        target.parent.mkdir(parents=True, exist_ok=True)
        text = (profile.parent / found).read_text(errors="replace")
        removed += [line.strip() for line in UNATTENDED.findall(text)]
        target.write_text(UNATTENDED.sub("", text))
        for argument in INCLUDE.findall(text):
            words = [
                re.sub(r"\\(.)", r"\1", word)
                for word in WORD.findall(argument.removesuffix("\r"))
            ]
            if len(words) == 1:
                pending.append(words[0])
    return removed


def preview(binary, name, state, extra, timeout):
    """Run the text UI until it asks to propagate, then quit. Returns (raw output, plan output, exit code)."""
    env = {
        key: value for key, value in os.environ.items() if not key.startswith("UNISON")
    }
    env["UNISON"] = str(state)
    # Pipes, not a PTY: a terminal would change the engines' UI mode.
    child = PopenSpawn(
        [str(binary), name, "-ui", "text", "-dumbtty", *extra],
        cwd=state,
        env=env,
        encoding="utf-8",
        codec_errors="replace",
    )
    output, plan_end, last_item, repeats = "", None, None, 0
    deadline = time.monotonic() + timeout

    def send(text):
        with contextlib.suppress(BrokenPipeError, ValueError):
            child.send(text)

    try:
        while True:
            patterns = (
                [pexpect.EOF]
                if plan_end is not None
                else [pexpect.EOF, FINAL_PROMPT, CONTINUE_PROMPT, ITEM_PROMPT]
            )
            try:
                index = child.expect(
                    patterns, timeout=max(deadline - time.monotonic(), 0)
                )
            except pexpect.TIMEOUT:
                output += child.before or ""
                raise TimeoutError(
                    f"{binary} did not finish within {timeout}s; last output:\n{output[-500:]}"
                ) from None
            output += child.before or ""
            if index == 0:
                break
            output += child.after or ""
            if index == 1:
                plan_end = len(output)
                send("q\n")
                child.sendeof()
                continue
            send(
                "\n" if index == 2 else "n\n"
            )  # "n" moves to the next item without changing its direction
            if index == 3:
                line = output.rsplit("\n", 1)[-1]
                repeats = repeats + 1 if line == last_item else 0
                last_item = line
                if repeats >= 3:
                    raise RuntimeError(
                        f"{binary} keeps re-asking about the same item:\n{line}"
                    )
            output += "\n"
        if plan_end is None and RAN_UNATTENDED.search(output):
            print(
                f"WARNING: {binary} synchronized without asking; changes may have been applied. See its raw output.",
                file=sys.stderr,
            )
        return output, output[:plan_end], child.wait()
    finally:
        if child.proc.poll() is None:
            child.kill(signal.SIGKILL)
            child.wait()


def plan_lines(text, sort):
    lines = []
    for line in ANSI.sub("", text).replace("\r", "").splitlines():
        line = PROMPT_TAIL.sub("", line)
        if DECISION.match(line):
            lines.append(" ".join(line.split()))
    return sorted(lines) if sort else lines


def main():
    parser = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter
    )
    parser.add_argument("profile", type=Path, help="path to a .prf profile")
    parser.add_argument(
        "--ref-bin",
        default=shutil.which("unison"),
        help="upstream unison (default: unison on PATH)",
    )
    parser.add_argument(
        "--port-bin",
        default=ROOT / "bin" / "unison-go",
        help="ubiquity binary (default: bin/unison-go)",
    )
    parser.add_argument(
        "--port-servercmd",
        help="command that starts Ubiquity on a remote root's host; the profile's "
        "servercmd names upstream there (default: the port binary's name on that host's PATH)",
    )
    parser.add_argument(
        "--diff-tool",
        default="diff -u",
        help="diff command; receives the reference and port plan files",
    )
    parser.add_argument(
        "--output",
        type=Path,
        help="new directory for state and plans (default: temporary directory)",
    )
    parser.add_argument(
        "--sort", action="store_true", help="sort plan lines before diffing"
    )
    parser.add_argument(
        "--timeout", type=int, default=3600, help="seconds allowed per engine"
    )
    parser.add_argument(
        "engine_args", nargs="*", help="after --: extra arguments for both engines"
    )
    args = parser.parse_args()
    extra = args.engine_args

    profile = args.profile.resolve()
    if profile.suffix != ".prf" or not profile.is_file():
        parser.error("profile must be an existing .prf file")
    if not args.ref_bin:
        parser.error("upstream unison not found on PATH; pass --ref-bin")
    if any(UNATTENDED_FLAG.match(item) for item in extra):
        parser.error(
            "engine arguments must not make the run unattended (repeat, daemon, batch, silent, auto)"
        )
    # The engines run with their state directory as the working directory.
    output = (
        args.output or Path(tempfile.mkdtemp(prefix="dry-run-compare-"))
    ).absolute()
    output.mkdir(mode=0o700, parents=True, exist_ok=args.output is None)

    plans = {}
    for label, binary in (("ref", args.ref_bin), ("port", args.port_bin)):
        state = output / (label + "-state")
        state.mkdir(mode=0o700)
        try:
            removed = install_profile(profile, state)
        except ValueError as error:
            parser.error(str(error))
        if removed:
            print(f"{label}: removed from profile copy: {'; '.join(removed)}")
        version = subprocess.run(
            [str(binary), "-version"],
            capture_output=True,
            text=True,
            timeout=10,
            check=False,
        ).stdout.strip()
        # Upstream compares archives on both hosts; a remote still holds the archive from your real syncs.
        if label == "ref":
            engine_args = extra + ["-ignorearchives"]
        elif args.port_servercmd:
            engine_args = extra + ["-servercmd", args.port_servercmd]
        else:
            engine_args = extra
        raw, plan, code = preview(
            binary, profile.stem, state, engine_args, args.timeout
        )
        lines = plan_lines(plan, args.sort)
        (output / f"{label}.raw.txt").write_text(raw)
        (output / f"{label}.plan.txt").write_text(
            "".join(line + "\n" for line in lines)
        )
        plans[label] = lines
        print(f"{label}: {version}; exit {code}; {len(lines)} proposed changes")

    print(f"output: {output}")
    if not plans["ref"] and not plans["port"]:
        print(
            "Neither engine proposed changes; see the .raw.txt files for what each printed."
        )
    sys.stdout.flush()
    command = shlex.split(args.diff_tool) + [
        str(output / "ref.plan.txt"),
        str(output / "port.plan.txt"),
    ]
    return subprocess.run(command, check=False).returncode


if __name__ == "__main__":
    sys.exit(main())
