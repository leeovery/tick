package cli

import (
	"io"
	"slices"
	"strings"
	"time"

	"github.com/leeovery/tick/internal/doctor"
	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

// Input is what every command handler takes: the project directory, the
// resolved format and its formatter, the standard streams, the clock, the
// command line as typed, and its arguments split at the end-of-flags marker.
// App builds it once per run; a command that takes no arguments gets it with
// both halves empty.
type Input struct {
	Dir       string
	Format    FormatConfig
	Formatter Formatter
	Stdout    io.Writer
	Stderr    io.Writer
	Stdin     io.Reader
	Clock     func() time.Time
	Args      []string // every argument after tick, as typed
	FlagArgs  []string
	Literals  []string
}

// Now returns the clock's time in UTC, truncated to the second: the form every
// timestamp a command stamps is stored in.
func (in Input) Now() time.Time {
	return in.Clock().UTC().Truncate(time.Second)
}

// asJSON returns the command line as typed, asking for JSON in place of any
// other format: the command a fix gives to show the same answer another way.
// Each argument a shell would split or expand is quoted.
func (in Input) asJSON() string {
	words := []string{"tick"}
	marked := false
	for _, arg := range in.Args {
		if !marked && arg == "--" {
			words = append(words, "--json")
			marked = true
		}
		if !marked && formatFlags[arg] {
			continue
		}
		words = append(words, shellWord(arg))
	}
	if !marked {
		words = append(words, "--json")
	}
	return strings.Join(words, " ")
}

// formatFlags are the global flags that choose the output format.
var formatFlags = map[string]bool{"--toon": true, "--pretty": true, "--json": true}

// shellWord returns arg as a shell reads it back: as it is when it holds only
// characters a shell leaves alone, otherwise single-quoted.
func shellWord(arg string) string {
	if arg != "" && strings.IndexFunc(arg, needsQuoting) < 0 {
		return arg
	}
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

// needsQuoting reports whether a shell could split or expand an argument
// holding r: anything but a letter, a digit or punctuation a shell leaves alone.
func needsQuoting(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return false
	default:
		return !strings.ContainsRune("-_./:=,@+%", r)
	}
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
