# Tick

Tick as it stands, by area. Each point names the decisions behind it, and an open point names its question; the detail and the reasons stay in the record: `ledger show <id>`.

A decision followed by "(Claude's call)" is Claude's, not yet agreed by Lee. Most came across from Agentic Workflows that way: its migration carried them from the discussions before its record, their maker unknown. The record came across as it stood, unaudited against the code, so where two decisions disagree the later work and the code win.

## What Tick is

- A minimal, deterministic task tracker for AI coding agents: JSONL committed to git as the source of truth, a SQLite cache that rebuilds itself, and a CLI whose answers never vary; `tick ready` gives the next task (D251 (Claude's call), D252 (Claude's call)).
- Agent-first and human-usable: agents are its main users, and people use it to oversee and step in (D253).
- Its values: fewer features done well, the same answer for the same input, and never a sync command (D254, D255 (Claude's call), D256). When in doubt, leave it out (D271 (Claude's call)).
- A tracker, not a workflow engine or a project management tool: it answers "what's ready?" and tracks state, whoever creates or works the tasks (D257 (Claude's call), D259 (Claude's call)). It defines no integration contract (D272 (Claude's call)).
- The typical loop: a person runs `tick init`, a planning agent creates tasks with priorities and dependencies, and an implementing agent loops `tick ready`, `tick start` and `tick done` (D258 (Claude's call)). Tasks can be added at any time (D260 (Claude's call)).
- Out of scope: several agents on one project, real-time sync, a GUI, and plugins or hooks (D267, D268, D269, D270). Archiving, a config file and Windows were left out of v1 (D264 (Claude's call), D265 (Claude's call), D266 (Claude's call)).
- v1's bar: every command as specified, fully tested, under 100ms an operation, a clean uninstall by `rm -rf .tick`, surviving cache deletion, git-friendly, and used on real projects (D273, D274, D277, D278, D279, D280, D281).
- Written in Go, on SQLite, with no CLI framework (D283 (Claude's call), D284 (Claude's call), D286 (Claude's call)).

## Tasks

- One kind of task: a subtask is a task with a parent, and a task with children is in effect an epic (D25 (Claude's call)).
- An ID is `tick-` and six lower-case hex characters from crypto/rand, retried up to five times on a collision (D7 (Claude's call), D90 (Claude's call), D94 (Claude's call), D95 (Claude's call)). IDs match in any case and print in lower case (D97 (Claude's call), D98 (Claude's call)).
- A unique prefix of three or more hex characters stands for the task, with or without `tick-`, wherever an ID is taken; an ambiguous one errors, listing the matches (D333 (Claude's call), D334 (Claude's call), D340 (Claude's call), D337 (Claude's call), D383 (Claude's call)).
- A title is required, one line, trimmed, and 500 characters at most (D8 (Claude's call), D9 (Claude's call), D10 (Claude's call), D11 (Claude's call)).
- Status is open, in_progress, done or cancelled, open by default (D12 (Claude's call), D72 (Claude's call)). Priority runs from 0, the highest, to 4, default 2; backlog is priority 4, not a status (D13 (Claude's call), D73 (Claude's call)).
- A description is optional free text, capped at 50,000 characters (D14 (Claude's call), D764 (Claude's call)).
- A type is one of bug, feature, task or chore, stored in lower case (D363 (Claude's call), D364 (Claude's call)).
- Tags are strict kebab-case, 30 characters and 10 a task at most; refs are any text without commas or whitespace, 200 characters and 10 a task at most; repeats are dropped (D366 (Claude's call), D368 (Claude's call), D369 (Claude's call), D370 (Claude's call), D372 (Claude's call), D385 (Claude's call), D382 (Claude's call)).
- Notes are timestamped text, added and removed by position, never edited (D341 (Claude's call), D343 (Claude's call), D344 (Claude's call)), each capped at 2,000 characters (D650 (Claude's call)).
- Timestamps are ISO 8601 in UTC with Z: created at creation, updated on every change, closed on done or cancel and cleared by reopen (D21 (Claude's call), D18 (Claude's call), D19 (Claude's call), D20 (Claude's call)).
- Each task carries a creation sequence, `seq`, that orders tasks created in the same second; a task without one gets the next on read, in line order, and no command prints it (D664, D672 (Claude's call), D678 (Claude's call), D679 (Claude's call)).
- Invalid values are refused before anything is written (D37 (Claude's call), D365 (Claude's call)).
- Open: what order a JSONL line's fields follow (Q8). Whether a task gains an assignee, worth it only if Tick becomes multi-user (Q154).

## Storage

- `.tick/tasks.jsonl`, committed, is the truth; `.tick/cache.db`, ignored by git, is an expendable SQLite cache; `.tick/lock` guards access (D38 (Claude's call), D39 (Claude's call)).
- One JSON object a line, empty optional fields left out (D33 (Claude's call), D34 (Claude's call)). A line may be any length; the store and doctor read through one shared line reader (D731 (Claude's call), D733 (Claude's call)).
- Every operation reads the file once and hashes it with SHA256; a hash differing from the cache's own, a missing cache or a failing one rebuilds the cache from what was read (D40 (Claude's call), D41 (Claude's call), D46 (Claude's call), D47 (Claude's call), D48 (Claude's call)).
- The cache carries a schema version, bumped with every schema change; a mismatch deletes and rebuilds it, with no ALTER TABLE migrations (D386, D389, D391, D393 (Claude's call)).
- Every mutation rewrites the whole file through a temp file, fsync and rename, then updates the cache and its hash in one transaction (D42 (Claude's call), D43 (Claude's call), D44 (Claude's call), D45 (Claude's call)).
- Writes take an exclusive lock and reads a shared one, giving up after 5 seconds (D51 (Claude's call), D52 (Claude's call), D53 (Claude's call), D54 (Claude's call)).
- `tick rebuild` forces a rebuild, parsing tasks.jsonl before it touches the cache (D49 (Claude's call), D745 (Claude's call)).
- A read error names its line, and the task ID where the line has one (D742 (Claude's call), D743 (Claude's call)).
- No archiving: done tasks stay in the one file (D126 (Claude's call), D127 (Claude's call)).
- Open: whether archiving comes back if large files prove slow (Q56), with an unarchive command, its metadata and its effect on dependencies (Q53, Q54, Q55). Whether atomic writes use natefinch/atomic or os.Rename by hand (Q18). Whether the store becomes an append-only log of events, worth it only if Tick becomes multi-user (Q155).
- Open, for Claude: a repeated value in one task's tags, refs or blocked_by list loads, then breaks every command, while doctor advises a rebuild that fails too (Q219).

## Dependencies and ready

- Hierarchy is a `parent` field and dependencies a `blocked_by` list: a parent groups its children and never blocks them (D99 (Claude's call), D100 (Claude's call), D24 (Claude's call)).
- Only `blocked_by` is stored; `--blocks` writes the inverse (D23 (Claude's call), D65 (Claude's call)).
- A dependency is met once its blocker is done or cancelled (D32 (Claude's call), D103 (Claude's call)).
- A task is ready when it's open or in progress, has no unfinished blocker and no open or in-progress child, and no ancestor up to the root is held by an unfinished dependency (D534, D538 (Claude's call), D104 (Claude's call), D318 (Claude's call)). An ancestor's own open children hold nothing back (D317 (Claude's call)).
- ready and blocked split the live tasks, each in exactly one; a force-started blocked task shows only in blocked (D539, D540).
- `tick ready` floats in-progress tasks above open ones, so `--count 1` resumes work first; only new work is `tick ready --status open` (D543, D535 (Claude's call)).
- Lists sort by priority, then created, then creation sequence, then ID (D667 (Claude's call), D685 (Claude's call)).
- A child can't be blocked by its parent; a parent may be blocked by its child; siblings and tasks across the hierarchy may depend on each other; every cycle is refused at write time (D112 (Claude's call), D113 (Claude's call), D114 (Claude's call), D115 (Claude's call), D116 (Claude's call), D117 (Claude's call)).
- The hierarchy has no depth limit, and a task whose parent is missing is a root (D121 (Claude's call), D122 (Claude's call)).
- A plan is scoped by `--parent <id>` on its root task, covering every descendant, on list, ready and blocked (D287 (Claude's call), D289 (Claude's call), D288 (Claude's call)). Open: whether the planning documents show the plan-root pattern (Q103).
- `tick dep tree [id]` shows dependencies, not hierarchy: with no ID the whole graph from its roots, with an ID what blocks the task and what it blocks, to full depth (D500 (Claude's call), D517 (Claude's call), D502 (Claude's call), D505 (Claude's call), D509 (Claude's call)).
- Open: the JSON shape of the dep tree, left to the build (Q159). Whether the misleading dep tree test is renamed (Q162).

## Status

- start moves open to in_progress; done and cancel close an open or in-progress task; reopen opens a closed one and clears closed; anything else errors (D74 (Claude's call), D75 (Claude's call)). done is for success and cancel for every other closure (D71 (Claude's call)).
- A parent with children is a container whose status follows them (D400). Cascades always run (D402 (Claude's call)):
  - starting a child starts its open ancestors (D401 (Claude's call));
  - a parent completes once every child is finished and one is done, and is cancelled if all are (D407 (Claude's call), D408 (Claude's call));
  - done or cancel on a parent carries to its unfinished children (D403 (Claude's call));
  - reopening a child under a done parent reopens it, up the chain (D404 (Claude's call), D405 (Claude's call));
  - adding an unfinished child to a done parent reopens it (D410 (Claude's call)).
- Cancelled is a hard stop and done can be revisited: nothing is added under or made to depend on a cancelled task, and nothing reopens under one (D421 (Claude's call), D422 (Claude's call), D423 (Claude's call), D425 (Claude's call)).
- Dependencies stay advisory and gate no status change (D427 (Claude's call)).
- One stateless StateMachine holds all eleven rules; cascades run from a work queue and persist in one atomic write (D428 (Claude's call), D434 (Claude's call), D435 (Claude's call), D440 (Claude's call)).
- Each task keeps its transitions, each with from, to, at and auto (D413 (Claude's call)). A user's command records auto=false, through ApplyUserTransition; a side effect auto=true, through ApplySystemTransition (D474 (Claude's call), D477 (Claude's call), D478 (Claude's call)).
- Cascade output lists only real changes, never unchanged tasks (D486 (Claude's call), D487 (Claude's call)).
- Open: how toon would show the unchanged children the cascade spec required (Q138). Whether the two exported transition entry points that skip the history are closed (Q195).

## Commands

- The commands: init, create, update, start, done, cancel, reopen, list, show, ready, blocked, dep add, dep remove, dep tree, note add, note remove, stats, doctor, rebuild, migrate and remove (D76 (Claude's call), D449 (Claude's call), D500 (Claude's call), D341 (Claude's call)).
- `tick ready` and `tick blocked` are list with `--ready` and `--blocked`, taking its other filters (D60 (Claude's call), D460 (Claude's call)).
- list filters by `--status`, `--priority`, `--parent`, `--type`, `--tag` and `--count`; commas in one `--tag` mean all, several `--tag` flags mean any (D459 (Claude's call), D356 (Claude's call), D357 (Claude's call)).
- create and update set type, tags and refs; update replaces them, and `--clear-type`, `--clear-tags` and `--clear-refs` remove them (D351 (Claude's call), D352 (Claude's call), D354 (Claude's call)).
- `tick remove` deletes for good, with its descendants, scrubbing the IDs from every blocked_by; it takes several IDs, all or nothing (D294 (Claude's call), D300 (Claude's call), D298 (Claude's call), D309 (Claude's call), D311 (Claude's call)). It asks first unless `--force`, whatever the terminal, and git history is the undo (D303 (Claude's call), D308 (Claude's call), D295 (Claude's call)).
- Every command rejects an unknown flag, naming it and pointing at help; global flags pass (D452 (Claude's call), D453 (Claude's call), D464 (Claude's call)).
- `--` ends the flags, so free text may begin with a dash; `--flag=value` works too (D645 (Claude's call), D646 (Claude's call)).
- Exit 0 on success and 1 on any error; errors go to stderr as plain text (D66 (Claude's call), D67 (Claude's call)).
- tick init creates `.tick/` and an empty tasks.jsonl, and errors where `.tick/` exists (D83 (Claude's call), D84 (Claude's call)).
- No bulk create (D69 (Claude's call)). Open: a bulk import later (Q24). How flags interact, and which wins (Q32).

## Output

- The format follows the terminal: TOON when piped, pretty on a terminal; `--toon`, `--pretty` and `--json` override it (D57 (Claude's call), D58 (Claude's call)).
- Every data command's TOON output reads with a standard TOON reader, encoded by toon-go (D577, D160 (Claude's call)).
- A document puts a task's own fields at its top level and each list in a table with its count, even when empty; related tasks carry their title and status (D607, D141 (Claude's call), D140 (Claude's call)).
- Free text survives a read-edit-write round trip byte for byte: the description is one TOON-quoted value, and every free-text field is trimmed before it's stored (D579 (Claude's call), D612, D584 (Claude's call)).
- `tick show --field`, or `--fields`, prints one field bare and several as the document narrowed to them; a list item is reached by its position from 1 (D625, D629, D633 (Claude's call)).
- A status change prints one `changed` table of id, title, from, to and auto, each task at most once (D617 (Claude's call), D618 (Claude's call)).
- A confirmation may stay prose, an answer to a query may not; a value TOON can't carry fails the command, naming it (D590 (Claude's call), D589 (Claude's call)).
- Pretty output is plain aligned columns, with no TUI library, borders, colours or icons; tick remove's confirmation is the only interaction (D156 (Claude's call), D161 (Claude's call), D163 (Claude's call), D169 (Claude's call)).
- JSON is standard JSON, for compatibility and debugging, and moves with TOON (D59 (Claude's call), D596 (Claude's call)).
- Tests decode TOON and JSON with real readers and check values; pretty keeps golden strings (D651, D653, D655 (Claude's call)).

## Doctor

- `tick doctor` reports and never changes data; it runs every check, lists each problem, and exits 1 only for errors (D185, D188 (Claude's call), D196 (Claude's call), D197 (Claude's call)).
- Errors: a stale cache, a line tick can't load, duplicate IDs, a malformed ID, an orphaned parent or dependency, a task depending on itself, a cycle, and a child blocked by its parent (D171 (Claude's call), D172 (Claude's call), D173 (Claude's call), D174 (Claude's call), D175 (Claude's call), D176 (Claude's call), D177 (Claude's call), D178 (Claude's call), D179 (Claude's call)).
- Warnings: a done parent with open children, and duplicate creation sequences (D180 (Claude's call), D688 (Claude's call)).
- A clean run means every command can open the store, as doctor reads each line the way tick loads it (D752 (Claude's call), D748).
- A stale cache suggests `tick rebuild`, but never while lines fail to load; any other error needs a fix by hand (D186, D761 (Claude's call), D187 (Claude's call)).
- Plain text only: a tick or a cross a check, and a count of issues (D193 (Claude's call), D194 (Claude's call), D195 (Claude's call)).
- Cache repair is `tick rebuild`, separate from doctor (D189 (Claude's call)).

## Migration

- `tick migrate --from <provider>` imports tasks once, only adding, from beads first (D226, D227 (Claude's call), D229, D233).
- `--dry-run` previews and `--pending-only` imports only unfinished tasks (D230 (Claude's call), D232 (Claude's call)).
- Each provider maps its source to a normalised contract, which a core knowing no provider validates and inserts; providers handle their own credentials (D235 (Claude's call), D237 (Claude's call), D239 (Claude's call)).
- Title is the only field required; missing data takes defaults, and fields with no place in Tick are dropped (D240 (Claude's call), D242 (Claude's call), D243 (Claude's call)).
- A failed task is reported and the rest import, with no rollback; running it again makes duplicates (D244, D245, D228).
- It prints each task as it goes, then a summary and the failures (D247, D248 (Claude's call)).
- Imports keep the CLI's rules: free text trimmed, and an issue over the description cap or the title rules skipped with its reason (D581 (Claude's call), D772 (Claude's call), D773 (Claude's call)).

## Setup

- No config file: flags set behaviour, and the defaults, the ID prefix and priority 2 among them, are hard-coded (D132 (Claude's call), D133 (Claude's call), D134 (Claude's call), D135 (Claude's call)). Config waits until users ask for it (D136 (Claude's call)).
- Installed once a machine, never a project (D198 (Claude's call)).
- Installed, in order of preference, by the install script, Homebrew, a GitHub release or go install (D200 (Claude's call)).
- The install script serves Linux: it detects the platform, installs the latest release to `/usr/local/bin` or else `~/.local/bin`, and has no fallbacks; on macOS it hands over to Homebrew (D209 (Claude's call), D212 (Claude's call), D213 (Claude's call), D215 (Claude's call), D218 (Claude's call)).
- Releases carry binaries for macOS and Linux on amd64 and arm64 (D204 (Claude's call)). No Windows support (D221 (Claude's call)). Open: whether releases carry Windows binaries (Q76).
- No self-update: Tick updates the way it was installed (D222 (Claude's call), D223 (Claude's call)). Ephemeral environments run the install script at session setup (D199 (Claude's call)). Open: whether agents can pin a version (Q78).
