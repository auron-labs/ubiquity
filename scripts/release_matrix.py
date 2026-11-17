#!/usr/bin/env python3
"""Run parity on explicitly provisioned host mounts, without mounting or formatting disks."""
import argparse
import datetime
import json
import re
from pathlib import Path
import subprocess

from parity import ROOT, load_expected_failures, summarize, write_report


def filesystem(value):
    kind, separator, name = value.partition("=")
    path = Path(name).resolve()
    if not separator or kind not in ("ext4", "xfs", "btrfs", "vfat", "tmpfs") or not path.is_dir():
        raise argparse.ArgumentTypeError("expected ext4|xfs|btrfs|vfat|tmpfs=/mounted/directory")
    record = json.loads(subprocess.check_output(["findmnt", "-J", "-T", str(path), "-o", "TARGET,FSTYPE,OPTIONS"], text=True))["filesystems"][0]
    if record["fstype"] != kind or "ro" in record["options"].split(","):
        raise argparse.ArgumentTypeError(f"expected a writable {kind} mount, got {record}")
    if any(character in str(path) for character in (",", ":", "\n")):
        raise argparse.ArgumentTypeError("mount paths cannot contain commas, colons or newlines")
    return kind, path, record


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--filesystem", type=filesystem, action="append", required=True)
    parser.add_argument("--output", type=Path, required=True, help="new evidence directory")
    parser.add_argument("--image", default="unison-release-parity")
    parser.add_argument("--fault-seed", type=int, default=1)
    parser.add_argument("--timeout", default="60m", help="per-mount Go suite timeout")
    args = parser.parse_args()
    if not re.fullmatch(r"[1-9][0-9]*(s|m|h)", args.timeout):
        parser.error("timeout must be a positive integer followed by s, m or h")
    args.output.mkdir(parents=True, exist_ok=False)
    expected = load_expected_failures()
    with (args.output / "build.log").open("w") as log:
        subprocess.run(["docker", "build", "--build-arg", "PARITY_TAGS=qualification", "-t", args.image,
                        "-f", "test/parity/Dockerfile", "."], cwd=ROOT, stdout=log, stderr=subprocess.STDOUT, check=True)
    image = subprocess.check_output(["docker", "image", "inspect", "--format", "{{.Id}}", args.image], text=True).strip()
    passed = True
    for index, (kind, path, mount) in enumerate(args.filesystem):
        output = args.output / f"{index}-{kind}"
        output.mkdir()
        command = ["docker", "run", "--rm", "--init", "--network=none", "--mount", f"type=bind,src={path},dst=/qualification",
                   "-e", "TMPDIR=/qualification", "-e", f"UNISON_FAULT_SEED={args.fault_seed}", image, "-test.timeout=" + args.timeout]
        with (output / "events.jsonl").open("w") as events, (output / "runner.log").open("w") as log:
            code = subprocess.run(command, stdout=events, stderr=log).returncode
        result = summarize([json.loads(line) for line in (output / "events.jsonl").read_text().splitlines()], code, expected_failures=expected)
        result["environment"] = {"revision": subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True).strip(),
                                 "working_tree": subprocess.check_output(["git", "status", "--short"], cwd=ROOT, text=True),
                                 "started_utc": datetime.datetime.now(datetime.timezone.utc).isoformat(),
                                 "image": image, "filesystem": mount, "fault_seed": args.fault_seed, "suite_timeout":args.timeout}
        write_report(output, result)
        passed &= result["passed"]
        print(f"{kind}: {'PASS' if result['passed'] else 'FAIL'} {output / 'report.md'}", flush=True)
    return 0 if passed else 1


if __name__ == "__main__":
    raise SystemExit(main())
