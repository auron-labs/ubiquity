// unison is a Go port of the Unison file synchronizer
// (github.com/bcpierce00/unison v2.53.8). See docs/CONTRACTS.md.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/aaronflorey/unison-rs/internal/cli"
	"github.com/aaronflorey/unison-rs/internal/prefs"
	"github.com/aaronflorey/unison-rs/internal/server"
	"github.com/aaronflorey/unison-rs/internal/session"
)

const version = "0.1.0"

func main() {
	os.Exit(run())
}

func run() int {
	parsed, err := cli.Parse(os.Args[1:])
	if err != nil {
		if ae, ok := err.(*cli.ArgError); ok {
			fmt.Fprintf(os.Stderr, "unison: %s.\n", ae.Msg)
			cli.Usage(os.Stderr)
			return 2
		}
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	early := parsed.Early

	if _, ok := early["version"]; ok {
		fmt.Printf("unison version %s\n", version)
		return 0
	}
	if v, ok := early["doc"]; ok {
		return printDoc(v)
	}
	if _, ok := early["help"]; ok {
		cli.Usage(os.Stdout)
		return 0
	}
	if _, ok := early["server"]; ok {
		return server.Run(os.Stdin, os.Stdout, os.Stderr)
	}
	if v, ok := early["socket"]; ok {
		_ = v
		fmt.Fprintln(os.Stderr, "unison: socket server mode is not supported (use ssh:// roots)")
		return 1
	}
	if ui, ok := early["ui"]; ok {
		for _, u := range ui {
			if u != "text" {
				fmt.Fprintln(os.Stderr, "unison: this build supports only '-ui text'")
				return 1
			}
		}
	}

	ctx := context.Background()
	s, err := session.Load(ctx, prefs.StateDir(), parsed.Positionals, parsed.Overrides)
	if err != nil {
		fmt.Fprintln(os.Stderr, "unison:", err)
		return 3
	}
	return session.Run(ctx, s, os.Stdout, os.Stderr)
}

func printDoc(args []string) int {
	topic := "topics"
	if len(args) > 0 {
		topic = args[0]
	}
	switch topic {
	case "topics":
		fmt.Println("Documentation topics:")
		fmt.Println("          all  the full manual")
		fmt.Println("       topics  this list")
	case "all":
		fmt.Println("(port in progress — see docs/CONTRACTS.md for the behavior contract)")
	default:
		fmt.Printf("Documentation topic %s not recognized.\n", topic)
	}
	return 0
}
