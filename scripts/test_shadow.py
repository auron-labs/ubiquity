import os
import shutil
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from common import decisions, manifest
from shadow import shadow, validate_roots


class ShadowTest(unittest.TestCase):
    def test_manifest_does_not_follow_links_and_detects_bytes_and_modes(self):
        with tempfile.TemporaryDirectory() as base:
            root = Path(base)
            (root / "file").write_text("hello")
            (root / "link").symlink_to("/nonexistent")
            before = manifest(root)
            self.assertEqual(before["link"][2], "/nonexistent")
            timed=manifest(root,times=True)
            self.assertEqual(len(timed["file"]),5)
            self.assertEqual(len(timed["link"]),3)
            (root / "file").write_text("HELLO")
            self.assertNotEqual(before, manifest(root))
            os.mkfifo(root / "fifo")
            with self.assertRaises(ValueError):
                manifest(root)

    def test_roots_and_outputs_cannot_overlap(self):
        with tempfile.TemporaryDirectory() as base:
            a, b = Path(base) / "a", Path(base) / "b"
            a.mkdir(); b.mkdir()
            for left, right, out in ((a, a, Path(base)/"out"), (a,b,a/"out"), (a,b,Path(base))):
                with self.assertRaises(ValueError):
                    validate_roots(left,right,out)

    def test_copy_failure_is_retained_without_running_engine(self):
        with tempfile.TemporaryDirectory() as base:
            a, b, output = [Path(base) / name for name in ("a", "b", "out")]
            a.mkdir(); b.mkdir()
            (a / "file").write_text("production")
            with patch("shadow.subprocess.run", side_effect=OSError("no reflinks")), patch("shadow.run_engine") as engine:
                report = shadow(a,b,output,Path("ref"),Path("port"))
                engine.assert_not_called()
            self.assertFalse(report["passed"])
            self.assertIn("no reflinks", report["error"])
            self.assertEqual((a/"file").read_text(), "production")
            self.assertTrue((output/"report.json").exists())

    def test_decision_normalization(self):
        self.assertEqual(decisions("new file  ====>            café\nfile      <----            b\n"),
                         ["----> café", "<---- b"])
        self.assertEqual(decisions("Connected [x] ---->   banner\n[x] file ---->   trace"), [])

    def test_shadow_uses_separate_copies_and_compares_both_engines(self):
        with tempfile.TemporaryDirectory() as base:
            a,b,output = [Path(base)/name for name in ("a","b","out")]
            a.mkdir(); b.mkdir(); (a/"file").write_text("original")
            def copy(command, **kwargs):
                shutil.copytree(command[-2],command[-1],dirs_exist_ok=True,symlinks=True)
            def sync(binary, left, right, state, flags, log, timeout):
                self.assertNotIn(left,(a,b))
                shutil.copy2(left/"file",right/"file")
                return {"exit_code":0,"decisions":[]}
            with patch("shadow.subprocess.run",side_effect=copy), patch("shadow.subprocess.check_output",return_value="fixture"), patch("shadow.run_engine",side_effect=sync):
                result=shadow(a,b,output,a/"file",a/"file")
            self.assertTrue(result["passed"])
            self.assertFalse((b/"file").exists())
            self.assertEqual((a/"file").read_text(),"original")
            self.assertNotEqual((a/"file").stat().st_ino,(output/"port/a/file").stat().st_ino)
