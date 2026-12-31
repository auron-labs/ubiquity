import contextlib
import io
import os
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from dry_run_compare import install_profile, main, plan_lines, preview

# Prints one item prompt and the final prompt like the text UI, and needs its profile in $UNISON.
FAKE_ENGINE = """#!/bin/sh
[ "$1" = -version ] && { echo fake; exit 0; }
[ -f "$UNISON/$1.prf" ] || { echo "no profile $UNISON/$1.prf"; exit 1; }
printf 'file     ---->            f1  [f] '
read answer
printf '\\nProceed with propagating updates? [] '
read answer
exit 3
"""


class InstallProfileTest(unittest.TestCase):
    def test_copies_includes_as_the_engines_resolve_them(self):
        with tempfile.TemporaryDirectory() as base:
            source, state = Path(base) / "home/.unison", Path(base) / "out/state"
            (source / "abs").mkdir(parents=True)
            state.mkdir(parents=True)
            (source / "main.prf").write_text(
                "root = /a\nbatch = true\nsource nested\\ file\ninclude? optional\n"
                "include /abs/inner\nsource ../shared\r\n  include indented\n"
            )
            (source / "nested file").write_text("auto = true\n")
            (source / "optional.prf").write_text("ignore = Name x\n")
            (source / "abs/inner.prf").write_text("ignore = Name y\n")
            (source.parent / "shared").write_text("ignore = Name z\n")
            (source / "indented.prf").write_text("not an include\n")
            removed = install_profile(source / "main.prf", state)
            self.assertEqual(sorted(removed), ["auto = true", "batch = true"])
            self.assertNotIn("batch", (state / "main.prf").read_text())
            for name in ("nested file", "optional.prf", "abs/inner.prf"):
                self.assertTrue((state / name).is_file(), name)
            self.assertTrue((state.parent / "shared").is_file())
            self.assertFalse((state / "indented.prf").exists())

    def test_refuses_includes_outside_the_output_directory(self):
        with tempfile.TemporaryDirectory() as base:
            source, state = Path(base) / "a/b/.unison", Path(base) / "out/state"
            source.mkdir(parents=True)
            state.mkdir(parents=True)
            (source / "main.prf").write_text("include ../../escape\n")
            (source.parent.parent / "escape.prf").write_text("ignore = Name x\n")
            with self.assertRaisesRegex(ValueError, "outside"):
                install_profile(source / "main.prf", state)


class PlanTest(unittest.TestCase):
    def test_plan_lines_keep_decisions_without_prompts_or_colour(self):
        text = (
            "Looking for changes\n\x1b[1mfile\x1b[0m     ---->            f1  [f] \n"
            "         <-?-> new file   b  []\r\n6 items will be synced\n"
        )
        self.assertEqual(plan_lines(text, False), ["file ----> f1", "<-?-> new file b"])
        self.assertEqual(plan_lines(text, True), ["<-?-> new file b", "file ----> f1"])

    def test_compares_plans_with_a_relative_output_directory(self):
        with tempfile.TemporaryDirectory() as base, contextlib.chdir(base):
            engine = Path(base) / "engine"
            engine.write_text(FAKE_ENGINE)
            engine.chmod(0o700)
            Path("test.prf").write_text("root = /a\n")
            argv = [
                "dry_run_compare.py",
                "test.prf",
                "--ref-bin",
                str(engine),
                "--port-bin",
                str(engine),
                "--output",
                "out",
                "--timeout",
                "10",
            ]
            with patch("sys.argv", argv), contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(main(), 0)
            for label in ("ref", "port"):
                self.assertEqual(
                    Path("out", label + ".plan.txt").read_text(), "file ----> f1\n"
                )

    def test_port_server_command_reaches_only_the_port(self):
        with tempfile.TemporaryDirectory() as base, contextlib.chdir(base):
            engine = Path(base) / "engine"
            engine.write_text(
                FAKE_ENGINE.replace("printf 'file", 'echo "args: $*"\nprintf \'file', 1)
            )
            engine.chmod(0o700)
            Path("test.prf").write_text("root = /a\n")
            argv = [
                "dry_run_compare.py",
                "test.prf",
                "--ref-bin",
                str(engine),
                "--port-bin",
                str(engine),
                "--port-servercmd",
                "/opt/ubiquity/unison-go",
                "--output",
                "out",
                "--timeout",
                "10",
            ]
            with patch("sys.argv", argv), contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(main(), 0)
            self.assertIn(
                "-servercmd /opt/ubiquity/unison-go",
                Path("out", "port.raw.txt").read_text(),
            )
            self.assertNotIn("-servercmd", Path("out", "ref.raw.txt").read_text())

    def test_engine_arguments_after_double_dash_cannot_make_the_run_unattended(self):
        with tempfile.TemporaryDirectory() as base:
            profile = Path(base) / "test.prf"
            profile.write_text("")
            argv = [
                "dry_run_compare.py",
                str(profile),
                "--ref-bin",
                "unison",
                "--sort",
                "--",
                "-ignore",
                "Name x",
                "-batch",
            ]
            with (
                patch("sys.argv", argv),
                contextlib.redirect_stderr(io.StringIO()) as stderr,
                self.assertRaises(SystemExit),
            ):
                main()
            self.assertIn("unattended", stderr.getvalue())
            self.assertEqual(os.listdir(base), ["test.prf"])


class PreviewTest(unittest.TestCase):
    def engine(self, base, script):
        engine = Path(base) / "engine"
        engine.write_text("#!/bin/sh\n" + script)
        engine.chmod(0o700)
        return engine

    def test_stops_an_engine_that_never_prompts(self):
        with tempfile.TemporaryDirectory() as base:
            engine = self.engine(base, "echo started; exec sleep 30\n")
            with self.assertRaisesRegex(TimeoutError, "started"):
                preview(engine, "p", Path(base), [], 1)

    def test_stops_an_engine_that_repeats_the_same_item(self):
        with tempfile.TemporaryDirectory() as base:
            engine = self.engine(
                base, "while :; do printf 'file  ---->  f1  [f] '; read answer; done\n"
            )
            with self.assertRaisesRegex(RuntimeError, "re-asking"):
                preview(engine, "p", Path(base), [], 10)


if __name__ == "__main__":
    unittest.main()
