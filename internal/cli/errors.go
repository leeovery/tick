package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/leeovery/tick/internal/task"
)

// usageError is a command line Tick can't act on: an unknown command or flag,
// a missing or malformed argument, or a flag value that doesn't parse. exitCode
// maps it to 2.
type usageError struct{ err error }

func (e *usageError) Error() string { return e.err.Error() }
func (e *usageError) Unwrap() error { return e.err }

// usage marks err as a usage error.
func usage(err error) error {
	return &usageError{err: err}
}

// fixedError is an error with what the person does about it, kept apart from
// the message so exitCode can print it on a line of its own.
type fixedError struct {
	err error
	fix string
}

func (e *fixedError) Error() string { return e.err.Error() }
func (e *fixedError) Unwrap() error { return e.err }

// Fix is the line exitCode prints after the error.
func (e *fixedError) Fix() string { return e.fix }

// withFix gives err the fix exitCode prints after it.
func withFix(err error, fix string) error {
	return &fixedError{err: err, fix: fix}
}

// usageWithFix marks err as a usage error with the fix exitCode prints after it.
func usageWithFix(err error, fix string) error {
	return usage(withFix(err, fix))
}

// missingArgument is the usage error for a command line short of an argument
// it needs, with command's usage as its fix.
func missingArgument(message, command string) error {
	return usageWithFix(errors.New(message), usageFix(command))
}

// usageFix is the fix giving command's usage as help gives it: a sub-command
// such as "dep add" its own line, dep and note one line per sub-command. A
// command help doesn't know points at help instead.
func usageFix(command string) string {
	usage, ok := usageOf(command)
	if !ok {
		return helpFix(command)
	}
	return usageBlock(usage)
}

// helpFix is the fix pointing at command's help, or at the top-level help when
// command is empty. A two-level command ("dep add") points at its parent's.
func helpFix(command string) string {
	if command == "" {
		return "Run tick help for usage."
	}
	return fmt.Sprintf("Run tick help %s for usage.", helpCommand(command))
}

// unknownFlagError is the usage error for a flag command doesn't take, naming
// the whole argument and pointing at command's help.
func unknownFlagError(arg, command string) error {
	return usageWithFix(fmt.Errorf("unknown flag %q for %q", arg, command), helpFix(command))
}

// unexpectedArgumentError is the usage error for an argument past the last
// one command takes, pointing at command's help.
func unexpectedArgumentError(arg, command string) error {
	return usageWithFix(fmt.Errorf("unexpected argument %q for %q", arg, command), helpFix(command))
}

// unknownCommandError is the usage error for a command Tick doesn't have.
func unknownCommandError(name string) error {
	return usageWithFix(fmt.Errorf("unknown command %q", name), helpFix(""))
}

// errReported is a failure the command's own output has already reported,
// such as a declined confirmation or a doctor report that found errors:
// exitCode prints nothing more for it.
var errReported = errors.New("already reported")

// exitInterrupted is the exit code of a run an interrupt cut short: 128 plus
// SIGINT's number, as a shell reports a process the interrupt ended.
const exitInterrupted = 130

// exitCode is the one renderer of errors: it reports err on stderr, then its
// fix on a line of its own when it carries one, and returns the exit code err
// maps to: 0 for nil, 2 for a usage error, 1 for any other. An err once ctx
// has ended is the interrupt's doing, whatever it wraps (SQLite reports its
// own "interrupted"), so it exits 130 and prints nothing, as a shell's
// interrupt would.
func (a *App) exitCode(ctx context.Context, err error) int {
	if err == nil {
		return 0
	}
	if ctx.Err() != nil {
		return exitInterrupted
	}
	if errors.Is(err, errReported) {
		return 1
	}
	err = classify(err)
	// The exit code still reports err when stderr can't take its message.
	_, _ = fmt.Fprintf(a.Stderr, "Error: %s\n", err)
	if f, ok := errors.AsType[*fixedError](err); ok {
		_, _ = fmt.Fprintln(a.Stderr, f.Fix())
	}
	if _, ok := errors.AsType[*usageError](err); ok {
		return 2
	}
	return 1
}

// classify gives the errors other packages report what only the cli knows of
// them: whether one is a usage error, and its fix, which names a command. Each
// of the cli's own errors is given its fix where it is made; another package's
// gets it here. Any other err is returned as it is.
func classify(err error) error {
	if _, ok := errors.AsType[*usageError](err); ok {
		return err
	}
	if errors.Is(err, task.ErrIDTooShort) {
		return usageWithFix(err, shortIDFix)
	}
	if errors.Is(err, task.ErrRemovalChanged) {
		return withFix(err, "Run tick remove again.")
	}
	if c, ok := errors.AsType[*task.CancelledTaskError](err); ok {
		return withFix(err, fmt.Sprintf("Reopen %s first.", c.ID))
	}
	return err
}

// shortIDFix is the fix for an ID too short to name any task.
const shortIDFix = "Give at least 3 hex characters of the ID, as in tick-a3f."
