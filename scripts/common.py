"""Shared pieces of the parity, qualification and plan-comparison scripts."""

import argparse
import hashlib
import json
import os
import re
import stat
import subprocess
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
EXPECTED_FAILURES = ROOT / "test/parity/MISMATCHES.json"
# Same default as test/parity/docker-entrypoint.sh, which applies to a direct `docker run`.
SUITE_TIMEOUT = "60m"

# Keep the corpus comparator's UI normalization (test/parity/harness.go).
DECISION = re.compile(
    r"^[ \t]*(?:\S+[ \t]+)*?(<[-=M?]+>?|[-=M?]+>)[ \t]+?(?:\S+(?: \S+)*?)?[ \t]{2,}(.+?)\s*$"
)
ANSI = re.compile(r"\x1b\[[0-?]*[ -/]*[@-~]")


def go_duration(value):
    if not re.fullmatch(r"[1-9][0-9]*(s|m|h)", value):
        raise argparse.ArgumentTypeError(
            "timeout must be a positive integer followed by s, m or h"
        )
    return value


def git_info(path=ROOT):
    return {
        "revision": subprocess.check_output(
            ["git", "rev-parse", "HEAD"], cwd=path, text=True
        ).strip(),
        "working_tree": subprocess.check_output(
            ["git", "status", "--short"], cwd=path, text=True
        ),
    }


def binary_info(binary):
    with binary.open("rb") as executable:
        digest = hashlib.file_digest(executable, "sha256").hexdigest()
    return {
        "binary_sha256": digest,
        "version": subprocess.check_output(
            [str(binary), "-version"], text=True, timeout=10
        ).strip(),
    }


def write_json(path, data):
    path.write_text(json.dumps(data, indent=2) + "\n")


def image_info(tag):
    """Image ID and the upstream reference recorded by test/parity/Dockerfile."""
    image, reference = subprocess.check_output(
        [
            "docker",
            "image",
            "inspect",
            "--format",
            '{{.Id}}\n{{index .Config.Labels "unison.reference"}}',
            tag,
        ],
        text=True,
    ).splitlines()
    return {"image": image, "reference": reference}


def docker_parity_command(image, timeout, *docker_args):
    return [
        "docker",
        "run",
        "--rm",
        "--init",
        "--network=none",
        *docker_args,
        image,
        "-test.timeout=" + timeout,
    ]


def load_expected_failures(path=EXPECTED_FAILURES):
    data = json.loads(path.read_text())["expected_failures"]
    if not isinstance(data, list):
        raise ValueError("expected_failures must be a list")  # noqa: TRY004 - invalid file content, as below
    contracts = (ROOT / "docs/CONTRACTS.md").read_text()
    seen = set()
    for entry in data:
        if (
            not isinstance(entry, dict)
            or set(entry) != {"package", "test", "contract_id"}
            or not all(isinstance(value, str) and value for value in entry.values())
            or "**" + entry["contract_id"] + "**" not in contracts
            and "| " + entry["contract_id"] + " |" not in contracts
        ):
            raise ValueError(f"Invalid expected failure: {entry!r}")
        key = (entry["package"], entry["test"])
        if key in seen:
            raise ValueError(f"Duplicate expected failure: {key}")
        seen.add(key)
    return data


def summarize(events, returncode, watchman=False, expected_failures=()):
    tests, packages = {}, {}
    for event in events:
        package = event.get("Package", "")
        if "Test" not in event:
            if event.get("Action") in ("pass", "fail", "skip"):
                packages[package] = event["Action"]
            continue
        name = event["Test"]
        key = (package, name)
        test = tests.setdefault(
            key,
            {"name": name, "package": package, "status": "incomplete", "output": []},
        )
        if event.get("Output"):
            test["output"].append(event["Output"])
        if event.get("Action") in ("pass", "fail", "skip"):
            test["status"] = event["Action"]
    # Parents aggregate their children; counting them would inflate coverage.
    leaves = [
        test
        for (package, name), test in tests.items()
        if not any(p == package and n.startswith(name + "/") for p, n in tests)
    ]
    counts = {
        status: sum(t["status"] == status for t in leaves)
        for status in ("pass", "fail", "skip", "incomplete")
    }
    complete = (
        bool(leaves)
        and bool(packages)
        and not counts["skip"]
        and not counts["incomplete"]
    )
    passed = (
        complete
        and returncode == 0
        and not counts["fail"]
        and all(s == "pass" for s in packages.values())
    )
    result = {
        "passed": passed,
        "complete": complete,
        "exit_code": returncode,
        "counts": counts,
        "packages": packages,
        "tests": leaves,
    }
    expected = {(entry["package"], entry["test"]): entry for entry in expected_failures}
    observed = {(test["package"], test["name"]): test for test in leaves}
    unexpected_failures = []
    for key, test in observed.items():
        if key in expected:
            test["contract_id"] = expected[key]["contract_id"]
            test["expectation"] = (
                "expected failure"
                if test["status"] == "fail"
                else "unexpected " + test["status"]
            )
        elif test["status"] == "fail":
            unexpected_failures.append(test["name"])
    stale = [
        entry
        for key, entry in expected.items()
        if key not in observed or observed[key]["status"] != "fail"
    ]
    failed_packages = {test["package"] for test in leaves if test["status"] == "fail"}
    # Go exits 1 for test failures; other exits and package-only failures remain errors.
    gate_passed = (
        complete
        and not unexpected_failures
        and not stale
        and returncode == (1 if counts["fail"] else 0)
        and all(
            status == ("fail" if package in failed_packages else "pass")
            for package, status in packages.items()
        )
        and all(test["package"] in packages for test in leaves)
    )
    result.update(
        parity_passed=passed,
        passed=gate_passed,
        expected_failures=list(expected_failures),
        unexpected_failures=unexpected_failures,
        stale_expected_failures=stale,
    )
    if watchman:
        required = {
            "TestPortDaemonConfig/watchman-rs/" + name
            for name in ("events", "event-driven-sync", "safety-rescan")
        }
        passed_names = {test["name"] for test in leaves if test["status"] == "pass"}
        if not required <= passed_names:
            result.update(
                passed=False,
                parity_passed=False,
                complete=False,
                error="Required watchman-rs checks did not all pass: "
                + ", ".join(sorted(required - passed_names)),
            )
    return result


def summarize_events(path, returncode, error=None, **kwargs):
    """Summarize a test2json stream; an earlier runner error or non-JSON output fails the run."""
    events = []
    for line in path.read_text().splitlines():
        try:
            events.append(json.loads(line))
        except json.JSONDecodeError:
            error = "Non-JSON test output; inspect events.jsonl and runner.log."
    result = summarize(events, returncode, **kwargs)
    if error:
        result.update(error=error, passed=False, parity_passed=False, complete=False)
    return result


def write_report(output, result, scope):
    write_json(output / "report.json", result)
    counts = result["counts"]
    lines = [
        "# Unison parity report",
        "",
        "Gate result: " + ("PASS" if result["passed"] else "FAIL / INCOMPLETE"),
        "",
        "Raw parity: " + ("PASS" if result["parity_passed"] else "FAIL / INCOMPLETE"),
        "",
        f"{counts['pass']} passed; {counts['fail']} failed; {counts['skip']} skipped; {counts['incomplete']} incomplete.",
        "",
        "Differential scenarios compare exit codes, normalized decisions and both replica trees after every step.",
        "Counts also include comparator self-checks, reference-health tests, per-engine fault probes and port-only scheduler checks; they are not a count of passing differential scenarios.",
        "",
        "```json",
        json.dumps(result["environment"], indent=2),
        "```",
        "",
        "## Checks",
        "",
        "| Check | Result |",
        "| --- | --- |",
    ]
    for test in result["tests"]:
        detail = test.get("expectation", "")
        if detail:
            detail = " — " + detail + " (" + test["contract_id"] + ")"
        lines.append(
            f"| {test['name'].replace('|', '&#124;')} | {test['status'].upper()}{detail} |"
        )
    if result["stale_expected_failures"]:
        lines += [
            "",
            "## Stale expected failures (passed, skipped, incomplete or missing)",
            "",
            "```json",
            json.dumps(result["stale_expected_failures"], indent=2),
            "```",
        ]
    if result.get("error"):
        lines += ["", "## Runner error", "", "```text", result["error"], "```"]
    for test in result["tests"]:
        if test["status"] != "pass":
            lines += [
                "",
                "## " + test["name"],
                "",
                "````text",
                "".join(test["output"]),
                "````",
            ]
    lines += ["", "## Scope", "", *scope, ""]
    (output / "report.md").write_text("\n".join(lines))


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
            if times and stat.S_ISREG(info.st_mode):
                value.append(info.st_mtime_ns)
            result[rel] = value

    walk(root)
    return result


def checksum_errors(before, after, backups, discard=(), ignored=()):
    errors = []

    def ignored_path(path):
        return any(
            path == prefix or path.startswith(prefix + "/") for prefix in ignored
        )

    filtered = [
        {p: v for p, v in tree.items() if not ignored_path(p)} for tree in after
    ]
    if filtered[0] != filtered[1]:
        errors.append("replicas differ outside ignored paths")
    saved = {tuple(value[2:4]) for value in backups.values() if value[0] == "file"}
    for side, tree in enumerate(after):
        for path in tree:
            if (
                Path(path).name.startswith(".unison.")
                and path.endswith(".tmp")
                and path not in before[side]
            ):
                errors.append(f"side {side + 1}: leftover temp {path}")
        for path, old in before[side].items():
            new = tree.get(path)
            if (
                old[0] == "file"
                and not ignored_path(path)
                and path not in discard
                and (new is None or new[0] != "file" or new[2:4] != old[2:4])
                and tuple(old[2:4]) not in saved
            ):
                errors.append(
                    f"side {side + 1}: old bytes lost without backup or deliberate discard: {path}"
                )
    return errors


def decisions(output):
    result = []
    for line in ANSI.sub("", output).splitlines():
        if line.strip().startswith(("Connected", "[")):
            continue
        match = DECISION.match(line)
        if match:
            result.append(match[1].replace("=", "-") + " " + match[2].strip())
    return sorted(result)


def isolated_env(state):
    env = {
        key: value for key, value in os.environ.items() if not key.startswith("UNISON")
    }
    env.update(
        UNISON=str(state),
        UNISONBACKUPDIR=str(state / "backup"),
        UNISONLOCALHOSTNAME="qualification",
        HOME=str(state),
    )
    return env


def run_engine(binary, a, b, state, flags, output, timeout):
    state.mkdir(exist_ok=True)
    start = time.monotonic()
    with output.open("w") as log:
        process = subprocess.run(
            [str(binary), str(a), str(b), "-batch", "-ui", "text", "-dumbtty", *flags],
            cwd=state,
            env=isolated_env(state),
            stdin=subprocess.DEVNULL,
            stdout=log,
            stderr=subprocess.STDOUT,
            timeout=timeout,
            check=False,
        )
    return {
        "exit_code": process.returncode,
        "seconds": time.monotonic() - start,
        "decisions": decisions(output.read_text(errors="replace")),
    }
