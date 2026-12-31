# Ubiquity

Ubiquity keeps two directories in sync, on one machine or between two machines
over SSH. Changes travel in both directions: edits, new files and deletions made
on either side reach the other, and files changed on both sides are reported as
conflicts instead of being overwritten.

It follows the synchronization rules and command line of
[Unison](https://github.com/bcpierce00/unison) 2.53.8 and reads your existing
`.prf` profiles. Profiles can also be written in [Pkl](https://pkl-lang.org),
which adds types and validation. The program is called `unison-go`, so it can be
installed next to Unison.

If you use Unison today, read [Moving from Unison](#moving-from-unison) first.
The two programs cannot synchronize with each other.

## Install

Ubiquity runs on Linux and macOS. Install the latest release with
[`bin`](https://github.com/aaronflorey/bin):

```sh
bin install github.com/auron-labs/ubiquity unison-go
```

Or download the archive for your system from the
[releases page](https://github.com/auron-labs/ubiquity/releases) and put
`unison-go` in a directory on your `PATH`. The archive also contains
`prf-to-pkl`, which [converts Unison profiles](#convert-a-prf-profile).

You also need:

- [`pkl`](https://pkl-lang.org/main/current/pkl-cli/index.html) on your `PATH`,
  unless you only run `.prf` profiles;
- OpenSSH and the same version of `unison-go` on both machines, to synchronize
  over SSH.

To build from source instead, see [Development](docs/DEVELOPMENT.md).

## Quick start

Try it on two throwaway directories:

```sh
mkdir left right
echo hello > left/notes.txt
unison-go left right
```

The first run warns that it has no history for this pair. Press Enter to
continue. Each change is then shown with an arrow for its direction:

```text
file     ---->            notes.txt
```

Press Enter to accept the direction, then `g` to go ahead. `?` lists every
command. Afterwards `right/notes.txt` exists. Edit or delete it and run the same
command again to see the change travel back.

Add `-batch` to run without questions. Conflicts are then skipped, and the exit
status is 1 if anything was skipped.

## Configuration

A profile saves the two directories and your options under a name. Profiles live
in `~/.unison`, or in the directory named by the `UNISON` environment variable.
The first run without a profile creates `default.pkl` there, together with the
schema file it refers to.

Copy `default.pkl` to `work.pkl` in the same directory, keep its `amends` line,
and add your settings below it:

```pkl
roots = new Listing {
  "/home/me/work"
  "ssh://laptop/work"
}
times = true
ignore = new Listing {
  "Name *.log"
  "Path build"
}
```

Then run it by name:

```sh
unison-go work
```

Every Unison preference is also a command-line flag with one dash, such as
`-times`, `-ignore "Name *.tmp"` or `-prefer newer`. Flags apply to that run
only. `unison-go -help` lists them, and `unison-go -doc preferences` describes
each one with its default.

A `.prf` profile works the same way: `unison-go work` uses a file named exactly
`work`, then `work.pkl`, then `work.prf`. Give the full filename to choose one
yourself.

While reviewing changes, press `I`, `N` or `E` to ignore the current path, file
name or extension from now on. The rule is saved in the profile
(`interactiveIgnore` in Pkl, `ignore =` in `.prf`). Remove it there and restart
to include the files again. `-addprefsto` saves the rules to another profile.

## Synchronize over SSH

Use an `ssh://` address for one of the two directories:

```sh
unison-go ~/work ssh://me@laptop/work
```

`ssh://host/path` starts from your home directory on that host.
`ssh://host//path`, with two slashes, is an absolute path.

`unison-go` starts itself on the other machine under the same name, so it must be
on the `PATH` of a login there. If it is somewhere else, say where:

```sh
unison-go ~/work ssh://laptop/work -servercmd /opt/bin/unison-go
```

`-servercmd` takes a command for the remote shell, for example
`-servercmd "env MY_VAR=value /usr/local/bin/unison-go"`. Quote a path that
contains spaces inside that text: `-servercmd "'/opt/My Unison/unison-go'"`.

## Keep directories in sync continuously

```sh
unison-go work -batch -repeat watch
```

This synchronizes once, then again whenever files change, until you stop it with
Ctrl-C. It stays in the foreground, so a systemd or launchd service can run it.

Only local directories are watched. Changes on an `ssh://` side are found by a
full check every five minutes; use `-repeat watch+60` to check every 60 seconds
as well.

File changes are detected with the operating system's notifications. To use
[Watchman](https://facebook.github.io/watchman/) instead, set
`watchBackend = "watchman"` in the profile. With
[watchman-rs](https://github.com/auron-labs/watchman-rs), also set
`WATCHMAN_SOCK` to the absolute path of its daemon's socket.

## Moving from Unison

- **Switch both sides together.** `unison-go` has its own network protocol and
  cannot talk to a Unison server.
- **History starts again.** Unison's archive files are not read. The first run
  compares the directories as they are, so a file that differs between them is a
  conflict, and a file you deleted on one side comes back. Finish a normal
  Unison run first, and keep a backup.
- **Transfers send whole files.** There is no delta transfer over SSH, so a small
  edit to a large file resends the file.
- **There is no graphical interface or socket server.**

The [list of intentional differences](docs/CONTRACTS.md#8-intentional-differences-approved-by-plan-pending-user-sign-off)
has the details.

### Convert a `.prf` profile

`.prf` profiles keep working as they are. To convert one to Pkl:

```sh
prf-to-pkl ~/.unison/work.prf ~/.unison/work.pkl
```

Files pulled in with `include` or `source` are merged into the result. The
converter does not overwrite an existing file. It also writes the schema file the
profile refers to; keep the two together if you move the profile. See the
[profile mapping](docs/CONTRACTS.md#9-prf--pkl-mapping) for how each setting is
translated.

With `bin`, install the converter with
`bin install --new github.com/auron-labs/ubiquity prf-to-pkl`.

## Error reporting

Set `SENTRY_DSN` to send crashes of `unison-go`, on either machine, to Sentry.
Without it, nothing is reported.

## Development

[docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) covers building, testing, the
comparison suite against Unison, and the source layout.

## License

[MIT](LICENSE), except for the code adapted from Unison: the regular expression
engine and the upstream-derived tests are GPL-3.0-or-later, see
[LICENSE.upstream](LICENSE.upstream).
