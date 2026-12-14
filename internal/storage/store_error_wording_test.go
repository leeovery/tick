package storage

import (
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/leeovery/tick/internal/task"
)

func TestStoreErrorWording(t *testing.T) {
	t.Run("it reports an unreadable tasks.jsonl as the os error alone, naming the file once", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads a mode-000 file")
		}
		tickDir := setupTickDir(t)
		jsonlPath := filepath.Join(tickDir, "tasks.jsonl")
		if err := os.Chmod(jsonlPath, 0o000); err != nil {
			t.Fatalf("chmod tasks.jsonl: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(jsonlPath, 0o644) })
		store, err := NewStore(tickDir)
		if err != nil {
			t.Fatalf("NewStore: %v", err)
		}
		defer store.Close()

		err = store.query(t.Context(), noopQuery)

		want := "open " + jsonlPath + ": permission denied"
		if !errors.Is(err, fs.ErrPermission) || err.Error() != want {
			t.Errorf("Query on a mode-000 tasks.jsonl = %v, want %q", err, want)
		}
	})

	t.Run("it reports a failed write in one line, naming the file the os error names", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root writes into a read-only directory")
		}
		tickDir := setupTickDir(t)
		store, err := NewStore(tickDir)
		if err != nil {
			t.Fatalf("NewStore: %v", err)
		}
		defer store.Close()
		if err := store.query(t.Context(), func(*sql.DB) error { return nil }); err != nil {
			t.Fatalf("Query to build the cache: %v", err)
		}
		if err := os.Chmod(tickDir, 0o500); err != nil {
			t.Fatalf("chmod .tick: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(tickDir, 0o755) })

		err = store.Mutate(t.Context(), func(tasks []task.Task) ([]task.Task, error) { return tasks, nil })

		want := regexp.MustCompile(`^could not write tasks\.jsonl: open ` + regexp.QuoteMeta(tickDir) + `/\.tasks-\d+\.jsonl\.tmp: permission denied$`)
		if err == nil || !want.MatchString(err.Error()) {
			t.Errorf("Mutate into a read-only .tick = %v, want a match for %s", err, want)
		}
	})

	t.Run("it names the lock file once where the cause names it", func(t *testing.T) {
		cause := &fs.PathError{Op: "open", Path: "/p/.tick/lock", Err: errors.New("input/output error")}

		err := lockFailure(false, cause)

		want := "could not acquire lock: open /p/.tick/lock: input/output error"
		if !errors.Is(err, cause) || err.Error() != want {
			t.Errorf("lockFailure(false, %v) = %v, want %q wrapping the cause", cause, err, want)
		}
	})
}

func TestStoreRebuildErrorWording(t *testing.T) {
	t.Run("it reports a cache.db it cannot remove as the os error alone", func(t *testing.T) {
		tickDir := setupTickDir(t)
		cachePath := filepath.Join(tickDir, "cache.db")
		if err := os.MkdirAll(filepath.Join(cachePath, "occupied"), 0o755); err != nil {
			t.Fatalf("make a non-empty directory at the cache path: %v", err)
		}
		store, err := NewStore(tickDir)
		if err != nil {
			t.Fatalf("NewStore: %v", err)
		}
		defer store.Close()

		_, err = store.Rebuild(t.Context())

		want := "remove " + cachePath + ": directory not empty"
		if err == nil || err.Error() != want {
			t.Errorf("Rebuild with a non-empty directory at cache.db = %v, want %q", err, want)
		}
	})
}

// builtCacheStore returns a tick directory whose cache.db the store has built
// from warningsTestTasks, with sql run against cache.db afterwards.
func builtCacheStore(t *testing.T, sqlStatements ...string) string {
	t.Helper()
	tickDir := setupTickDirWithTasks(t, warningsTestTasks())
	store, err := NewStore(tickDir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if err := store.query(t.Context(), noopQuery); err != nil {
		t.Fatalf("Query to build the cache: %v", err)
	}
	store.Close()

	db, err := sql.Open("sqlite", filepath.Join(tickDir, "cache.db"))
	if err != nil {
		t.Fatalf("open cache.db: %v", err)
	}
	defer func() { _ = db.Close() }()
	for _, stmt := range sqlStatements {
		if _, err := db.ExecContext(t.Context(), stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	return tickDir
}

// staleTasks rewrites tasks.jsonl so the cache no longer matches it.
func staleTasks(t *testing.T, tickDir string) {
	t.Helper()
	tasks := warningsTestTasks()
	tasks[0].Title = "Retitled"
	if err := WriteJSONL(filepath.Join(tickDir, "tasks.jsonl"), tasks); err != nil {
		t.Fatalf("rewrite tasks.jsonl: %v", err)
	}
}

func TestStoreCacheErrorWording(t *testing.T) {
	const refuseClear = `CREATE TRIGGER refuse_clear BEFORE DELETE ON tasks BEGIN SELECT RAISE(ABORT, 'clear refused'); END`

	rebuildFailures := []struct {
		name string
		act  func(s *Store) error
	}{
		{"Query", func(s *Store) error { return s.query(t.Context(), noopQuery) }},
		{"Mutate", func(s *Store) error {
			return s.Mutate(t.Context(), func(tasks []task.Task) ([]task.Task, error) { return tasks, nil })
		}},
	}
	for _, tt := range rebuildFailures {
		t.Run("it reports a failed rebuild through "+tt.name+" in one line, nothing nested", func(t *testing.T) {
			tickDir := builtCacheStore(t, refuseClear)
			staleTasks(t, tickDir)
			store, err := NewStore(tickDir)
			if err != nil {
				t.Fatalf("NewStore: %v", err)
			}
			defer store.Close()

			err = tt.act(store)

			want := "could not rebuild cache.db: clear tasks: constraint failed: clear refused (1811)"
			if err == nil || err.Error() != want {
				t.Errorf("%s with a cache refusing its rebuild = %v, want %q", tt.name, err, want)
			}
		})
	}

	t.Run("it reports a cache.db it cannot open again after recovering", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root creates files in a read-only directory")
		}
		tickDir := setupTickDirWithTasks(t, warningsTestTasks())
		if err := os.WriteFile(filepath.Join(tickDir, "lock"), nil, 0o644); err != nil {
			t.Fatalf("create the lock file: %v", err)
		}
		if err := os.Chmod(tickDir, 0o555); err != nil {
			t.Fatalf("chmod .tick: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(tickDir, 0o755) })
		var warnings []string
		store, err := NewStore(tickDir, WithWarnings(func(msg string) { warnings = append(warnings, msg) }))
		if err != nil {
			t.Fatalf("NewStore: %v", err)
		}
		defer store.Close()

		err = store.query(t.Context(), noopQuery)

		want := "could not open cache.db: create schema: unable to open database file: out of memory (14)"
		if err == nil || err.Error() != want {
			t.Errorf("Query in a read-only .tick = %v, want %q", err, want)
		}
		wantWarning := "could not open cache.db, recreating it: create schema: unable to open database file: out of memory (14)"
		if len(warnings) != 1 || warnings[0] != wantWarning {
			t.Errorf("warnings = %q, want [%q]", warnings, wantWarning)
		}
	})

	warningCases := []struct {
		name string
		sql  string
		want string
	}{
		{
			"it warns of a schema version it cannot read, and recreates the cache",
			`UPDATE metadata SET value = 'x' WHERE key = 'schema_version'`,
			`could not read the cache's schema version, recreating it: schema version: strconv.Atoi: parsing "x": invalid syntax`,
		},
		{
			"it warns of a freshness check it cannot make, and recreates the cache",
			`UPDATE metadata SET value = NULL WHERE key = 'jsonl_hash'`,
			`could not check the cache is fresh, recreating it: read JSONL hash: sql: Scan error on column index 0, name "value": converting NULL to string is unsupported`,
		},
	}
	for _, tc := range warningCases {
		t.Run(tc.name, func(t *testing.T) {
			tickDir := builtCacheStore(t, tc.sql)
			var warnings []string
			store, err := NewStore(tickDir, WithWarnings(func(msg string) { warnings = append(warnings, msg) }))
			if err != nil {
				t.Fatalf("NewStore: %v", err)
			}
			defer store.Close()

			if err := store.query(t.Context(), noopQuery); err != nil {
				t.Fatalf("Query = %v, want nil after recreating the cache", err)
			}

			if len(warnings) != 1 || warnings[0] != tc.want {
				t.Errorf("warnings = %q, want [%q]", warnings, tc.want)
			}
		})
	}
}
