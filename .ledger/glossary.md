# Glossary

Tick's own words, one meaning each.

- **Task:** the one thing Tick tracks; a subtask is a task with a parent (D808).
- **The store:** `.tick/tasks.jsonl`, one task a line, committed to git and the source of truth (D38, D33).
- **The cache:** `.tick/cache.db`, a SQLite copy of the store for queries, ignored by git and rebuilt whenever it falls behind (D38, D46).
- **Freshness:** whether the cache matches the store, judged by the SHA256 of tasks.jsonl it records (D40).
- **Parent and child:** the hierarchy, set by a task's `parent` field; it groups tasks and never blocks them (D99, D100).
- **Container:** a task with children, whose status follows theirs (D400).
- **Leaf:** a task with no open or in-progress children; only a leaf can be ready (D104).
- **Blocker:** a task named in another's `blocked_by`, holding it back until done or cancelled (D23, D103).
- **Live task:** one open or in progress (D539).
- **Ready:** a live leaf with no unfinished blocker and no ancestor held by one; what `tick ready` lists (D538).
- **Blocked:** a live task that isn't ready; what `tick blocked` lists (D539).
- **Closed:** done or cancelled, the two finished statuses (D20, D71).
- **Backlog:** priority 4, never a status (D73).
- **Transition:** a change of status, kept in the task's history with from, to, at and auto (D413).
- **Cascade:** the transitions one command causes beyond the task it names, up or down the hierarchy (D402, D435).
- **auto:** true on a transition Tick made itself, false on one a command asked for (D474).
- **Partial ID:** a unique prefix of an ID's hex part, three characters or more, standing for the task (D333, D383).
- **Creation sequence:** `seq`, a task's number in creation order, which orders tasks created in the same second (D664).
- **Plan root:** a top-level task a plan's tasks sit under, so `--parent` scopes queries to the plan (D287).
- **TOON:** Token-Oriented Object Notation, the default output for agents, read by a standard TOON reader (D138, D577).
- **Pretty:** the human-readable output a terminal gets: plain aligned columns (D156).
- **Field selection:** `tick show --field`, printing one field bare or several as a narrowed document (D629).
- **The changed table:** the one table a status change prints, a row for each task that moved (D617).
- **End-of-flags marker:** `--`, after which nothing is read as a flag (D645).
- **Provider:** what `tick migrate` imports from, such as beads, mapping its tasks to Tick's contract (D235).
