import unittest
from qualification import checksum_errors


class CanaryCheckTest(unittest.TestCase):
    def test_preservation_and_explicit_exceptions(self):
        old = ["file", 0o644, 3, "old-hash"]
        new = ["file", 0o644, 3, "new-hash"]
        before = [{"f": old}, {"f": old}]
        after = [{"f": new}, {"f": new}]
        self.assertEqual(len(checksum_errors(before,after,{})),2)
        self.assertEqual(checksum_errors(before,after,{"copy":["file",0o600,3,"old-hash"]}),[])
        self.assertEqual(checksum_errors(before,after,{},discard=["f"]),[])
        self.assertEqual(checksum_errors(before,after,{},ignored=["f"]),[])
        after[1]["extra"] = old
        self.assertIn("replicas differ outside ignored paths", checksum_errors(before,after,{}))
        after[0][".unison.f.tmp"] = old
        self.assertTrue(any("leftover temp" in error for error in checksum_errors(before,after,{})))
