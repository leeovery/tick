// Package main is the entry point for the tick CLI tool.
package main

import (
	"context"
	"os"
	"os/signal"
	"time"

	"github.com/leeovery/tick/internal/cli"
)

func main() {
	os.Exit(run(context.Background(), os.Args))
}

// run turns an interrupt into the cancellation of the context every command
// runs under, then runs the one args name. A second interrupt ends the process
// at once, as one would with nothing watching it.
func run(ctx context.Context, args []string) int {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	context.AfterFunc(ctx, stop)

	app := &cli.App{
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Stdin:  os.Stdin,
		Getwd:  os.Getwd,
		IsTTY:  cli.DetectTTY(os.Stdout),
		Clock:  time.Now,
	}
	return app.Run(ctx, args)
}
