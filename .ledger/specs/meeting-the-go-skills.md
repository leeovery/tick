# Making Tick meet the Go skills

Tick against Lee's Go skills in `.claude/skills/go-*`: actions, architecture, concurrency, errors, interfaces, quality, testing and types. Four read-only audits on 13 Dec 2026, one per pair of skills, found Tick sound on the basics and short of the skills in the places below. Lee asked for all of it (sessions/2026-12-13.md#making-tick-meet-the-go-skills). This spec is the build's list: each phase's slices are cut from it in Tick.

Every slice follows the skills; where a skill and this spec differ, this spec says why. Behaviour changes only where a section says so: elsewhere the change is refactoring, held by the end-to-end CLI tests, the README sample tests and the conformance inventory.

## 1. Safety net and wrong output

Behaviour changes, on purpose. Each is driven with the built binary as well as tested.

### 1.1 Drop tick migrate
`tick migrate` and `internal/migrate/` (with `beads`) go (D836, D837). Remove the command, its handler, flags, help entry, agent-guide lines, README section and conformance entry, and the tests of all of them. Nothing else imports `internal/migrate`.

### 1.2 Pin the stored format
- One test sets every field of a task, including type, tags, refs, notes, transitions and seq, and pins the JSONL line byte for byte.
- A round trip compares whole structs, so a field added to `Task` that the mapper forgets fails a test.
- `testdata/` keeps a sample of the oldest line shape still on disk (no seq, no transitions), and a test decodes it.

### 1.3 Fuzz the parsers of outside bytes
Fuzz targets, seeded from the existing fixtures, for `storage.DecodeTaskLine` and `ParseJSONL` (property: parse, write, parse again gives the same tasks), `jsonl.Lines`, and doctor's `ScanJSONLines`. tasks.jsonl is hand-editable and merged by git, so it counts as outside bytes.

### 1.4 Errors that name the wrong cause
- A lock that times out keeps D54's message; any other lock failure is wrapped with its cause (`internal/storage/store.go`, both lock paths). Today a permissions error reads "another process may be using tick".
- Doctor's line-consuming checks say "tasks.jsonl not found" only for `fs.ErrNotExist`; any other read failure shows its error (`internal/doctor/helpers.go`). Today a permissions error reads "not found" in ten checks, with the advice to run tick init.
- Doctor's cache check also compares the cache's schema version, as `ensureFresh` does, so an old-schema cache reads stale (`internal/doctor/cache_staleness.go`).

### 1.5 Output that escapes
- `printDocument` returns the write error, so a failed write to stdout exits 1 rather than 0 with the output cut short.
- Storage's four `log.Printf` warnings go through a sink the store is given, which the app points at its own stderr: no timestamp prefix, and tests can capture them.

### 1.6 remove deletes what was confirmed
`tick remove` shows the tasks it will delete, asks, then recomputes them inside the write. The confirmed set travels into the write; if the recomputed set differs, the command refuses and asks for a re-run. With `--force` nothing was shown, and the write deletes what it finds.

### 1.7 A status outside the four
Loading stays tolerant; a new doctor error check names each task whose status is none of open, in_progress, done or cancelled, with its line, and says to correct it (D835).

## 2. One owner per rule

Refactoring, apart from the error wording in 2.4.

### 2.1 Typed values with one owner each
- `task.Status` gains `ParseStatus`, `Statuses()` and `IsTerminal()`; the five hand copies of the set and the three inline terminal tests use them (cli list and stats, doctor, cascades, the finished set).
- `task.Action` (start, done, cancel, reopen) replaces the action strings through the state machine, cascades and handlers, parsed once at the edge.
- `task.Type` with constants and `ParseType`; `task.Priority` with exported minimum, maximum and default and a `Valid` method, replacing the four copies of 0–4 and the three of the default.
- Switches over these are exhaustive, with no default standing in for a case.

### 2.2 One finder
One way to find a task by ID in a slice replaces the hand-written loops, with one equality rule. The clock moved to phase 3, where the handlers' input struct carries it.

### 2.3 One error renderer, exit codes and fix lines
- Every path returns its error to `exitCode`, which alone prints `Error:` and picks the code. Doctor's own "not a tick project" wording goes.
- A usage error (an unknown command or flag, a missing or malformed argument) exits 2; any other error exits 1 (D840). An unknown command given a flag reports the unknown command, not an unknown flag pointing at help that doesn't exist.
- An error carries its fix apart from its message, through a small behaviour interface the renderer asks; the renderer prints the fix on a line of its own (D841). The "Usage: …" and "Run 'tick help' …" text inside messages moves there. Errors stay plain text whatever the format (D67).
- With fixes out of the messages, error strings follow Go's style (lower case, no closing punctuation), so phase 5 can turn ST1005 back on.

### 2.4 Error wording
One voice for the whole program, without "failed to" and without a cause restated at every layer: the storage chain "failed to ensure cache freshness: failed to rebuild cache: failed to …" becomes one line. A helper returns bare and its caller wraps once; paths the os error already names aren't repeated. The status and priority errors get one wording each.

### 2.5 Doctor's inputs as arguments
- The scan and the file opener stop riding in `context.WithValue`: the scan is passed to each check, and the opener is a field the tests set. Nothing in doctor needs a context then.
- Every check reads a line's fields the way loading does, through the decoded task, never `Parsed["…"]` by exact key (found in phase 1: the ID, relationship and repeated-value checks).
- Names the linters flag: `IdFormatCheck`, `DuplicateIdCheck`.

### 2.6 Tidying
- The `init()` in `flags.go` becomes an initialiser.
- Dead code goes: `task.Transition` and its duplicate tests, `task.NewTask`, `ValidateDependency` and `ValidateDependencies`, exports used only by tests.
- `StubFormatter` moves into the test files.
- The dead `json` tags on `Task` go; the wire structs carry them.
- `ListFilter`'s priority becomes a `*int`.
- Comments that narrate go; comments say why.
- `errors.As` and `os.IsNotExist` give way to `errors.AsType` and `errors.Is`.
- Pretty's dates get a display function of their own, not the storage format.
- Cycle errors print IDs lower-cased, as D98 says.
- A stored `seq` at the largest int makes the next sequence overflow; loading refuses it, naming the task, rather than handing out a negative. The guard sits where sequences are handed out, so create and backfill never write a seq loading would refuse, and doctor reports such a store (D844 (Claude's call)).

## 3. The operations, out of the command code

Refactoring.

- create, update, dep add, dep remove, note add, note remove and remove become operations in `internal/task`: pure functions over the task slice taking typed input and the time, returning the new slice and what changed. Handlers parse, call one operation inside `Store.Mutate`, and render. The blocks create and update share today (parent lookup, the not-found checks) exist once.
- ID resolution moves out of the handlers into the operation's input or a store method used inside the write.
- `task.ID` is a named type, lower-cased at the edges (typed input and loading), so the `NormalizeID` calls inside the domain go; an ID's shape is checked by doctor and by resolution, not at load (D97, D98, D848 (Claude's call)).
- One clock: `App` gains a `Clock func() time.Time`, set in main and carried by the input struct, whose `Now()` truncates it to what stamps time, the state machine's functions included; the eight copies of `time.Now().UTC().Truncate(time.Second)` go, and timestamp tests pin exact values.
- Handlers take one input struct in place of the positional `Run<Command>(dir, fc, fmtr, flagArgs, literals, stdout)` (D838); CLAUDE.md's handler-signature line changes with it.
- The state machine becomes package functions in `internal/task`, with no `StateMachine` struct (D839). D435 and D438, which describe its API, are replaced or kept once the new API exists, with Lee's word.

## 4. The queries, behind storage

Refactoring. list, show and stats ask named store methods (a filtered list, a task's detail, the stats) that return view types, so `internal/cli` no longer imports `database/sql` or knows the cache schema. The ready and blocked conditions move with them.

## 5. Gates

- `.golangci.yml` starts from the go-quality skill's config, one linter at a time, each landing with its findings fixed: errcheck with explicit `_ =` discards, exhaustive, gochecknoinits, the naming checks, thelper (renaming row builders to the skill's keys), revive, errorlint, forbidigo, depguard. The caps that hide findings come off.
- Guards for the rules CLAUDE.md states: no `bufio.Scanner` over tasks.jsonl, no testify, `database/sql` only in storage, `os.Exit`, `log` and the process streams only in `cmd/`.
- `scripts/gates` runs the go-quality skill's gates, race tests and `govulncheck` included, and mint's `pre_tag` runs it, as kit's does. No CI, as `.modernize` records.

## 6. The tests' own hygiene

- A task builder with options named for the state they produce, and one runner in place of the near-identical `run*` helpers; tests move to them.
- Tables whose rows carry check functions become plain tables; the `wantErr` table splits; every table row runs under `t.Run`.
- Error assertions pin the whole message where it is the program's output, and match identity with `errors.Is` elsewhere. The dead assertion in `scripts/install_test.go` asserts.
- Failure messages name the call and its input, got before want.
- `t.Helper()` where it's missing.
