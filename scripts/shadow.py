#!/usr/bin/env python3
"""Compare engines on separate reflink copies of quiescent replica snapshots."""

import argparse
import subprocess
from pathlib import Path

from common import binary_info, manifest, run_engine, write_json


def validate_roots(a, b, output):
    for root in (a, b):
        if root.is_symlink() or not root.is_dir():
            raise ValueError("Roots must be real snapshot directories, not symlinks")
    a, b, output = a.resolve(), b.resolve(), output.resolve()
    if a == b or a in b.parents or b in a.parents:
        raise ValueError("Roots must be disjoint")
    if any(
        output == root or root in output.parents or output in root.parents
        for root in (a, b)
    ):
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
                subprocess.run(
                    [
                        "cp",
                        "-a",
                        "--reflink=always",
                        "--",
                        str(source) + "/.",
                        str(target),
                    ],
                    check=True,
                )
                if manifest(target, times) != before[0 if label == "a" else 1]:
                    raise ValueError("Snapshot copy metadata/content changed")
            info = binary_info(binary)
            result = run_engine(
                binary,
                work / "a",
                work / "b",
                work / "state",
                flags,
                work / "sync.log",
                timeout,
            )
            result.update(info)
            result["trees"] = [manifest(work / side, times) for side in ("a", "b")]
            result["invariant_errors"] = []
            if result["exit_code"] == 0:
                # Ignore patterns can legitimately leave different replicas. Full
                # convergence is checked by canary-check with explicit paths.
                idle = run_engine(
                    binary,
                    work / "a",
                    work / "b",
                    work / "state",
                    flags,
                    work / "idle.log",
                    timeout,
                )
                if (
                    idle["exit_code"] != 0
                    or idle["decisions"]
                    or result["trees"]
                    != [manifest(work / side, times) for side in ("a", "b")]
                ):
                    result["invariant_errors"].append("second sync is not idle")
            report["engines"][name] = result
        ref, go = report["engines"].values()
        report["passed"] = (
            ref["exit_code"] in (0, 1)
            and ref["exit_code"] == go["exit_code"]
            and ref["decisions"] == go["decisions"]
            and ref["trees"] == go["trees"]
            and not ref["invariant_errors"]
            and not go["invariant_errors"]
        )
        if before != [manifest(root, times) for root in (a, b)]:
            raise ValueError(
                "Input snapshots changed during qualification; evidence invalid"
            )
    except (OSError, ValueError, subprocess.SubprocessError) as error:
        report["error"] = str(error)
    write_json(output / "report.json", report)
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root_a", type=Path)
    parser.add_argument("root_b", type=Path)
    parser.add_argument(
        "--quiescent-snapshots",
        action="store_true",
        required=True,
        help="confirm inputs are stable, preferably read-only filesystem snapshots, not live roots",
    )
    parser.add_argument("--ref-bin", type=Path, required=True)
    parser.add_argument("--port-bin", type=Path, required=True)
    parser.add_argument(
        "--output",
        type=Path,
        required=True,
        help="new directory on a reflink-capable filesystem",
    )
    parser.add_argument(
        "--ignore",
        action="append",
        default=[],
        help="Unison ignore pattern; may repeat",
    )
    parser.add_argument("--times", action="store_true")
    parser.add_argument("--timeout", type=int, default=3600)
    args = parser.parse_args()
    flags = [item for pattern in args.ignore for item in ("-ignore", pattern)]
    flags += ["-times=" + str(args.times).lower()]
    try:
        report = shadow(
            args.root_a,
            args.root_b,
            args.output,
            args.ref_bin.resolve(),
            args.port_bin.resolve(),
            flags,
            args.times,
            args.timeout,
        )
    except (OSError, ValueError) as error:
        parser.error(str(error))
    print(
        ("PASS" if report["passed"] else "FAIL")
        + ": "
        + str(args.output / "report.json")
    )
    return 0 if report["passed"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
