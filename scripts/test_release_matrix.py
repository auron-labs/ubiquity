import json
import subprocess
import tempfile
import unittest
from pathlib import Path

from release_matrix import mount_record


class MountTest(unittest.TestCase):
    def test_checks_the_actual_mount_type(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory)
            actual = json.loads(
                subprocess.check_output(
                    ["findmnt", "-J", "-T", directory, "-o", "FSTYPE"], text=True
                )
            )
            kind = actual["filesystems"][0]["fstype"]
            self.assertEqual(mount_record(kind, path)["fstype"], kind)
            other = "vfat" if kind != "vfat" else "ext4"
            with self.assertRaisesRegex(ValueError, "expected a writable " + other):
                mount_record(other, path)
            with self.assertRaisesRegex(ValueError, "findmnt failed"):
                mount_record(kind, path / "missing")
