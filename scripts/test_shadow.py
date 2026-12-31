import hashlib
import json
import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from common import ROOT, checksum_errors, decisions, manifest
from shadow import shadow, validate_roots


class ShadowTest(unittest.TestCase):
    def test_manifest_does_not_follow_links_and_detects_bytes_and_modes(self):
        with tempfile.TemporaryDirectory() as base:
            root = Path(base)
            (root / "file").write_text("hello")
            (root / "link").symlink_to("/nonexistent")
            before = manifest(root)
            self.assertEqual(before["link"][2], "/nonexistent")
            timed = manifest(root, times=True)
            self.assertEqual(len(timed["file"]), 5)
            self.assertEqual(len(timed["link"]), 3)
            (root / "file").write_text("HELLO")
            self.assertNotEqual(before, manifest(root))
            os.mkfifo(root / "fifo")
            with self.assertRaises(ValueError):
                manifest(root)

    def test_roots_and_outputs_cannot_overlap(self):
        with tempfile.TemporaryDirectory() as base:
            a, b = Path(base) / "a", Path(base) / "b"
            a.mkdir()
            b.mkdir()
            for left, right, out in (
                (a, a, Path(base) / "out"),
                (a, b, a / "out"),
                (a, b, Path(base)),
            ):
                with self.assertRaises(ValueError):
                    validate_roots(left, right, out)

    def test_copy_failure_is_retained_without_running_engine(self):
        with tempfile.TemporaryDirectory() as base:
            a, b, output = [Path(base) / name for name in ("a", "b", "out")]
            a.mkdir()
            b.mkdir()
            (a / "file").write_text("production")
            with (
                patch("shadow.subprocess.run", side_effect=OSError("no reflinks")),
                patch("shadow.run_engine") as engine,
            ):
                report = shadow(a, b, output, Path("ref"), Path("port"))
                engine.assert_not_called()
            self.assertFalse(report["passed"])
            self.assertIn("no reflinks", report["error"])
            self.assertEqual((a / "file").read_text(), "production")
            self.assertTrue((output / "report.json").exists())

    def test_decision_normalization(self):
        self.assertEqual(
            decisions(
                "new file  ====>            café\nfile      <----            b\n"
            ),
            ["----> café", "<---- b"],
        )
        self.assertEqual(
            decisions("Connected [x] ---->   banner\n[x] file ---->   trace"), []
        )

    def test_go_harness_fixture(self):
        """test/parity checks its Go copies against the same fixture."""
        fixture = json.loads(
            (ROOT / "test/parity/testdata/normalization.json").read_text()
        )
        self.assertEqual(decisions(fixture["output"]), fixture["decisions"])

        def tree(files):
            return {
                path: [
                    "file",
                    int(mode, 8),
                    len(data.encode()),
                    hashlib.sha256(data.encode()).hexdigest(),
                ]
                for path, (mode, data) in files.items()
            }

        for case in fixture["invariants"]:
            errors = checksum_errors(
                [tree(side) for side in case["before"]],
                [tree(side) for side in case["after"]],
                tree(case.get("backups", {})),
                case.get("discard", ()),
                case.get("ignored", ()),
            )
            self.assertEqual(len(errors), case["errors"], (case["name"], errors))

    def test_shadow_runs_both_engines_on_copies(self):
        with tempfile.TemporaryDirectory() as base:
            a, b, output = [Path(base) / name for name in ("a", "b", "out")]
            a.mkdir()
            b.mkdir()
            (a / "file").write_text("original")
            engine = Path(base) / "engine"
            engine.write_text(
                '#!/bin/sh\n[ "$1" = -version ] && { echo fake; exit 0; }\n'
                '[ -e "$2/file" ] || cp "$1/file" "$2/file"\n'
            )
            engine.chmod(0o700)
            run = subprocess.run

            def copy_without_reflinks(command, **kwargs):
                if command[0] != "cp":
                    return run(command, **kwargs)
                shutil.copytree(
                    command[-2], command[-1], dirs_exist_ok=True, symlinks=True
                )

            with patch("shadow.subprocess.run", side_effect=copy_without_reflinks):
                report = shadow(a, b, output, engine, engine)
            self.assertTrue(report["passed"], report)
            self.assertEqual(report["engines"]["port"]["version"], "fake")
            self.assertFalse((b / "file").exists())
            self.assertEqual((output / "port/b/file").read_text(), "original")
