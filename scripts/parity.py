#!/usr/bin/env python3
"""Run the Go differential corpus locally or in Docker and retain its evidence."""

import argparse
import datetime
import json
import os
import re
from pathlib import Path
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
IMAGE = "unison-parity:2.53.8"
EXPECTED_FAILURES = ROOT / "test/parity/MISMATCHES.json"


def load_expected_failures(path=EXPECTED_FAILURES):
    data = json.loads(path.read_text())["expected_failures"]
    if not isinstance(data, list):
        raise ValueError("expected_failures must be a list")
    contracts = (ROOT / "docs/CONTRACTS.md").read_text()
    seen = set()
    for entry in data:
        if (not isinstance(entry, dict) or set(entry) != {"package", "test", "contract_id"}
                or not all(isinstance(value, str) and value for value in entry.values())
                or "**" + entry["contract_id"] + "**" not in contracts
                and "| " + entry["contract_id"] + " |" not in contracts):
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
        test = tests.setdefault(key, {"name": name, "package": package, "status": "incomplete", "output": []})
        if event.get("Output"):
            test["output"].append(event["Output"])
        if event.get("Action") in ("pass", "fail", "skip"):
            test["status"] = event["Action"]
    # Parents aggregate their children; counting them would inflate coverage.
    leaves = [test for (package, name), test in tests.items()
              if not any(p == package and n.startswith(name + "/") for p, n in tests)]
    counts = {status: sum(t["status"] == status for t in leaves)
              for status in ("pass", "fail", "skip", "incomplete")}
    complete = bool(leaves) and bool(packages) and not counts["skip"] and not counts["incomplete"]
    passed = complete and returncode == 0 and not counts["fail"] and all(s == "pass" for s in packages.values())
    result = {"passed": passed, "complete": complete, "exit_code": returncode,
              "counts": counts, "packages": packages, "tests": leaves}
    expected = {(entry["package"], entry["test"]): entry for entry in expected_failures}
    observed = {(test["package"], test["name"]): test for test in leaves}
    unexpected_failures = []
    for key, test in observed.items():
        if key in expected:
            test["contract_id"] = expected[key]["contract_id"]
            test["expectation"] = "expected failure" if test["status"] == "fail" else "unexpected " + test["status"]
        elif test["status"] == "fail":
            unexpected_failures.append(test["name"])
    stale = [entry for key, entry in expected.items()
             if key not in observed or observed[key]["status"] != "fail"]
    failed_packages = {test["package"] for test in leaves if test["status"] == "fail"}
    # Go exits 1 for test failures; other exits and package-only failures remain errors.
    gate_passed = (complete and not unexpected_failures and not stale
                   and returncode == (1 if counts["fail"] else 0)
                   and all(status == ("fail" if package in failed_packages else "pass")
                           for package, status in packages.items())
                   and all(test["package"] in packages for test in leaves))
    result.update(parity_passed=passed, passed=gate_passed,
                  expected_failures=list(expected_failures), unexpected_failures=unexpected_failures,
                  stale_expected_failures=stale)
    if watchman:
        required = {"TestPortDaemonConfig/watchman-rs/" + name for name in ("events", "event-driven-sync", "safety-rescan")}
        passed_names = {test["name"] for test in leaves if test["status"] == "pass"}
        if not required <= passed_names:
            result.update(passed=False, parity_passed=False, complete=False,
                          error="Required watchman-rs checks did not all pass: " + ", ".join(sorted(required - passed_names)))
    return result


def write_report(output, result):
    (output / "report.json").write_text(json.dumps(result, indent=2) + "\n")
    counts = result["counts"]
    lines = ["# Unison parity report", "", "Gate result: " + ("PASS" if result["passed"] else "FAIL / INCOMPLETE"), "",
             "Raw parity: " + ("PASS" if result["parity_passed"] else "FAIL / INCOMPLETE"), "",
             f"{counts['pass']} passed; {counts['fail']} failed; {counts['skip']} skipped; {counts['incomplete']} incomplete.", "",
             "Differential scenarios compare exit codes, normalized decisions and both replica trees after every step.",
             "Counts also include comparator self-checks, reference-health tests, per-engine fault probes and port-only scheduler checks; they are not a count of passing differential scenarios.", "",
             "```json", json.dumps(result["environment"], indent=2), "```", "",
             "## Checks", "", "| Check | Result |", "| --- | --- |"]
    for test in result["tests"]:
        detail = test.get("expectation", "")
        if detail:
            detail = " — " + detail + " (" + test["contract_id"] + ")"
        lines.append(f"| {test['name'].replace('|', '&#124;')} | {test['status'].upper()}{detail} |")
    if result["stale_expected_failures"]:
        lines += ["", "## Stale expected failures (passed, skipped, incomplete or missing)", "",
                  "```json", json.dumps(result["stale_expected_failures"], indent=2), "```"]
    if result.get("error"):
        lines += ["", "## Runner error", "", "```text", result["error"], "```"]
    for test in result["tests"]:
        if test["status"] != "pass":
            lines += ["", "## " + test["name"], "", "````text", "".join(test["output"]), "````"]
    lines += ["", "Watchman-rs: " + ("requested; event delivery, reference-polling equivalence and mmap safety-rescan checks are required."
              if result["environment"].get("watchman_rs", {}).get("requested") else "not requested; no Watchman-rs coverage is claimed.")]
    lines += ["", "## Scope", "",
              "This run covers the checked-in local and SSH corpus, config behavior and lifecycle probes, native profile precedence, real PTY interactions, distinct-UID ownership, upstream-derived regressions, copy-program interruption/resumption, repeat/daemon checks, comparator self-checks, and all 36 pairs in the bounded one-path model.",
              "TestConfigInventory requires an explicit input for every generated profile field. It measures option inventory, not complete behavioral coverage of each preference.",
              "TestReferenceSelftest runs upstream's own internal suite as a reference-health check; it does not test the Go implementation.",
              "The bounded model starts with a synced file, independently chooses unchanged/absent/two file contents/directory/symlink on each side, then syncs and restarts.",
              "Snapshots compare content, types, permission and special bits, symlink targets, central backups, and explicitly selected timestamps (nanoseconds), UID/GID metadata, xattrs and ACL attributes. Move checks also verify explicit decision counts and preserved file identity.",
              "Unselected metadata, privileged successful chown, graphical interfaces, all possible backup histories and option combinations, cross-implementation wire/archive compatibility, socket transport, other fault scenarios, and other platforms are not established by this run.",
              "See test/parity/UPSTREAM.md for the source inventory, adaptations and remaining coverage limits.",
              "See docs/CONTRACTS.md for intentional differences and test/parity/MISMATCHES.md for historical findings.",
              "Raw Go test events are in events.jsonl; runner/build diagnostics are in runner.log.", ""]
    (output / "report.md").write_text("\n".join(lines))


def checked(command, log, **kwargs):
    subprocess.run(command, stdout=log, stderr=subprocess.STDOUT, check=True, **kwargs)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--local", action="store_true", help="use installed Go, upstream Unison, rsync and optional loopback SSH instead of Docker")
    parser.add_argument("--ref-bin", default=os.environ.get("UNISON_REF_BIN"), help="upstream executable for --local (default: UNISON_REF_BIN or .ref/unison-src/src/unison)")
    parser.add_argument("--watchman-src", type=Path, help="build this watchman-rs checkout and require its event/daemon checks (needs Cargo for --local)")
    parser.add_argument("--output", type=Path, help="new report directory (default: unique directory under parity-results/)")
    parser.add_argument("--random-seeds", default="1,2,3", help="comma-separated reproducible history seeds")
    parser.add_argument("--random-rounds", type=int, default=12, help="sync rounds per random history (1..10000)")
    parser.add_argument("--timeout", default="60m", help="Go suite timeout, e.g. 25m or 24h for nightly seeds")
    args = parser.parse_args()
    if not re.fullmatch(r"[1-9][0-9]*(s|m|h)", args.timeout):
        parser.error("timeout must be a positive integer followed by s, m or h")
    try:
        if not args.random_seeds or any(not value.strip() for value in args.random_seeds.split(",")):
            raise ValueError()
        seeds = [int(value) for value in args.random_seeds.split(",")]
        if any(seed < -(2**63) or seed >= 2**63 for seed in seeds) or not 1 <= args.random_rounds <= 10000:
            raise ValueError()
    except ValueError:
        parser.error("random seeds must be signed 64-bit integers; rounds must be 1..10000")
    if args.ref_bin and not args.local:
        parser.error("--ref-bin / UNISON_REF_BIN requires --local; Docker builds upstream 2.53.8")
    if args.output:
        output = args.output.resolve()
        output.mkdir(parents=True, exist_ok=False)
    else:
        parent = ROOT / "parity-results"
        parent.mkdir(exist_ok=True)
        output = Path(tempfile.mkdtemp(prefix="run-", dir=parent))
    environment = {"mode": "local" if args.local else "docker", "started_utc": datetime.datetime.now(datetime.timezone.utc).isoformat()}
    environment["suite_timeout"] = args.timeout
    environment["random_histories"] = {"seeds": seeds, "rounds": args.random_rounds}
    events, code, error = [], 2, None
    expected_failures = []
    with (output / "runner.log").open("w") as log, (output / "events.jsonl").open("w") as raw, tempfile.TemporaryDirectory(prefix="unison-parity-") as scratch:
        try:
            expected_failures = load_expected_failures()
            environment["revision"] = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip()
            environment["working_tree"] = subprocess.check_output(["git", "status", "--short"], cwd=ROOT, text=True)
            watchman_src = args.watchman_src.resolve() if args.watchman_src else None
            environment["watchman_rs"] = {"requested": bool(watchman_src)}
            if watchman_src:
                environment["watchman_rs"].update(
                    revision=subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=watchman_src, text=True).strip(),
                    working_tree=subprocess.check_output(["git", "status", "--short"], cwd=watchman_src, text=True))
            if args.local:
                ref = Path(args.ref_bin or ROOT / ".ref/unison-src/src/unison").resolve()
                environment["reference"] = subprocess.check_output([str(ref), "-version"], text=True, stderr=subprocess.STDOUT, timeout=10).strip()
                environment["go"] = subprocess.check_output(["go", "version"], text=True).strip()
                port = str(Path(scratch) / "unison-go")
                print(f"Building project; diagnostics: {output / 'runner.log'}", flush=True)
                checked(["go", "build", "-o", port, "./cmd/unison"], log, cwd=ROOT)
                env = dict(os.environ, UNISON_REF_BIN=str(ref), UNISON_GO_BIN=port)
                env.update(UNISON_RANDOM_SEEDS=args.random_seeds, UNISON_RANDOM_ROUNDS=str(args.random_rounds))
                env.pop("UNISON_RANDOM_REPLAY", None)
                env.pop("UNISON_WATCHMAN_BIN", None)
                if watchman_src:
                    checked(["cargo", "build", "--locked", "--bin", "watchman"], log, cwd=watchman_src)
                    env["UNISON_WATCHMAN_BIN"] = str(watchman_src / "target/debug/watchman")
                command = ["go", "test", "-json", "-count=1", "-timeout=" + args.timeout, "./test/parity"]
            else:
                print(f"Building parity image; diagnostics: {output / 'runner.log'}", flush=True)
                checked(["docker", "build", "-t", IMAGE, "-f", "test/parity/Dockerfile", "."], log, cwd=ROOT)
                image = IMAGE
                if watchman_src:
                    image = IMAGE + "-watchman-rs"
                    checked(["docker", "build", "-t", image, "-f", str(ROOT / "test/parity/Watchman.Dockerfile"), str(watchman_src)], log, cwd=ROOT)
                environment["reference"] = "Unison 2.53.8 (36bdb88f96477d121d5d7b49a93fc5e316b6534c)"
                environment["image"] = subprocess.check_output(["docker", "image", "inspect", "--format", "{{.Id}}", image], text=True).strip()
                command = ["docker", "run", "--rm", "--init", "--network=none",
                           "--cidfile", str(Path(scratch) / "container.id"),
                           "-e", "UNISON_RANDOM_SEEDS=" + args.random_seeds,
                           "-e", "UNISON_RANDOM_ROUNDS=" + str(args.random_rounds), image, "-test.timeout=" + args.timeout]
                env = os.environ.copy()
            print(f"Running parity checks; evidence: {output}", flush=True)
            # Stream directly to disk so a crash or test timeout retains evidence.
            try:
                with subprocess.Popen(command, cwd=ROOT, env=env, stdout=raw, stderr=log) as process:
                    try:
                        code = process.wait()
                    except KeyboardInterrupt:
                        process.terminate()
                        try:
                            process.wait(timeout=5)
                        except subprocess.TimeoutExpired:
                            process.kill()
                        raise
            finally:
                cidfile = Path(scratch) / "container.id"
                if cidfile.exists():
                    subprocess.run(["docker", "rm", "-f", cidfile.read_text().strip()],
                                   stdout=log, stderr=subprocess.STDOUT, timeout=15)
        except (OSError, ValueError, TypeError, KeyError, subprocess.SubprocessError) as exc:
            error = str(exc)
        except KeyboardInterrupt:
            error = "Runner interrupted; results are incomplete."
            code = 130
    for line in (output / "events.jsonl").read_text().splitlines():
        try:
            events.append(json.loads(line))
        except json.JSONDecodeError:
            error = "Non-JSON test output; inspect events.jsonl and runner.log."
    result = summarize(events, code, watchman=bool(args.watchman_src), expected_failures=expected_failures)
    result["environment"] = environment
    if error:
        result.update(error=error, passed=False, parity_passed=False, complete=False)
    write_report(output, result)
    print(f"{'PASS' if result['passed'] else 'FAIL / INCOMPLETE'}: {result['counts']}")
    print(output / "report.md")
    return 0 if result["passed"] else (1 if result["complete"] else 2)


if __name__ == "__main__":
    sys.exit(main())
