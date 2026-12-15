package session

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"github.com/aaronflorey/unison-rs/internal/recon"
	"github.com/aaronflorey/unison-rs/internal/replica"
	"github.com/aaronflorey/unison-rs/internal/terminal"
)

// report prints the batch listing of reconciled items (uitext.ml). Problems
// and conflicts show even when silent; details accompany rows unless terse.
func (r *syncRun) report(items []core.ReconItem) {
	for _, it := range items {
		conflict := it.Direction == core.Conflict
		if r.Silent && it.Problem == "" && !conflict {
			continue
		}
		if r.Silent && conflict {
			fmt.Fprintln(r.out)
		}
		fmt.Fprintln(r.out, r.decisionLine(it))
		if it.Problem != "" {
			fmt.Fprintln(r.out, it.Problem)
		} else if !r.Terse {
			r.displayDetails(it)
		}
	}
}

// shortStatus is one replica's eight-column status (Uicommon.replicaContent2shortString).
// Without an archive, creations are plain "file", "link" or "dir".
func shortStatus(rc core.ReplicaContent, foundArchive bool) string {
	switch {
	case rc.Status == core.Unchanged:
		return ""
	case rc.Status == core.MovedIn || rc.Status == core.MovedOut:
		if rc.Typ == core.Dir {
			return "rnmd dir"
		}
		return "renamed"
	case rc.Status == core.Deleted && rc.Typ == core.Absent:
		return "deleted"
	}
	creation := func(plain string) string {
		if foundArchive {
			return "new " + plain
		}
		return plain
	}
	switch rc.Typ {
	case core.File:
		switch rc.Status {
		case core.Created:
			return creation("file")
		case core.Modified:
			return "changed"
		case core.PropsChanged:
			return "props"
		}
	case core.Symlink:
		switch rc.Status {
		case core.Created:
			return creation("link")
		case core.Modified:
			return "chgd lnk"
		}
	case core.Dir:
		switch rc.Status {
		case core.Created:
			return creation("dir")
		case core.Modified:
			return "chgd dir"
		case core.PropsChanged:
			return "props"
		}
	}
	return ""
}

func displayPath(it core.ReconItem) string {
	if it.Move == nil {
		return it.Path
	}
	rc := it.Content(it.Move.Side)
	if rc.Status == core.MovedIn {
		return it.Path + " (<-- previous name: " + it.Move.Other.Path + ")"
	}
	path := it.Path + " (--> new name: " + it.Move.Other.Path + ")"
	other := it.Move.Other.Content(3 - it.Move.Side)
	if other.Typ != core.Absent {
		path += " <will overwrite a " + other.Typ.String() + " in the other replica>"
	}
	return path
}

// livePath and liveContent refer to the current object when a moved-out row
// is displayed at its old name. Diff and detail commands use the new object.
func livePath(it core.ReconItem, side int) string {
	if it.Move != nil && it.Content(side).Status == core.MovedOut {
		return it.Move.Other.PathFor(side)
	}
	return it.PathFor(side)
}

func liveContent(it core.ReconItem, side int) core.ReplicaContent {
	if it.Move != nil && it.Content(side).Status == core.MovedOut {
		return it.Move.Other.Content(side)
	}
	return it.Content(side)
}

// decisionLine is one row of the listing, with upstream's trailing spaces.
func (r *syncRun) decisionLine(it core.ReconItem) string {
	if it.Problem != "" {
		return fmt.Sprintf("%-8s %s %-8s   %s  ", "", terminal.Style(r.color, "31", "error"), "", displayPath(it))
	}
	arrow, code := it.Direction.Arrow(), "1;35"
	switch it.Direction {
	case core.Replica1ToReplica2:
		code = "1;32"
	case core.Replica2ToReplica1:
		code = "1;34"
	case core.MergeDir:
		code = "1;36"
	}
	if it.Direction != it.DefaultDirection {
		arrow = strings.ReplaceAll(arrow, "-", "=")
	}
	return fmt.Sprintf("%-8s %s %-8s   %s  ", shortStatus(it.Rc1, r.foundArchive), terminal.Style(r.color, code, arrow),
		shortStatus(it.Rc2, r.foundArchive), displayPath(it))
}

// rootsHeader names the replica columns of the interactive listing.
func (r *syncRun) rootsHeader() string {
	labels := r.rootLabels()
	return fmt.Sprintf("\n%-12.12s   %-12.12s       \n", labels[0], labels[1])
}

func permString(perm, mask uint32) string {
	if mask == 0 {
		return "unknown permissions"
	}
	bit := func(bit uint32, unknown, off, on string) string {
		if bit&mask == 0 {
			return unknown
		}
		if perm&bit != 0 {
			return on
		}
		return off
	}
	return bit(0o4000, "", "-", "S") + bit(0o2000, "", "-", "s") + bit(0o1000, "?", "", "t") +
		bit(0o400, "?", "-", "r") + bit(0o200, "?", "-", "w") + bit(0o100, "?", "-", "x") +
		bit(0o040, "?", "-", "r") + bit(0o020, "?", "-", "w") + bit(0o010, "?", "-", "x") +
		bit(0o004, "?", "-", "r") + bit(0o002, "?", "-", "w") + bit(0o001, "?", "-", "x")
}

func (r *syncRun) propsString(rc core.ReplicaContent) string {
	t := time.Unix(0, rc.Desc.Mtime).Local()
	return fmt.Sprintf("modified on %04d-%02d-%02d at %2d:%02d:%02d  size %-9d %s", t.Year(), int(t.Month()), t.Day(),
		t.Hour(), t.Minute(), t.Second(), rc.Size, permString(rc.Desc.Perm, r.PS.PermMask))
}

// longStatus is Uicommon.replicaContent2string for the details view.
func (r *syncRun) longStatus(rc core.ReplicaContent) string {
	switch {
	case rc.Status == core.Unchanged && rc.Typ == core.Absent:
		return "absent"
	case rc.Status == core.Unchanged:
		return fmt.Sprintf("unchanged %-7.7s  %s", rc.Typ, r.propsString(rc))
	case rc.Status == core.Deleted && rc.Typ == core.Absent:
		return "deleted"
	case rc.Status == core.MovedOut || rc.Status == core.MovedIn:
		if rc.Typ == core.Dir {
			return "moved/renamed dir  " + r.propsString(rc)
		}
		return "moved/renamed fil  " + r.propsString(rc)
	}
	creation := func(plain string) string {
		if r.foundArchive {
			return "new " + plain
		}
		return plain
	}
	label := ""
	switch rc.Typ {
	case core.File:
		switch rc.Status {
		case core.Created:
			label = creation("file")
		case core.Modified:
			label = "changed file"
		case core.PropsChanged:
			label = "changed props"
		}
	case core.Symlink:
		switch rc.Status {
		case core.Created:
			label = creation("symlink")
		case core.Modified:
			label = "changed symlink"
		}
	case core.Dir:
		switch rc.Status {
		case core.Created:
			label = creation("dir")
		case core.Modified:
			label = "changed dir"
		case core.PropsChanged:
			label = "dir props changed"
		}
	}
	if label == "" {
		return "absent"
	}
	return fmt.Sprintf("%-17s  %s", label, r.propsString(rc))
}

// displayDetails prints the per-replica state of an item (uitext.ml
// displayDetails).
func (r *syncRun) displayDetails(it core.ReconItem) {
	if it.Problem != "" {
		fmt.Fprintf(r.out, "Error: %s\n\n", it.Problem)
		return
	}
	labels := r.rootLabels()
	for side := 1; side <= 2; side++ {
		fmt.Fprintf(r.out, "%-12.12s : %s\n", labels[side-1], r.longStatus(liveContent(it, side)))
	}
}

func (r *syncRun) reconciliationHelp(conflict bool) []terminal.HelpRow {
	toRight, toLeft := "left to right", "right to left"
	if labels := r.rootLabels(); !replica.IsLocal(r.targets[0]) || !replica.IsLocal(r.targets[1]) {
		toRight, toLeft = "from "+labels[0]+" to "+labels[1], "from "+labels[1]+" to "+labels[0]
	}
	follow := "f"
	if !conflict {
		follow = "<ret> or f or <spc>"
	}
	return []terminal.HelpRow{
		{Keys: follow, Doc: "follow unison's recommendation (if any)"},
		{Keys: "n or j or <down> or <tab>", Doc: "go to the next item"},
		{Keys: "p or b or k or <up> or <shift+tab>", Doc: "go back to previous item"},
		{Keys: "<del> or <bsp> or <del>", Doc: "revert then go back to previous item"},
		{Keys: "0 or <home>", Doc: "go to the start of the list"},
		{Keys: "9 or <end>", Doc: "go to the end of the list"},
		{Keys: "5 or <pg down>", Doc: "go forward to the middle of the following items"},
		{Keys: "6 or <pg up>", Doc: "go backward to the middle of the preceding items"},
		{Keys: "R", Doc: "reverse the list of paths"},
		{Keys: "d", Doc: "show differences (curr or match)"},
		{Keys: "x", Doc: "show details (curr or match)"},
		{Keys: "L", Doc: "list all (or matching) following changes tersely"},
		{Keys: "l", Doc: "list all (or matching) following changes with details"},
		{Keys: "A or *", Doc: "match all the following"},
		{Keys: "1", Doc: "match all the following that propagate " + toRight},
		{Keys: "2", Doc: "match all the following that propagate " + toLeft},
		{Keys: "C", Doc: "match all the following conflicts"},
		{Keys: "P or =", Doc: "match all the following with only props changes"},
		{Keys: "M", Doc: "match all the following merges"},
		{Keys: "X or !", Doc: "invert the matching condition"},
		{Keys: "&", Doc: "and the last two matching conditions"},
		{Keys: "|", Doc: "or the last two matching conditions"},
		{Keys: "D or _", Doc: "delete/pop the active matching condition"},
		{Keys: "U or $", Doc: "unmatch (select current)"},
		{Keys: "r or u", Doc: "revert to unison's default recommendation (curr or match)"},
		{Keys: "m", Doc: "merge the versions (curr or match)"},
		{Keys: "> or . or <right>", Doc: "propagate from " + toRight + " (curr or match)"},
		{Keys: "< or , or <left>", Doc: "propagate from " + toLeft + " (curr or match)"},
		{Keys: "] or \"", Doc: "resolve conflicts in favor of the newer (curr or match)"},
		{Keys: "[ or '", Doc: "resolve conflicts in favor of the older (curr or match)"},
		{Keys: "c", Doc: "resolve conflicts in favor of changed (curr or match)"},
		{Keys: "i", Doc: "invert direction of propagation (curr or match)"},
		{Keys: "/ or :", Doc: "skip (curr or match)"},
		{Keys: "%", Doc: "skip all the following"},
		{Keys: "-", Doc: "skip and discard for this session (curr or match)"},
		{Keys: "+", Doc: "skip and discard all the following"},
		{Keys: "I", Doc: "ignore this path permanently"},
		{Keys: "E", Doc: "permanently ignore files with this extension"},
		{Keys: "N", Doc: "permanently ignore paths ending with this name"},
		{Keys: "s", Doc: "stop reconciling and go to the proceed menu"},
		{Keys: "g", Doc: "proceed immediately to propagating changes"},
		{Keys: "q or <esc>", Doc: "exit unison without propagating any changes"},
	}
}

var proceedHelp = []terminal.HelpRow{
	{Keys: "y or g", Doc: "Yes: proceed with updates as selected above"},
	{Keys: "n", Doc: "No: go through reconciliation process again"},
	{Keys: "p or b", Doc: "go back to the last item of the reconciliation"},
	{Keys: "N", Doc: "sort by Name"},
	{Keys: "S", Doc: "sort by Size"},
	{Keys: "W", Doc: "sort neW first (toggle)"},
	{Keys: "D", Doc: "Default ordering"},
	{Keys: "R", Doc: "Reverse the sort order"},
	{Keys: "q or <esc>", Doc: "exit unison without propagating any changes"},
}

var (
	archiveWarningHelp = []terminal.HelpRow{
		{Keys: "<ret> or <ret> or <spc> or y", Doc: "Continue"},
		{Keys: "n or q or x", Doc: "Exit"},
	}
	dangerousPathHelp = []terminal.HelpRow{
		{Keys: "y", Doc: "Continue"},
		{Keys: "n or q or x or <ret>", Doc: "Exit"},
	}
	mergeConfirmHelp = []terminal.HelpRow{
		{Keys: "y or g", Doc: "Yes: commit"},
		{Keys: "n", Doc: "No: leave this file unchanged"},
	}
)

// reconcile lets the user review and override the planned items.
func (r *syncRun) reconcile(ctx context.Context, items []core.ReconItem, ordering *sortOrder) ([]core.ReconItem, error) {
	in, out := r.ui, r.out
	auto := r.Auto
	if len(items) != 0 && !r.Silent {
		fmt.Fprint(out, r.rootsHeader())
	}
	var matching selectionStack
	shared := map[string]bool{}
	shareChoice := func(item core.ReconItem) {
		if !shared[item.Path] {
			return
		}
		for j := range items {
			if items[j].Path == item.Path {
				items[j].Direction, items[j].Reason = item.Direction, item.Reason
			}
		}
	}
	defaultReasons := make(map[string]string, len(items))
	for _, it := range items {
		defaultReasons[it.Path] = it.Reason
	}
	i := 0
	proceedRetry := false
	for {
		if i >= len(items) {
			updates := false
			for _, it := range items {
				updates = updates || !it.Skipped()
			}
			if !updates {
				return items, nil
			}
			if err := r.logPlan(ctx, items); err != nil {
				return nil, err
			}
			prefix := "\n"
			if proceedRetry {
				prefix = ""
			}
			proceedRetry = false
			fmt.Fprint(out, prefix+"Proceed with propagating updates? [] ")
			key, err := in.EchoedKey()
			if err != nil {
				return nil, err
			}
			switch key {
			case "y", "g":
				in.EndLine()
				return items, nil
			case "n":
				in.EndLine()
				i, auto = 0, false
				matching = nil
			case "p", "b":
				in.EndLine()
				i, auto = len(items)-1, false
				matching = nil
			case "N", "S":
				ordering.current = sortPreferences{bySize: key == "S"}
				ordering.sort(items, false)
			case "W":
				ordering.current.newFirst = !ordering.current.newFirst
				ordering.sort(items, false)
			case "D":
				ordering.current = ordering.defaults
				ordering.sort(items, false)
			case "R":
				slices.Reverse(items)
			case "q", "\x1b":
				in.EndLine()
				return nil, errors.New("Synchronization aborted")
			case "?", "\x1bOP":
				in.EndLine()
				terminal.WriteHelp(out, proceedHelp)
				proceedRetry = true
			default:
				in.Unrecognized(key)
				proceedRetry = true
			}
			continue
		}
		proceedRetry = false
		it := &items[i]
		if it.Problem != "" {
			fmt.Fprintln(out, r.decisionLine(*it))
			i++
			continue
		}
		fmt.Fprint(out, r.decisionLine(*it))
		if auto && it.Direction != core.Conflict {
			fmt.Fprintln(out)
			i++
			continue
		}
		prompt := "[f] "
		if it.Direction == core.Conflict {
			prompt = "[] "
		}
		fmt.Fprint(out, prompt)
		key, err := in.EchoedKey()
		if err != nil {
			return nil, err
		}
		if key == "I" || key == "E" || key == "N" {
			if err := r.ignore(ctx, key, it.PathFor(1)); err != nil {
				return nil, err
			}
			kept := make([]core.ReconItem, 0, len(items)+1)
			for _, item := range items[:i+1] {
				if !pred.Ignored(r.Matcher, r.IgnoreNot, item.PathFor(1)) {
					kept = append(kept, item)
				}
			}
			next := len(kept)
			if !pred.Ignored(r.Matcher, r.IgnoreNot, it.PathFor(1)) {
				shared[it.Path] = true
			}
			for _, item := range items[i:] {
				if !pred.Ignored(r.Matcher, r.IgnoreNot, item.PathFor(1)) {
					kept = append(kept, item)
				}
			}
			items, i = kept, next
			continue
		}
		if matching.command(key, out) {
			continue
		}
		if key == "-" && len(matching) > 0 {
			kept := items[:i+1]
			for _, item := range items[i+1:] {
				if !matching.matches(item) {
					kept = append(kept, item)
				}
			}
			items = kept
			continue
		}
		bulk := len(matching) > 0 && matchingAction(key)
		targets := []*core.ReconItem{it}
		if bulk {
			targets = nil
			for j := i + 1; j < len(items); j++ {
				targets = append(targets, &items[j])
			}
		}
		for _, it := range targets {
			if bulk && !matching.matches(*it) {
				continue
			}
			if bulk && it.Problem != "" && key != "d" && key != "x" {
				continue
			}
			changed := false
			switch key {
			case "", " ", "f":
				switch {
				case it.Direction != core.Conflict:
					in.EndLine()
					i++
				case key == "f":
					in.EndLine()
					fmt.Fprintln(out, "No default action [type '?' for help]")
				default:
					in.Unrecognized(key)
				}
			case "n", "j", "\t", "\x1b[B":
				in.EndLine()
				i++
			case "p", "b", "k", "\x1b[A", "\x1b[Z":
				in.EndLine()
				if i > 0 {
					i--
				}
			case "\x7f", "\b", "\x1b[3~":
				it.Direction = it.DefaultDirection
				it.Reason = defaultReasons[it.Path]
				if i > 0 {
					i--
				}
			case "0", "\x1b[H", "\x1b[1~":
				in.EndLine()
				i = 0
			case "9", "\x1b[F", "\x1b[4~":
				in.EndLine()
				i = len(items) - 1
			case "5", "\x1b[6~":
				i += (len(items) - i) / 2
			case "6", "\x1b[5~":
				i -= (i + 1) / 2
			case "R":
				slices.Reverse(items)
				i = len(items) - 1 - i
			case ">", ".", "\x1b[C":
				it.Direction, changed = core.Replica1ToReplica2, true
			case "<", ",", "\x1b[D":
				it.Direction, changed = core.Replica2ToReplica1, true
			case "r", "u":
				it.Direction, changed = it.DefaultDirection, true
				it.Reason = defaultReasons[it.Path]
			case "m":
				it.Direction, changed = core.MergeDir, true
			case "/", ":":
				if it.Direction != core.Conflict {
					it.Direction, it.Reason = core.Conflict, "skip requested"
				}
				changed = true
			case "i":
				switch it.Direction {
				case core.Replica1ToReplica2:
					it.Direction, changed = core.Replica2ToReplica1, true
				case core.Replica2ToReplica1:
					it.Direction, changed = core.Replica1ToReplica2, true
				default:
					if !bulk {
						fmt.Fprintln(out, "Cannot invert direction")
					}
				}
			case "]", "\"", "[", "'":
				recon.SetDirectionByTime(it, key == "]" || key == "\"", it.Direction == core.Conflict)
				changed = true
			case "c":
				if it.Rc1.Status == core.Modified && it.Rc2.Status == core.PropsChanged {
					it.Direction, changed = core.Replica1ToReplica2, true
				}
				if it.Rc2.Status == core.Modified && it.Rc1.Status == core.PropsChanged {
					it.Direction, changed = core.Replica2ToReplica1, true
				}
				if !changed && !bulk {
					fmt.Fprintln(out, "Cannot set direction")
				}
			case "%":
				for j := i + 1; j < len(items); j++ {
					if !items[j].Skipped() {
						items[j].Direction, items[j].Reason = core.Conflict, "skip requested"
						shareChoice(items[j])
					}
				}
			case "-":
				items = append(items[:i], items[i+1:]...)
			case "+":
				items = items[:i+1]
			case "s":
				in.EndLine()
				i = len(items)
			case "g":
				in.EndLine()
				return items, nil
			case "q", "\x1b":
				in.EndLine()
				return nil, errors.New("Synchronization aborted")
			case "d":
				if err := r.showDiff(ctx, *it); err != nil {
					fmt.Fprintln(out, err)
				}
			case "x":
				r.displayDetails(*it)
			case "l", "L":
				for _, item := range items[i:] {
					if !matching.matches(item) {
						continue
					}
					fmt.Fprintln(out, r.decisionLine(item))
					if key == "l" {
						r.displayDetails(item)
					}
				}
			default:
				if terminal.IsHelp(key) {
					in.EndLine()
					terminal.WriteHelp(out, r.reconciliationHelp(it.Direction == core.Conflict))
				} else {
					in.Unrecognized(key)
				}
			}
			if changed || key == "\x7f" || key == "\b" || key == "\x1b[3~" {
				shareChoice(*it)
			}
			if changed && !bulk {
				fmt.Fprintln(out, r.decisionLine(*it))
				i++
			}
		}
	}
}
