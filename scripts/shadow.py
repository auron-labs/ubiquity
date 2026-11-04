#!/usr/bin/env python3
"""Compare engines on separate reflink copies of quiescent replica snapshots."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import time

# Keep the corpus comparator's UI normalization (test/parity/harness.go).
DECISION = re.compile(r"^[ \t]*(?:\S+[ \t]+)*?(<[-=M?]+>?|[-=M?]+>)[ \t]+?(?:\S+(?: \S+)*?)?[ \t]{2,}(.+?)\s*$")
ANSI = re.compile(r"\x1b\[[0-?]*[ -/]*[@-~]")


def decisions(output):
    result = []
    for line in ANSI.sub("", output).splitlines():
        if line.strip().startswith(("Connected", "[")):
            continue
        match = DECISION.match(line)
        if match:
            result.append(match[1].replace("=", "-") + " " + match[2].strip())
    return sorted(result)


def manifest(root, times=False):
    """Never follow symlinks or read devices/FIFOs; hash bytes in bounded memory."""
    result = {}
    def walk(directory):
        for path in sorted(directory.iterdir()):
            info = path.lstat()
            mode = stat.S_IMODE(info.st_mode)
            rel = str(path.relative_to(root))
            if stat.S_ISLNK(info.st_mode):
                value = ["link", mode, os.readlink(path)]
            elif stat.S_ISDIR(info.st_mode):
                value = ["dir", mode]
                walk(path)
            elif stat.S_ISREG(info.st_mode):
                with path.open("rb") as source:
                    digest = hashlib.file_digest(source, "sha256").hexdigest()
                value = ["file", mode, info.st_size, digest]
            else:
                raise ValueError(f"Unsupported special file: {path}")
            if times and not stat.S_ISDIR(info.st_mode):
                value.append(info.st_mtime_ns)
            result[rel] = value
    walk(root)
    return result


def checksum_errors(before, after, backups, discard=(), ignored=()):
    errors = []
    def ignored_path(path):
        return any(path == prefix or path.startswith(prefix + "/") for prefix in ignored)
    filtered = [{p: v for p, v in tree.items() if not ignored_path(p)} for tree in after]
    if filtered[0] != filtered[1]:
        errors.append("replicas differ outside ignored paths")
    saved = {tuple(value[2:4]) for value in backups.values() if value[0] == "file"}
    for side, tree in enumerate(after):
        for path in tree:
            if Path(path).name.startswith(".unison.") and path.endswith(".tmp") and path not in before[side]:
                errors.append(f"side {side+1}: leftover temp {path}")
        for path, old in before[side].items():
            new = tree.get(path)
            if (old[0] == "file" and not ignored_path(path) and path not in discard
                    and (new is None or new[0] != "file" or new[2:4] != old[2:4])
                    and tuple(old[2:4]) not in saved):
                errors.append(f"side {side+1}: old bytes lost without backup or deliberate discard: {path}")
    return errors



def isolated_env(state):
    env = {key: value for key, value in os.environ.items() if not key.startswith("UNISON")}
    env.update(UNISON=str(state), UNISONBACKUPDIR=str(state / "backup"),
               UNISONLOCALHOSTNAME="qualification", HOME=str(state))
    return env


def run_engine(binary, a, b, state, flags, output, timeout):
    state.mkdir(exist_ok=True)
    start = time.monotonic()
    with output.open("w") as log:
        process = subprocess.run([str(binary), str(a), str(b), "-batch", "-ui", "text", "-dumbtty", *flags],
                                 cwd=state, env=isolated_env(state), stdin=subprocess.DEVNULL,
                                 stdout=log, stderr=subprocess.STDOUT, timeout=timeout)
    return {"exit_code": process.returncode, "seconds": time.monotonic() - start,
            "decisions": decisions(output.read_text(errors="replace"))}


def validate_roots(a, b, output):
    for root in (a, b):
        if root.is_symlink() or not root.is_dir():
            raise ValueError("Roots must be real snapshot directories, not symlinks")
    a, b, output = a.resolve(), b.resolve(), output.resolve()
    if a == b or a in b.parents or b in a.parents:
        raise ValueError("Roots must be disjoint")
    if any(output == root or root in output.parents or output in root.parents for root in (a, b)):
        raise ValueError("Evidence/copies must be outside both input snapshots")
    return a, b, output


def shadow(a, b, output, reference, port, flags=(), times=False, timeout=3600):
    a, b, output = validate_roots(a, b, output)
    before = [manifest(root, times) for root in (a, b)]
    output.mkdir(mode=0o700, parents=True, exist_ok=False)
    report = {"passed": False, "cold_archives": True, "engines": {}}
    try:
        for name, binary in (("reference", reference), ("port", port)):
            work = output / name
            work.mkdir()
            for label, source in (("a", a), ("b", b)):
                target = work / label
                target.mkdir()
                # Fail rather than silently copying TB of data on a non-reflink FS.
                subprocess.run(["cp", "-a", "--reflink=always", "--", str(source) + "/.", str(target)], check=True)
                if manifest(target, times) != before[0 if label == "a" else 1]:
                    raise ValueError("Snapshot copy metadata/content changed")
            version = subprocess.check_output([str(binary), "-version"], text=True, timeout=10).strip()
            result = run_engine(binary, work / "a", work / "b", work / "state", flags, work / "sync.log", timeout)
            result["version"] = version
            with binary.open("rb") as executable:
                result["binary_sha256"] = hashlib.file_digest(executable,"sha256").hexdigest()
            result["trees"] = [manifest(work / side, times) for side in ("a", "b")]
            result["invariant_errors"] = []
            if result["exit_code"] == 0:
                # Ignore patterns can legitimately leave different replicas. Full
                # convergence is checked by canary-check with explicit paths.
                idle = run_engine(binary, work / "a", work / "b", work / "state", flags, work / "idle.log", timeout)
                if idle["exit_code"] != 0 or idle["decisions"] or result["trees"] != [manifest(work / side, times) for side in ("a", "b")]:
                    result["invariant_errors"].append("second sync is not idle")
            report["engines"][name] = result
        ref, go = report["engines"].values()
        report["passed"] = (ref["exit_code"] in (0, 1) and ref["exit_code"] == go["exit_code"]
                            and ref["decisions"] == go["decisions"] and ref["trees"] == go["trees"]
                            and not ref["invariant_errors"] and not go["invariant_errors"])
        if before != [manifest(root, times) for root in (a, b)]:
            raise ValueError("Input snapshots changed during qualification; evidence invalid")
    except (OSError, ValueError, subprocess.SubprocessError) as error:
        report["error"] = str(error)
    (output / "report.json").write_text(json.dumps(report, indent=2) + "\n")
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root_a", type=Path)
    parser.add_argument("root_b", type=Path)
    parser.add_argument("--quiescent-snapshots", action="store_true", required=True,
                        help="confirm inputs are stable, preferably read-only filesystem snapshots, not live roots")
    parser.add_argument("--ref-bin", type=Path, required=True)
    parser.add_argument("--port-bin", type=Path, required=True)
    parser.add_argument("--output", type=Path, required=True, help="new directory on a reflink-capable filesystem")
    parser.add_argument("--ignore", action="append", default=[], help="Unison ignore pattern; may repeat")
    parser.add_argument("--times", action="store_true")
    parser.add_argument("--timeout", type=int, default=3600)
    args = parser.parse_args()
    flags = [item for pattern in args.ignore for item in ("-ignore", pattern)]
    flags += ["-times=" + str(args.times).lower()]
    try:
        report = shadow(args.root_a, args.root_b, args.output, args.ref_bin.resolve(), args.port_bin.resolve(),
                        flags, args.times, args.timeout)
    except (OSError, ValueError) as error:
        parser.error(str(error))
    print(("PASS" if report["passed"] else "FAIL") + ": " + str(args.output / "report.json"))
    return 0 if report["passed"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
