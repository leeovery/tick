package storage

import (
	"database/sql"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

// v2SchemaSQL is the cache's tables at schema version 2: tasks without seq,
// dependencies without ordinal.
const v2SchemaSQL = `
CREATE TABLE tasks (
  id TEXT PRIMARY KEY,
  title TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'open',
  priority INTEGER NOT NULL DEFAULT 2,
  description TEXT,
  type TEXT,
  parent TEXT,
  created TEXT NOT NULL,
  updated TEXT NOT NULL,
  closed TEXT
);
CREATE TABLE dependencies (task_id TEXT NOT NULL, blocked_by TEXT NOT NULL, PRIMARY KEY (task_id, blocked_by));
CREATE TABLE task_tags (task_id TEXT NOT NULL, tag TEXT NOT NULL, PRIMARY KEY (task_id, tag));
CREATE TABLE task_refs (task_id TEXT NOT NULL, ref TEXT NOT NULL, PRIMARY KEY (task_id, ref));
CREATE TABLE task_notes (task_id TEXT NOT NULL, text TEXT NOT NULL, created TEXT NOT NULL);
CREATE TABLE task_transitions (task_id TEXT NOT NULL, from_status TEXT NOT NULL, to_status TEXT NOT NULL, at TEXT NOT NULL, auto INTEGER NOT NULL DEFAULT 0);
CREATE TABLE metadata (key TEXT PRIMARY KEY, value TEXT);
`

// setupV2Cache writes tasks to a project's tasks.jsonl and beside it a
// cache.db shaped as schema version 2, holding the tasks and a hash matching
// the file, so only the version is stale. It returns the .tick directory.
func setupV2Cache(t *testing.T, tasks []task.Task) string {
	t.Helper()
	tickDir := setupTickDirWithTasks(t, tasks)
	raw, err := os.ReadFile(filepath.Join(tickDir, "tasks.jsonl"))
	if err != nil {
		t.Fatalf("read tasks.jsonl: %v", err)
	}
	db, err := sql.Open("sqlite", filepath.Join(tickDir, "cache.db"))
	if err != nil {
		t.Fatalf("open cache.db: %v", err)
	}
	defer func() { _ = db.Close() }()

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(t.Context(), query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	exec(v2SchemaSQL)
	for _, tk := range tasks {
		exec(`INSERT INTO tasks (id, title, status, priority, parent, created, updated) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			tk.ID, tk.Title, tk.Status, tk.Priority, tk.Parent, task.FormatTimestamp(tk.Created), task.FormatTimestamp(tk.Updated))
		for _, blocker := range tk.BlockedBy {
			exec(`INSERT INTO dependencies (task_id, blocked_by) VALUES (?, ?)`, tk.ID, blocker)
		}
	}
	exec(`INSERT INTO metadata (key, value) VALUES ('jsonl_hash', ?), ('schema_version', '2')`, computeHash(raw))
	return tickDir
}

// cachedRows reads every row query finds in the project's cache.db as a
// task ID and a value, in the order the query gives them.
func cachedRows[V any](t *testing.T, tickDir, query string) map[task.ID][]V {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(tickDir, "cache.db"))
	if err != nil {
		t.Fatalf("open cache.db: %v", err)
	}
	defer func() { _ = db.Close() }()
	rows, err := db.QueryContext(t.Context(), query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer func() { _ = rows.Close() }()
	got := map[task.ID][]V{}
	for rows.Next() {
		var id task.ID
		var value V
		if err := rows.Scan(&id, &value); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		got[id] = append(got[id], value)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return got
}

// assertCurrentSchema fails the test unless the project's cache.db records
// the current schema version.
func assertCurrentSchema(t *testing.T, tickDir string) {
	t.Helper()
	stamp, err := ReadCacheStamp(t.Context(), filepath.Join(tickDir, "cache.db"))
	if err != nil {
		t.Fatalf("ReadCacheStamp error = %v", err)
	}
	if stamp.SchemaVersion != CurrentSchemaVersion() {
		t.Errorf("ReadCacheStamp schema version = %d, want %d", stamp.SchemaVersion, CurrentSchemaVersion())
	}
}

func TestStoreUpgradesAVersion2CacheWithSequences(t *testing.T) {
	// IDs descend through sequence order, so ID order would reverse it.
	tasks := []task.Task{
		tasktest.New("tick-f0000f", tasktest.Sequenced(1)),
		tasktest.New("tick-e00005", tasktest.Sequenced(2)),
		tasktest.New("tick-d00004", tasktest.Sequenced(3)),
	}
	tickDir := setupV2Cache(t, tasks)
	store, err := NewStore(tickDir)
	if err != nil {
		t.Fatalf("NewStore error = %v", err)
	}
	defer store.Close()

	listed, err := store.List(t.Context(), ListFilter{View: ListViewAll})
	if err != nil {
		t.Fatalf("List over a version 2 cache error = %v", err)
	}

	var gotOrder []task.ID
	for _, s := range listed {
		gotOrder = append(gotOrder, s.ID)
	}
	if want := []task.ID{"tick-f0000f", "tick-e00005", "tick-d00004"}; !slices.Equal(gotOrder, want) {
		t.Errorf("List over a version 2 cache = %v, want %v", gotOrder, want)
	}
	assertCurrentSchema(t, tickDir)
	gotSeqs := cachedRows[int](t, tickDir, `SELECT id, seq FROM tasks`)
	wantSeqs := map[task.ID][]int{"tick-f0000f": {1}, "tick-e00005": {2}, "tick-d00004": {3}}
	if !maps.EqualFunc(gotSeqs, wantSeqs, slices.Equal[[]int]) {
		t.Errorf("cached seqs after the upgrade = %v, want %v", gotSeqs, wantSeqs)
	}
}

func TestStoreUpgradesAVersion2CacheWithDependencyOrdinals(t *testing.T) {
	// Each task names its blockers in neither creation nor ID order.
	declared := []task.ID{"tick-ccc333", "tick-aaa111", "tick-bbb222"}
	unrelated := []task.ID{"tick-000b02", "tick-000a01"}
	tasks := []task.Task{
		tasktest.New("tick-aaa111", tasktest.Sequenced(1)),
		tasktest.New("tick-bbb222", tasktest.Sequenced(2)),
		tasktest.New("tick-ccc333", tasktest.Sequenced(3)),
		tasktest.New("tick-000a01", tasktest.Sequenced(4)),
		tasktest.New("tick-000b02", tasktest.Sequenced(5)),
		tasktest.New("tick-f0000f", tasktest.Sequenced(6), tasktest.BlockedBy(declared...)),
		tasktest.New("tick-e0000e", tasktest.Sequenced(7), tasktest.BlockedBy(unrelated...)),
	}
	tickDir := setupV2Cache(t, tasks)
	store, err := NewStore(tickDir)
	if err != nil {
		t.Fatalf("NewStore error = %v", err)
	}
	defer store.Close()

	d, err := store.Detail(t.Context(), "tick-f0000f")
	if err != nil {
		t.Fatalf("Detail over a version 2 cache error = %v", err)
	}

	var blockers []task.ID
	for _, b := range d.Blockers {
		blockers = append(blockers, b.ID)
	}
	if !slices.Equal(blockers, declared) {
		t.Errorf("Detail(tick-f0000f) blockers over a version 2 cache = %v, want %v", blockers, declared)
	}
	assertCurrentSchema(t, tickDir)
	got := cachedRows[task.ID](t, tickDir, `SELECT task_id, blocked_by FROM dependencies ORDER BY task_id, ordinal`)
	want := map[task.ID][]task.ID{"tick-f0000f": declared, "tick-e0000e": unrelated}
	if !maps.EqualFunc(got, want, slices.Equal[[]task.ID]) {
		t.Errorf("cached dependencies by ordinal after the upgrade = %v, want %v", got, want)
	}
}
