import json
from pathlib import Path
import tempfile
import unittest

from parity import summarize, write_report


class ReportTest(unittest.TestCase):
    def test_leaf_counts_and_skips(self):
        events = [dict(Package="p", Test=name, Action=status) for name, status in
                  [("TestCorpus/a", "pass"), ("TestCorpus/b", "skip"), ("TestCorpus", "pass")]]
        events.append(dict(Package="p", Action="pass"))
        result = summarize(events, 0)
        self.assertEqual(result["counts"], {"pass": 1, "fail": 0, "skip": 1, "incomplete": 0})
        self.assertFalse(result["passed"])
        self.assertFalse(result["complete"])

    def test_failures_and_missing_evidence(self):
        self.assertFalse(summarize([], 0)["passed"])
        events = [dict(Package="p", Test="TestCase", Action="run")]
        self.assertEqual(summarize(events, 1)["counts"]["incomplete"], 1)
        events += [dict(Package="p", Test="TestCase", Action="fail", Output="decisions differ\n"), dict(Package="p", Action="fail")]
        result = summarize(events, 1)
        self.assertEqual(result["counts"]["fail"], 1)
        self.assertIn("decisions differ", "".join(result["tests"][0]["output"]))
        events = [dict(Package="p", Test="TestCase", Action="pass"), dict(Package="p", Action="pass")]
        self.assertTrue(summarize(events, 0)["passed"])
        self.assertFalse(summarize(events, 1)["passed"])
        self.assertFalse(summarize(events[:-1], 0)["passed"])

    def test_reports_retain_failure_evidence(self):
        events = [dict(Package="p", Test="TestCase", Action="fail", Output="trees differ\nref: abc\ngo: abd\n"), dict(Package="p", Action="fail")]
        result = summarize(events, 1)
        result["environment"] = {"reference": "fixture"}
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory)
            write_report(output, result)
            self.assertEqual(json.loads((output / "report.json").read_text()), result)
            report = (output / "report.md").read_text()
            self.assertIn("FAIL / INCOMPLETE", report)
            self.assertIn("trees differ\nref: abc\ngo: abd", report)


if __name__ == "__main__":
    unittest.main()
