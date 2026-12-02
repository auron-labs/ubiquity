package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"github.com/aaronflorey/unison-rs/internal/terminal"
)

// report prints the batch-mode listing of reconciled items.
func report(w io.Writer, items []core.ReconItem, silent, color bool) {
	synced := 0
	skipped := 0
	for _, it := range items {
		if it.Problem != "" {
			fmt.Fprintln(w, decisionLine(color, it))
			skipped++
			continue
		}
		if silent && it.Direction != core.Conflict {
			continue
		}
		fmt.Fprintln(w, decisionLine(color, it))
		if it.Direction == core.Conflict {
			skipped++
		} else {
			synced++
		}
	}
	if !silent {
		fmt.Fprintf(w, "\n%d items will be synced, %d skipped\n", synced, skipped)
	}
}

func statusWord(rc core.ReplicaContent) string {
	if rc.Status == core.Unchanged {
		return ""
	}
	if rc.Status == core.MovedIn || rc.Status == core.MovedOut {
		if rc.Typ == core.Dir {
			return "rnmd dir"
		}
		return "renamed"
	}
	t := "file"
	switch rc.Typ {
	case core.Dir:
		t = "dir"
	case core.Symlink:
		t = "link"
	case core.Absent:
		t = "deleted"
	}
	switch rc.Status {
	case core.Created:
		return "new " + t
	case core.Deleted:
		return "deleted"
	case core.PropsChanged:
		return "props"
	case core.Modified:
		switch rc.Typ {
		case core.Dir:
			return "chgd dir"
		case core.Symlink:
			return "chgd lnk"
		default:
			return "changed"
		}
	}
	return t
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

func decisionLine(color bool, it core.ReconItem) string {
	if it.Problem != "" {
		return fmt.Sprintf("  %s: %s: %s", terminal.Style(color, "31", "error"), it.Path, it.Problem)
	}
	arrow, code := "<-?->", "1;35"
	switch it.Direction {
	case core.Replica1ToReplica2:
		arrow, code = "---->", "1;32"
	case core.Replica2ToReplica1:
		arrow, code = "<----", "1;34"
	case core.MergeDir:
		arrow, code = "<-M->", "1;36"
	}
	if len(it.Errors1)+len(it.Errors2) > 0 {
		if it.Direction == core.Replica1ToReplica2 {
			arrow, code = "--?->", "1;33"
		}
		if it.Direction == core.Replica2ToReplica1 {
			arrow, code = "<-?--", "1;33"
		}
	}
	if it.Direction != it.DefaultDirection {
		arrow = strings.ReplaceAll(arrow, "-", "=")
	}
	return fmt.Sprintf("%-8s %s %-8s   %s", statusWord(it.Rc1), terminal.Style(color, code, arrow), statusWord(it.Rc2), displayPath(it))
}

func displayDetails(out io.Writer, it core.ReconItem) {
	fmt.Fprintf(out, "  %s\n", displayPath(it))
	if it.Problem != "" {
		fmt.Fprintln(out, "  "+it.Problem)
		return
	}
	for i, rc := range []core.ReplicaContent{liveContent(it, 1), liveContent(it, 2)} {
		fmt.Fprintf(out, "  root %d: %s", i+1, rc.Typ)
		if rc.Typ != core.Absent {
			fmt.Fprintf(out, ", permissions %04o, %d bytes, modified %s", rc.Desc.Perm, rc.Desc.Size, time.Unix(0, rc.Desc.Mtime).Format(time.RFC3339Nano))
			if rc.Desc.Uid >= 0 {
				owner := strconv.Itoa(rc.Desc.Uid)
				if rc.Desc.UidName != "" {
					owner = rc.Desc.UidName
				}
				fmt.Fprintf(out, ", owner %s", owner)
			}
			if rc.Desc.Gid >= 0 {
				group := strconv.Itoa(rc.Desc.Gid)
				if rc.Desc.GidName != "" {
					group = rc.Desc.GidName
				}
				fmt.Fprintf(out, ", group %s", group)
			}
		}
		fmt.Fprintln(out)
	}
	for _, message := range append(append([]string{}, it.Errors1...), it.Errors2...) {
		fmt.Fprintln(out, "  "+message)
	}
}

// reconcile lets the user review and override the planned items.
func (r *syncRun) reconcile(ctx context.Context, items []core.ReconItem, ordering *sortOrder) ([]core.ReconItem, error) {
	in, out := r.ui, r.out
	auto := r.Auto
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
	for {
		if i >= len(items) {
			updates := false
			for _, it := range items {
				updates = updates || it.Problem == "" && it.Direction != core.Conflict
			}
			if !updates {
				return items, nil
			}
			fmt.Fprint(out, "Proceed with propagating updates? [yn] ")
			key, err := in.Key()
			if err != nil {
				return nil, err
			}
			fmt.Fprintln(out, key)
			switch key {
			case "y", "g":
				return items, nil
			case "n":
				i, auto = 0, false
				matching = nil
			case "p", "b":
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
				return nil, errors.New("Synchronization aborted")
			default:
				fmt.Fprintln(out, "y: proceed; n: review; N/S: sort name/size; W: toggle new first; D: default sort; R: reverse; q: quit")
			}
			continue
		}
		it := &items[i]
		if it.Problem != "" {
			fmt.Fprintln(out, decisionLine(r.color, *it))
			i++
			continue
		}
		fmt.Fprint(out, decisionLine(r.color, *it), "  ")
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
		key, err := in.Key()
		if err != nil {
			return nil, err
		}
		fmt.Fprintln(out, key)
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
				if it.Direction == core.Conflict {
					fmt.Fprintln(out, "No default action [type '?' for help]")
				} else {
					i++
				}
			case "n", "j", "\t", "\x1b[B":
				i++
			case "p", "b", "k", "\x1b[A", "\x1b[Z":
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
				i = 0
			case "9", "\x1b[F", "\x1b[4~":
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
				changed = true
				if it.Direction != core.Conflict && it.DefaultDirection != core.Conflict {
					break
				}
				if it.Rc1.Status == core.Deleted {
					if it.DefaultDirection == core.Conflict {
						it.Direction = core.Replica2ToReplica1
					}
					break
				}
				if it.Rc2.Status == core.Deleted {
					if it.DefaultDirection == core.Conflict {
						it.Direction = core.Replica1ToReplica2
					}
					break
				}
				if it.Rc1.Desc.Mtime == it.Rc2.Desc.Mtime {
					break
				}
				left := it.Rc1.Desc.Mtime > it.Rc2.Desc.Mtime
				if key == "[" || key == "'" {
					left = !left
				}
				it.Direction = core.Replica2ToReplica1
				if left {
					it.Direction = core.Replica1ToReplica2
				}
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
					if items[j].Problem == "" && items[j].Direction != core.Conflict {
						items[j].Direction, items[j].Reason = core.Conflict, "skip requested"
						shareChoice(items[j])
					}
				}
			case "-":
				items = append(items[:i], items[i+1:]...)
			case "+":
				items = items[:i+1]
			case "s":
				i = len(items)
			case "g":
				return items, nil
			case "q", "\x1b":
				return nil, errors.New("Synchronization aborted")
			case "d":
				if err := r.showDiff(ctx, *it); err != nil {
					fmt.Fprintln(out, err)
				}
			case "x":
				displayDetails(out, *it)
			case "l", "L":
				for _, item := range items[i:] {
					if !matching.matches(item) {
						continue
					}
					fmt.Fprintln(out, decisionLine(r.color, item))
					if key == "l" {
						displayDetails(out, item)
					}
				}
			default:
				fmt.Fprintln(out, "f: follow recommendation; n/p: next/previous; >/<: choose direction; /: skip; r: revert; m: merge; d: diff; x: details; I/E/N: permanently ignore path/extension/name; A/1/2/C/P/M: match following items; X: invert match; &/|: combine; D: pop; U: clear; -: discard; s: proceed menu; g: propagate; q: quit")
			}
			if changed || key == "\x7f" || key == "\b" || key == "\x1b[3~" {
				shareChoice(*it)
			}
			if changed && !bulk {
				fmt.Fprintln(out, decisionLine(r.color, *it))
				i++
			}
		}
	}
}
