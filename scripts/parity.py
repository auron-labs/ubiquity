#!/usr/bin/env python3
"""Run the Go differential corpus locally or in Docker and retain its evidence."""

import argparse
import datetime
import os
import subprocess
import sys
import tempfile
from pathlib import Path

from common import (
    ROOT,
    SUITE_TIMEOUT,
    docker_parity_command,
    git_info,
    go_duration,
    image_info,
    load_expected_failures,
    summarize_events,
    write_report,
)

IMAGE = "unison-parity:2.53.8"


def random_seeds(value):
    try:
        seeds = [int(item) for item in value.split(",")]
    except ValueError:
        seeds = []
    if not seeds or any(not -(2**63) <= seed < 2**63 for seed in seeds):
        raise argparse.ArgumentTypeError(
            "random seeds must be comma-separated signed 64-bit integers"
        )
    return seeds


def random_rounds(value):
    rounds = int(value)
    if not 1 <= rounds <= 10000:
        raise argparse.ArgumentTypeError("random rounds must be 1..10000")
    return rounds


def scope(watchman):
    return [
        (
            "Watchman-rs: requested; event delivery, reference-polling equivalence and mmap safety-rescan checks are required."
            if watchman
            else "Watchman-rs: not requested; no Watchman-rs coverage is claimed."
        ),
        "",
        "This run covers the checked-in local and SSH corpus, config behavior and lifecycle probes, native profile precedence, real PTY interactions, distinct-UID ownership, upstream-derived regressions, copy-program interruption/resumption, repeat/daemon checks, comparator self-checks, and all 36 pairs in the bounded one-path model.",
        "TestConfigInventory requires an explicit input for every generated profile field. It measures option inventory, not complete behavioral coverage of each preference.",
        "TestReferenceSelftest runs upstream's own internal suite as a reference-health check; it does not test the Go implementation.",
        "The bounded model starts with a synced file, independently chooses unchanged/absent/two file contents/directory/symlink on each side, then syncs and restarts.",
        "Snapshots compare content, types, permission and special bits, symlink targets, central backups, and explicitly selected timestamps (nanoseconds), UID/GID metadata, xattrs and ACL attributes. Move checks also verify explicit decision counts and preserved file identity.",
        "Unselected metadata, privileged successful chown, graphical interfaces, all possible backup histories and option combinations, cross-implementation wire/archive compatibility, socket transport, other fault scenarios, and other platforms are not established by this run.",
        "See test/parity/UPSTREAM.md for the source inventory, adaptations and remaining coverage limits.",
        "See docs/CONTRACTS.md for intentional differences and test/parity/MISMATCHES.md for historical findings.",
        "Raw Go test events are in events.jsonl; runner/build diagnostics are in runner.log.",
    ]


def checked(command, log, **kwargs):
    subprocess.run(command, stdout=log, stderr=subprocess.STDOUT, check=True, **kwargs)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--local",
        action="store_true",
        help="use installed Go, upstream Unison, rsync and optional loopback SSH instead of Docker",
    )
    parser.add_argument(
        "--ref-bin",
        default=os.environ.get("UNISON_REF_BIN"),
        help="upstream executable for --local (default: UNISON_REF_BIN or .ref/unison-src/src/unison)",
    )
    parser.add_argument(
        "--watchman-src",
        type=Path,
        help="build this watchman-rs checkout and require its event/daemon checks (needs Cargo for --local)",
    )
    parser.add_argument(
        "--output",
        type=Path,
        help="new report directory (default: unique directory under parity-results/)",
    )
    parser.add_argument(
        "--random-seeds",
        type=random_seeds,
        default="1,2,3",
        help="comma-separated reproducible history seeds",
    )
    parser.add_argument(
        "--random-rounds",
        type=random_rounds,
        default=12,
        help="sync rounds per random history (1..10000)",
    )
    parser.add_argument(
        "--timeout",
        type=go_duration,
        default=SUITE_TIMEOUT,
        help="Go suite timeout, e.g. 25m or 24h for nightly seeds",
    )
    args = parser.parse_args()
    seeds = ",".join(map(str, args.random_seeds))
    if args.ref_bin and not args.local:
        parser.error(
            "--ref-bin / UNISON_REF_BIN requires --local; Docker builds upstream 2.53.8"
        )
    if args.output:
        output = args.output.resolve()
        output.mkdir(parents=True, exist_ok=False)
    else:
        parent = ROOT / "parity-results"
        parent.mkdir(exist_ok=True)
        output = Path(tempfile.mkdtemp(prefix="run-", dir=parent))
    environment = {
        "mode": "local" if args.local else "docker",
        "started_utc": datetime.datetime.now(datetime.UTC).isoformat(),
    }
    environment["suite_timeout"] = args.timeout
    environment["random_histories"] = {
        "seeds": args.random_seeds,
        "rounds": args.random_rounds,
    }
    code, error = 2, None
    expected_failures = []
    with (
        (output / "runner.log").open("w") as log,
        (output / "events.jsonl").open("w") as raw,
        tempfile.TemporaryDirectory(prefix="unison-parity-") as scratch,
    ):
        try:
            expected_failures = load_expected_failures()
            environment.update(git_info())
            watchman_src = args.watchman_src.resolve() if args.watchman_src else None
            environment["watchman_rs"] = {"requested": bool(watchman_src)}
            if watchman_src:
                environment["watchman_rs"].update(git_info(watchman_src))
            if args.local:
                ref = Path(
                    args.ref_bin or ROOT / ".ref/unison-src/src/unison"
                ).resolve()
                environment["reference"] = subprocess.check_output(
                    [str(ref), "-version"],
                    text=True,
                    stderr=subprocess.STDOUT,
                    timeout=10,
                ).strip()
                environment["go"] = subprocess.check_output(
                    ["go", "version"], text=True
                ).strip()
                port = str(Path(scratch) / "unison-go")
                print(
                    f"Building project; diagnostics: {output / 'runner.log'}",
                    flush=True,
                )
                checked(["go", "build", "-o", port, "./cmd/unison"], log, cwd=ROOT)
                env = dict(os.environ, UNISON_REF_BIN=str(ref), UNISON_GO_BIN=port)
                env.update(
                    UNISON_RANDOM_SEEDS=seeds,
                    UNISON_RANDOM_ROUNDS=str(args.random_rounds),
                )
                env.pop("UNISON_RANDOM_REPLAY", None)
                env.pop("UNISON_WATCHMAN_BIN", None)
                if watchman_src:
                    checked(
                        ["cargo", "build", "--locked", "--bin", "watchman"],
                        log,
                        cwd=watchman_src,
                    )
                    env["UNISON_WATCHMAN_BIN"] = str(
                        watchman_src / "target/debug/watchman"
                    )
                command = [
                    "go",
                    "test",
                    "-json",
                    "-count=1",
                    "-timeout=" + args.timeout,
                    "./test/parity",
                ]
            else:
                print(
                    f"Building parity image; diagnostics: {output / 'runner.log'}",
                    flush=True,
                )
                checked(
                    [
                        "docker",
                        "build",
                        "-t",
                        IMAGE,
                        "-f",
                        "test/parity/Dockerfile",
                        ".",
                    ],
                    log,
                    cwd=ROOT,
                )
                image = IMAGE
                if watchman_src:
                    image = IMAGE + "-watchman-rs"
                    checked(
                        [
                            "docker",
                            "build",
                            "--build-arg",
                            "PARITY_IMAGE=" + IMAGE,
                            "-t",
                            image,
                            "-f",
                            str(ROOT / "test/parity/Watchman.Dockerfile"),
                            str(watchman_src),
                        ],
                        log,
                        cwd=ROOT,
                    )
                environment.update(image_info(image))
                command = docker_parity_command(
                    image,
                    args.timeout,
                    "--cidfile",
                    str(Path(scratch) / "container.id"),
                    "-e",
                    "UNISON_RANDOM_SEEDS=" + seeds,
                    "-e",
                    "UNISON_RANDOM_ROUNDS=" + str(args.random_rounds),
                )
                env = os.environ.copy()
            print(f"Running parity checks; evidence: {output}", flush=True)
            # Stream directly to disk so a crash or test timeout retains evidence.
            try:
                with subprocess.Popen(
                    command, cwd=ROOT, env=env, stdout=raw, stderr=log
                ) as process:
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
                    subprocess.run(
                        ["docker", "rm", "-f", cidfile.read_text().strip()],
                        stdout=log,
                        stderr=subprocess.STDOUT,
                        timeout=15,
                        check=False,
                    )
        except (
            OSError,
            ValueError,
            TypeError,
            KeyError,
            subprocess.SubprocessError,
        ) as exc:
            error = str(exc)
        except KeyboardInterrupt:
            error = "Runner interrupted; results are incomplete."
            code = 130
    result = summarize_events(
        output / "events.jsonl",
        code,
        error,
        watchman=bool(args.watchman_src),
        expected_failures=expected_failures,
    )
    result["environment"] = environment
    write_report(output, result, scope(bool(args.watchman_src)))
    print(f"{'PASS' if result['passed'] else 'FAIL / INCOMPLETE'}: {result['counts']}")
    print(output / "report.md")
    return 0 if result["passed"] else (1 if result["complete"] else 2)


if __name__ == "__main__":
    sys.exit(main())
