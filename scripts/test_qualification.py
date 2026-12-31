import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from common import checksum_errors
from qualification import main


class CanaryCheckTest(unittest.TestCase):
    def test_preservation_and_explicit_exceptions(self):
        old = ["file", 0o644, 3, "old-hash"]
        new = ["file", 0o644, 3, "new-hash"]
        before = [{"f": old}, {"f": old}]
        after = [{"f": new}, {"f": new}]
        self.assertEqual(len(checksum_errors(before, after, {})), 2)
        self.assertEqual(
            checksum_errors(before, after, {"copy": ["file", 0o600, 3, "old-hash"]}), []
        )
        self.assertEqual(checksum_errors(before, after, {}, discard=["f"]), [])
        self.assertEqual(checksum_errors(before, after, {}, ignored=["f"]), [])
        after[1]["extra"] = old
        self.assertIn(
            "replicas differ outside ignored paths", checksum_errors(before, after, {})
        )
        after[0][".unison.f.tmp"] = old
        self.assertTrue(
            any(
                "leftover temp" in error for error in checksum_errors(before, after, {})
            )
        )

    def test_manifest_output_is_private_and_never_overwritten(self):
        with tempfile.TemporaryDirectory() as base:
            root = Path(base) / "root"
            root.mkdir()
            (root / "f").write_text("bytes")
            output = Path(base) / "manifest.json"
            with patch(
                "sys.argv",
                ["qualification", "manifest", str(root), "--output", str(output)],
            ):
                self.assertEqual(main(), 0)
                self.assertEqual(output.stat().st_mode & 0o777, 0o600)
                with self.assertRaises(FileExistsError):
                    main()
