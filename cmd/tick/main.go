// Package main is the entry point for the tick CLI tool.
package main

import (
	"os"
	"time"

	"github.com/leeovery/tick/internal/cli"
)

func main() {
	app := &cli.App{
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Stdin:  os.Stdin,
		Getwd:  os.Getwd,
		IsTTY:  cli.DetectTTY(os.Stdout),
		Clock:  time.Now,
	}
	os.Exit(app.Run(os.Args))
}
