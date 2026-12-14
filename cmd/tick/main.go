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
// runs under, then runs the one args name. A run an interrupt came during
// ends by the interrupt itself once it returns, whatever it returned: one cut
// short has printed nothing, and one whose write the interrupt let finish has
// printed its result.
func run(ctx context.Context, args []string) int {
	ctx, stop := watchInterrupt(ctx)
	defer stop()

	app := &cli.App{
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Stdin:  os.Stdin,
		Getwd:  os.Getwd,
		IsTTY:  cli.DetectTTY(os.Stdout),
		Clock:  time.Now,
	}
	code := app.Run(ctx, args)
	if ctx.Err() != nil {
		dieByInterrupt()
	}
	return code
}

// watchInterrupt returns ctx ended by an interrupt, and the stop that lets the
// interrupt go. A second interrupt ends the process at once, as one would with
// nothing watching it. An interrupt the process started ignoring, as a
// non-interactive shell ignores it for a command it runs in the background,
// stays ignored: watching it would install a handler over the ignore.
func watchInterrupt(ctx context.Context) (context.Context, context.CancelFunc) {
	if signal.Ignored(os.Interrupt) {
		return ctx, func() {}
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	context.AfterFunc(ctx, stop)
	return ctx, stop
}

// dieByInterrupt ends the process by SIGINT, so its shell reports a death by
// the signal, as it would with nothing watching it. bash carries a script on
// past a command that exits, whatever its code, and stops one only when its
// command dies by the interrupt. Once reset, nothing watches SIGINT, so the
// runtime ends the process by it. The signal lands on another thread, so it
// waits for it; should it never land, it returns and main exits with run's code.
func dieByInterrupt() {
	signal.Reset(os.Interrupt)
	self, err := os.FindProcess(os.Getpid())
	if err != nil || self.Signal(os.Interrupt) != nil {
		return
	}
	time.Sleep(time.Second)
}
