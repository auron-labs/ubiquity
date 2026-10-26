package session

import (
	"fmt"
	"io"

	"github.com/aaronflorey/unison-rs/internal/core"
)

type selectionStack []func(core.ReconItem) bool

func (stack selectionStack) matches(it core.ReconItem) bool {
	return len(stack) == 0 || stack[len(stack)-1](it)
}

func (stack *selectionStack) command(key string, out io.Writer) bool {
	var predicate func(core.ReconItem) bool
	switch key {
	case "A", "*":
		predicate = func(core.ReconItem) bool { return true }
	case "1", "2", "C", "M":
		direction := map[string]core.Direction{"1": core.Replica1ToReplica2, "2": core.Replica2ToReplica1, "C": core.Conflict, "M": core.MergeDir}[key]
		predicate = func(it core.ReconItem) bool { return it.Problem == "" && it.Direction == direction }
	case "P", "=":
		predicate = func(it core.ReconItem) bool {
			return it.Problem == "" && (it.Rc1.Status == core.PropsChanged && (it.Rc2.Status == core.PropsChanged || it.Rc2.Status == core.Unchanged) || it.Rc1.Status == core.Unchanged && it.Rc2.Status == core.PropsChanged)
		}
	case "U", "$":
		if len(*stack) == 0 {
			fmt.Fprintln(out, "Matching condition already disabled")
		} else {
			*stack = nil
			fmt.Fprintln(out, "  Disabling matching condition")
		}
		return true
	case "D", "_", "X", "!", "&", "|":
		if len(*stack) == 0 {
			fmt.Fprintln(out, "Matching condition not enabled")
			return true
		}
		n := len(*stack)
		top := (*stack)[n-1]
		switch key {
		case "D", "_":
			*stack = (*stack)[:n-1]
			if n == 1 {
				fmt.Fprintln(out, "  Disabling matching condition")
			}
		case "X", "!":
			(*stack)[n-1] = func(it core.ReconItem) bool { return !top(it) }
		case "&", "|":
			if n < 2 {
				fmt.Fprintln(out, "Missing previous matching condition")
				return true
			}
			previous := (*stack)[n-2]
			*stack = (*stack)[:n-1]
			(*stack)[n-2] = func(it core.ReconItem) bool {
				if key == "&" {
					return top(it) && previous(it)
				}
				return top(it) || previous(it)
			}
		}
		return true
	default:
		return false
	}
	if len(*stack) == 0 {
		fmt.Fprintln(out, "  Enabling matching condition")
	}
	*stack = append(*stack, predicate)
	return true
}

func matchingAction(key string) bool {
	switch key {
	case ">", ".", "\x1b[C", "<", ",", "\x1b[D", "r", "u", "m", "/", ":", "i", "]", "\"", "[", "'", "c", "d", "x":
		return true
	}
	return false
}
