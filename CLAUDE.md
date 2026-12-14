# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project

Tick is a CLI task management tool written in Go. It stores tasks in JSONL (the source of truth, rewritten whole and atomically on each change) with a SQLite cache for fast queries. File locking (gofrs/flock) ensures safe concurrent access.

## Commands

```bash
# Every gate, in order, stopping at the first that fails: gofmt, vet,
# race tests, golangci-lint, build, go.mod tidiness, go fix -diff,
# govulncheck (needs the network). Work is done when it passes; mint runs it
# before tagging.
scripts/gates

# Build
go build -o tick ./cmd/tick/

# Test
go test ./...                          # all tests
go test ./internal/cli                 # single package
go test ./internal/cli -run TestInit   # single test
go test ./internal/storage -count=1    # no cache

# Lint
go vet ./...
gofmt -w ./internal ./cmd
golangci-lint run ./...   # config in .golangci.yml (the go-quality skill's, each linter with its reason)
```

## Architecture

```
cmd/tick/main.go          → entry point, injects Stdout/Stderr/Stdin/Getwd/IsTTY/Clock into cli.App
internal/cli/             → command handlers, flag parsing, formatters (Toon/Pretty/JSON)
internal/task/            → domain model (Task, Status, state machine functions, cascades, transition history)
internal/storage/         → JSONL persistence + SQLite cache and the queries over it, file locking via .tick/lock
internal/storage/storagetest/ → WriteStampedEmptyCache: a cache.db holding no tasks, stamped with a given hash and schema version, for a test judging a cache by its stamp; only tests import it
internal/jsonl/           → tasks.jsonl line reader with no line-length ceiling; read tasks.jsonl through it, never bufio.Scanner
internal/doctor/          → diagnostic checks (JSONL syntax, dependency cycles, cache staleness)
internal/testutil/        → shared test helpers (FindRepoRoot, ZeroFields, ReferenceLines, AssertDirHolds, Stamp); imported only by tests and the test-only builder tasktest
internal/task/tasktest/   → the task builder for every package's tests (New and its options); only tests import it
internal/guard/           → source-guard helpers: parse (Files) and type-check (Packages) the module, allowances (Allow); only tests import it
scripts/install.sh        → platform-aware installer (Homebrew on macOS, binary download on Linux)
scripts/gates             → runs every gate; mint's pre_tag hook
release                   → runs mint release (see Releasing with mint)
```

**Data flow:** `main` → `run`, which makes the one context (`signal.NotifyContext` on an interrupt) → `App.Run(ctx, args)` → parse flags → resolve format → build one `Input` → dispatch to `Run<Command>(ctx, in)` → one operation inside `Store.Mutate`, or one named query (`Store.List`, `Store.Detail`, `Store.Stats`) → JSONL + SQLite. Only `internal/storage` holds SQL: nothing outside it imports `database/sql` or the SQLite driver, tests included (depguard's `sql` rule), and doctor runs its checks under the shared lock (`storage.WithSharedLock`) and reads the cache's hash and schema version through `storage.ReadCacheStamp`

**Storage model:** `.tick/` directory in project root contains `tasks.jsonl` (source of truth), `cache.db` (SQLite, rebuilt from JSONL via SHA256 hash comparison + schema version check), a read rebuilding it only under the exclusive lock, and `lock` (flock). Schema version stored in metadata table; mismatch triggers delete+rebuild.

## Key Patterns

- **DI via struct fields:** App injects Stdout, Stderr, Stdin, Getwd, IsTTY and Clock. Store uses functional options (`StoreOption`).
- **Operations:** create, update, start/done/cancel/reopen, dep add/remove, note add/remove and remove are operations in `internal/task` (`Create`, `Update`, `Transition`, `AddDep`, `RemoveDep`, `AddNote`, `RemoveNote`, `PlanRemoval`/`Remove`): functions over the task slice taking a typed input — IDs as typed (`PartialID`, length-checked by `ParsePartialID` before the store is read), and the time — that resolve the IDs inside the write (`ResolveID`), run every guard before the first change, and return the new slice and what changed, leaving the slice they were given as it was (`cloneTasks`). A handler parses, calls one inside `Store.Mutate`, and renders; field checks (title, type, tags…) stay in the handler.
- **Handler signature:** `Run<Command>(ctx context.Context, in Input) error`, `Input` in `input.go` — `App.Run` builds it once: the directory (from `workingDir`, the one `Getwd` call; `setup` reads no project and gets none), `FormatConfig`, formatter, standard streams, `Clock`, and the arguments split at the end-of-flags marker (empty for every command that takes none). Plain-text commands (`doctor`, `setup`, `agent`) take it too, with only the verbose logger set in `FormatConfig`. A command that needs more takes a struct embedding `Input` (`ListInput`, `TransitionInput`, `RemoveInput`, `DoctorInput`). Fully-positional commands read `in.positional()`. Every timestamp a command stamps comes from `in.Now()` (`Clock` in UTC, truncated to the second); tests set `App.Clock` to `testClock` and pin `testStamp`.
- **Context and interrupts:** `ctx` is first wherever it goes, never kept in a struct (`Input` included): handlers, every `Store` method but `Close` (they use database/sql's `Context` calls and wait for the lock under it), `doctor.Check.Run` and `storage.ReadCacheStamp`. Nothing below `run` makes one; tests pass `t.Context()`. forbidigo holds it (`context.Background`/`TODO` outside `cmd/tick/main.go`), as it holds that only `main` reads the clock (`time.Now`, `Since`, `Until`). `Store.Mutate` checks `ctx` before the write and never during it, so an interrupt either writes nothing or lets the atomic write finish; a cache call an interrupt fails is never taken for a corrupt cache (`recoverCache`). The remove prompt reads stdin through `readAnswer`, which gives up when `ctx` ends. A second interrupt ends the process at once. `run` in `cmd/tick` watches the interrupt (`watchInterrupt`) unless the process started ignoring it, as a non-interactive shell's background job does, and once `App.Run` returns from a run an interrupt came during, whatever its code, ends the process by SIGINT itself (`dieByInterrupt`), so the shell sees a death by the signal: bash carries a script on past a command that merely exits. A write the interrupt let finish has printed its result by then; `App.Run` still returns 0 for it.
- **Formatter interface:** `Formatter` with methods FormatTaskList, FormatTaskDetail, FormatCascadeTransition, FormatDepChange, FormatDepTree, FormatStats, FormatMessage, FormatRemoval. Three implementations: ToonFormatter, PrettyFormatter, JSONFormatter. Document-producing methods return `(string, error)`; handlers write through `printDocument()` in `helpers.go`, which prints nothing on error. TOON output is library-encoded end to end (no hand-built sections) — a value the encoder refuses (C0 control char other than tab/newline/CR) fails the command with a diagnostic naming the field or section and the task, rather than emitting a document without it.
- **Status change output:** every command that moves statuses renders one `changed{id,title,from,to,auto}` table in toon/JSON (`StatusChanges.Rows()` merges cascade blocks so a task appears at most once). `start`/`done`/`cancel`/`reopen` return only the table; `create`/`update` pass a non-nil `*StatusChanges` to `outputMutationResult` so the detail document always carries a `changed` section (count-zero when nothing moved); `note add`/`remove` pass nil and carry none. Pretty keeps its transition line and cascade tree.
- **Field selection:** `show --field/--fields` is resolved by the `showFields` registry in `show_fields.go` (names are the detail document's own keys; list sections accept a `.N` position). One resolved value prints bare and ignores the format flags; anything else is the detail document narrowed via `TaskDetail.Fields`, in normal section order. `--quiet` with a selection is refused.
- **Format auto-detection:** TTY → pretty, non-TTY → toon. Override with `--toon`, `--pretty`, `--json`.
- **Error wrapping:** `fmt.Errorf("context: %w", err)` throughout.
- **Errors and exit codes:** every path returns its error to `App.exitCode` in `errors.go`, the one renderer: it prints `Error: <message>`, then the error's fix (`withFix`) on a line of its own, and exits 2 for a `usageError` (an unknown command or flag, a missing, extra or malformed argument, a bad flag value; mark one with `usage()`, or `missingArgument()` for a missing one), 1 for anything else, and 130, printing nothing, for any error once the run's `ctx` has ended: the interrupt cut it short. A fix names a command, which only the cli knows, so another package's error carries none: `classify` gives it its kind and fix first (task's `ErrIDTooShort` becomes a usage error with its fix; `ErrRemovalChanged` and `*task.CancelledTaskError` get theirs), and the cli's own errors get theirs where they're made. A new refusal in `task` is a sentinel or error type there and a case in `classify`. Every command refuses an argument past the last it takes, before or after the end-of-flags marker, as `unexpected argument "x" for "done"` with its help as the fix: `argumentLimits` in `flags.go` holds each command's most (none for `setup`, `init`, `agent`, `list`, `ready`, `blocked`, `stats`, `doctor`, `rebuild` and `version`; `note add` and `remove` take any number; `help` takes a command, and a sub-command of `dep` or `note`), and `validateCommandLine` counts the positionals `scanFlags` finds. A fix, such as `Usage: …` or `Run tick help … for usage.`, never goes in the message; messages are lower case with no closing punctuation. A failure the command's output already reported wraps `errReported` and prints nothing more.
- **Task IDs:** `tick-` prefix + 6 hex chars (3 random bytes), held as `task.ID`. Lower-cased where they enter: `task.ParseID` as tasks.jsonl loads, `task.ParsePartialID` for typed input (refusing fewer than 3 hex characters, before the store is read), which `task.ResolveID` resolves, a unique prefix to the full ID, inside the operation or inside the store's one read (`Store.Detail`, and `Store.List` for its parent). Inside, IDs compare with `==`.
- **Task fields:** Title, Status, Priority, Description, Parent, Dependencies (blocked-by/blocks), Type (bug/feature/task/chore), Tags (kebab-case labels), Refs (external links), Notes (timestamped annotations), Transitions (history of status changes).
- **Status transitions:** start (open → in_progress), done and cancel (open or in_progress → done or cancelled), reopen (done or cancelled → open). The rules are package functions in `internal/task` (`state_machine.go`, `apply_cascades.go`, `cascades.go`), with no struct; each function that stamps time takes it as `now`, so the package never reads the clock. Only `ApplyUserTransition` and `ApplySystemTransition` change a status: the bare `changeStatus` is unexported. The transition commands reach them through the `Transition` operation.
- **Cascade rules:** Status changes auto-propagate through parent/child hierarchies. Two public entry points, both functions taking the tasks, the target, the action and `now`: `ApplyUserTransition` (auto=false on primary target) and `ApplySystemTransition` (auto=true on primary target); both delegate to unexported `applyWithCascades`. `Cascades` computes a change's cascades without applying them; `ValidateAddChild` and `ValidateAddDep` guard Rules 7 and 8 and the dependency graph. Rule 2: start cascades up (open ancestors → in_progress). Rule 3: completion cascades up (all children terminal → parent auto-completes). Rule 4: done/cancel cascades down (non-terminal descendants follow). Rule 5: reopen cascades up (done ancestors → open). Rule 6: adding child to done parent reopens it. Rule 7: cannot add child to cancelled parent. Rule 8: cannot depend on cancelled task. Rule 9: cannot reopen under a cancelled ancestor at any depth, a reopen whose Rule 5 cascade or Rule 6 reopen would reach one included; the refusal names the nearest. The refusals of Rules 7, 8 and 9 are a `*CancelledTaskError` naming the cancelled task, to which `classify` gives the fix `Reopen <id> first.`.
- **Transition history:** `TransitionRecord` tracks from/to/at/auto on each task. Stored in JSONL and `task_transitions` SQLite table. Auto flag distinguishes user-initiated (auto=false via `ApplyUserTransition`) from system-initiated transitions (auto=true via `ApplySystemTransition`); cascade transitions are always auto=true.
- **Ready/blocked queries:** `internal/storage/ready.go` defines the `readyNo*()` SQL conditions composed into `readyConditions()` and `blockedConditions()` (De Morgan inverse). Ancestor blocking uses a recursive CTE walking the parent chain.
- **List queries:** `list`, `ready` and `blocked` parse their flags into a `storage.ListFilter` (its `ListView` is all, ready or blocked; `Store.List` refuses a `Count` below 1) and ask `Store.List`, which returns the read model `task.Summary` (the fields a list shows) that `FormatTaskList` renders. The SQL, the descendant CTE and the tag composition live in `internal/storage/list.go`.
- **Detail and stats queries:** `show`, and the mutations that render a task's detail, ask `Store.Detail`, which returns the read model `task.Detail`: the whole task (its tags and refs sorted), its parent's title, and its blockers and children as `task.Summary` rows; `TaskDetail` in `internal/cli` embeds it and adds the CLI's `Fields` and `Changes`. `stats` asks `Store.Stats`, which returns `storage.Stats`, an aggregate over the store rather than a projection of a task. The SQL lives in `internal/storage/detail.go` and `stats.go`.
- **Tag filtering:** AND (comma-separated in one `--tag`) / OR (multiple `--tag` flags) composition via SQL subqueries; a tag repeated in one group counts once.
- **Cache schema versioning:** `schemaVersion` constant in `cache.go` (currently v4); `ensureFresh()` checks version before freshness hash — mismatch triggers delete+recreate+rebuild.
- **Flag validation:** `ValidateFlags()` in `flags.go` rejects unknown flags, and a value-taking flag that ends the line without its value, before store access. Central `commandFlags` registry maps each command to its valid flags. `ready`/`blocked` flag sets derived from `list` via `copyFlagsExcept()` to prevent drift. Drift-detection tests keep `commandFlags`, and the commands `argumentLimits` refuses any argument, in sync with the help registry.
- **Flag value spellings:** a value-taking flag accepts `--flag value` and `--flag=value`. `cutFlagValue()` in `flags.go` cuts a flag-shaped argument at its first `=`; `flagScanner` walks a command's flag arguments against its `commandFlags` entry, resolves a value-taking flag's value from either spelling into `value`, and ends the walk with `err` set when that value is missing: it is the one owner of `requires a value`, for `scanFlags` and every parser. Each parser that holds value cases switches on the cut name and records the whole argument for positionals, so text carrying `=` or spelling a flag survives intact. Global flags stay exact-match in `applyGlobalFlag`.
- **Tests:** stdlib `testing` only (no testify), `t.Run()` subtests, `t.TempDir()` for isolation, `t.Helper()` on helpers. A CLI test builds its App with `newTestApp(t, opts...)` in `test_app_test.go` (`testClock`, buffered stdout and stderr, an empty stdin, a temp working directory, output off a terminal so documents are TOON), setting only what it cares about through `inDir`, `withGetwd`, `onTTY`, `withStdin`, `withStdout` and `withStderr`, and runs a command line through its `run`, or `runTick(t, dir, args...)` for stdout, stderr and the exit code, or `runTickOK` for stdout when it must exit 0; never a hand-built `&App{}`. A test's tasks come from `tasktest.New(id, opts...)` (open, priority 2, created at `tasktest.Built`, a day before `testutil.Stamp`; last updated when created unless `UpdatedAt` says otherwise, in whatever order the options come; a done or cancelled one closed as last updated), stating only what the test is about with options named for the state they produce (`Done()`, `ChildOf(p)`, `BlockedBy(ids...)`, `Titled(s)`…). It panics on a task no store could hold: closed while neither done nor cancelled, updated before created, or closed, transitioned or noted outside created to updated. `package task`'s own tests use `newTask`, its in-package twin, since they can't import tasktest; `twin_test.go` holds the two to one result. A `task.Task` literal stays only where its stored shape or zero value is what the test checks. A test that needs the cache in a given state, or checks what the cache holds, belongs in `internal/storage`'s own tests, where the schema lives (the cache's columns, such as `tasks.seq`, are read there and nowhere else); a test elsewhere sees the cache only through a command's output, a `Store` method, `storage.ReadCacheStamp`, or a stamped empty cache from `storagetest.WriteStampedEmptyCache`. Toon/JSON assertions decode the output and check values (`decodeToonDoc`, `toonRows`, `assertToonFields` in `toon_decode_test.go`); pretty keeps golden-string assertions.
- **Source guards:** rules no linter can say are tests that read the module's source, each beside the rule's owner, through `internal/guard` (`Files` parses, `Packages` type-checks from `go list`, `Allow` keeps an allowance that fails when an entry goes stale), with a second test proving it fails over a fixture module and refuses to pass over nothing: no `bufio.Scanner` anywhere (`internal/jsonl/guard_test.go`); a task's `Status` assigned, address-taken or keyed in a literal only by the state machine's `changeStatus`, creation, loading from tasks.jsonl or a cache row, and tasktest's `withStatus`, the test builder's one status setter (`internal/task/guard_test.go`); every `Run<Command>` handler taking a `context.Context`, then `Input` or a struct embedding it, and returning `error`, and no fix (a line break, `Usage:`, `tick help`) inside an `errors.New` or `fmt.Errorf` message (`internal/cli/guard_test.go`); and every table a test ranges over (named `tests`, or `cases` beside another, or a slice-of-struct literal) running each row under `t.Run` or a runner of its package (`internal/guard/rows_test.go`).
- **Conformance inventory:** `conformance_test.go` lists every document the CLI produces (`conformanceDocs`) and decodes each with a real TOON reader and a strict single-value JSON decoder. `TestConformanceInventoryCoversEveryCommand` requires every key of `commandFlags` to be claimed exactly once by the must-parse, prose or out-of-scope set under both drivers — a new command needs an inventory entry or a declared exemption.
- **README samples are tested:** `readme_samples_test.go` renders each `$ tick …` fence in README.md against a seeded project and compares byte-for-byte (`readmeSampleGroups`). Every prompted fence must be claimed by a `readmeSample` or listed in `readmeSampleExemptions`; the `show` section must document every flag `tick help show` lists; the Global Flags block must list `--`. Changing formatter output or a README sample means updating both.

## Task Management (Dogfooding)

When using Tick for task management in this project, always use the Homebrew-installed `tick` CLI — never `go build` or `./tick`. We're dogfooding our own tool, but the local source may be mid-edit and unbuildable.

## Release & Distribution

- tick ships through press; its config is `.press.toml`, and an agent runs `press agent` before changing its release.
- Version injected at build time via ldflags (`-X github.com/leeovery/tick/internal/cli.Version=<version>`); defaults to `"dev"`
- Static binaries (CGO_ENABLED=0) for darwin/linux × amd64/arm64
- Archives named `tick_{version}_{os}_{arch}.tar.gz`
- macOS install: `brew install leeovery/tools/tick` (formula lives in separate `homebrew-tools` repo)
- Linux install: `scripts/install.sh` downloads from GitHub releases

## Releasing with mint

This repo releases with mint: `./release` runs `mint release` with the
flags you pass. Run `mint agent release` before releasing or suggesting a
release, and `mint agent` for mint's other guides.

The person releases this repo. When changes worth releasing have landed, say so and hand over
the release command. Release only when the person asks you to.

## The design record

The design record is kept with Ledger, in `.ledger/`: the decisions, questions and findings Tick is shaped by, a session file for each day of talk, and the current picture of the product. It moved there from Agentic Workflows on 13 Dec 2026, replayed from Workflows' event stream.

- `ledger agent` prints how to keep it; the session-start hook prints the same at each start and after each compaction.
- Only `ledger add` writes the record. Never edit `.ledger/record.jsonl`.

### Where things are

- **`.ledger/product.md`**: Tick as it stands, by area. Each point names the decisions behind it, and an open point names its question. Rewritten in place whenever a decision changes what it says.
- **`.ledger/glossary.md`**: Tick's own words, one meaning each.
- **`.ledger/now.md`**: Tick's phase, then one line per thread under way, deleted when done.
- **`.ledger/roadmap.md`**: Next, decided work queued; Later, what's possible, such as the ideas from Workflows' inbox.
- **`.ledger/specs/`**: a spec for a piece of work too big to build from its decisions alone, citing them. Once built it moves to `specs/built/`, frozen. Each Workflows unit's spec is there already.
- **`.ledger/record.jsonl`**: the record. Each entry from Workflows keeps its old id in `origin.was`.
- **`.ledger/sessions/<date>.md`**: one file per day Tick's design is talked about.
- **`.ledger/history/`**: Workflows' discussion and investigation logs, discovery sessions and inbox, frozen. `history/README.md` says what's where. The record, not history, is what holds.
- **The git hooks** are Ledger's own, in `.git/hooks`, written by `ledger init` once per clone.

### The areas

**what-tick-is**, **tasks** (the fields, IDs and ordering), **storage** (the store, the cache and locking), **dependencies** (hierarchy, blocking, ready and the dep tree), **status** (transitions and cascades), **commands**, **output** (TOON, pretty and JSON), **doctor**, **migration** and **setup** (installing and configuring). A new area forms when the talk keeps returning to ground no area covers. Moving entries is one `retag` entry, never an edit.

### What to read when

- **At the start of a day, or after a compaction:** what `ledger agent` prints, then what it says to read first.
- **Before deciding anything about Tick's design:** the area's section of `product.md`, and `ledger area <name>`. Read the decision itself (`ledger show <id>`) before relying on it.
- **When the reasons matter:** the decision's `why`, then its `said` and `cites` in `history/` or `specs/built/`.
- **Looking for something:** this file, then `product.md`, then `ledger search`, `show` or `area`, then a search of `.ledger/`.

### Recording

`ledger agent` holds the practice. Beyond it, for Tick:

- **The decisions from Workflows** keep who it said made them. Most were carried from the discussions before Workflows' record, their maker unknown (`origin.given` says `carried`), and Lee agreed them on 13 Dec 2026 as describing what's built. None was checked line by line against the code: where one disagrees with the code, the code wins, and a new decision replaces it when the ground comes up, as seven replaced eleven on the move.

## Tasks in Tick

This repo keeps a task list with Tick, in `.tick/`. Before reading or changing it, run `tick agent`.
