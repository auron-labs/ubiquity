package main

import (
	"context"
	"fmt"
	"os"

	"github.com/aaronflorey/unison-rs/internal/prefs"
)

func main() {
	const usage = "Usage: prf-to-pkl INPUT.prf OUTPUT.pkl"
	args := os.Args[1:]
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Println(usage)
		return
	}
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err := prefs.ConvertPRF(context.Background(), args[0], args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "prf-to-pkl:", err)
		os.Exit(1)
	}
}
