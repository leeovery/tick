package cli

import (
	"fmt"
	"io"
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
	Usage       string // "tick create <title> [flags]"
	Description string // multi-line detail
	Flags       []flagInfo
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
			"automatically. Priority defaults to 2 (medium).\n" +
			"If the parent task is done, it is automatically reopened.\n" +
			"Put -- before a title that begins with a dash; everything after\n" +
			"-- is text.",
		Flags: []flagInfo{
			{"--priority", "<0-4>", "Task priority (default: 2)", false},
			{"--description", "<text>", "Task description", false},
			{"--type", "<bug|feature|task|chore>", "Task type", false},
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
			{"--status", "<open|in_progress|done|cancelled>", "Filter by status", false},
			{"--priority", "<0-4>", "Filter by priority", false},
			{"--type", "<bug|feature|task|chore>", "Filter by type", false},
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
		Usage:       "tick show <task-id> [flags]",
		Description: "Displays complete details for a single task including description,\ndependencies, subtasks, and timestamps.",
		Flags: []flagInfo{
			{"--field, --fields", "<name,...>", "Select fields by name; a section may be narrowed with .N (e.g. notes.2)", false},
		},
	},
	{
		Name:    "update",
		Summary: "Update task fields",
		Usage:   "tick update <task-id> [flags]",
		Description: "Updates one or more fields on an existing task.\n" +
			"At least one flag is required.\n" +
			"Reparenting: if the new parent is done, it is reopened. If the old\n" +
			"parent's remaining children are all terminal, it auto-completes.",
		Flags: []flagInfo{
			{"--title", "<text>", "New title", false},
			{"--description", "<text>", "New description", false},
			{"--clear-description", "", "Remove description", false},
			{"--priority", "<0-4>", "New priority", false},
			{"--type", "<bug|feature|task|chore>", "Set task type", false},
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
		Usage:   "tick start <task-id>",
		Description: "Transitions a task from open to in_progress.\n" +
			"Cascades: automatically starts any open ancestors.",
	},
	{
		Name:    "done",
		Summary: "Complete a task (in_progress → done)",
		Usage:   "tick done <task-id>",
		Description: "Transitions a task from in_progress to done.\n" +
			"Cascades: marks all non-terminal descendants as done. If all siblings\n" +
			"are now terminal, auto-completes the parent (and upward recursively).",
	},
	{
		Name:    "cancel",
		Summary: "Cancel a task (any → cancelled)",
		Usage:   "tick cancel <task-id>",
		Description: "Cancels a task regardless of current status.\n" +
			"Cascades: cancels all non-terminal descendants. If all siblings are\n" +
			"now terminal, auto-completes the parent (done or cancel as appropriate).",
	},
	{
		Name:    "reopen",
		Summary: "Reopen a task (done/cancelled → open)",
		Usage:   "tick reopen <task-id>",
		Description: "Transitions a done or cancelled task back to open.\n" +
			"Cascades: reopens any done ancestors. Blocked if parent is cancelled.",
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
		Usage:   "tick note <add|remove> <task-id> <text|index>",
		Description: "Adds or removes timestamped notes on a task.\n" +
			"'add' appends a new note with the given text.\n" +
			"'remove' deletes the note at the given 1-based index.\n" +
			"Put -- before note text that begins with a dash; everything after\n" +
			"-- is text.",
	},
	{
		Name:    "dep",
		Summary: "Manage task dependencies",
		Usage:   "tick dep <add|remove|tree> [args]",
		Description: "Adds or removes a dependency between two tasks, or displays the\n" +
			"dependency tree.\n" +
			"  add <task-id> <blocked-by-id>    Add a dependency\n" +
			"  remove <task-id> <blocked-by-id> Remove a dependency\n" +
			"  tree [task-id]                   Show dependency tree\n" +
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
			{"--status", "<open|in_progress|done|cancelled>", "Filter by status", false},
			{"--priority", "<0-4>", "Filter by priority", false},
			{"--type", "<bug|feature|task|chore>", "Filter by type", false},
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
			{"--status", "<open|in_progress|done|cancelled>", "Filter by status", false},
			{"--priority", "<0-4>", "Filter by priority", false},
			{"--type", "<bug|feature|task|chore>", "Filter by type", false},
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
		Name:        "doctor",
		Summary:     "Run diagnostic checks",
		Usage:       "tick doctor",
		Description: "Runs diagnostic checks on the tick data: JSONL syntax, ID format,\nduplicates, orphaned references, dependency cycles, and cache staleness.",
	},
	{
		Name:    "migrate",
		Summary: "Import tasks from external tools",
		Usage:   "tick migrate --from <provider> [flags]",
		Description: "Imports tasks from an external tool into tick.\n" +
			"Currently supported providers: beads.",
		Flags: []flagInfo{
			{"--from", "<provider>", "Source provider (required)", true},
			{"--dry-run", "", "Preview without importing", false},
			{"--pending-only", "", "Import only pending/open tasks", false},
		},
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
const agentPointer = "Claude and other agents: run 'tick agent' to learn how Tick works."

// findCommand returns the commandInfo for the given name, or nil.
func findCommand(name string) *commandInfo {
	for i := range commands {
		if commands[i].Name == name {
			return &commands[i]
		}
	}
	return nil
}

// printTopLevelHelp writes the full command listing to w.
func printTopLevelHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage: tick <command> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, agentPointer)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	for _, cmd := range commands {
		fmt.Fprintf(w, "  %-14s%s\n", cmd.Name, cmd.Summary)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Global flags:")
	fmt.Fprintln(w, "  --help, -h      Show help")
	fmt.Fprintln(w, "  --quiet, -q     Suppress output")
	fmt.Fprintln(w, "  --verbose, -v   Show debug information")
	fmt.Fprintln(w, "  --toon          Force TOON output format")
	fmt.Fprintln(w, "  --pretty        Force pretty output format")
	fmt.Fprintln(w, "  --json          Force JSON output format")
	fmt.Fprintln(w, "  --version, -V   Show tick version")
	fmt.Fprintln(w, "  --              End of flags; every later argument is text")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run 'tick help <command>' for detailed help on a command.")
	fmt.Fprintln(w, "Run 'tick help --all' for complete reference of all commands and flags.")
}

// printAllHelp writes compact, concatenated help for every command to w.
// Designed for AI agents to discover the full CLI surface in one call.
func printAllHelp(w io.Writer) {
	fmt.Fprintln(w, "Global flags: --help/-h --quiet/-q --verbose/-v --toon --pretty --json --version/-V --")
	fmt.Fprintln(w)
	for i, cmd := range commands {
		fmt.Fprintln(w, cmd.Usage)
		fmt.Fprintf(w, "  %s\n", cmd.Summary)
		printFlagBlock(w, cmd.Flags)
		if i < len(commands)-1 {
			fmt.Fprintln(w)
		}
	}
}

// printFlagBlock writes one line per flag, descriptions aligned two spaces past
// the widest label in flags.
func printFlagBlock(w io.Writer, flags []flagInfo) {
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
		fmt.Fprintf(w, "  %-*s%s\n", column, labels[i], f.Desc)
	}
}

// printCommandHelp writes detailed help for a single command to w.
func printCommandHelp(w io.Writer, cmd *commandInfo) {
	fmt.Fprintf(w, "Usage: %s\n", cmd.Usage)
	fmt.Fprintln(w)
	fmt.Fprintln(w, cmd.Description)

	if len(cmd.Flags) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Flags:")
		printFlagBlock(w, cmd.Flags)
	}
}
