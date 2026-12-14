package cli

import (
	"fmt"
	"strings"

	"github.com/leeovery/tick/internal/task"
)

// The arguments of the flags that take a status, a type or a priority, spelled
// from the task package's own sets.
var (
	statusArg   = "<" + task.JoinValues(task.Statuses(), "|", "|") + ">"
	typeArg     = "<" + task.JoinValues(task.Types(), "|", "|") + ">"
	priorityArg = fmt.Sprintf("<%d-%d>", task.PriorityMin, task.PriorityMax)
)

// flagInfo describes a single command flag for help output.
type flagInfo struct {
	Name     string // "--priority"
	Arg      string // "<0-4>", "<id,...>", "" for bool
	Desc     string // "Task priority (default: 2)"
	Required bool
}

// commandInfo describes a command for help output.
type commandInfo struct {
	Name        string
	Summary     string // one-line for top-level listing
	Usage       string // "tick create <title> [flags]"; one line per sub-command for dep and note
	Description string // multi-line detail
	Flags       []flagInfo
}

// subcommand is a sub-command of dep or note and the arguments it takes.
type subcommand struct {
	name string
	args string
}

// usage is the sub-command's usage line under parent.
func (s subcommand) usage(parent string) string {
	return fmt.Sprintf("tick %s %s %s", parent, s.name, s.args)
}

// subcommands holds the sub-commands of dep and note, each in the order its
// usage lists them: the one list of their names, which help, the usage errors
// and qualifyCommand read, and the dispatch's runners are checked against.
var subcommands = map[string][]subcommand{
	"dep": {
		{"add", "<id> <blocked-by-id>"},
		{"remove", "<id> <blocked-by-id>"},
		{"tree", "[<id>]"},
	},
	"note": {
		{"add", "<id> <text>"},
		{"remove", "<id> <index>"},
	},
}

// findSubcommand returns parent's sub-command named name, and whether parent
// has one.
func findSubcommand(parent, name string) (subcommand, bool) {
	for _, sub := range subcommands[parent] {
		if sub.name == name {
			return sub, true
		}
	}
	return subcommand{}, false
}

// subcommandUsage is the usage of parent, one line per sub-command.
func subcommandUsage(parent string) string {
	subs := subcommands[parent]
	lines := make([]string, len(subs))
	for i, sub := range subs {
		lines[i] = sub.usage(parent)
	}
	return strings.Join(lines, "\n")
}

// usageOf returns the usage help gives command, or a sub-command such as "dep
// add" its own line of its parent's usage, and whether help gives any.
func usageOf(command string) (string, bool) {
	parent, name, isSub := strings.Cut(command, " ")
	cmd := findCommand(parent)
	if cmd == nil {
		return "", false
	}
	if !isSub {
		return cmd.Usage, true
	}
	sub, ok := findSubcommand(parent, name)
	if !ok {
		return "", false
	}
	return sub.usage(parent), true
}

// usageBlock lays usage out after "Usage: ", each later line aligned beneath
// the first.
func usageBlock(usage string) string {
	return "Usage: " + strings.ReplaceAll(usage, "\n", "\n       ")
}

// commands is the ordered registry of all tick commands.
var commands = []commandInfo{
	{
		Name:    "setup",
		Summary: "Print the guide Claude follows to set a project up for Tick",
		Usage:   "tick setup",
		Description: "Prints the guide Claude follows to set a project up for Tick: run\n" +
			"tick init, check it worked, put any fault right with the person,\n" +
			"commit, then run tick agent. Reads no project and changes nothing.\n" +
			"Prints plain text whatever format flag is given.",
	},
	{
		Name:    "init",
		Summary: "Initialize a new tick project",
		Usage:   "tick init",
		Description: "Creates a .tick/ directory in the current working directory holding an\n" +
			"empty tasks.jsonl and a .gitignore that keeps the cache and lock out of\n" +
			"git, and adds a short \"## Tasks in Tick\" section to CLAUDE.md pointing\n" +
			"agents at tick agent, creating CLAUDE.md where there is none.\n" +
			"Where .tick/ already exists, adds whichever of .tick/.gitignore and the\n" +
			"CLAUDE.md section is missing, reports what it wrote and what it left,\n" +
			"and never touches tasks.jsonl.\n" +
			"In a linked git worktree it refuses, naming the main checkout: every\n" +
			"worktree reads and writes the main checkout's list.",
	},
	{
		Name:    "agent",
		Summary: "Print how Tick works, for Claude and other agents",
		Usage:   "tick agent",
		Description: "Prints how Tick works, for Claude and other agents: its commands,\n" +
			"the hierarchy, cascades, ready and blocked, notes, refs and the\n" +
			"output formats. Where no .tick/ directory is found, it says so in a\n" +
			"line pointing to tick setup, then prints the guide all the same.\n" +
			"Prints plain text whatever format flag is given.",
	},
	{
		Name:    "create",
		Summary: "Create a new task",
		Usage:   "tick create <title> [flags]",
		Description: "Creates a new task with the given title. A unique ID is generated\n" +
			"automatically. Priority defaults to " + fmt.Sprintf("%d (%s)", task.PriorityDefault, priorityLabels[task.PriorityDefault]) + ".\n" +
			"If the parent task is done, it is automatically reopened.\n" +
			"Put -- before a title that begins with a dash; everything after\n" +
			"-- is text.",
		Flags: []flagInfo{
			{"--priority", priorityArg, fmt.Sprintf("Task priority (default: %d)", task.PriorityDefault), false},
			{"--description", "<text>", "Task description", false},
			{"--type", typeArg, "Task type", false},
			{"--tags", "<tag,...>", "Comma-separated tags (kebab-case)", false},
			{"--refs", "<ref,...>", "Comma-separated external references", false},
			{"--parent", "<id>", "Parent task ID (creates a subtask)", false},
			{"--blocked-by", "<id,...>", "Task IDs this is blocked by", false},
			{"--blocks", "<id,...>", "Task IDs this blocks", false},
		},
	},
	{
		Name:    "list",
		Summary: "List tasks with optional filters",
		Usage:   "tick list [flags]",
		Description: "Lists tasks with optional filtering by status, priority, parent,\n" +
			"or dependency state. --ready and --blocked are mutually exclusive.",
		Flags: []flagInfo{
			{"--status", statusArg, "Filter by status", false},
			{"--priority", priorityArg, "Filter by priority", false},
			{"--type", typeArg, "Filter by type", false},
			{"--tag", "<tag,...>", "Filter by tag (AND within flag, OR across flags)", false},
			{"--parent", "<id>", "Filter by parent task", false},
			{"--ready", "", "Show only ready tasks (no blockers, children, or blocked ancestor)", false},
			{"--blocked", "", "Show only blocked tasks", false},
			{"--count", "<n>", "Limit results to N tasks", false},
		},
	},
	{
		Name:        "show",
		Summary:     "Show full task detail",
		Usage:       "tick show <id> [flags]",
		Description: "Displays complete details for a single task including description,\ndependencies, subtasks, and timestamps.",
		Flags: []flagInfo{
			{"--field, --fields", "<name,...>", "Select fields by name; a section may be narrowed with .N (e.g. notes.2)", false},
		},
	},
	{
		Name:    "update",
		Summary: "Update task fields",
		Usage:   "tick update <id> [flags]",
		Description: "Updates one or more fields on an existing task.\n" +
			"At least one flag is required.\n" +
			"Reparenting: if the new parent is done, it is reopened. If the old\n" +
			"parent's remaining children are all terminal, it auto-completes.",
		Flags: []flagInfo{
			{"--title", "<text>", "New title", false},
			{"--description", "<text>", "New description", false},
			{"--clear-description", "", "Remove description", false},
			{"--priority", priorityArg, "New priority", false},
			{"--type", typeArg, "Set task type", false},
			{"--clear-type", "", "Remove type", false},
			{"--tags", "<tag,...>", "Replace tags (comma-separated)", false},
			{"--clear-tags", "", "Remove all tags", false},
			{"--refs", "<ref,...>", "Replace refs (comma-separated)", false},
			{"--clear-refs", "", "Remove all refs", false},
			{"--parent", "<id>", "New parent task ID", false},
			{"--blocks", "<id,...>", "Task IDs this blocks", false},
		},
	},
	{
		Name:    "start",
		Summary: "Start a task (open → in_progress)",
		Usage:   "tick start <id>",
		Description: "Transitions a task from open to in_progress.\n" +
			"Cascades: automatically starts any open ancestors.",
	},
	{
		Name:    "done",
		Summary: "Complete a task (open or in_progress → done)",
		Usage:   "tick done <id>",
		Description: "Transitions an open or in_progress task to done.\n" +
			"Cascades: marks all non-terminal descendants as done. If all siblings\n" +
			"are now terminal, auto-completes the parent (and upward recursively).",
	},
	{
		Name:    "cancel",
		Summary: "Cancel a task (open or in_progress → cancelled)",
		Usage:   "tick cancel <id>",
		Description: "Cancels an open or in_progress task; a done or cancelled one is refused.\n" +
			"Cascades: cancels all non-terminal descendants. If all siblings are\n" +
			"now terminal, auto-completes the parent (done or cancel as appropriate).",
	},
	{
		Name:    "reopen",
		Summary: "Reopen a task (done/cancelled → open)",
		Usage:   "tick reopen <id>",
		Description: "Transitions a done or cancelled task back to open.\n" +
			"Cascades: reopens any done ancestors.\n" +
			"Blocked while any ancestor, at any depth, is cancelled.",
	},
	{
		Name:    "remove",
		Summary: "Permanently remove tasks from the project",
		Usage:   "tick remove <id> [<id>...] [flags]",
		Description: "Permanently deletes one or more tasks from the JSONL source of truth.\n" +
			"Removing a parent task cascades to all its descendants — children,\n" +
			"grandchildren, etc. are removed together. Dependency references to\n" +
			"removed tasks are automatically cleaned from surviving tasks.\n\n" +
			"Recovery: since tasks.jsonl is tracked in Git, accidental removals\n" +
			"can be recovered from Git history.",
		Flags: []flagInfo{
			{"--force, -f", "", "Skip confirmation prompt", false},
		},
	},
	{
		Name:    "note",
		Summary: "Add or remove task notes",
		Usage:   subcommandUsage("note"),
		Description: "Adds or removes timestamped notes on a task.\n" +
			"'add' appends a new note with the given text.\n" +
			"'remove' deletes the note at the given 1-based index.\n" +
			"Put -- before note text that begins with a dash; everything after\n" +
			"-- is text.",
	},
	{
		Name:    "dep",
		Summary: "Manage task dependencies",
		Usage:   subcommandUsage("dep"),
		Description: "Adds or removes a dependency between two tasks, the first blocked by\n" +
			"the second, or displays the dependency tree: of one task, or with no\n" +
			"ID of every task.\n" +
			"Prevents self-references, dependency cycles, and adding a\n" +
			"cancelled task as a dependency.",
	},
	{
		Name:    "ready",
		Summary: "List ready tasks (alias: list --ready)",
		Usage:   "tick ready [flags]",
		Description: "Lists tasks with no unresolved blockers, no open children, and no\n" +
			"dependency-blocked ancestor. Alias for list --ready.\n" +
			"Accepts the same additional filters as list.",
		Flags: []flagInfo{
			{"--status", statusArg, "Filter by status", false},
			{"--priority", priorityArg, "Filter by priority", false},
			{"--type", typeArg, "Filter by type", false},
			{"--tag", "<tag,...>", "Filter by tag (AND within flag, OR across flags)", false},
			{"--parent", "<id>", "Filter by parent task", false},
			{"--count", "<n>", "Limit results to N tasks", false},
		},
	},
	{
		Name:    "blocked",
		Summary: "List blocked tasks (alias: list --blocked)",
		Usage:   "tick blocked [flags]",
		Description: "Lists tasks that have unresolved blockers, open children, or a\n" +
			"dependency-blocked ancestor. Alias for list --blocked.\n" +
			"Accepts the same additional filters as list.",
		Flags: []flagInfo{
			{"--status", statusArg, "Filter by status", false},
			{"--priority", priorityArg, "Filter by priority", false},
			{"--type", typeArg, "Filter by type", false},
			{"--tag", "<tag,...>", "Filter by tag (AND within flag, OR across flags)", false},
			{"--parent", "<id>", "Filter by parent task", false},
			{"--count", "<n>", "Limit results to N tasks", false},
		},
	},
	{
		Name:        "stats",
		Summary:     "Show task statistics",
		Usage:       "tick stats",
		Description: "Displays summary statistics: task counts by status and priority.",
	},
	{
		Name:        "rebuild",
		Summary:     "Rebuild SQLite cache from JSONL",
		Usage:       "tick rebuild",
		Description: "Forces a full rebuild of the SQLite cache from tasks.jsonl.",
	},
	{
		Name:    "doctor",
		Summary: "Run diagnostic checks",
		Usage:   "tick doctor",
		Description: "Runs diagnostic checks on the tick data: JSONL syntax errors, invalid\n" +
			"IDs, duplicates, duplicate creation sequences, creation sequences with\n" +
			"no room left, a value repeated in one task's tags, refs or blocked_by,\n" +
			"unknown status values, priorities outside 0–4, types outside the four,\n" +
			"orphaned references, self-referential dependencies, dependency cycles,\n" +
			"parent cycles, a task open or in progress under a cancelled ancestor,\n" +
			"parent/child constraint violations, and cache staleness.",
	},
	{
		Name:        "version",
		Summary:     "Show tick version",
		Usage:       "tick version",
		Description: "Prints the tick version and exits.",
	},
	{
		Name:        "help",
		Summary:     "Show help for a command",
		Usage:       "tick help [<command>]",
		Description: "Shows usage information. With no argument, lists all commands.\nWith a command name, shows detailed help for that command.",
	},
}

// agentPointer is the root help's line sending agents to tick agent.
const agentPointer = "Claude and other agents: run tick agent to learn how Tick works."

// findCommand returns the commandInfo for the given name, or nil.
func findCommand(name string) *commandInfo {
	for i := range commands {
		if commands[i].Name == name {
			return &commands[i]
		}
	}
	return nil
}

// topLevelHelp returns the full command listing.
func topLevelHelp() string {
	var b strings.Builder
	fmt.Fprintln(&b, "Usage: tick <command> [flags]")
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, agentPointer)
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "Commands:")
	for _, cmd := range commands {
		fmt.Fprintf(&b, "  %-14s%s\n", cmd.Name, cmd.Summary)
	}
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "Global flags:")
	fmt.Fprintln(&b, "  --help, -h      Show help")
	fmt.Fprintln(&b, "  --quiet, -q     Suppress output")
	fmt.Fprintln(&b, "  --verbose, -v   Show debug information")
	fmt.Fprintln(&b, "  --toon          Force TOON output format")
	fmt.Fprintln(&b, "  --pretty        Force pretty output format")
	fmt.Fprintln(&b, "  --json          Force JSON output format")
	fmt.Fprintln(&b, "  --version, -V   Show tick version")
	fmt.Fprintln(&b, "  --              End of flags; every later argument is text")
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "Run tick help <command> for detailed help on a command.")
	fmt.Fprintln(&b, "Run tick help --all for complete reference of all commands and flags.")
	return b.String()
}

// allHelp returns compact, concatenated help for every command.
// Designed for AI agents to discover the full CLI surface in one call.
func allHelp() string {
	var b strings.Builder
	fmt.Fprintln(&b, "Global flags: --help/-h --quiet/-q --verbose/-v --toon --pretty --json --version/-V --")
	fmt.Fprintln(&b)
	for i, cmd := range commands {
		fmt.Fprintln(&b, cmd.Usage)
		fmt.Fprintf(&b, "  %s\n", cmd.Summary)
		writeFlagBlock(&b, cmd.Flags)
		if i < len(commands)-1 {
			fmt.Fprintln(&b)
		}
	}
	return b.String()
}

// writeFlagBlock writes one line per flag, descriptions aligned two spaces past
// the widest label in flags.
func writeFlagBlock(b *strings.Builder, flags []flagInfo) {
	labels := make([]string, len(flags))
	column := 0
	for i, f := range flags {
		labels[i] = f.Name
		if f.Arg != "" {
			labels[i] += " " + f.Arg
		}
		column = max(column, len(labels[i])+2)
	}
	for i, f := range flags {
		fmt.Fprintf(b, "  %-*s%s\n", column, labels[i], f.Desc)
	}
}

// commandHelp returns detailed help for a single command.
func commandHelp(cmd *commandInfo) string {
	var b strings.Builder
	fmt.Fprintln(&b, usageBlock(cmd.Usage))
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, cmd.Description)

	if len(cmd.Flags) > 0 {
		fmt.Fprintln(&b)
		fmt.Fprintln(&b, "Flags:")
		writeFlagBlock(&b, cmd.Flags)
	}
	return b.String()
}
