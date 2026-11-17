import argparse
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from release_matrix import filesystem


class FilesystemTest(unittest.TestCase):
    def test_checks_real_type_and_readonly_mount(self):
        with tempfile.TemporaryDirectory() as directory:
            def record(kind, options):
                return json.dumps({"filesystems": [{"target":directory,"fstype":kind,"options":options}]})
            with patch("release_matrix.subprocess.check_output", return_value=record("ext4","rw,relatime")):
                self.assertEqual(filesystem("ext4="+directory)[:2], ("ext4",Path(directory)))
            for kind, options in (("overlay","rw"),("ext4","ro")):
                with patch("release_matrix.subprocess.check_output", return_value=record(kind,options)):
                    with self.assertRaises(argparse.ArgumentTypeError):
                        filesystem("ext4="+directory)
            with self.assertRaises(argparse.ArgumentTypeError):
                filesystem("unknown="+directory)
