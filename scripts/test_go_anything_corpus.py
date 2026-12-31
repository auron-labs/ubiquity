import json
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


class GoAnythingCorpusTest(unittest.TestCase):
    def inputs(self):
        return [
            json.loads(line)
            for line in (ROOT / "test/go-anything/inputs.jsonl")
            .read_text()
            .splitlines()
        ]

    def test_case_names_are_unique(self):
        names = [case["name"] for case in self.inputs()]
        self.assertEqual(len(names), len(set(names)))

    def test_every_upstream_help_option_has_a_case(self):
        options = set()
        for line in (
            (ROOT / "test/go-anything/upstream-help.txt").read_text().splitlines()
        ):
            match = re.match(r"^\s+-([A-Za-z0-9][A-Za-z0-9_-]*)(?:\s|$)", line)
            if match:
                options.add(match.group(1))
        covered = {"doc", "version"}
        for case in self.inputs():
            if (
                case["name"].startswith("parse-")
                and len(case["args"]) > 1
                and case["args"][0] == "-version"
            ):
                covered.add(case["args"][1].removeprefix("-"))
        # Beyond the exact help inventory, the corpus deliberately probes
        # documented aliases, private/undocumented spellings and spellings
        # that must be rejected because case or punctuation is significant.
        aliases = {
            "backupcurrent",
            "backupcurrentnot",
            "backuplocation",
            "backupversions",
            "confirmbigdeletes",
            "host",
            "killServer",
            "mirror",
            "mirrornot",
            "mirrorversions",
            "numericIds",
            "pretendwin",
            "showArchiveName",
            "testServer",
        }
        negative_spellings = {
            "clienthostname",
            "movesExperimental",
            "movesexperimental",
        }
        undocumented = {
            "debugtimes",
            "expert",
            "keeptempfilesaftermerge",
            "prefsdocs",
            "prefsman",
            "server",
            "showprev",
            "timers",
        }
        allowed_extras = aliases | negative_spellings | undocumented
        self.assertTrue(options <= covered)
        self.assertEqual(allowed_extras, covered - options)


if __name__ == "__main__":
    unittest.main()
