package parity

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/aaronflorey/unison-rs/internal/cli"
	"github.com/aaronflorey/unison-rs/internal/prefs"
)

// Every schema property has explicit inputs. These are lifecycle probes, not a
// claim that accepting an option establishes all of its semantics.
var configInputs = map[string][][]string{
	"roots":                   {{"-root", "@A", "-root", "@B"}},
	"path":                    {{"-path", "d"}, {"-path", "f", "-path", "d"}},
	"rootalias":               {{"-rootalias", "//parity/@A -> //aliased/@A", "-showarchive"}},
	"ignore":                  {{"-ignore", "Name *.tmp"}},
	"addprefsto":              {{"-addprefsto", "@STATE/extra-preferences"}},
	"ignorenot":               {{"-ignore", "Name *.tmp", "-ignorenot", "Name keep.tmp"}},
	"follow":                  {{"-follow", "Name link"}},
	"immutable":               {{"-immutable", "Path d"}},
	"immutablenot":            {{"-immutable", "Path d", "-immutablenot", "Path d/inner"}},
	"atomic":                  {{"-atomic", "Path d"}},
	"prefer":                  {{"-prefer", "@A"}, {"-prefer", "@B"}, {"-times", "-prefer", "newer"}, {"-times", "-prefer", "older"}},
	"force":                   {{"-force", "@A"}, {"-force", "@B"}, {"-times", "-force", "newer"}, {"-times", "-force", "older"}},
	"preferpartial":           {{"-preferpartial", "Path f -> @B"}},
	"forcepartial":            {{"-forcepartial", "Path f -> @B"}},
	"nodeletion":              {{"-nodeletion", "@B"}, {"-nodeletion", "true"}},
	"noupdate":                {{"-noupdate", "@B"}, {"-noupdate", "true"}},
	"nocreation":              {{"-nocreation", "@A"}, {"-nocreation", "true"}},
	"nodeletionpartial":       {{"-nodeletionpartial", "Path gone -> @B"}},
	"noupdatepartial":         {{"-noupdatepartial", "Path f -> @B"}},
	"nocreationpartial":       {{"-nocreationpartial", "Path new -> @A"}},
	"maxsizethreshold":        {{"-maxsizethreshold", "0"}, {"-maxsizethreshold", "1"}, {"-maxsizethreshold", "-1"}},
	"fastcheck":               {{"-fastcheck=true"}, {"-fastcheck=false"}, {"-fastcheck=default"}},
	"ignorecase":              {{"-ignorecase=true"}, {"-ignorecase=false"}, {"-ignorecase=default"}},
	"unicode":                 {{"-unicode=true"}, {"-unicode=false"}, {"-unicode=default"}},
	"mountpoint":              {{"-mountpoint", "d"}, {"-mountpoint", "missing"}},
	"movesExperimental":       {{"-moves-experimental=true"}, {"-moves-experimental=false"}},
	"maxerrors":               {{"-maxerrors", "1"}, {"-maxerrors", "2"}},
	"perms":                   {{"-perms", "0"}, {"-perms", "511"}},
	"dontchmod":               {{"-dontchmod", "-perms", "0"}, {"-dontchmod=false"}, {"-dontchmod=true"}},
	"links":                   {{"-links=true"}, {"-links=false"}, {"-links=default"}},
	"rsrc":                    {{"-rsrc=true"}, {"-rsrc=false"}, {"-rsrc=default"}},
	"xattrignore":             {{"-xattrs", "-xattrignore", "Regex .*"}},
	"xattrignorenot":          {{"-xattrs", "-xattrignore", "Regex .*", "-xattrignorenot", "Path keep"}},
	"copyprog":                {{"-copythreshold", "0", "-copyprog", "rsync --partial --inplace"}},
	"copyprogrest":            {{"-copythreshold", "0", "-copyprogrest", "rsync --partial --append-verify"}},
	"copythreshold":           {{"-copythreshold", "0"}, {"-copythreshold", "1"}, {"-copythreshold", "-1"}},
	"copymax":                 {{"-copymax", "1"}, {"-copymax", "2"}},
	"maxthreads":              {{"-maxthreads", "0"}, {"-maxthreads", "1"}, {"-maxthreads", "5"}, {"-maxthreads", "6"}, {"-maxthreads", "7"}},
	"diff":                    {{"-diff", "diff -u CURRENT1 CURRENT2"}},
	"backuploc":               {{"-backup", "Name *", "-backuploc", "local"}, {"-backup", "Name *", "-backuploc", "central"}},
	"backupprefix":            {{"-backup", "Name *", "-backuploc", "local", "-backupprefix", "back/$VERSION-"}},
	"backupsuffix":            {{"-backup", "Name *", "-backuploc", "local", "-backupsuffix", ".backup"}},
	"backup":                  {{"-backup", "Name *", "-backuploc", "local"}},
	"backupnot":               {{"-backup", "Name *", "-backupnot", "Path f", "-backuploc", "local"}},
	"backupcurr":              {{"-backupcurr", "Name *", "-backuploc", "local"}},
	"backupcurrnot":           {{"-backupcurr", "Name *", "-backupcurrnot", "Path f", "-backuploc", "local"}},
	"maxbackups":              {{"-backup", "Name *", "-backuploc", "local", "-maxbackups", "1"}, {"-backup", "Name *", "-backuploc", "local", "-maxbackups", "3"}},
	"backupdir":               {{"-backup", "Name *", "-backupdir", "@STATE/custom-backup"}},
	"sshcmd":                  {{"-sshcmd", "ssh"}},
	"sshargs":                 {{"-sshargs", "-o BatchMode=yes"}},
	"servercmd":               {{"-servercmd", "unison"}},
	"clientHostName":          {{"-clientHostName", "parity-client", "-showarchive"}},
	"dumbtty":                 {{"-dumbtty=true"}, {"-dumbtty=false"}, {"-dumbtty=default"}},
	"color":                   {{"-color=true"}, {"-color=false"}, {"-color=default"}},
	"label":                   {{"-label", "parity label"}},
	"key":                     {{"-key", "p"}},
	"height":                  {{"-height", "5"}, {"-height", "30"}},
	"sortfirst":               {{"-sortfirst", "Path z.tmp"}},
	"sortlast":                {{"-sortlast", "Path f"}},
	"merge":                   {{"-merge", "Path f -> echo merged > NEW"}},
	"keeptempfilesaftermerge": {{"-keeptempfilesaftermerge=true"}, {"-keeptempfilesaftermerge=false"}},
	"logfile":                 {{"-log", "-logfile", "@STATE/actions.log"}},
	"debug":                   {{"-debug", "recon"}, {"-debug", "update", "-debug", "recon"}},
	"repeat":                  {{"-repeat", "no-such-interval"}},
	"retry":                   {{"-retry", "0"}, {"-retry", "2"}},
}

func init() {
	for _, name := range strings.Fields(`confirmbigdel ignoreinodenumbers ignorearchives ignorelocks showarchive watch times owner group numericids xattrs acl fat rsync xferbycopying copyonconflict backups addversionno stream halfduplex killserver auto batch silent terse contactquietly sortbysize sortnewfirst confirmmerge log debugtimes timers fastercheckUNSAFE`) {
		configInputs[name] = [][]string{{"-" + name + "=true"}, {"-" + name + "=false"}}
	}
}

// These three extensions have no upstream equivalent. Their actual scheduler
// behavior is covered by internal/daemon; keep them separate from differential tests.
var portConfigInputs = map[string][]string{
	"daemon":            {"-daemon=true"},
	"watchBackend":      {"-watchBackend", "none"},
	"watchScanInterval": {"-watchScanInterval", "0"},
}

// Generated UI rules live in a separate Pkl property so the original ignore
// expression is preserved. Exercise that property through native profiles.
var profileConfigInputs = map[string]ProfileFixture{
	"interactiveIgnore": {Reference: "ignore = Path f\n", Port: "interactiveIgnore = new Listing { \"Path f\" }\n"},
}

func TestConfigInventory(t *testing.T) {
	typ := reflect.TypeOf(prefs.Profile{})
	want := map[string]bool{}
	for i := 0; i < typ.NumField(); i++ {
		name := typ.Field(i).Tag.Get("pkl")
		want[name] = true
		if len(configInputs[name]) == 0 && len(portConfigInputs[name]) == 0 && profileConfigInputs[name].Port == "" {
			t.Errorf("config option %s has no parity inputs", name)
		}
	}
	for name := range configInputs {
		if !want[name] {
			t.Errorf("stale config option %s", name)
		}
	}
	for name := range profileConfigInputs {
		if !want[name] {
			t.Errorf("stale native profile option %s", name)
		}
	}
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate schema")
	}
	schema, err := os.ReadFile(filepath.Join(filepath.Dir(source), "..", "..", "pkl", "Unison.pkl"))
	must(t, err)
	properties := regexp.MustCompile(`(?m)^([A-Za-z][A-Za-z0-9]*):`).FindAllSubmatch(schema, -1)
	if len(properties) != len(want) {
		t.Errorf("schema has %d fields, generated profile has %d", len(properties), len(want))
	}
	for _, property := range properties {
		name := string(property[1])
		if !want[name] {
			t.Errorf("schema property %s is missing from generated profile and parity inputs", name)
		}
	}
	for name, flags := range portConfigInputs {
		if !want[name] {
			t.Errorf("stale port config option %s", name)
		}
		p, err := cli.Parse(flags)
		if err != nil {
			t.Fatal(err)
		}
		prof := prefs.DefaultProfile()
		if err := prefs.ApplyCLI(&prof, p.Overrides); err != nil {
			t.Fatal(err)
		}
		before := reflect.ValueOf(prefs.DefaultProfile())
		after := reflect.ValueOf(prof)
		for i := 0; i < typ.NumField(); i++ {
			if typ.Field(i).Tag.Get("pkl") == name && reflect.DeepEqual(before.Field(i).Interface(), after.Field(i).Interface()) {
				t.Errorf("%s did not override its default", name)
			}
		}
	}
	t.Logf("%d schema options: %d differential CLI, %d native profile, %d port extensions", len(want), len(configInputs), len(profileConfigInputs), len(portConfigInputs))
}

func TestNativeProfileConfigParity(t *testing.T) {
	for name, fixture := range profileConfigInputs {
		for _, remote := range []bool{false, true} {
			transport := "local"
			if remote {
				transport = "ssh"
			}
			t.Run(name+"/"+transport, func(t *testing.T) {
				s := Scenario{Name: name, Profiles: &fixture, Init: []FileOp{{Op: "write", Path: "f", Data: "base"}, {Op: "write", Path: "keep", Data: "base"}}, Steps: []Step{
					{Name: "establish", Expect: Expect{Code: 0}},
					{Name: "configured ignore", Ops: []FileOp{{Op: "write", Side: 1, Path: "f", Data: "left change"}, {Op: "write", Side: 2, Path: "f", Data: "right change"}, {Op: "write", Side: 1, Path: "keep", Data: "copied"}}, Expect: Expect{Code: 0}, Checks: []FileCheck{{Side: 1, Path: "f", Kind: "file", Data: "left change"}, {Side: 2, Path: "f", Kind: "file", Data: "right change"}, {Side: 2, Path: "keep", Kind: "file", Data: "copied"}}},
				}}
				if remote {
					RunSSH(t, s)
				} else {
					Run(t, s)
				}
			})
		}
	}
}

func configScenario(name string, flags []string) Scenario {
	s := Scenario{
		Name: name,
		Init: []FileOp{
			{Op: "write", Path: "f", Data: "original", Mtime: 1000},
			{Op: "write", Path: "gone", Data: "delete me", Mtime: 1000},
			{Op: "write", Path: "keep", Data: "survivor", Mtime: 1000},
			{Op: "write", Path: "d/inner", Data: "nested", Mtime: 1000},
		},
		Steps: []Step{
			{Name: "establish archives", Expect: Expect{Code: -1}},
			{Name: "create update delete and permissions", Ops: []FileOp{
				{Op: "write", Path: "f", Data: "updated on a", Side: 1, Mtime: 2000},
				{Op: "rm", Path: "gone", Side: 1},
				{Op: "write", Path: "new", Data: "created on b", Side: 2, Mtime: 2000},
				{Op: "write", Path: "z.tmp", Data: "ignored?", Side: 1},
				{Op: "write", Path: "keep.tmp", Data: "rescued?", Side: 1},
				{Op: "write", Path: "d/inner", Data: "nested update on a", Side: 1, Mtime: 2000},
				{Op: "chmod", Path: "keep", Mode: 0o600, Side: 1},
				{Op: "symlink", Path: "link", Data: "f", Side: 1},
			}, Expect: Expect{Code: -1}},
			{Name: "conflicting edits", Ops: []FileOp{
				{Op: "write", Path: "f", Data: "conflict on a", Side: 1, Mtime: 3000},
				{Op: "write", Path: "f", Data: "different conflict on b", Side: 2, Mtime: 4000},
			}, Expect: Expect{Code: -1}},
			{Name: "restart", Expect: Expect{Code: -1}},
		},
	}
	for i := range s.Steps {
		s.Steps[i].Flags = flags
		s.Steps[i].CompareOrder = strings.HasPrefix(name, "sort")
		switch name {
		case "debug":
			s.Steps[i].OutputChecks = []OutputCheck{{Pattern: `\[(recon|update)\]`}}
		case "debugtimes":
			s.Steps[i].Flags = append(append([]string{}, flags...), "-debug", "update")
			pattern := `\[update\]`
			if flags[0] == "-debugtimes=true" {
				pattern = `\[[0-9]{2}:[0-9]{2}:[0-9]{2}: update\]`
			}
			s.Steps[i].OutputChecks = []OutputCheck{{Pattern: pattern}}
		case "timers":
			s.Steps[i].OutputChecks = []OutputCheck{{Pattern: `\([0-9]+\.[0-9]{2} seconds\)`, Absent: flags[0] == "-timers=false"}}
		case "contactquietly":
			s.Steps[i].OutputChecks = []OutputCheck{{Pattern: `Contacting server|Connected \[`, Absent: flags[0] == "-contactquietly=true"}}
		case "showarchive":
			s.Steps[i].OutputChecks = []OutputCheck{{Pattern: "Archive name is", Absent: flags[0] == "-showarchive=false"}}
		case "rootalias":
			s.Steps[i].OutputChecks = []OutputCheck{{Pattern: "Archive name is //aliased"}}
		case "clientHostName":
			s.Steps[i].OutputChecks = []OutputCheck{{Pattern: "Archive name is //parity-client"}}
		}
	}
	if name == "logfile" {
		s.Steps[1].Checks = []FileCheck{{Side: 4, Path: "actions.log", Kind: "file"}}
	}
	if name == "backupdir" {
		s.Steps[1].Checks = []FileCheck{{Side: 4, Path: "custom-backup/f", Kind: "file", Data: "original"}}
	}
	if name == "times" && flags[0] == "-times=true" {
		for i := range s.Steps {
			s.Steps[i].SnapMtime = []string{"f", "d/inner"}
		}
	}
	if name == "group" || name == "numericids" {
		s.Steps[1].Ops = append(s.Steps[1].Ops, FileOp{Op: "chgrp", Path: "f", Side: 1})
		for i := range s.Steps {
			s.Steps[i].SnapOwnership = []string{"f"}
			if name == "numericids" {
				s.Steps[i].Flags = append(append([]string{}, flags...), "-group")
			}
		}
	}
	if name == "xattrs" || name == "xattrignore" || name == "xattrignorenot" {
		s.Steps[1].Ops = append(s.Steps[1].Ops,
			FileOp{Op: "xattr", Path: "f", Attr: "user.keep", Data: "retained", Side: 1},
			FileOp{Op: "xattr", Path: "f", Attr: "user.drop", Data: "filtered", Side: 1})
		for i := range s.Steps {
			s.Steps[i].SnapXattrs = []string{"f"}
		}
	}
	if name == "acl" {
		s.Steps[1].Ops = append(s.Steps[1].Ops, FileOp{Op: "acl", Path: "f", Data: "u:65534:r--", Side: 1})
		for i := range s.Steps {
			s.Steps[i].SnapXattrs = []string{"f"}
		}
	}
	if name == "log" {
		kind := "file"
		if flags[0] == "-log=false" {
			kind = "absent"
		}
		s.Steps[1].Checks = []FileCheck{{Side: 4, Path: "unison.log", Kind: kind}}
	}
	return s
}

func TestConfigParity(t *testing.T) {
	names := make([]string, 0, len(configInputs))
	for name := range configInputs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			for _, flags := range configInputs[name] {
				t.Run(strings.Join(flags, " "), func(t *testing.T) { Run(t, configScenario(name, flags)) })
			}
		})
	}
}

func TestConfigSSHParity(t *testing.T) {
	inputs := map[string][][]string{
		"sshcmd":       {{"-sshcmd", "@SSH"}},
		"sshargs":      {{"-sshargs", "-o BatchMode=yes -o ConnectTimeout=3 -o 'LogLevel ERROR'"}},
		"servercmd":    {{"-servercmd", "@SERVER"}},
		"copyprog":     {{"-copythreshold", "0", "-copyprog", "rsync --partial --inplace"}},
		"copyprogrest": {{"-copythreshold", "0", "-copyprogrest", "rsync --partial --append-verify"}},
	}
	for _, name := range strings.Fields("addversionno stream halfduplex killserver contactquietly rsync xferbycopying maxthreads copymax copythreshold clientHostName") {
		inputs[name] = configInputs[name]
	}
	names := make([]string, 0, len(inputs))
	for name := range inputs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			for _, flags := range inputs[name] {
				t.Run(strings.Join(flags, " "), func(t *testing.T) {
					s := configScenario(name, flags)
					for i := range s.Steps {
						switch name {
						case "sshcmd":
							s.Steps[i].Checks = []FileCheck{{Side: 4, Path: "ssh-client.started", Kind: "file", Data: "started"}}
						case "servercmd":
							s.Steps[i].Checks = []FileCheck{{Side: 4, Path: "remote-state/server-command", Kind: "match", Data: `remote-server\n$`}}
						case "addversionno":
							pattern := `remote-server\n$`
							if flags[0] == "-addversionno=true" {
								pattern = `remote-server-[0-9]+\.[0-9]+\n$`
							}
							s.Steps[i].Checks = []FileCheck{{Side: 4, Path: "remote-state/server-command", Kind: "match", Data: pattern}}
						}
					}
					RunSSH(t, s)
				})
			}
		})
	}
}
