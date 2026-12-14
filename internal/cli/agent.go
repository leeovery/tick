package cli

import (
	"context"
	"fmt"

	"github.com/leeovery/tick/internal/task"
)

// agentNotSetUp opens the agent guide where no .tick/ directory is found.
const agentNotSetUp = "This project isn't set up for Tick: run `tick setup` and follow it.\n\n"

// agentGuide is written for Claude and other agents. It teaches how Tick
// works, never when to use it nor a caller's conventions, and carries no
// state of any project's list. The status and type sets and the priority
// range and default come from the task package.
var agentGuide = fmt.Sprintf(`# How Tick works

Tick is a task tracker for the command line: tasks with a status, a priority, a place in a hierarchy and dependencies on each other, kept in the repository.

## The store
- .tick/tasks.jsonl is the list, one task a line, committed to git. It is the source of truth.
- .tick/cache.db is a SQLite cache of the list, for queries. It is expendable: Tick rebuilds it whenever the list has changed.
- Only tick writes the list. Never edit tasks.jsonl by hand.
- tick doctor checks the list and the cache and reports what's wrong; it changes nothing. tick rebuild rebuilds the cache from the list.
- Every worktree of a repository reads and writes the main checkout's list.

## Tasks
- id: tick- and six hex characters, as tick-a1b2c3. Wherever a command takes an ID, a unique prefix of three or more hex characters will do, with or without tick-: a1b or tick-a1b.
- title: one line, required.
- status: %[1]s. A new task is %[2]s.
- priority: %[3]d to %[4]d, %[3]d highest. The default is %[5]d.
- type: %[6]s. Optional.
- tags: kebab-case labels, as auth or tech-debt.
- refs: external references, as a URL or an issue key, with no spaces or commas.
- description: free text, over several lines if need be.
- notes: timestamped notes, kept in the order added and removed by their position, counting from 1.
- parent and blocked_by: see The hierarchy and Dependencies.

## Commands
Setting up:
- tick setup: prints the guide for setting a project up for Tick.
- tick init: creates .tick/ holding tasks.jsonl and a .gitignore, and adds the "Tasks in Tick" section to CLAUDE.md. Where .tick/ exists, it adds only what's missing. In a linked worktree it refuses, naming the main checkout.
- tick agent: prints this guide.

Creating and changing tasks:
- tick create <title>, with --priority N, --type T, --description TEXT, --tags a,b, --refs a,b, --parent ID, --blocked-by ID,... and --blocks ID,... Prints the new task's detail.
- tick update <id>, with at least one of --title, --description, --clear-description, --priority, --type, --clear-type, --tags, --clear-tags, --refs, --clear-refs, --parent and --blocks. --tags and --refs replace the whole list; each --clear- flag removes its field; --parent "" removes the parent.
- tick note add <id> <text>, and tick note remove <id> <index>.
- tick remove <id>...: deletes tasks for good, with their descendants, and takes them out of other tasks' blocked_by. It asks for confirmation on stdin; --force (-f) skips the question, and is needed where nothing can answer it.

Moving status:
- tick start <id>: open to in_progress.
- tick done <id>: open or in_progress to done.
- tick cancel <id>: open or in_progress to cancelled.
- tick reopen <id>: done or cancelled to open.

Reading:
- tick list: every task, by priority, then oldest first. Filters: --status S, --priority N, --type T, --parent ID (all its descendants), --ready, --blocked, --count N, and --tag a,b, which matches tasks carrying both; repeat --tag to match either.
- tick ready and tick blocked: see Ready and blocked.
- tick show <id>: a task's full detail, with its blockers, children, tags, refs and notes.
- tick show <id> --field NAME (or --fields) selects by the detail's own names: id, title, status, priority, type, parent, created, updated, closed, description, blocked_by, children, tags, refs, notes.
  - One single-value name (id, title, status, priority, type, parent, created, updated, closed, description) prints its value bare, unquoted and whatever the format flags: tick show a1b --field description.
  - A list section (blocked_by, children, tags, refs, notes) takes a position, counting from 1. tags, refs and notes print one value bare with a position, as tags.2 or notes.2.
  - Named alone, a list section prints the detail narrowed to it. blocked_by and children never print bare: with a position, as blocked_by.1, they print a one-row table.
  - Several names, comma-separated, print the detail narrowed to them.
  - Whatever doesn't print bare follows the format flags.
  - --quiet can't be combined with --field or --fields.
- tick dep tree [<id>]: the whole dependency graph, or one task's blockers and what it blocks.
- tick stats: counts by status, ready and blocked, and priority.

Dependencies:
- tick dep add <id> <blocked-by-id>: <id> is now blocked by <blocked-by-id>.
- tick dep remove <id> <blocked-by-id>.

Upkeep:
- tick doctor and tick rebuild: see The store.
- tick help [command] and tick help --all: usage. tick version: the version.

## The hierarchy
- A task's parent is set with --parent on create or update, to any depth. A parent groups its children.
- A parent with an open or in-progress child isn't ready: its work is in its children.
- A task can't be its own parent, or move under one of its own descendants.
- A child can't be blocked by its own parent.

## Dependencies
- A task's blocked_by lists the tasks it waits on. Set it with --blocked-by on create or with tick dep add. --blocks on create or update makes the task a blocker of the tasks named.
- A dependency is met once its blocker is done or cancelled.
- Tick refuses a dependency that would make a cycle, a task blocked by itself, a child blocked by its parent, or one on a cancelled task.

## Status and cascades
- start takes an open task to in_progress. done and cancel take an open or in_progress task to done or cancelled. reopen takes a done or cancelled task back to open.
- A change carries along the hierarchy:
  - start: every open ancestor goes in_progress.
  - done or cancel: every unfinished descendant follows it.
  - Once every child of a parent is done or cancelled, the parent completes: done if any child is done, cancelled if all were cancelled. This carries on upward.
  - reopen: done ancestors reopen, up to the first that isn't done.
  - Creating a child under a done parent, or moving one there, reopens the parent. Moving a task away completes its old parent if it still has children and every one is finished.
  - Nothing can be created or moved under a cancelled task, or depend on one.
  - Nothing reopens under a cancelled task, at any depth: a reopen, or a child added to a done parent, is refused while any ancestor is cancelled.
- start, done, cancel and reopen print a changed table: id, title, from, to and auto, a row for each task that moved. auto is false for the task you named and true for those the cascade moved. create and update add the same table to the task's detail, with no rows when nothing moved.

## Ready and blocked
- Ready: open or in_progress, every blocker done or cancelled, no open or in-progress child, and no ancestor with an unmet dependency. tick ready lists in-progress tasks first, then by priority and age.
- Blocked: open or in_progress, and not ready.
- tick ready and tick blocked take list's filters, as tick ready --tag auth --count 1.

## Output
- Piped, as an agent reads it, output is TOON, a compact tabular format. On a terminal it is pretty, aligned tables. --toon, --pretty or --json force one.
- tick doctor, tick setup, tick agent, tick help and tick version print plain text whatever is given.
- --quiet (-q): create, update, note and show print the task's ID alone; list, ready and blocked print one ID a line; the other commands that print a document print nothing. It doesn't apply to doctor, setup, agent, help and version, which print as normal.
- --verbose (-v) logs what Tick does to stderr.
- A flag's value may follow it or be attached: --priority 1 or --priority=1.
- -- ends the flags: everything after it is text, so a title or note may begin with a dash, as tick create -- "-x flag fails".
- Errors go to stderr as plain text: what went wrong, then what to do on a line of its own where there is something. Exit 1 is a failure; exit 2 is a wrong call (an unknown command or flag, a missing, extra or malformed argument, or a bad flag value).
- An interrupt ends tick by the signal, which a shell reports as 130. A write already under way finishes, and tick prints its result before it ends; a second interrupt ends it at once, even before that result prints. After an interrupt, check the store (tick show or tick list) before running a create again.
`,
	task.JoinValues(task.Statuses(), ", ", " or "),
	task.StatusOpen,
	task.PriorityMin,
	task.PriorityMax,
	task.PriorityDefault,
	task.JoinValues(task.Types(), ", ", " or "),
)

// RunAgent prints the agent guide. Where the input's directory lies in no
// project set up for Tick, it says so first, pointing to tick setup, and still
// prints the guide.
func RunAgent(ctx context.Context, in Input) error {
	if _, err := DiscoverTickDir(in.Dir); err != nil {
		if err := printText(in.Stdout, agentNotSetUp); err != nil {
			return err
		}
	}
	return printText(in.Stdout, agentGuide)
}
