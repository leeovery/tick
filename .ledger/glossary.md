# Glossary

Tick's own words, one meaning each.

- **Task:** the one thing Tick tracks; a subtask is a task with a parent (D25 (Claude's call)).
- **The store:** `.tick/tasks.jsonl`, one task a line, committed to git and the source of truth (D38 (Claude's call), D33 (Claude's call)).
- **The cache:** `.tick/cache.db`, a SQLite copy of the store for queries, ignored by git and rebuilt whenever it falls behind (D38 (Claude's call), D46 (Claude's call)).
- **Freshness:** whether the cache matches the store, judged by the SHA256 of tasks.jsonl it records (D40 (Claude's call)).
- **Parent and child:** the hierarchy, set by a task's `parent` field; it groups tasks and never blocks them (D99 (Claude's call), D100 (Claude's call)).
- **Container:** a task with children, whose status follows theirs (D400).
- **Leaf:** a task with no open or in-progress children; only a leaf can be ready (D104 (Claude's call)).
- **Blocker:** a task named in another's `blocked_by`, holding it back until done or cancelled (D23 (Claude's call), D103 (Claude's call)).
- **Live task:** one open or in progress (D539).
- **Ready:** a live leaf with no unfinished blocker and no ancestor held by one; what `tick ready` lists (D538 (Claude's call)).
- **Blocked:** a live task that isn't ready; what `tick blocked` lists (D539).
- **Closed:** done or cancelled, the two finished statuses (D20 (Claude's call), D71 (Claude's call)).
- **Backlog:** priority 4, never a status (D73 (Claude's call)).
- **Transition:** a change of status, kept in the task's history with from, to, at and auto (D413 (Claude's call)).
- **Cascade:** the transitions one command causes beyond the task it names, up or down the hierarchy (D402 (Claude's call), D435 (Claude's call)).
- **auto:** true on a transition Tick made itself, false on one a command asked for (D474 (Claude's call)).
- **Partial ID:** a unique prefix of an ID's hex part, three characters or more, standing for the task (D333 (Claude's call), D383 (Claude's call)).
- **Creation sequence:** `seq`, a task's number in creation order, which orders tasks created in the same second (D664).
- **Plan root:** a top-level task a plan's tasks sit under, so `--parent` scopes queries to the plan (D287 (Claude's call)).
- **TOON:** Token-Oriented Object Notation, the default output for agents, read by a standard TOON reader (D138 (Claude's call), D577).
- **Pretty:** the human-readable output a terminal gets: plain aligned columns (D156 (Claude's call)).
- **Field selection:** `tick show --field`, printing one field bare or several as a narrowed document (D629).
- **The changed table:** the one table a status change prints, a row for each task that moved (D617 (Claude's call)).
- **End-of-flags marker:** `--`, after which nothing is read as a flag (D645 (Claude's call)).
- **Provider:** what `tick migrate` imports from, such as beads, mapping its tasks to Tick's contract (D235 (Claude's call)).
