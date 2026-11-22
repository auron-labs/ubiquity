package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/aaronflorey/unison-rs/internal/core"
	"github.com/aaronflorey/unison-rs/internal/pred"
	"golang.org/x/sys/unix"
)

func terminalColors(out, errw io.Writer, dumb bool) bool {
	_, noColor := os.LookupEnv("NO_COLOR")
	terminal := func(w io.Writer) bool {
		f, ok := w.(*os.File)
		if !ok {
			return false
		}
		_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
		return err == nil
	}
	return !dumb && !noColor && os.Getenv("TERM") != "dumb" && terminal(out) && terminal(errw)
}

func decisionLine(s *Settings, it core.ReconItem) string {
	if it.Problem != "" {
		label := "error"
		if s.color {
			label = "\x1b[31merror\x1b[0m"
		}
		return fmt.Sprintf("  %s: %s: %s", label, it.Path, it.Problem)
	}
	arrow, color := "<-?->", "1;35"
	switch it.Direction {
	case core.Replica1ToReplica2:
		arrow, color = "---->", "1;32"
	case core.Replica2ToReplica1:
		arrow, color = "<----", "1;34"
	case core.MergeDir:
		arrow, color = "<-M->", "1;36"
	}
	if len(it.Errors1)+len(it.Errors2) > 0 {
		if it.Direction == core.Replica1ToReplica2 {
			arrow, color = "--?->", "1;33"
		}
		if it.Direction == core.Replica2ToReplica1 {
			arrow, color = "<-?--", "1;33"
		}
	}
	if it.Direction != it.DefaultDirection {
		arrow = strings.ReplaceAll(arrow, "-", "=")
	}
	if s.color {
		arrow = "\x1b[" + color + "m" + arrow + "\x1b[0m"
	}
	return fmt.Sprintf("%-8s %s %-8s   %s", statusWord(it.Rc1, it.Direction), arrow, statusWord(it.Rc2, it.Direction), it.DisplayPath())
}

func displayDetails(out io.Writer, it core.ReconItem) {
	fmt.Fprintf(out, "  %s\n", it.DisplayPath())
	if it.Problem != "" {
		fmt.Fprintln(out, "  "+it.Problem)
		return
	}
	for i, rc := range []core.ReplicaContent{it.LiveContent(1), it.LiveContent(2)} {
		fmt.Fprintf(out, "  root %d: %s", i+1, rc.Typ)
		if rc.Typ != core.Absent {
			fmt.Fprintf(out, ", permissions %04o, %d bytes, modified %s", rc.Desc.Perm, rc.Desc.Size, time.Unix(0, rc.Desc.Mtime).Format(time.RFC3339Nano))
			if rc.Desc.Uid >= 0 {
				owner := fmt.Sprint(rc.Desc.Uid)
				if rc.Desc.UidName != "" {
					owner = rc.Desc.UidName
				}
				fmt.Fprintf(out, ", owner %s", owner)
			}
			if rc.Desc.Gid >= 0 {
				group := fmt.Sprint(rc.Desc.Gid)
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

func (in *textInput) reconcile(ctx context.Context, items []core.ReconItem, s *Settings, ordering *sortOrder, diff func(core.ReconItem) error) ([]core.ReconItem, error) {
	auto := s.Auto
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
			fmt.Fprint(in.out, "Proceed with propagating updates? [yn] ")
			key, err := in.key()
			if err != nil {
				return nil, err
			}
			fmt.Fprintln(in.out, key)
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
				for a, b := 0, len(items)-1; a < b; a, b = a+1, b-1 {
					items[a], items[b] = items[b], items[a]
				}
			case "q", "\x1b":
				return nil, errors.New("Synchronization aborted")
			default:
				fmt.Fprintln(in.out, "y: proceed; n: review; N/S: sort name/size; W: toggle new first; D: default sort; R: reverse; q: quit")
			}
			continue
		}
		it := &items[i]
		if it.Problem != "" {
			fmt.Fprintln(in.out, decisionLine(s, *it))
			i++
			continue
		}
		fmt.Fprint(in.out, decisionLine(s, *it), "  ")
		if auto && it.Direction != core.Conflict {
			fmt.Fprintln(in.out)
			i++
			continue
		}
		prompt := "[f] "
		if it.Direction == core.Conflict {
			prompt = "[] "
		}
		fmt.Fprint(in.out, prompt)
		key, err := in.key()
		if err != nil {
			return nil, err
		}
		fmt.Fprintln(in.out, key)
		if key == "I" || key == "E" || key == "N" {
			if err := in.ignore(ctx, s, key, it.PathFor(1)); err != nil {
				return nil, err
			}
			kept := make([]core.ReconItem, 0, len(items)+1)
			for _, item := range items[:i+1] {
				if !pred.Ignored(s.Matcher, s.IgnoreNot, item.PathFor(1)) {
					kept = append(kept, item)
				}
			}
			next := len(kept)
			if !pred.Ignored(s.Matcher, s.IgnoreNot, it.PathFor(1)) {
				shared[it.Path] = true
			}
			for _, item := range items[i:] {
				if !pred.Ignored(s.Matcher, s.IgnoreNot, item.PathFor(1)) {
					kept = append(kept, item)
				}
			}
			items, i = kept, next
			continue
		}
		if matching.command(key, in.out) {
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
					fmt.Fprintln(in.out, "No default action [type '?' for help]")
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
				for a, b := 0, len(items)-1; a < b; a, b = a+1, b-1 {
					items[a], items[b] = items[b], items[a]
				}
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
						fmt.Fprintln(in.out, "Cannot invert direction")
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
				changed = true
			case "c":
				if it.Rc1.Status == core.Modified && it.Rc2.Status == core.PropsChanged {
					it.Direction, changed = core.Replica1ToReplica2, true
				}
				if it.Rc2.Status == core.Modified && it.Rc1.Status == core.PropsChanged {
					it.Direction, changed = core.Replica2ToReplica1, true
				}
				if !changed && !bulk {
					fmt.Fprintln(in.out, "Cannot set direction")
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
				if err := diff(*it); err != nil {
					fmt.Fprintln(in.out, err)
				}
			case "x":
				displayDetails(in.out, *it)
			case "l", "L":
				for _, item := range items[i:] {
					if !matching.matches(item) {
						continue
					}
					fmt.Fprintln(in.out, decisionLine(s, item))
					if key == "l" {
						displayDetails(in.out, item)
					}
				}
			default:
				fmt.Fprintln(in.out, "f: follow recommendation; n/p: next/previous; >/<: choose direction; /: skip; r: revert; m: merge; d: diff; x: details; I/E/N: permanently ignore path/extension/name; A/1/2/C/P/M: match following items; X: invert match; &/|: combine; D: pop; U: clear; -: discard; s: proceed menu; g: propagate; q: quit")
			}
			if changed || key == "\x7f" || key == "\b" || key == "\x1b[3~" {
				shareChoice(*it)
			}
			if changed && !bulk {
				fmt.Fprintln(in.out, decisionLine(s, *it))
				i++
			}
		}
	}
}
