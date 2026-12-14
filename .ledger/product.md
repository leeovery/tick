# Tick

Tick as it stands, by area. Each point names the decisions behind it, and an open point names its question; the detail and the reasons stay in the record: `ledger show <id>`.

The decisions came across from Agentic Workflows on 13 Dec 2026, replayed from its event stream, and Lee agreed them as describing what's built; eleven the code had overtaken were replaced by seven saying what it does now.

## What Tick is

- A minimal, deterministic task tracker for AI coding agents: JSONL committed to git as the source of truth, a SQLite cache that rebuilds itself, and a CLI whose answers never vary; `tick ready` gives the next task (D251, D252).
- Agent-first and human-usable: agents are its main users, and people use it to oversee and step in (D253).
- Its values: fewer features done well, the same answer for the same input, and never a sync command (D254, D255, D256). When in doubt, leave it out (D271).
- A tracker, not a workflow engine or a project management tool: it answers "what's ready?" and tracks state, whoever creates or works the tasks (D257, D259). It defines no integration contract (D272).
- The typical loop: a person runs `tick init`, a planning agent creates tasks with priorities and dependencies, and an implementing agent loops `tick ready`, `tick start` and `tick done` (D258). Tasks can be added at any time (D260).
- Out of scope: several agents on one project, real-time sync, a GUI, and plugins or hooks (D267, D268, D269, D270). Archiving, a config file and Windows were left out of v1 (D264, D265, D266).
- v1's bar: every command as specified, fully tested, under 100ms an operation, a clean uninstall by `rm -rf .tick`, surviving cache deletion, git-friendly, and used on real projects (D273, D274, D277, D278, D279, D280, D281).
- Written in Go, on SQLite through modernc.org/sqlite, with no CLI framework (D283, D284, D804, D286).

## Tasks

- One kind of task: a subtask is a task with a parent, and a task with children is in effect an epic; type names the kind of work, never the level (D808, D806).
- An ID is `tick-` and six lower-case hex characters from crypto/rand, retried up to five times on a collision (D7, D90, D94, D95). IDs match in any case and print in lower case; a stored ID, parent or blocker in another case loads lower-cased (D97, D98, D848).
- A unique prefix of three or more hex characters stands for the task, with or without `tick-`, wherever an ID is taken; an ambiguous one errors, listing the matches (D333, D334, D340, D337, D383).
- A title is required, one line, trimmed, and 500 characters at most (D8, D9, D10, D11).
- Status is open, in_progress, done or cancelled, open by default (D12, D72). Priority runs from 0, the highest, to 4, default 2; backlog is priority 4, not a status (D13, D73).
- A description is optional free text, capped at 50,000 characters (D14, D764).
- A type is one of bug, feature, task or chore, stored in lower case (D363, D364).
- Tags are strict kebab-case, 30 characters and 10 a task at most; refs are any text without commas or whitespace, 200 characters and 10 a task at most; repeats are dropped (D807, D366, D368, D369, D370, D372, D385, D382).
- Notes are timestamped text, added and removed by position, never edited, beside the description (D799, D341, D343, D344), each capped at 2,000 characters (D801, D776).
- Timestamps are ISO 8601 in UTC with Z: created at creation, updated on every change, closed on done or cancel and cleared by reopen (D21, D18, D19, D20). A stored timestamp with a fraction of a second loads truncated to the second, the precision Tick writes (D842).
- Each task carries a creation sequence, `seq`, that orders tasks created in the same second; a task without one gets the next on read, in line order, and no command prints it (D664, D672, D678, D679).
- A seq never runs past the largest int: loading refuses a store that would, naming the task with the highest seq, and create refuses before writing (D844).
- Invalid values are refused before anything is written (D37, D365).
- A task has sixteen fields, which its tasks.jsonl line writes in one fixed order (D809).
- Open: whether a task gains an assignee, worth it only if Tick becomes multi-user (Q154).

## Storage

- `.tick/tasks.jsonl`, committed, is the truth; `.tick/cache.db`, ignored by git, is an expendable SQLite cache; `.tick/lock` guards access (D38, D39).
- Every worktree of a repository reads and writes the main checkout's `.tick/`, found through git's common directory without running git; with none there, or in a bare repository, Tick looks upward from where it runs (D827, D830).
- A repository nested in a checkout keeps its own `.tick/`, used only from inside it; one with no list is passed over on both sides of a worktree, and a submodule counts as part of the repository holding it (D834).
- One JSON object a line, empty optional fields left out (D33, D34). A line may be any length; the store and doctor read through one shared line reader (D731, D733).
- Every operation reads the file and hashes it with SHA256; a hash differing from the cache's own, a missing cache or a failing one rebuilds the cache from what was read, a read reading the file again under the exclusive lock to rebuild (D40, D41, D46, D47, D48, D858).
- The cache carries a schema version, bumped with every schema change; a mismatch deletes and rebuilds it, with no ALTER TABLE migrations (D386, D389, D391, D393).
- Every mutation rewrites the whole file through a temp file, fsync and rename, done by hand, then updates the cache and its hash in one transaction (D42, D43, D44, D45, D817).
- Writes take an exclusive lock and reads a shared one, a read taking the exclusive lock only to rebuild a stale cache; doctor reads under the shared lock; a command gives up after 5 seconds of waiting (D51, D52, D53, D54, D858).
- `tick rebuild` forces a rebuild, parsing tasks.jsonl before it touches the cache (D49, D745).
- A read error names its line, and the task ID where the line has one (D742, D743).
- No archiving: done tasks stay in the one file (D126, D127).
- A value repeated within one task's tags, refs or blocked_by list is dropped on load, the first kept, so the store still opens; doctor warns of it (D822).
- A status other than open, in_progress, done or cancelled, a priority outside 0–4, or a type outside the four loads as it is, and doctor reports it as an error to correct (D835, D846).
- Open: whether archiving comes back if large files prove slow (Q56). Whether the store becomes an append-only log of events, worth it only if Tick becomes multi-user (Q155).

## Dependencies and ready

- Hierarchy is a `parent` field and dependencies a `blocked_by` list: a parent groups its children and never blocks them (D99, D100, D24).
- Only `blocked_by` is stored; `--blocks` writes the inverse (D23, D65).
- A dependency is met once its blocker is done or cancelled (D32, D103).
- A task is ready when it's open or in progress, has no unfinished blocker and no open or in-progress child, and no ancestor up to the root is held by an unfinished dependency (D534, D538, D104, D318). An ancestor's own open children hold nothing back (D317).
- ready and blocked split the live tasks, each in exactly one; a force-started blocked task shows only in blocked (D539, D540).
- `tick ready` floats in-progress tasks above open ones, so `--count 1` resumes work first; only new work is `tick ready --status open` (D543, D535).
- Lists sort by priority, then created, then creation sequence, then ID (D667, D685).
- A child can't be blocked by its parent; a parent may be blocked by its child; siblings and tasks across the hierarchy may depend on each other; every cycle is refused at write time (D112, D113, D114, D115, D116, D117).
- The hierarchy has no depth limit, and a task whose parent is missing is a root (D121, D122). No task may become a child of its own descendant, and a parent cycle hand-edited into the store hangs no command (D849).
- A plan is scoped by `--parent <id>` on its root task, covering every descendant, on list, ready and blocked (D287, D289, D288).
- `tick dep tree [<id>]` shows dependencies, not hierarchy: with no ID the whole graph from its roots, with an ID what blocks the task and what it blocks, to full depth (D500, D517, D502, D505, D509, D857).
- Under `--json` the dep tree nests, each task with its children (D821).

## Status

- start moves open to in_progress; done and cancel close an open or in-progress task; reopen opens a closed one and clears closed; anything else errors (D74, D75). done is for success and cancel for every other closure (D71).
- A parent with children is a container whose status follows them, completing by cascade as well as by hand (D400, D800). Cascades always run (D402):
  - starting a child starts its open ancestors (D401);
  - a parent completes once every child is finished and one is done, and is cancelled if all are (D407, D408);
  - done or cancel on a parent carries to its unfinished children (D403);
  - reopening a child under a done parent reopens it, up the chain (D404, D405);
  - adding an unfinished child to a done parent reopens it (D410).
- Cancelled is a hard stop and done can be revisited: nothing is added under or made to depend on a cancelled task, and nothing reopens under one at any depth, a reopen whose cascade would reopen a task under a cancelled ancestor refused too; each refusal names the cancelled task to reopen first (D421, D422, D423, D425, D854, D855, D856).
- Dependencies stay advisory and gate no status change (D427).
- The eleven rules live together in internal/task as plain functions, not a struct's methods; cascades run from a work queue and persist in one atomic write (D428, D839, D435, D440).
- Each task keeps its transitions, each with from, to, at and auto (D413). A user's command records auto=false, through ApplyUserTransition; a side effect auto=true, through ApplySystemTransition (D474, D477, D478).
- Cascade output lists only real changes, never unchanged tasks (D802, D486, D487).
- Only ApplyUserTransition and ApplySystemTransition change a status, each recording the transition. The state machine is package functions with no struct, its cascades run from a work queue (D851, D852, D839, D435).

## Commands

- The commands: init, create, update, start, done, cancel, reopen, list, show, ready, blocked, dep add, dep remove, dep tree, note add, note remove, stats, doctor, rebuild and remove, with setup, agent, help and version (D813, D823, D824, D803, D500, D341, D836). dep takes the task, then its blocker (D811, D812).
- `tick ready` and `tick blocked` are list with `--ready` and `--blocked`, taking its other filters (D60, D460).
- list filters by `--status`, `--priority`, `--parent`, `--type`, `--tag` and `--count`; commas in one `--tag` mean all, several `--tag` flags mean any (D459, D356, D357).
- create and update set type, tags and refs; update replaces them, and `--clear-type`, `--clear-tags` and `--clear-refs` remove them (D351, D352, D354).
- `tick remove` deletes for good, with its descendants, scrubbing the IDs from every blocked_by; it takes several IDs, all or nothing (D294, D300, D298, D309, D311). It asks first unless `--force`, whatever the terminal, and git history is the undo (D303, D308, D295).
- Every command rejects an unknown flag, naming it and pointing at help; global flags pass (D452, D453, D464). It refuses an argument it doesn't take as well; help takes a command and, for dep and note, one sub-command word (D845).
- `--` ends the flags, so free text may begin with a dash; `--flag=value` works too (D645, D646).
- Exit 0 on success, 2 for a usage error and 1 for any other error; errors go to stderr as plain text whatever the format, an error's fix on a line of its own (D840, D67, D841). An interrupt ends tick by the signal, which a shell reports as 130, after a write already under way finishes and prints; a tick started with the interrupt ignored keeps ignoring it (D850).
- tick init creates `.tick/`, an empty tasks.jsonl, `.tick/.gitignore` and Tick's section of CLAUDE.md; where `.tick/` exists it adds whichever of the last two is missing, and in a linked worktree it refuses, naming the main checkout (D83, D826, D829, D825, D828, D830).
- One format flag at most; a flag and its clear flag, or `--ready` and `--blocked`, refuse each other; a value flag given twice keeps the last, but `--tag` (D818).
- No bulk create (D69). Open: a bulk import later (Q24).

## Output

- The format follows the terminal: TOON when piped, pretty on a terminal; `--toon`, `--pretty` and `--json` override it, but for doctor, setup, agent, help and version, which print plain text (D57, D833, D836).
- Every data command's TOON output reads with a standard TOON reader, encoded by toon-go (D577, D160).
- A document puts a task's own fields at its top level and each list in a table with its count, even when empty; related tasks carry their title and status (D607, D141, D140).
- Free text survives a read-edit-write round trip byte for byte: the description is one TOON-quoted value, and every free-text field is trimmed before it's stored (D579, D612, D584).
- `tick show --field`, or `--fields`, prints one field bare and several as the document narrowed to them; a list item is reached by its position from 1 (D625, D629, D633).
- A status change prints one `changed` table of id, title, from, to and auto, each task at most once (D617, D618).
- A confirmation may stay prose, an answer to a query may not; a value TOON can't carry fails the command, naming it, and says the task was saved where one was (D590, D589, D857).
- Pretty output is plain aligned columns, with no TUI library, borders, colours or icons; tick remove's confirmation is the only interaction (D156, D161, D163, D169).
- JSON is standard JSON, for compatibility and debugging, and moves with TOON (D59, D596).
- Tests decode TOON and JSON with real readers and check values; pretty keeps golden strings (D651, D653, D655).

## Doctor

- `tick doctor` reports and never changes data; it runs every check, lists each problem, and exits 1 only for errors (D185, D188, D196, D197).
- Errors: a stale cache, a line tick can't load, duplicate IDs, a malformed ID, an orphaned parent or dependency, a task depending on itself, a cycle, a child blocked by its parent, a parent cycle, a task open or in progress under a cancelled ancestor, a status, priority or type outside its values, and creation sequences with no room left, for the tasks stored without one or for a new task (D171, D172, D173, D174, D175, D176, D177, D178, D179, D835, D849, D846, D844, D847, D854).
- Warnings: a done parent with open children, and duplicate creation sequences (D180, D688).
- A clean run means every command can open the store, as doctor reads each line the way tick loads it (D752, D748).
- A stale cache suggests `tick rebuild`, but never while lines fail to load or sequences have no room left; any other error needs a fix by hand (D186, D761, D187, D844).
- Plain text only: a tick or a cross a check, and a count of issues (D193, D194, D195).
- Cache repair is `tick rebuild`, separate from doctor (D189).

## Migration

- Tick has no import command: `tick migrate` went with the beads import, its only provider (D836, D837).

## Setup

- No config file: flags set behaviour, and the defaults, the ID prefix and priority 2 among them, are hard-coded (D132, D133, D134, D135). Config waits until users ask for it (D136).
- Installed once a machine, never a project (D198).
- Installed, in order of preference, by the install script, Homebrew, a GitHub release or go install (D200).
- The install script serves Linux: it detects the platform, installs the latest release to `/usr/local/bin` or else `~/.local/bin`, and has no fallbacks; on macOS it hands over to Homebrew (D209, D212, D213, D215).
- press builds, signs and publishes releases, with binaries for macOS and Linux on amd64 and arm64, and macOS installs with `brew install leeovery/tools/tick` (D805, D204). No Windows support and no Windows binaries (D221, D819).
- `tick setup` prints the guide Claude follows to set a project up; `tick agent` prints how Tick works, never when to use it, and outside a project points to `tick setup` (D823, D824, D831).
- CLAUDE.md's Tick section only points to `tick agent`, tied to reading or changing the list, and is the only Tick text a repo keeps (D825).
- No self-update: Tick updates the way it was installed (D222, D223). Ephemeral environments run the install script at session setup (D199). The install script installs the latest release, with no pin (D820).
