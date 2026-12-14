package cli

import (
	"io"
	"slices"
	"time"

	"github.com/leeovery/tick/internal/doctor"
	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

// Input is what every command handler takes: the project directory, the
// resolved format and its formatter, the standard streams, the clock, and the
// command line's arguments split at the end-of-flags marker. App builds it
// once per run; a command that takes no arguments gets it with both halves empty.
type Input struct {
	Dir       string
	Format    FormatConfig
	Formatter Formatter
	Stdout    io.Writer
	Stderr    io.Writer
	Stdin     io.Reader
	Clock     func() time.Time
	FlagArgs  []string
	Literals  []string
}

// Now returns the clock's time in UTC, truncated to the second: the form every
// timestamp a command stamps is stored in.
func (in Input) Now() time.Time {
	return in.Clock().UTC().Truncate(time.Second)
}

// withFlagArgs returns in with its flag half replaced, for a command that
// consumes a leading sub-command word before handing the rest on.
func (in Input) withFlagArgs(flagArgs []string) Input {
	in.FlagArgs = flagArgs
	return in
}

// positional returns every argument in order, the flag half then the literals,
// for a command whose arguments are all positional.
func (in Input) positional() []string {
	return slices.Concat(in.FlagArgs, in.Literals)
}

// ListInput is the list command's input: the shared base, the parsed filter,
// and --parent's value as typed, which RunList parses into the filter once it
// has found the project.
type ListInput struct {
	Input
	Filter storage.ListFilter
	Parent string
}

// TransitionInput is a status transition command's input: the shared base and
// the action the command names.
type TransitionInput struct {
	Input
	Action task.Action
}

// RemoveInput is what the remove command's write takes: the shared base, the
// IDs as typed, and the scope the confirmation prompt showed (nil when nothing
// was shown).
type RemoveInput struct {
	Input
	IDs       []task.PartialID
	Confirmed *task.RemovalScope
}

// DoctorInput is the doctor command's input: the shared base, the runner
// holding the checks, and the .tick directory they run against.
type DoctorInput struct {
	Input
	Runner  *doctor.DiagnosticRunner
	TickDir string
}
