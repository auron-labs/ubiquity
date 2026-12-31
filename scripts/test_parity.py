import contextlib
import io
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from common import load_expected_failures, summarize, write_report
from parity import main


class ReportTest(unittest.TestCase):
    def test_invalid_arguments_fail_before_creating_evidence(self):
        for argument in (
            "--timeout=0m",
            "--timeout=-1h",
            "--timeout=1.5m",
            "--timeout=forever",
            "--random-seeds=",
            "--random-seeds=1,,2",
            "--random-seeds=x",
            "--random-seeds=" + str(2**63),
            "--random-rounds=0",
            "--random-rounds=10001",
        ):
            with (
                patch("sys.argv", ["parity.py", argument]),
                contextlib.redirect_stderr(io.StringIO()),
            ):
                with self.assertRaises(SystemExit) as error:
                    main()
                self.assertEqual(error.exception.code, 2)

    def test_watchman_checks_are_required_when_requested(self):
        events = [{"Package": "p", "Action": "pass"}]
        for name in ("events", "event-driven-sync", "safety-rescan"):
            self.assertFalse(summarize(events, 0, watchman=True)["complete"])
            events.append(
                {
                    "Package": "p",
                    "Test": "TestPortDaemonConfig/watchman-rs/" + name,
                    "Action": "pass",
                }
            )
        self.assertTrue(summarize(events, 0, watchman=True)["passed"])
        for status in ("skip", "fail", "run"):
            events[-1]["Action"] = status
            result = summarize(events, 0, watchman=True)
            self.assertFalse(result["passed"])
            self.assertIn("safety-rescan", result["error"])

    def test_leaf_counts_and_skips(self):
        events = [
            {"Package": "p", "Test": name, "Action": status}
            for name, status in [
                ("TestCorpus/a", "pass"),
                ("TestCorpus/b", "skip"),
                ("TestCorpus", "pass"),
            ]
        ]
        events.append({"Package": "p", "Action": "pass"})
        result = summarize(events, 0)
        self.assertEqual(
            result["counts"], {"pass": 1, "fail": 0, "skip": 1, "incomplete": 0}
        )
        self.assertFalse(result["passed"])
        self.assertFalse(result["complete"])

    def test_failures_and_missing_evidence(self):
        self.assertFalse(summarize([], 0)["passed"])
        events = [{"Package": "p", "Test": "TestCase", "Action": "run"}]
        self.assertEqual(summarize(events, 1)["counts"]["incomplete"], 1)
        events += [
            {
                "Package": "p",
                "Test": "TestCase",
                "Action": "fail",
                "Output": "decisions differ\n",
            },
            {"Package": "p", "Action": "fail"},
        ]
        result = summarize(events, 1)
        self.assertEqual(result["counts"]["fail"], 1)
        self.assertIn("decisions differ", "".join(result["tests"][0]["output"]))
        events = [
            {"Package": "p", "Test": "TestCase", "Action": "pass"},
            {"Package": "p", "Action": "pass"},
        ]
        self.assertTrue(summarize(events, 0)["passed"])
        self.assertFalse(summarize(events, 1)["passed"])
        self.assertFalse(summarize(events[:-1], 0)["passed"])

    def test_expected_failures_gate_without_hiding_red_tests(self):
        expected = [
            {"package": "p", "test": "TestCorpus/gap", "contract_id": "C-DET-7"}
        ]
        events = [
            {
                "Package": "p",
                "Test": "TestCorpus/gap",
                "Action": "fail",
                "Output": "trees differ\n",
            },
            {"Package": "p", "Test": "TestCorpus", "Action": "fail"},
            {"Package": "p", "Action": "fail"},
        ]
        result = summarize(events, 1, expected_failures=expected)
        self.assertTrue(result["passed"])
        self.assertFalse(result["parity_passed"])
        self.assertEqual(result["counts"]["fail"], 1)
        self.assertEqual(result["tests"][0]["status"], "fail")
        result["environment"] = {}
        with tempfile.TemporaryDirectory() as directory:
            write_report(Path(directory), result, [])
            report = (Path(directory) / "report.md").read_text()
            self.assertIn("Raw parity: FAIL", report)
            self.assertIn("FAIL — expected failure (C-DET-7)", report)
            self.assertIn("trees differ", report)
        for status in ("pass", "skip", "run"):
            changed = [
                {"Package": "p", "Test": "TestCorpus/gap", "Action": status},
                {"Package": "p", "Action": "pass"},
            ]
            result = summarize(changed, 0, expected_failures=expected)
            self.assertFalse(result["passed"])
            self.assertEqual(result["stale_expected_failures"], expected)
        self.assertFalse(summarize([], 0, expected_failures=expected)["passed"])
        extra = events + [{"Package": "p", "Test": "TestOther", "Action": "fail"}]
        self.assertFalse(summarize(extra, 1, expected_failures=expected)["passed"])
        for code in (0, 2, 137):
            self.assertFalse(
                summarize(events, code, expected_failures=expected)["passed"]
            )
        self.assertFalse(
            summarize(
                events + [{"Package": "broken", "Action": "fail"}],
                1,
                expected_failures=expected,
            )["passed"]
        )

    def test_expected_failure_file_validation(self):
        entry = {"package": "p", "test": "TestGap", "contract_id": "C-DET-7"}
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "expected.json"
            path.write_text(json.dumps({"expected_failures": [entry]}))
            self.assertEqual(load_expected_failures(path), [entry])
            for entries in (
                {},
                [None],
                [entry, entry],
                [dict(entry, contract_id="C-NONEXISTENT")],
                [dict(entry, test="")],
                [{}],
            ):
                path.write_text(json.dumps({"expected_failures": entries}))
                with self.assertRaises(ValueError):
                    load_expected_failures(path)

    def test_reports_retain_failure_evidence(self):
        events = [
            {
                "Package": "p",
                "Test": "TestCase",
                "Action": "fail",
                "Output": "trees differ\nref: abc\ngo: abd\n",
            },
            {"Package": "p", "Action": "fail"},
        ]
        result = summarize(events, 1)
        result["environment"] = {"reference": "fixture"}
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory)
            write_report(output, result, [])
            self.assertEqual(json.loads((output / "report.json").read_text()), result)
            report = (output / "report.md").read_text()
            self.assertIn("FAIL / INCOMPLETE", report)
            self.assertIn("trees differ\nref: abc\ngo: abd", report)


if __name__ == "__main__":
    unittest.main()
