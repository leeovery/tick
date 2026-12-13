package cli

import (
	"fmt"
	"maps"
	"strings"
)

// FlagDef describes a command flag's behavior.
type FlagDef struct {
	TakesValue bool
}

// CommandFlags maps command names to their valid flags and flag definitions.
type CommandFlags map[string]map[string]FlagDef

// globalFlagSet contains all global flags that are accepted by every command.
// parseArgs applies and drops them wherever they appear before the end-of-flags
// marker; after it they are ordinary text.
var globalFlagSet = map[string]bool{
	"--quiet":   true,
	"-q":        true,
	"--verbose": true,
	"-v":        true,
	"--toon":    true,
	"--pretty":  true,
	"--json":    true,
	"--help":    true,
	"-h":        true,
	"--version": true,
	"-V":        true,
}

// commandFlags is the central registry of valid per-command flags.
var commandFlags = withListFilters(CommandFlags{
	"setup": {},
	"init":  {},
	"agent": {},
	"create": {
		"--priority":    {TakesValue: true},
		"--description": {TakesValue: true},
		"--blocked-by":  {TakesValue: true},
		"--blocks":      {TakesValue: true},
		"--parent":      {TakesValue: true},
		"--type":        {TakesValue: true},
		"--tags":        {TakesValue: true},
		"--refs":        {TakesValue: true},
	},
	"update": {
		"--title":             {TakesValue: true},
		"--description":       {TakesValue: true},
		"--priority":          {TakesValue: true},
		"--parent":            {TakesValue: true},
		"--clear-description": {TakesValue: false},
		"--type":              {TakesValue: true},
		"--clear-type":        {TakesValue: false},
		"--tags":              {TakesValue: true},
		"--clear-tags":        {TakesValue: false},
		"--refs":              {TakesValue: true},
		"--clear-refs":        {TakesValue: false},
		"--blocks":            {TakesValue: true},
	},
	"list": {
		"--ready":    {TakesValue: false},
		"--blocked":  {TakesValue: false},
		"--status":   {TakesValue: true},
		"--priority": {TakesValue: true},
		"--parent":   {TakesValue: true},
		"--type":     {TakesValue: true},
		"--tag":      {TakesValue: true},
		"--count":    {TakesValue: true},
	},
	"show": {
		"--field":  {TakesValue: true},
		"--fields": {TakesValue: true},
	},
	"start":       {},
	"done":        {},
	"cancel":      {},
	"reopen":      {},
	"dep add":     {},
	"dep remove":  {},
	"dep tree":    {},
	"note add":    {},
	"note remove": {},
	"remove": {
		"--force": {TakesValue: false},
		"-f":      {TakesValue: false},
	},
	"stats":   {},
	"doctor":  {},
	"rebuild": {},
})

// flagScanLimit caps how many leading arguments ValidateFlags inspects for a
// command whose remaining arguments are free text by definition. A command
// absent from the map is scanned in full.
var flagScanLimit = map[string]int{
	"note add": 1,
}

// withListFilters adds ready and blocked to flags, each taking list's flags
// without --ready and --blocked, which the command already implies or
// contradicts, so neither drifts from list.
func withListFilters(flags CommandFlags) CommandFlags {
	flags["ready"] = copyFlagsExcept(flags["list"], "--ready", "--blocked")
	flags["blocked"] = copyFlagsExcept(flags["list"], "--blocked", "--ready")
	return flags
}

// copyFlagsExcept returns a shallow copy of source with the excluded keys removed.
func copyFlagsExcept(source map[string]FlagDef, exclude ...string) map[string]FlagDef {
	result := make(map[string]FlagDef, len(source))
	maps.Copy(result, source)
	for _, e := range exclude {
		delete(result, e)
	}
	return result
}

// ValidateFlags checks that all flag-like arguments in args are valid for the given command.
// A value-taking flag may carry its value attached as "--flag=value" or separated as the
// following argument. Global flags are always accepted, exact-match only. An unknown
// flag is a usage error naming the whole argument and the command, with the command's
// help as its fix; a two-level command ("dep add") points at its parent's help.
// A separated value missing from the end of args is a usage error naming the flag.
// Commands listed in flagScanLimit have only their leading arguments inspected.
func ValidateFlags(command string, args []string, flags CommandFlags) error {
	_, err := scanFlags(command, args, flags)
	return err
}

// scanFlags checks args as ValidateFlags does, and returns the positional
// arguments among them, in order: every argument that is neither a flag nor a
// flag's separated value.
func scanFlags(command string, args []string, flags CommandFlags) ([]string, error) {
	cmdFlags := flags[command]

	scanEnd := len(args)
	if limit, capped := flagScanLimit[command]; capped {
		scanEnd = min(limit, scanEnd)
	}

	var positionals []string
	for i := 0; i < scanEnd; i++ {
		arg := args[i]
		if !isFlagShaped(arg) {
			positionals = append(positionals, arg)
			continue
		}

		if globalFlagSet[arg] {
			continue
		}

		name, _, attached := cutFlagValue(arg)
		def, ok := cmdFlags[name]
		if !ok || (attached && !def.TakesValue) {
			return nil, unknownFlagError(arg, command)
		}

		if def.TakesValue && !attached {
			i++
			if i >= len(args) {
				return nil, usage(fmt.Errorf("%s requires a value", name))
			}
		}
	}

	return append(positionals, args[scanEnd:]...), nil
}

// isFlagShaped reports whether arg reads as a flag: it begins with "-" and is
// not a negative number such as "-1".
func isFlagShaped(arg string) bool {
	if !strings.HasPrefix(arg, "-") {
		return false
	}
	return len(arg) == 1 || arg[1] < '0' || arg[1] > '9'
}

// argumentLimits holds how many positional arguments each command takes at
// most. A command absent from it takes any number: note add's text, remove's
// IDs, and a dep or note command line whose sub-command its handler refuses.
var argumentLimits = map[string]int{
	"setup":       0,
	"init":        0,
	"agent":       0,
	"list":        0,
	"ready":       0,
	"blocked":     0,
	"stats":       0,
	"doctor":      0,
	"rebuild":     0,
	"version":     0,
	"create":      1,
	"show":        1,
	"update":      1,
	"start":       1,
	"done":        1,
	"cancel":      1,
	"reopen":      1,
	"dep tree":    1,
	"dep add":     2,
	"dep remove":  2,
	"note remove": 2,
}

// validateCommandLine checks command's flags through ValidateFlags, then refuses
// the first positional argument, before or after the end-of-flags marker, past
// the number argumentLimits allows command.
func validateCommandLine(command string, flagArgs, literals []string) error {
	positionals, err := scanFlags(command, flagArgs, commandFlags)
	if err != nil {
		return err
	}
	positionals = append(positionals, literals...)
	limit, limited := argumentLimits[command]
	if !limited || len(positionals) <= limit {
		return nil
	}
	return unexpectedArgumentError(positionals[limit], command)
}

// knownCommand reports whether flags registers name as a command, alone or as
// the parent of its sub-commands ("dep" for "dep add"). A two-level key given
// as one argument ("dep add") names no command.
func knownCommand(flags CommandFlags, name string) bool {
	for command := range flags {
		if helpCommand(command) == name {
			return true
		}
	}
	return false
}

// helpCommand returns the command name to use in help references.
// For two-level commands (containing a space), it returns the parent command.
// For single-level commands, it returns the command itself.
func helpCommand(command string) string {
	if before, _, ok := strings.Cut(command, " "); ok {
		return before
	}
	return command
}

// splitLiteralArgs splits the trailing n arguments off args as literals: text the
// caller placed after the end-of-flags marker, which must not be inspected as
// flags. When literals are split off, flagArgs has its capacity clipped, so
// appending to it cannot overwrite the first literal.
func splitLiteralArgs(args []string, n int) (flagArgs, literals []string) {
	n = min(n, len(args))
	if n <= 0 {
		return args, nil
	}
	boundary := len(args) - n
	return args[:boundary:boundary], args[boundary:]
}

// cutFlagValue cuts a flag-shaped argument at its first "=", returning the name
// before it, the value after it, and whether an "=" was present. An argument not
// beginning with "-" is returned whole, with attached false.
func cutFlagValue(arg string) (name, value string, attached bool) {
	if !strings.HasPrefix(arg, "-") {
		return arg, "", false
	}
	name, value, attached = strings.Cut(arg, "=")
	return name, value, attached
}

// flagScanner walks a command's flag arguments, exposing each one whole and cut
// into an attached flag name and value, and resolving a flag's value from either
// spelling. Callers switch on name, read whole for a positional, and call value
// for a flag that takes one.
type flagScanner struct {
	args []string
	i    int
	// whole is the current argument exactly as given.
	whole string
	// name is whole up to its first "=", for a flag-shaped argument.
	name          string
	attachedValue string
	attached      bool
}

func newFlagScanner(args []string) *flagScanner {
	return &flagScanner{args: args, i: -1}
}

// next advances to the following argument, reporting whether one was available.
func (s *flagScanner) next() bool {
	s.i++
	if s.i >= len(s.args) {
		return false
	}
	s.whole = s.args[s.i]
	s.name, s.attachedValue, s.attached = cutFlagValue(s.whole)
	return true
}

// value returns the current flag's value: the attached one when the argument
// carried "=", otherwise the following argument, which it consumes. ok is false
// when a separated value is called for and no argument follows.
func (s *flagScanner) value() (v string, ok bool) {
	if s.attached {
		return s.attachedValue, true
	}
	if s.i+1 >= len(s.args) {
		return "", false
	}
	s.i++
	return s.args[s.i], true
}
