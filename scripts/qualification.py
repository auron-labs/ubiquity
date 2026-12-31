#!/usr/bin/env python3
"""Disposable scale/watch probes and read-only canary manifest verification."""

import argparse
import hashlib
import json
import math
import os
import random
import shlex
import signal
import subprocess
import time
from pathlib import Path

from common import (
    binary_info,
    checksum_errors,
    git_info,
    isolated_env,
    manifest,
    run_engine,
    write_json,
)


def scale(output, engines, files, large_bytes, timeout):
    results = {}
    for name, binary in engines:
        work = output / name
        a, b, state = [work / child for child in ("a", "b", "state")]
        a.mkdir(parents=True)
        b.mkdir()
        for i in range(files):
            (a / f"small-{i:08d}").write_bytes(f"file {i}\n".encode())
        block = random.Random(1).randbytes(1024 * 1024)
        with (a / "large").open("wb") as target:
            remaining = large_bytes
            while remaining:
                chunk = block[: min(remaining, len(block))]
                target.write(chunk)
                remaining -= len(chunk)
        before = [manifest(root) for root in (a, b)]
        # GNU time records the individual process's high-water mark, not the
        # cumulative RUSAGE_CHILDREN maximum from an earlier engine.
        wrapper = work / "engine"
        wrapper.write_text(
            '#!/bin/sh\nexec /usr/bin/time -q -f %M -o "$UNISON/peak-rss-kib" '
            + shlex.quote(str(binary))
            + ' "$@"\n'
        )
        wrapper.chmod(0o700)
        result = run_engine(wrapper, a, b, state, [], work / "sync.log", timeout)
        result["peak_rss_kib"] = int((state / "peak-rss-kib").read_text())
        result["binary"] = str(binary)
        result.update(binary_info(binary))
        after = [manifest(root) for root in (a, b)]
        errors = checksum_errors(before, after, {})
        idle = run_engine(binary, a, b, state, [], work / "idle.log", timeout)
        if (
            idle["exit_code"] != 0
            or idle["decisions"]
            or after != [manifest(root) for root in (a, b)]
        ):
            errors.append("second sync is not idle")
        result.update(
            errors=errors, trees=after, passed=result["exit_code"] == 0 and not errors
        )
        results[name] = result
    reference, port = results.values()
    return {
        "passed": all(result["passed"] for result in results.values())
        and reference["trees"] == port["trees"],
        "files": files,
        "large_bytes": large_bytes,
        "engines": results,
    }


def soak(output, binary, hours, seed, interval, convergence_timeout):
    info = binary_info(binary)
    a, b, state = [output / child for child in ("a", "b", "state")]
    for path in (a, b, state):
        path.mkdir()
    randomizer = random.Random(seed)
    expected, samples = {}, []
    log = (output / "watch.log").open("w")
    process = subprocess.Popen(
        [
            str(binary),
            str(a),
            str(b),
            "-batch",
            "-ui",
            "text",
            "-dumbtty",
            "-repeat",
            "watch",
            "-confirmbigdel=false",
        ],
        cwd=state,
        env=isolated_env(state),
        stdin=subprocess.DEVNULL,
        stdout=log,
        stderr=subprocess.STDOUT,
        start_new_session=True,
    )
    started = time.monotonic()
    try:
        while time.monotonic() - started < hours * 3600:
            if process.poll() is not None:
                raise RuntimeError(f"watch exited unexpectedly: {process.returncode}")
            # Separate namespaces let both replicas change without authorizing
            # the test engine to discard an unresolved concurrent edit.
            for side, root in enumerate((a, b)):
                name = f"side-{side}-{randomizer.randrange(32)}"
                if randomizer.randrange(4) == 0:
                    (root / name).unlink(missing_ok=True)
                    expected.pop(name, None)
                else:
                    data = randomizer.randbytes(randomizer.randrange(1, 8192))
                    (root / name).write_bytes(data)
                    expected[name] = hashlib.sha256(data).hexdigest()
            deadline = time.monotonic() + convergence_timeout
            while True:
                trees = [manifest(root) for root in (a, b)]
                actual = [
                    {
                        path: value[3]
                        for path, value in tree.items()
                        if value[0] == "file"
                    }
                    for tree in trees
                ]
                if trees[0] == trees[1] and actual == [expected, expected]:
                    break
                if process.poll() is not None or time.monotonic() > deadline:
                    raise RuntimeError("watch did not converge to the checksum oracle")
                time.sleep(0.2)
            status = Path(f"/proc/{process.pid}/status").read_text()
            rss = next(
                int(line.split()[1])
                for line in status.splitlines()
                if line.startswith("VmRSS:")
            )
            samples.append(
                {
                    "seconds": time.monotonic() - started,
                    "rss_kib": rss,
                    "fds": len(list(Path(f"/proc/{process.pid}/fd").iterdir())),
                }
            )
            write_json(output / "samples.json", samples)
            time.sleep(interval)
    finally:
        if process.poll() is None:
            os.killpg(process.pid, signal.SIGTERM)
            try:
                process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                os.killpg(process.pid, signal.SIGKILL)
                process.wait()
        log.close()
    before = [manifest(root) for root in (a, b)]
    idle = run_engine(binary, a, b, state, [], output / "idle.log", convergence_timeout)
    passed = (
        idle["exit_code"] == 0
        and not idle["decisions"]
        and before == [manifest(root) for root in (a, b)]
    )
    return {
        "passed": passed,
        "binary": str(binary),
        **info,
        "seed": seed,
        "requested_hours": hours,
        "elapsed_seconds": time.monotonic() - started,
        "samples": samples,
        "idle": idle,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="mode", required=True)
    dump = sub.add_parser("manifest")
    dump.add_argument("root", type=Path)
    dump.add_argument("--output", type=Path, required=True)
    check = sub.add_parser(
        "canary-check", help="read manifests only; never sync live roots"
    )
    for name in ("before-a", "before-b", "after-a", "after-b", "backups"):
        check.add_argument("--" + name, type=Path, required=True)
    check.add_argument("--discard", action="append", default=[])
    check.add_argument("--ignore", action="append", default=[])
    for mode in ("scale", "soak"):
        command = sub.add_parser(mode)
        command.add_argument(
            "--output", type=Path, required=True, help="new disposable directory"
        )
        command.add_argument("--port-bin", type=Path, required=True)
        if mode == "scale":
            command.add_argument("--ref-bin", type=Path, required=True)
            command.add_argument("--files", type=int, default=100000)
            command.add_argument("--large-bytes", type=int, default=2 * 1024**3)
            command.add_argument("--timeout", type=int, default=7200)
        else:
            command.add_argument("--hours", type=float, default=24)
            command.add_argument("--seed", type=int, default=1)
            command.add_argument("--interval", type=float, default=5)
            command.add_argument("--convergence-timeout", type=float, default=60)
    args = parser.parse_args()
    if args.mode == "manifest":
        data = manifest(args.root.resolve())
        with os.fdopen(
            os.open(args.output, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), "w"
        ) as output:
            json.dump(data, output, indent=2)
        return 0
    if args.mode == "canary-check":
        load = lambda path: json.loads(path.read_text())
        errors = checksum_errors(
            [load(args.before_a), load(args.before_b)],
            [load(args.after_a), load(args.after_b)],
            load(args.backups),
            args.discard,
            args.ignore,
        )
        print(json.dumps({"passed": not errors, "errors": errors}, indent=2))
        return int(bool(errors))
    if args.mode == "scale" and (
        args.files < 1 or args.large_bytes < 1 or args.timeout <= 0
    ):
        parser.error("scale counts and timeout must be positive")
    if args.mode == "soak" and any(
        not math.isfinite(value) or value <= 0
        for value in (args.hours, args.interval, args.convergence_timeout)
    ):
        parser.error("soak durations must be positive")
    args.output = args.output.resolve()
    args.output.mkdir(mode=0o700, parents=True, exist_ok=False)
    report: dict[str, object]
    try:
        if args.mode == "scale":
            report = scale(
                args.output,
                [
                    ("reference", args.ref_bin.resolve()),
                    ("port", args.port_bin.resolve()),
                ],
                args.files,
                args.large_bytes,
                args.timeout,
            )
        else:
            report = soak(
                args.output,
                args.port_bin.resolve(),
                args.hours,
                args.seed,
                args.interval,
                args.convergence_timeout,
            )
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as error:
        report = {"passed": False, "error": str(error)}
    report["environment"] = {"kernel": os.uname().release, **git_info()}
    write_json(args.output / "report.json", report)
    print(
        ("PASS" if report["passed"] else "FAIL")
        + ": "
        + str(args.output / "report.json")
    )
    return int(not report["passed"])


if __name__ == "__main__":
    raise SystemExit(main())
