package cli

import (
	"fmt"
	"io"

	"github.com/leeovery/tick/internal/storage"
)

// VerboseLogger writes verbose debug messages to a writer (intended for stderr).
// All messages are prefixed with "verbose: " for grep-ability.
// A nil VerboseLogger is a no-op (safe to call Log on nil receiver).
type VerboseLogger struct {
	w io.Writer
}

// NewVerboseLogger creates a VerboseLogger that writes to the given writer.
func NewVerboseLogger(w io.Writer) *VerboseLogger {
	return &VerboseLogger{w: w}
}

// Log writes a verbose-prefixed message. Safe to call on a nil receiver (no-op).
func (vl *VerboseLogger) Log(msg string) {
	if vl == nil {
		return
	}
	fmt.Fprintf(vl.w, "verbose: %s\n", msg)
}

// verboseLogger returns a VerboseLogger writing to the App's stderr when flags
// ask for verbose output, and nil otherwise.
func (a *App) verboseLogger(flags globalFlags) *VerboseLogger {
	if !flags.verbose {
		return nil
	}
	return NewVerboseLogger(a.Stderr)
}

// storeOpts returns the storage.StoreOption(s) the FormatConfig asks for: verbose
// logging when it has a Logger, and warnings when it has a Warnings writer.
func storeOpts(fc FormatConfig) []storage.StoreOption {
	var opts []storage.StoreOption
	if fc.Logger != nil {
		opts = append(opts, storage.WithVerbose(fc.Logger.Log))
	}
	if fc.Warnings != nil {
		opts = append(opts, storage.WithWarnings(func(msg string) {
			// A warning that can't reach stderr has nowhere left to go.
			_, _ = fmt.Fprintf(fc.Warnings, "warning: %s\n", msg)
		}))
	}
	return opts
}
