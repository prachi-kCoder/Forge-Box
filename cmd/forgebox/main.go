package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/forgebox/forgebox/internal/cli"
)

func main() {
	if err := cli.Run(os.Args[1:]); err != nil {
		var exit interface{ ExitCode() int }
		if errors.As(err,&exit){os.Exit(exit.ExitCode())}
		fmt.Fprintln(os.Stderr, "forgebox:", err)
		os.Exit(1)
	}
}
