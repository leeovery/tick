<div align="center">

# Tick

**Task management for agentic engineering**

A Go CLI that gives AI agents deterministic, token-efficient task tracking,
<br>without the complexity of full project management tools.

[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8.svg)](https://go.dev)

[Install](#install) · [Set up with Claude](#set-up-with-claude) · [Quick Start](#quick-start) · [Commands](#commands) · [Output Formats](#output-formats) · [Why Tick?](#why-tick)

</div>

---

Tick is a lightweight CLI for tracking tasks, dependencies, and status transitions inside your project. It stores everything in a plain JSONL file (human-readable, git-friendly) with a SQLite cache for fast queries. Run `tick init`, and you're set.

It's built to be used by AI agents as much as by humans. Output auto-switches between a token-efficient format for agents and clean tables for terminals, so the same commands work in both contexts.

## Why Tick?

Claude, Cursor, and other AI coding agents need a way to track tasks across sessions. The built-in approaches have problems:

- **TodoWrite / in-context lists** — lost between sessions, no persistence, no dependency tracking
- **Markdown files** — no structure, agents parse them inconsistently, output is verbose
- **Beads / full PM tools** — too much complexity for a coding session, heavy overhead

Tick sits in between: structured enough for agents to reason about reliably, simple enough that it doesn't get in the way.

### Key differences

| | Tick | TodoWrite | Markdown | Beads |
|---|---|---|---|---|
| Persists across sessions | Yes | No | Yes | Yes |
| Dependencies & blockers | Yes | No | No | Yes |
| Token-efficient output | TOON (30-60% savings) | N/A | No | No |
| Deterministic format | Yes | Varies | No | Yes |
| Complexity | Low | Minimal | Minimal | High |
| Setup | `tick init` | None | None | Config |

## Install

**macOS**

```bash
brew install leeovery/tools/tick
```

**Linux**

```bash
curl -fsSL https://raw.githubusercontent.com/leeovery/tick/main/scripts/install.sh | bash
```

**Go**

```bash
go install github.com/leeovery/tick/cmd/tick@latest
```

## Set up with Claude

Paste this into Claude Code, in your project:

```text
Set this project up with Tick: run tick setup and
follow it. If tick is missing, install it first with
brew install leeovery/tools/tick.
```

Claude then sets Tick up for you, and you don't need to learn its commands: it runs `tick init` in the repository's main checkout, checks the result with `tick list` and `tick doctor`, commits what init made, tells you it's done, then runs `tick agent`.

`tick agent` prints how Tick works: its commands, the hierarchy, cascades, ready and blocked, notes, refs and the output formats. Claude, or any other agent, can run it at any time to learn Tick.

## Quick Start

```bash
tick init                           # create .tick/ in your project
tick create "Build auth module"     # create a task
tick create "Write tests" --priority 1 --blocked-by tick-a1b2
tick list                           # see all tasks
tick ready                          # tasks with no blockers
tick start tick-a1b2                # open → in_progress
tick done tick-a1b2                 # in_progress → done
```

## Commands

### `setup`

Print the guide Claude follows to set a project up for Tick: run `tick init`, check it worked, put any fault right with you, commit what init made, then run `tick agent`. It reads no project and changes nothing, and runs anywhere. It prints plain text whatever format flag is given.

```bash
tick setup
```

### `init`

Initialize a new tick project in the current directory. Creates a `.tick/` directory holding an empty `tasks.jsonl` and a `.gitignore` that keeps the SQLite cache and lock file out of git (`tasks.jsonl` is committed). It also adds a short section headed `## Tasks in Tick` to the project's `CLAUDE.md`, pointing agents at `tick agent`, and creates `CLAUDE.md` where there is none; a `CLAUDE.md` that already has the heading is left as it is.

Run in a project that already has `.tick/`, init fills in whichever of `.tick/.gitignore` and the `CLAUDE.md` section is missing, reports what it wrote and what it left, and never touches `tasks.jsonl`. It exits 0 either way.

In a linked git worktree, init refuses and names the main checkout, where it belongs.

```bash
tick init
```

### `agent`

Print how Tick works, for Claude and other agents: the store, task fields, every command with its key flags, the hierarchy, dependencies, status cascades, ready and blocked, and the output formats. It teaches how Tick works, not when to use it, and prints nothing of the project's own tasks. Run where no `.tick/` is found, it says so in a line pointing to `tick setup`, then prints the guide all the same. It prints plain text whatever format flag is given.

```bash
tick agent
```

### `create`

Create a new task. Returns the full task detail on success, with a `changed` section listing any task whose status moved as a result — creating under a done parent reopens it (see [Transition & Cascade Output](#transition--cascade-output)).

```bash
tick create <title> [flags]
```

| Flag | Type | Default | Description |
|---|---|---|---|
| `--priority` | `0-4` | `2` | `0` critical, `1` high, `2` medium, `3` low, `4` backlog |
| `--description` | string | | Task description (supports multi-line) |
| `--type` | string | | Task type: `bug`, `feature`, `task`, `chore` |
| `--tags` | strings | | Comma-separated tags (kebab-case, max 10) |
| `--refs` | strings | | Comma-separated external references (URLs, issue keys) |
| `--parent` | ID | | Make this a subtask of another task |
| `--blocked-by` | IDs | | Comma-separated list of tasks this depends on |
| `--blocks` | IDs | | Comma-separated list of tasks this blocks |

```bash
tick create "Build auth module"
tick create "Critical fix" --priority 0 --type bug
tick create "Write tests" --blocked-by tick-a1b2,tick-c3d4 --tags backend,testing
tick create "Login endpoint" --parent tick-a1b2 --refs https://github.com/org/repo/issues/42
tick create -- "--dry-run support"     # -- passes a dash-leading title
```

### `list`

List tasks with optional filters. Results are sorted by priority (ascending), then creation date; within a priority band, tasks tied on creation date come back in creation order.

```bash
tick list [flags]
```

| Flag | Type | Default | Description |
|---|---|---|---|
| `--status` | string | | Filter by status: `open`, `in_progress`, `done`, `cancelled` |
| `--priority` | `0-4` | | Filter by priority level |
| `--type` | string | | Filter by type: `bug`, `feature`, `task`, `chore` |
| `--tag` | string | | Filter by tag (repeatable, see below) |
| `--parent` | ID | | Show descendants of a task |
| `--ready` | bool | `false` | Show only ready tasks (open or in_progress, no unresolved blockers, no open children, no dependency-blocked ancestor) |
| `--blocked` | bool | `false` | Show only blocked tasks (open or in_progress with unresolved blockers, open children, or dependency-blocked ancestor) |
| `--count` | int | | Limit results to N tasks |

`--ready` and `--blocked` are mutually exclusive.

**Tag filtering** supports AND/OR composition:
- `--tag ui,backend` — AND: tasks must have **both** tags
- `--tag ui --tag api` — OR: tasks with **either** tag
- `--tag ui,backend --tag api` — mixed: (ui AND backend) OR api

```bash
tick list                           # all tasks
tick list --status open             # filter by status
tick list --priority 0              # only critical tasks
tick list --type bug                # only bugs
tick list --tag backend             # tasks tagged "backend"
tick list --parent tick-a1b2        # descendants of a task
tick list --count 5                 # first 5 results
```

### `ready`

Alias for `tick list --ready`. Shows tasks that are open or in progress, have no unresolved blockers, no open children, and no dependency-blocked ancestor. Accepts the same filter flags as `list` (`--status`, `--priority`, `--type`, `--tag`, `--parent`, `--count`).

```bash
tick ready
tick ready --count 1                  # next task to work on
tick ready --type bug --count 3
```

### `blocked`

Alias for `tick list --blocked`. Shows tasks that are open or in progress but waiting on dependencies, have open children, or have an ancestor with unresolved blockers. Accepts the same filter flags as `list`.

```bash
tick blocked
tick blocked --tag backend
```

### `show`

Display full detail for a single task, including type, tags, refs, notes, blockers, children, and description.

```bash
tick show <id>
tick show <id> --field <name,...>
```

| Flag | Type | Description |
|---|---|---|
| `--field` | strings | Select fields by name (comma-separated) |
| `--fields` | strings | Alias of `--field` |

The accepted names are the ones the output document uses: `id`, `title`, `status`, `priority`, `type`, `parent`, `created`, `updated`, `closed`, `description`, `notes`, `tags`, `refs`, `children`, `blocked_by`. Every list section — `notes`, `tags`, `refs`, `children`, `blocked_by` — also accepts a 1-based position, written `notes.2`. The flag may be repeated, so `--field title --field status` selects both; whitespace around a name is ignored, and a name given twice counts once.

One name returns the bare value: no key, no quoting, nothing around it. The two lines below are the description's own bytes, not a formatted block.

```
$ tick show tick-a1b2 --field description
Full task description here.
Can be multiple lines.
```

Several names return the normal document with only those sections in it, in normal output order rather than the order they were typed.

```
$ tick show tick-a1b2 --field description,notes
notes[2]{index,text,created}:
  1,Discussed approach with team,"2026-01-19T14:00:00Z"
  2,Blocked on the migration landing,"2026-01-19T15:00:00Z"

description: "Full task description here.\nCan be multiple lines."
```

A lone name of a list section returns that whole section. A lone position on `notes`, `tags` or `refs` names one value and returns it bare.

```
$ tick show tick-a1b2 --field notes.2
Blocked on the migration landing
```

A lone position on `children` or `blocked_by` returns its one-row section instead, because a row is not a value. Inside a multi-name selection a position always returns a section, narrowed to the items it names while the count follows the selection. A narrowed `notes` section keeps each row's real 1-based `index`, so `--field title,notes.2` renders `notes[1]{index,text,created}:` with a row indexed `2` and the position you read is still the one to act on. The other sections carry no index column, so a narrowed one hands back the item without its position.

A request that returns a bare value ignores `--toon`, `--pretty` and `--json`; a request that returns a document honours them. `--quiet` together with a field selection is refused. An unrecognised name or a position below 1 is a wrong call and exits 2; a position past the end of its section exits 1.

### `update`

Modify one or more fields on an existing task. At least one flag is required. Returns the full task detail, with a `changed` section for any task whose status moved as a result: moving a task under a done parent reopens it, and moving the last unfinished child away from a parent auto-completes it.

```bash
tick update <id> [flags]
```

| Flag | Type | Description |
|---|---|---|
| `--title` | string | Set a new title |
| `--description` | string | Set or replace the description |
| `--clear-description` | bool | Remove the description (mutually exclusive with `--description`) |
| `--priority` | `0-4` | Change priority level |
| `--type` | string | Set task type (`bug`, `feature`, `task`, `chore`) |
| `--clear-type` | bool | Remove the type |
| `--tags` | strings | Replace tags (comma-separated) |
| `--clear-tags` | bool | Remove all tags |
| `--refs` | strings | Replace refs (comma-separated) |
| `--clear-refs` | bool | Remove all refs |
| `--parent` | ID | Set or change the parent task (pass empty string to clear) |
| `--blocks` | IDs | Comma-separated list of tasks this blocks |

```bash
tick update tick-a1b2 --title "Revised title" --priority 1
tick update tick-a1b2 --type bug --tags critical,backend
tick update tick-a1b2 --parent tick-c3d4
```

### `start` / `done` / `cancel` / `reopen`

Transition a task between statuses.

```bash
tick start  <id>                    # open → in_progress
tick done   <id>                    # open/in_progress → done
tick cancel <id>                    # open/in_progress → cancelled
tick reopen <id>                    # done/cancelled → open
```

`done` and `cancel` set a closed timestamp. `reopen` clears it.

**Cascading:** Status changes automatically propagate through parent/child hierarchies:

- **Start** cascades up — starting a child auto-starts open ancestors
- **Done/Cancel** cascades down — completing or cancelling a parent cascades to non-terminal descendants
- **Done/Cancel** cascades up — when all children are terminal, the parent auto-completes (done if any child is done, cancelled if all cancelled)
- **Reopen** cascades up — reopening a child reopens done ancestors
- Adding a child to a **done** parent auto-reopens it; adding to a **cancelled** parent is blocked
- Nothing reopens under a **cancelled** task, at any depth: a reopen, or adding a child to a done parent, is blocked while any ancestor is cancelled
- **Reparenting** — moving a child away from a parent triggers completion re-evaluation: if all remaining children are terminal, the old parent auto-completes

### `remove`

Permanently delete one or more tasks. Removing a parent cascades to all descendants. Dependency references on surviving tasks are automatically cleaned up.

```bash
tick remove <id> [<id>...] [flags]
```

| Flag | Type | Description |
|---|---|---|
| `--force, -f` | bool | Skip confirmation prompt |

```bash
tick remove tick-a1b2                  # remove with confirmation
tick remove tick-a1b2 tick-c3d4 -f     # remove multiple, skip prompt
```

Since `tasks.jsonl` is tracked in git, accidental removals can be recovered from history.

### `note`

Add or remove timestamped notes on a task.

```bash
tick note add <id> <text>
tick note remove <id> <index>
```

```bash
tick note add tick-a1b2 "Discussed approach with team"
tick note remove tick-a1b2 1          # remove note at index 1 (1-based)
tick note add tick-a1b2 -- "--json output was wrong here"
```

### `dep`

Manage and visualize task dependencies. Tick validates all dependency changes and prevents cycles, self-references, children blocked by their own parent, and dependencies on cancelled tasks.

```bash
tick dep add    <id> <blocked-by-id>
tick dep remove <id> <blocked-by-id>
tick dep tree   [<id>]
```

```bash
tick dep add    tick-a1b2 tick-c3d4    # tick-a1b2 is now blocked by tick-c3d4
tick dep remove tick-a1b2 tick-c3d4    # remove that dependency
```

In TOON and pretty, `dep add` and `dep remove` print a one-line confirmation. Under `--json` they return an object with `action`, `task_id` and `blocker` keys.

**`dep tree`** — Visualize dependency chains. Two modes:

```bash
tick dep tree                          # full graph: all dependency chains
tick dep tree tick-a1b2                # focused: upstream + downstream from a task
```

Full graph covers every task that participates in a dependency, plus a summary line. All three formats cover every participant: the pretty tree draws root tasks (tasks that block others but aren't blocked themselves) with their downstream chains, then seeds a tree from each participant nothing already drawn reaches — a cycle's member, or a blocker ID that no longer matches a task — with its downstream chain nested beneath it. A dangling blocker ID is thus the top-level entry itself, drawn with status `missing` and no title, above the task it blocks. Focused view walks both directions from the target — what blocks it and what it unblocks. The pretty and JSON trees draw a diamond's shared branch under each of its blockers; the toon edge lists carry one row per stored dependency — `dep_tree` over the whole graph, and the focused `blocked_by`/`blocks` sections over the dependencies inside the target's neighbourhood.

When no task is blocked, pretty prints `No dependencies found.`; TOON and JSON return the populated document emptied — a count-zero `dep_tree` section beside `chains: 0`, `longest: 0` and `blocked: 0` — so an agent parses one shape either way and reads the counts. The focused TOON and JSON documents open with the target's `id`, `title` and `status`, then its `blocked_by` and `blocks` edge sections, which carry a count-zero header when the task has no dependencies in that direction.

<table>
<tr>
<td>

**Pretty** (box-drawing tree)
```
$ tick dep tree
tick-a1b2  Setup auth (done)
└── tick-c3d4  Login endpoint (open)
    └── tick-f3e4  Write tests (open)

1 chain, longest: 2, 2 blocked
```

</td>
<td>

**TOON** (flat edge list)
```
$ tick dep tree
dep_tree[2]{from,to}:
  tick-a1b2,tick-c3d4
  tick-c3d4,tick-f3e4

chains: 1
longest: 2
blocked: 2
```

</td>
</tr>
</table>

### `stats`

Show aggregate task counts grouped by status, workflow state (ready/blocked), and priority.

```bash
tick stats
```

In TOON the counts are top-level fields beside a per-priority table:

```
$ tick stats
total: 3
open: 2
in_progress: 1
done: 0
cancelled: 0
ready: 3
blocked: 0

by_priority[5]{priority,count}:
  0,0
  1,1
  2,1
  3,1
  4,0
```

### `doctor`

Run diagnostic checks against your task data. Read-only, never modifies data.

```bash
tick doctor
```

Checks for: JSONL syntax errors, invalid IDs, duplicates, duplicate creation sequences, creation sequences with no room left, a value repeated in one task's tags, refs or blocked_by, unknown status values, priorities outside 0–4, types outside the four, orphaned references, self-referential dependencies, dependency cycles, parent cycles, a task open or in progress under a cancelled ancestor, parent/child constraint violations, and cache staleness.

### `rebuild`

Force a full SQLite cache rebuild from the JSONL source file, bypassing the freshness check.

```bash
tick rebuild
```

### `version`

Print the tick version and exit. The `--version` global flag is equivalent.

```bash
tick version
tick --version
```

### `help`

Show usage information. With no argument, lists all commands and global flags. With a command name, shows detailed help including flags.

```bash
tick help                           # list all commands
tick help create                    # detailed help for create
tick help --all                     # full reference of all commands and flags
tick create --help                  # same as tick help create
tick -h                             # same as tick help
```

## Output Formats

Tick auto-detects the context and picks the right format:

| Context | Default format | Override |
|---|---|---|
| Terminal (TTY) | `--pretty` | `--toon`, `--json` |
| Pipe / agent | `--toon` | `--pretty`, `--json` |

<table>
<tr>
<td>

**Agent / pipe** (TOON)
```
$ tick list
tasks[3]{id,title,status,priority,type}:
  tick-a1b2,Auth middleware,in_progress,1,feature
  tick-f3e4,Write tests,open,2,task
  tick-d5c6,Update docs,open,3,""
```

</td>
<td>

**Terminal** (Pretty)
```
$ tick list
ID          STATUS       PRI  TYPE     TITLE
tick-a1b2   in_progress  1    feature  Auth middleware
tick-f3e4   open         2    task     Write tests
tick-d5c6   open         3    -        Update docs
```

</td>
</tr>
</table>

### TOON (Token-Oriented Object Notation)

Designed for AI consumption. A list of same-shaped rows becomes a tabular section — a `name[N]{cols}:` header declaring the schema once, followed by compact CSV-like rows; a single object becomes named `key: value` fields; a collection of scalars becomes an inline `name[N]: a,b` list. Uses 30-60% fewer tokens than equivalent JSON.

```
tasks[2]{id,title,status,priority,type}:
  tick-a1b2,Setup auth,done,1,feature
  tick-c3d4,Login endpoint,open,1,task
```

```
id: tick-a1b2
title: Setup auth
status: in_progress
priority: 1
type: feature
created: "2026-01-19T10:00:00Z"
updated: "2026-01-19T14:30:00Z"

blocked_by[1]{id,title,status}:
  tick-c3d4,Database migrations,done

children[0]{id,title,status}:

tags[2]: auth,backend

refs[1]: "https://github.com/org/repo/issues/42"

notes[1]{index,text,created}:
  1,Discussed approach with team,"2026-01-19T14:00:00Z"

description: "Full task description here.\nCan be multiple lines."
```

TOON cannot carry a C0 control character other than tab, newline and carriage return — an ANSI escape pasted in from terminal output is the usual way one arrives. A command whose TOON document would carry such a value fails, naming the field it could not show and the task carrying the refused value — the offending row, where the document is a task list — rather than printing a document without it, and gives the command that shows the same answer as JSON. A command that saved before its document was refused says the write happened, so a script does not make it again:

```
Error: task tick-a1b2c3 was saved, but its title can't be shown as TOON: it holds the control character U+001B
Run tick show tick-a1b2c3 --json to see it.
```

The value is stored and read back intact either way: `--json` returns it, and so does `tick show <id> --field <name>`.

### Pretty

Clean aligned columns for terminals. No borders, no colors, no icons.

```
ID          STATUS  PRI  TYPE     TITLE
tick-a1b2   done    1    feature  Setup auth
tick-c3d4   open    1    task     Login endpoint
```

### Transition & Cascade Output

When you run `start`, `done`, `cancel`, or `reopen`, the output lists every task whose status changed: the task you named first, then any task the change cascaded to. The `auto` column marks the cascaded ones.

`create` and `update` can move other tasks' statuses too, through the cascade rules above. Their output is the task's detail document with the same `changed` table as a section after `notes`, present even when nothing moved (`changed[0]{id,title,from,to,auto}:`); pretty prints the transition lines after the detail instead. `show`, `note add` and `note remove` carry no `changed` section.

<table>
<tr>
<td>

**Simple transition** (TOON)
```
$ tick start tick-a1b2
changed[1]{id,title,from,to,auto}:
  tick-a1b2,Setup auth,open,in_progress,false
```

</td>
<td>

**Simple transition** (Pretty)
```
$ tick start tick-a1b2
tick-a1b2: open → in_progress
```

</td>
<td>

**Simple transition** (JSON)
```json
{
  "changed": [
    {
      "id": "tick-a1b2",
      "title": "Setup auth",
      "from": "open",
      "to": "in_progress",
      "auto": false
    }
  ]
}
```

</td>
</tr>
</table>

**Cascade** — completing a parent cascades to children:

<table>
<tr>
<td>

**TOON** (`changed` table)
```
$ tick done tick-a1b2
changed[2]{id,title,from,to,auto}:
  tick-a1b2,Setup auth,in_progress,done,false
  tick-c3d4,Subtask one,open,done,true
```

</td>
<td>

**Pretty** (tree with box-drawing)
```
$ tick done tick-a1b2
tick-a1b2: in_progress → done

Cascaded:
└─ tick-c3d4 "Subtask one": open → done
```

</td>
</tr>
</table>

### JSON

Standard 2-space indented JSON with snake_case keys. A task detail carries each note with its 1-based `index`, and `create`/`update` add a `changed` list mirroring the TOON table.

```json
[
  {
    "id": "tick-a1b2",
    "title": "Setup auth",
    "status": "in_progress",
    "priority": 1,
    "type": "feature"
  }
]
```

## Partial ID Matching

Task IDs can be abbreviated to any unique prefix of at least 3 hex characters. If only one task matches, it resolves automatically. This works everywhere a task ID is accepted.

```bash
tick show tick-a1b                   # resolves to tick-a1b2c3 if unique
tick start a1b2                      # tick- prefix is optional
tick dep add a1b c3d                 # both IDs resolved
```

## Storage

Tick stores data in a `.tick/` directory at your project root:

- `tasks.jsonl` — the source of truth (one JSON object per line, human-editable, git-friendly), rewritten whole and atomically on each change
- `cache.db` — SQLite cache (auto-rebuilt when JSONL changes, do not commit)
- `lock` — file lock for safe concurrent access

`tick init` writes `.tick/.gitignore`, which keeps the cache, SQLite's side files, the lock and tick's in-flight rewrites of `tasks.jsonl` out of git:

```
cache.db
cache.db-*
lock
.tasks-*.jsonl.tmp
```

Commit `tasks.jsonl` and `.tick/.gitignore`. In a project initialized before init wrote this file, run `tick init` again to add it.

### Worktrees

Every git worktree of a repository reads and writes one list: the main checkout's `.tick/`. Run from a linked worktree, tick finds the main checkout through git's own files, without running git, so a worktree never reads or forks the copy of `tasks.jsonl` its branch carries. A repository nested inside a checkout keeps its own `.tick/`, used only from inside it; one with no list is passed over. A bare repository, or a main checkout with no `.tick/`, falls back to looking upward from where tick runs. `--verbose` names the `.tick/` in use.

## Global Flags

```
--help, -h        Show help (tick --help or tick <command> --help)
--version, -V     Print version and exit (equivalent to `tick version`)
--quiet, -q       Minimal output (IDs only where applicable)
--verbose, -v     Debug logging to stderr
--toon            Force TOON format
--pretty          Force pretty format
--json            Force JSON format
--                End of flags; every argument after it is text
```

Global flags are accepted on every command. Unknown or misspelled flags are rejected with a helpful error:

```
$ tick list --stauts open
Error: unknown flag "--stauts" for "list"
Run tick help list for usage.
```

Flags come before `--`; everything after it is text, including an argument that spells a global flag exactly, so `tick note add tick-a1b2 -- --json` stores the literal note `--json`. On `note add` the marker is recommended rather than required — dash-leading note text that does not spell a global flag is read as text without it. `create` checks its title against its own flags, so a dash-leading title needs the marker. A flag that takes a value also accepts it attached as `--flag=value`, which is how a value that is exactly `--`, or one that spells a global flag, is written: `tick update tick-a1b2 --title=-- --description=--json`.

## Errors and Exit Codes

Errors go to stderr as plain text, whatever the output format: one line saying what went wrong, then, where there is something to do about it, a line of its own saying what, as the unknown flag above points at `tick help list`.

| Code | When |
|---|---|
| 0 | It worked. |
| 1 | The command failed: a task that isn't there, a change the rules refuse, a store that can't be read, or `tick doctor` finding errors. |
| 2 | It was called wrongly: an unknown command or flag, a missing, extra or malformed argument, or a flag value that doesn't parse. |
| 130 | An interrupt (Ctrl-C) ended it. Tick ends by the signal itself, which a shell reports as 130; a caller that isn't a shell sees a death by SIGINT rather than an exit code. A write already under way finishes, and Tick prints its result before it ends; a second interrupt ends it at once, even before that result prints. So after an interrupt, check the store with `tick show` or `tick list` before running a `create` again. |

## License

MIT
