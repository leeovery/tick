package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/leeovery/tick/internal/task"
)

// Version is set at build time via ldflags:
//
//	go build -ldflags "-X github.com/leeovery/tick/internal/cli.Version=1.2.3"
var Version = "dev"

// printVersion writes the canonical "tick version <Version>" line to w.
// Centralising the format string keeps the --version flag and the version
// subcommand byte-for-byte identical by construction rather than by test.
func printVersion(w io.Writer) error {
	return printLine(w, "tick version "+Version)
}

// App is the top-level CLI application, testable via injected writers and working directory.
type App struct {
	Stdout io.Writer
	Stderr io.Writer
	// Stdin is the standard input reader. Injected for testability (confirmation prompts).
	Stdin io.Reader
	// Getwd returns the current working directory. Injected for testability.
	Getwd func() (string, error)
	// IsTTY indicates whether stdout is a terminal. Set during flag parsing.
	IsTTY bool
	// Clock is the clock every timestamp a command stamps is read from.
	Clock func() time.Time
}

// Run parses args, dispatches subcommands, and returns the exit code exitCode
// maps the outcome to.
func (a *App) Run(args []string) int {
	flags, subcmd, subArgs, parseErr := parseArgs(args[1:])
	if parseErr != nil {
		return a.exitCode(parseErr)
	}

	flagArgs, literals := splitLiteralArgs(subArgs, flags.literals)
	in := Input{
		Stdout:   a.Stdout,
		Stderr:   a.Stderr,
		Stdin:    a.Stdin,
		Clock:    a.Clock,
		FlagArgs: flagArgs,
		Literals: literals,
	}

	// --version global flag short-circuits before help and subcommand dispatch,
	// mirroring the existing version subcommand output byte-for-byte.
	if flags.version {
		return a.exitCode(printVersion(a.Stdout))
	}

	if subcmd == "" {
		return a.exitCode(printText(a.Stdout, topLevelHelp()))
	}

	// Version bypasses format/formatter machinery — always plain text.
	if subcmd == "version" {
		if err := validateCommandLine(subcmd, flagArgs, literals); err != nil {
			return a.exitCode(err)
		}
		return a.exitCode(printVersion(a.Stdout))
	}

	// Help bypasses format/formatter machinery — always plain text.
	if subcmd == "help" {
		return a.handleHelp(flagArgs, literals)
	}
	if flags.help {
		return a.handleHelp([]string{subcmd}, nil)
	}

	if !knownCommand(commandFlags, subcmd) {
		return a.exitCode(unknownCommandError(subcmd))
	}

	// Plain-text commands bypass format/formatter machinery: they print the
	// same text whatever format flag is given.
	if cmd, ok := plainTextCommand(subcmd); ok {
		if err := validateCommandLine(subcmd, flagArgs, literals); err != nil {
			return a.exitCode(err)
		}
		in.Format.Logger = a.verboseLogger(flags)
		if cmd.readsProject {
			var err error
			if in.Dir, err = a.workingDir(); err != nil {
				return a.exitCode(err)
			}
		}
		return a.exitCode(cmd.run(in))
	}

	fc, err := NewFormatConfig(flags, a.autoFormat())
	if err != nil {
		return a.exitCode(err)
	}

	fc.Logger = a.verboseLogger(flags)
	fc.Warnings = a.Stderr

	fmtr := NewFormatter(fc.Format)

	if fc.Logger != nil {
		var formatName string
		switch fc.Format {
		case FormatToon:
			formatName = "toon"
		case FormatPretty:
			formatName = "pretty"
		case FormatJSON:
			formatName = "json"
		}
		fc.Logger.Log("format resolved: " + formatName)
	}

	qualifiedCmd, cmdFlagArgs := qualifyCommand(subcmd, flagArgs)
	if err := validateCommandLine(qualifiedCmd, cmdFlagArgs, literals); err != nil {
		return a.exitCode(err)
	}

	in.Format, in.Formatter = fc, fmtr
	if in.Dir, err = a.workingDir(); err != nil {
		return a.exitCode(err)
	}
	return a.exitCode(dispatch(subcmd, in))
}

// autoFormat is the format output takes when no flag names one: pretty for a
// terminal, toon for anything else.
func (a *App) autoFormat() Format {
	if a.IsTTY {
		return FormatPretty
	}
	return FormatToon
}

// workingDir returns the directory tick runs in, the start of its search for
// the project.
func (a *App) workingDir() (string, error) {
	dir, err := a.Getwd()
	if err != nil {
		return "", fmt.Errorf("could not determine working directory: %w", err)
	}
	return dir, nil
}

// dispatch runs the formatted command subcmd with its input.
func dispatch(subcmd string, in Input) error {
	switch subcmd {
	case "init":
		return RunInit(in)
	case "create":
		return RunCreate(in)
	case "list":
		return runListCommand(in)
	case "show":
		return RunShow(in)
	case "update":
		return RunUpdate(in)
	case "ready":
		return runListCommand(in, "--ready")
	case "blocked":
		return runListCommand(in, "--blocked")
	case "dep":
		return runDepCommand(in)
	case "note":
		return runNoteCommand(in)
	case "remove":
		return runRemoveCommand(in)
	case "stats":
		return RunStats(in)
	case "rebuild":
		return RunRebuild(in)
	default:
		action, err := task.ParseAction(subcmd)
		if err != nil {
			return unknownCommandError(subcmd)
		}
		return RunTransition(TransitionInput{Input: in, Action: action})
	}
}

// plainText is a command that prints plain text rather than a formatted
// document: its runner, and whether it reads the project, so needs the
// working directory.
type plainText struct {
	run          func(Input) error
	readsProject bool
}

// plainTextCommand returns the plain-text command subcmd names, with ok false
// for every other command.
func plainTextCommand(subcmd string) (cmd plainText, ok bool) {
	switch subcmd {
	case "doctor":
		return plainText{run: runDoctorCommand, readsProject: true}, true
	case "setup":
		return plainText{run: RunSetup}, true
	case "agent":
		return plainText{run: RunAgent, readsProject: true}, true
	default:
		return plainText{}, false
	}
}

// runListCommand implements list, and ready and blocked as list with their
// filter flag preset.
func runListCommand(in Input, preset ...string) error {
	filter, parent, err := parseListFlags(append(preset, in.FlagArgs...), in.Literals)
	if err != nil {
		return usage(err)
	}
	return RunList(ListInput{Input: in, Filter: filter, Parent: parent})
}

// handleHelp implements the help command and --help/-h flag. Only an argument
// before the end-of-flags marker can be a flag; a literal names a command.
func (a *App) handleHelp(flagArgs, literals []string) int {
	args := slices.Concat(flagArgs, literals)
	if len(args) == 0 {
		return a.exitCode(printText(a.Stdout, topLevelHelp()))
	}
	if extra := helpExtraArgument(args); extra != "" {
		return a.exitCode(unexpectedArgumentError(extra, "help"))
	}
	if len(flagArgs) > 0 && flagArgs[0] == "--all" {
		return a.exitCode(printText(a.Stdout, allHelp()))
	}
	if len(flagArgs) > 0 && strings.HasPrefix(flagArgs[0], "-") {
		return a.exitCode(unknownFlagError(flagArgs[0], "help"))
	}
	cmd := findCommand(args[0])
	if cmd == nil {
		return a.exitCode(unknownCommandError(args[0]))
	}
	return a.exitCode(printText(a.Stdout, commandHelp(cmd)))
}

// helpExtraArgument returns the first of args help doesn't take, or "" when
// it takes them all: a command name, then for a command with sub-commands
// (dep, note) one of their names, whose help is the command's own.
func helpExtraArgument(args []string) string {
	taken := 1
	if len(args) > 1 {
		if _, ok := commandFlags[args[0]+" "+args[1]]; ok {
			taken = 2
		}
	}
	if len(args) > taken {
		return args[taken]
	}
	return ""
}

const endOfFlagsMarker = "--"

// globalFlags holds parsed global CLI flags.
type globalFlags struct {
	quiet   bool
	verbose bool
	toon    bool
	pretty  bool
	json    bool
	help    bool
	version bool
	// literals counts the trailing arguments that followed the end-of-flags marker.
	literals int
}

// parseArgs separates global flags from the subcommand and its arguments.
// Global flags are extracted from all positions (before and after the subcommand),
// following the pattern of tools like git where "git commit --verbose" works the
// same as "git --verbose commit". The first bare "--" ends flag parsing: it is
// dropped from the returned args, no later argument sets a global flag, and each
// argument appended to the returned args is counted in flags.literals. Command
// resolution continues past the marker, so a marker before the subcommand still
// leaves the next argument as the subcommand and does not count it. Returns the
// parsed global flags, the subcommand name, the remaining subcommand-specific
// args, and an error if an unknown flag appears before the subcommand.
func parseArgs(args []string) (globalFlags, string, []string, error) {
	var flags globalFlags
	var subcmd string
	var rest []string

	foundCmd := false
	pastMarker := false
	for _, arg := range args {
		if !pastMarker {
			if arg == endOfFlagsMarker {
				pastMarker = true
				continue
			}
			if applyGlobalFlag(&flags, arg) {
				continue
			}
		}
		if !foundCmd {
			if strings.HasPrefix(arg, "-") {
				return flags, "", nil, usageWithFix(fmt.Errorf("unknown flag %q", arg), helpFix(""))
			}
			subcmd = arg
			foundCmd = true
			continue
		}
		rest = append(rest, arg)
		if pastMarker {
			flags.literals++
		}
	}
	return flags, subcmd, rest, nil
}

// qualifyCommand determines the fully-qualified command name for validation.
// For two-level commands (dep, note), it peeks at the first argument in flagArgs
// to form "dep add", "dep remove", etc. and returns the remaining args after the
// sub-subcommand. If the sub-subcommand is not a known sub-subcommand, it returns
// the top-level command and full flagArgs (the handler will produce its own error
// for unknown sub-subcommands).
func qualifyCommand(subcmd string, flagArgs []string) (string, []string) {
	if subcmd != "dep" && subcmd != "note" {
		return subcmd, flagArgs
	}
	if len(flagArgs) == 0 {
		return subcmd, flagArgs
	}
	sub := flagArgs[0]
	switch sub {
	case "add", "remove":
		return subcmd + " " + sub, flagArgs[1:]
	case "tree":
		if subcmd == "dep" {
			return subcmd + " " + sub, flagArgs[1:]
		}
		return subcmd, flagArgs
	default:
		return subcmd, flagArgs
	}
}

// applyGlobalFlag checks if arg is a known global flag and applies it to flags.
// Returns true if the arg was a global flag, false otherwise.
func applyGlobalFlag(flags *globalFlags, arg string) bool {
	switch arg {
	case "--quiet", "-q":
		flags.quiet = true
	case "--verbose", "-v":
		flags.verbose = true
	case "--toon":
		flags.toon = true
	case "--pretty":
		flags.pretty = true
	case "--json":
		flags.json = true
	case "--help", "-h":
		flags.help = true
	case "--version", "-V":
		flags.version = true
	default:
		return false
	}
	return true
}
