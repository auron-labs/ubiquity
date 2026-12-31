#!/usr/bin/env python3
"""Run parity on explicitly provisioned host mounts, without mounting or formatting disks."""

import argparse
import datetime
import json
import subprocess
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

KINDS = ("ext4", "xfs", "btrfs", "vfat", "tmpfs")


def filesystem(value):
    kind, separator, name = value.partition("=")
    path = Path(name).resolve()
    if not separator or kind not in KINDS or not path.is_dir():
        raise argparse.ArgumentTypeError(
            "expected " + "|".join(KINDS) + "=/mounted/directory"
        )
    if any(character in str(path) for character in (",", ":", "\n")):
        raise argparse.ArgumentTypeError(
            "mount paths cannot contain commas, colons or newlines"
        )
    return kind, path


def mount_record(kind, path):
    """The findmnt record for path; ValueError unless it is a writable kind mount."""
    try:
        output = subprocess.check_output(
            ["findmnt", "-J", "-T", str(path), "-o", "TARGET,FSTYPE,OPTIONS"], text=True
        )
    except (OSError, subprocess.CalledProcessError) as error:
        raise ValueError(f"findmnt failed for {path}: {error}") from error
    record = json.loads(output)["filesystems"][0]
    if record["fstype"] != kind or "ro" in record["options"].split(","):
        raise ValueError(f"expected a writable {kind} mount at {path}, got {record}")
    return record


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--filesystem", type=filesystem, action="append", required=True)
    parser.add_argument(
        "--output", type=Path, required=True, help="new evidence directory"
    )
    parser.add_argument("--image", default="unison-release-parity")
    parser.add_argument("--fault-seed", type=int, default=1)
    parser.add_argument(
        "--timeout",
        type=go_duration,
        default=SUITE_TIMEOUT,
        help="per-mount Go suite timeout",
    )
    args = parser.parse_args()
    try:
        mounts = [
            (kind, path, mount_record(kind, path)) for kind, path in args.filesystem
        ]
    except ValueError as error:
        parser.error(str(error))
    args.output.mkdir(parents=True, exist_ok=False)
    expected = load_expected_failures()
    with (args.output / "build.log").open("w") as log:
        subprocess.run(
            [
                "docker",
                "build",
                "--build-arg",
                "PARITY_TAGS=qualification",
                "-t",
                args.image,
                "-f",
                "test/parity/Dockerfile",
                ".",
            ],
            cwd=ROOT,
            stdout=log,
            stderr=subprocess.STDOUT,
            check=True,
        )
    image = image_info(args.image)
    passed = True
    for index, (kind, path, mount) in enumerate(mounts):
        output = args.output / f"{index}-{kind}"
        output.mkdir()
        command = docker_parity_command(
            image["image"],
            args.timeout,
            "--mount",
            f"type=bind,src={path},dst=/qualification",
            "-e",
            "TMPDIR=/qualification",
            "-e",
            f"UNISON_FAULT_SEED={args.fault_seed}",
        )
        with (
            (output / "events.jsonl").open("w") as events,
            (output / "runner.log").open("w") as log,
        ):
            code = subprocess.run(
                command, stdout=events, stderr=log, check=False
            ).returncode
        result = summarize_events(
            output / "events.jsonl", code, expected_failures=expected
        )
        result["environment"] = {
            **git_info(),
            **image,
            "started_utc": datetime.datetime.now(datetime.UTC).isoformat(),
            "filesystem": mount,
            "fault_seed": args.fault_seed,
            "suite_timeout": args.timeout,
        }
        write_report(
            output,
            result,
            [
                f"This run covers the parity suite and the release-only `qualification` probes with TMPDIR on the {kind} mount at {path} (fault seed {args.fault_seed}).",
                "See test/parity/RELEASE.md for what this establishes and what remains required before release.",
                "Raw Go test events are in events.jsonl; runner diagnostics are in runner.log; the image build log is ../build.log.",
            ],
        )
        passed &= result["passed"]
        print(
            f"{kind}: {'PASS' if result['passed'] else 'FAIL'} {output / 'report.md'}",
            flush=True,
        )
    return 0 if passed else 1


if __name__ == "__main__":
    raise SystemExit(main())
