package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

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
}

// Run parses args, dispatches subcommands, and returns an exit code (0 = success, 1 = error).
func (a *App) Run(args []string) int {
	// Parse global flags and extract subcommand.
	flags, subcmd, subArgs, parseErr := parseArgs(args[1:])
	if parseErr != nil {
		fmt.Fprintf(a.Stderr, "Error: %s\n", parseErr)
		return 1
	}

	flagArgs, literals := splitLiteralArgs(subArgs, flags.literals)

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
		return a.exitCode(printVersion(a.Stdout))
	}

	// Help bypasses format/formatter machinery — always plain text.
	if subcmd == "help" {
		return a.handleHelp(subArgs)
	}
	if flags.help {
		return a.handleHelp([]string{subcmd})
	}

	if !knownCommand(commandFlags, subcmd) {
		return a.unknownCommand(subcmd)
	}

	// Plain-text commands bypass format/formatter machinery: they print the
	// same text whatever format flag is given.
	if run, ok := a.plainTextCommand(subcmd, a.verboseLogger(flags.verbose)); ok {
		if err := ValidateFlags(subcmd, flagArgs, commandFlags); err != nil {
			fmt.Fprintf(a.Stderr, "Error: %s\n", err)
			return 1
		}
		return run()
	}

	// Resolve format once in dispatcher.
	fc, err := NewFormatConfig(flags, a.IsTTY)
	if err != nil {
		fmt.Fprintf(a.Stderr, "Error: %s\n", err)
		return 1
	}

	fc.Logger = a.verboseLogger(fc.Verbose)
	fc.Warnings = a.Stderr

	fmtr := NewFormatter(fc.Format)

	// Log format resolution if verbose.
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

	// Determine fully-qualified command name and validate flags before dispatch.
	qualifiedCmd, cmdFlagArgs := qualifyCommand(subcmd, flagArgs)
	if err := ValidateFlags(qualifiedCmd, cmdFlagArgs, commandFlags); err != nil {
		fmt.Fprintf(a.Stderr, "Error: %s\n", err)
		return 1
	}

	switch subcmd {
	case "init":
		err = a.handleInit(fc, fmtr, flagArgs, literals)
	case "create":
		err = a.handleCreate(fc, fmtr, flagArgs, literals)
	case "list":
		err = a.handleList(fc, fmtr, flagArgs, literals)
	case "show":
		err = a.handleShow(fc, fmtr, flagArgs, literals)
	case "update":
		err = a.handleUpdate(fc, fmtr, flagArgs, literals)
	case string(task.ActionStart), string(task.ActionDone), string(task.ActionCancel), string(task.ActionReopen):
		var action task.Action
		if action, err = task.ParseAction(subcmd); err == nil {
			err = a.handleTransition(action, fc, fmtr, flagArgs, literals)
		}
	case "ready":
		err = a.handleReady(fc, fmtr, flagArgs, literals)
	case "blocked":
		err = a.handleBlocked(fc, fmtr, flagArgs, literals)
	case "dep":
		err = a.handleDep(fc, fmtr, flagArgs, literals)
	case "note":
		err = a.handleNote(fc, fmtr, flagArgs, literals)
	case "remove":
		err = a.handleRemove(fc, fmtr, flagArgs, literals)
	case "stats":
		err = a.handleStats(fc, fmtr)
	case "rebuild":
		err = a.handleRebuild(fc, fmtr)
	default:
		return a.unknownCommand(subcmd)
	}

	return a.exitCode(err)
}

// unknownCommand reports that Tick has no command named name and returns the
// exit code for it.
func (a *App) unknownCommand(name string) int {
	fmt.Fprintf(a.Stderr, "Error: Unknown command '%s'. Run 'tick help' for usage.\n", name)
	return 1
}

// exitCode reports err on stderr and returns the exit code it maps to: 0 for
// nil, 1 otherwise. An aborted confirmation has already said so and prints
// nothing more.
func (a *App) exitCode(err error) int {
	if err == nil {
		return 0
	}
	if !errors.Is(err, errAborted) {
		fmt.Fprintf(a.Stderr, "Error: %s\n", err)
	}
	return 1
}

// plainTextCommand returns the runner for a command that prints plain text
// rather than a formatted document, with ok false for every other command.
func (a *App) plainTextCommand(subcmd string, logger *VerboseLogger) (run func() int, ok bool) {
	switch subcmd {
	case "doctor":
		return func() int { return a.handleDoctor(logger) }, true
	case "setup":
		return func() int { return a.exitCode(RunSetup(a.Stdout)) }, true
	case "agent":
		return a.handleAgent, true
	default:
		return nil, false
	}
}

// handleAgent implements the agent subcommand.
func (a *App) handleAgent() int {
	dir, err := a.Getwd()
	if err != nil {
		return a.exitCode(fmt.Errorf("could not determine working directory: %w", err))
	}
	return a.exitCode(RunAgent(dir, a.Stdout))
}

// handleInit implements the init subcommand.
func (a *App) handleInit(fc FormatConfig, fmtr Formatter, _, _ []string) error {
	dir, err := a.Getwd()
	if err != nil {
		return fmt.Errorf("could not determine working directory: %w", err)
	}
	return RunInit(dir, fc, fmtr, a.Stdout)
}

// handleCreate implements the create subcommand.
func (a *App) handleCreate(fc FormatConfig, fmtr Formatter, flagArgs, literals []string) error {
	dir, err := a.Getwd()
	if err != nil {
		return fmt.Errorf("could not determine working directory: %w", err)
	}
	return RunCreate(dir, fc, fmtr, flagArgs, literals, a.Stdout)
}

// handleList implements the list subcommand.
func (a *App) handleList(fc FormatConfig, fmtr Formatter, flagArgs, literals []string) error {
	dir, err := a.Getwd()
	if err != nil {
		return fmt.Errorf("could not determine working directory: %w", err)
	}
	filter, err := parseListFlags(flagArgs, literals)
	if err != nil {
		return err
	}
	return RunList(dir, fc, fmtr, filter, a.Stdout)
}

// handleShow implements the show subcommand.
func (a *App) handleShow(fc FormatConfig, fmtr Formatter, flagArgs, literals []string) error {
	dir, err := a.Getwd()
	if err != nil {
		return fmt.Errorf("could not determine working directory: %w", err)
	}
	return RunShow(dir, fc, fmtr, flagArgs, literals, a.Stdout)
}

// handleUpdate implements the update subcommand.
func (a *App) handleUpdate(fc FormatConfig, fmtr Formatter, flagArgs, literals []string) error {
	dir, err := a.Getwd()
	if err != nil {
		return fmt.Errorf("could not determine working directory: %w", err)
	}
	return RunUpdate(dir, fc, fmtr, flagArgs, literals, a.Stdout)
}

// handleReady implements the ready subcommand (alias for list --ready).
func (a *App) handleReady(fc FormatConfig, fmtr Formatter, flagArgs, literals []string) error {
	dir, err := a.Getwd()
	if err != nil {
		return fmt.Errorf("could not determine working directory: %w", err)
	}
	filter, err := parseListFlags(append([]string{"--ready"}, flagArgs...), literals)
	if err != nil {
		return err
	}
	return RunList(dir, fc, fmtr, filter, a.Stdout)
}

// handleBlocked implements the blocked subcommand (alias for list --blocked).
func (a *App) handleBlocked(fc FormatConfig, fmtr Formatter, flagArgs, literals []string) error {
	dir, err := a.Getwd()
	if err != nil {
		return fmt.Errorf("could not determine working directory: %w", err)
	}
	filter, err := parseListFlags(append([]string{"--blocked"}, flagArgs...), literals)
	if err != nil {
		return err
	}
	return RunList(dir, fc, fmtr, filter, a.Stdout)
}

// handleStats implements the stats subcommand.
func (a *App) handleStats(fc FormatConfig, fmtr Formatter) error {
	dir, err := a.Getwd()
	if err != nil {
		return fmt.Errorf("could not determine working directory: %w", err)
	}
	return RunStats(dir, fc, fmtr, a.Stdout)
}

// handleRebuild implements the rebuild subcommand.
func (a *App) handleRebuild(fc FormatConfig, fmtr Formatter) error {
	dir, err := a.Getwd()
	if err != nil {
		return fmt.Errorf("could not determine working directory: %w", err)
	}
	return RunRebuild(dir, fc, fmtr, a.Stdout)
}

// handleRemove implements the remove subcommand.
// It parses args once, resolves partial IDs via store.ResolveID, computes the blast radius
// for non-force removals using Store.ReadTasks (shared lock, read-only), runs the interactive
// confirmation prompt using App's Stdin/Stderr, then delegates to RunRemove for the actual mutation,
// handing it the confirmed scope so the write changes only what the prompt showed.
func (a *App) handleRemove(fc FormatConfig, fmtr Formatter, flagArgs, literals []string) error {
	dir, err := a.Getwd()
	if err != nil {
		return fmt.Errorf("could not determine working directory: %w", err)
	}

	rawIDs, force := parseRemoveArgs(flagArgs, literals)

	if len(rawIDs) == 0 {
		return fmt.Errorf("task ID is required. Usage: tick remove <id> [<id>...]")
	}

	// Resolve partial IDs to full canonical IDs.
	store, err := openStore(dir, fc)
	if err != nil {
		return err
	}

	ids := make([]string, len(rawIDs))
	for i, raw := range rawIDs {
		resolved, resolveErr := store.ResolveID(raw)
		if resolveErr != nil {
			store.Close()
			return resolveErr
		}
		ids[i] = resolved
	}

	var confirmed *removalScope
	if !force {
		tasks, readErr := store.ReadTasks()
		store.Close()
		if readErr != nil {
			return readErr
		}
		br, brErr := computeBlastRadius(tasks, ids)
		if brErr != nil {
			return brErr
		}
		if err := confirmRemovalWithCascade(br, a.Stdin, a.Stderr); err != nil {
			return err
		}
		confirmed = &br.scope
	} else {
		store.Close()
	}

	return RunRemove(dir, fc, fmtr, ids, confirmed, a.Stdout)
}

// handleTransition implements the start/done/cancel/reopen subcommands.
func (a *App) handleTransition(action task.Action, fc FormatConfig, fmtr Formatter, flagArgs, literals []string) error {
	dir, err := a.Getwd()
	if err != nil {
		return fmt.Errorf("could not determine working directory: %w", err)
	}
	return RunTransition(dir, action, fc, fmtr, flagArgs, literals, a.Stdout)
}

// handleHelp implements the help command and --help/-h flag.
func (a *App) handleHelp(args []string) int {
	if len(args) == 0 {
		return a.exitCode(printText(a.Stdout, topLevelHelp()))
	}
	if args[0] == "--all" {
		return a.exitCode(printText(a.Stdout, allHelp()))
	}
	cmd := findCommand(args[0])
	if cmd == nil {
		return a.unknownCommand(args[0])
	}
	return a.exitCode(printText(a.Stdout, commandHelp(cmd)))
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
				return flags, "", nil, fmt.Errorf("unknown flag %q. Run 'tick help' for usage.", arg)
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
