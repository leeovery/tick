package storage

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/tick/internal/task"
)

// mixedCaseStore is a tasks.jsonl hand-edited into mixed case: IDs, a parent
// and a blocked_by list naming one task twice in two spellings.
const mixedCaseStore = `{"id":"TICK-AAA111","title":"a","status":"open","priority":2,"parent":"Tick-PPP000","blocked_by":["TICK-BBB222","tick-bbb222"],"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}
{"id":"tick-bbb222","title":"b","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}
{"id":"TICK-PPP000","title":"p","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}
`

func setupMixedCaseStore(t *testing.T) (string, *Store) {
	t.Helper()
	tickDir := setupTickDir(t)
	if err := os.WriteFile(filepath.Join(tickDir, "tasks.jsonl"), []byte(mixedCaseStore), 0644); err != nil {
		t.Fatalf("write tasks.jsonl: %v", err)
	}
	store, err := NewStore(tickDir)
	if err != nil {
		t.Fatalf("NewStore returned error: %v", err)
	}
	t.Cleanup(store.Close)
	return tickDir, store
}

func TestStoreHeldInMixedCase(t *testing.T) {
	t.Run("it loads every ID and reference lower-cased, dropping a reference repeated in another case", func(t *testing.T) {
		_, store := setupMixedCaseStore(t)

		tasks, err := store.ReadTasks(t.Context())
		if err != nil {
			t.Fatalf("ReadTasks returned error: %v", err)
		}

		a := tasks[0]
		if a.ID != "tick-aaa111" || a.Parent != "tick-ppp000" {
			t.Errorf("task A = {ID: %q, Parent: %q}, want {ID: %q, Parent: %q}", a.ID, a.Parent, "tick-aaa111", "tick-ppp000")
		}
		if want := []task.ID{"tick-bbb222"}; !slices.Equal(a.BlockedBy, want) {
			t.Errorf("task A blocked_by = %q, want %q", a.BlockedBy, want)
		}
		if tasks[2].ID != "tick-ppp000" {
			t.Errorf("task P ID = %q, want %q", tasks[2].ID, "tick-ppp000")
		}
	})

	t.Run("it caches every ID lower-cased, so the cache's joins meet", func(t *testing.T) {
		_, store := setupMixedCaseStore(t)

		var got []string
		err := store.query(t.Context(), func(db *sql.DB) error {
			rows, err := db.QueryContext(t.Context(), `SELECT t.id || ' ' || IFNULL(t.parent, '-') || ' ' || IFNULL(d.blocked_by, '-')
				FROM tasks t LEFT JOIN dependencies d ON d.task_id = t.id ORDER BY t.id`)
			if err != nil {
				return err
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var row string
				if err := rows.Scan(&row); err != nil {
					return err
				}
				got = append(got, row)
			}
			return rows.Err()
		})
		if err != nil {
			t.Fatalf("Query returned error: %v", err)
		}

		want := []string{"tick-aaa111 tick-ppp000 tick-bbb222", "tick-bbb222 - -", "tick-ppp000 - -"}
		if !slices.Equal(got, want) {
			t.Errorf("cached rows = %q, want %q", got, want)
		}
	})

	t.Run("it resolves an ID stored in upper case, exactly and by prefix", func(t *testing.T) {
		_, store := setupMixedCaseStore(t)

		for _, input := range []string{"tick-aaa111", "TICK-AAA111", "aaa"} {
			t.Run(input, func(t *testing.T) {
				p, err := task.ParsePartialID(input)
				if err != nil {
					t.Fatalf("ParsePartialID(%q) returned error: %v", input, err)
				}
				if got := detailOf(t, store, p).Task.ID; got != "tick-aaa111" {
					t.Errorf("Detail(%q) = %q, want %q", input, got, "tick-aaa111")
				}
			})
		}
	})

	t.Run("it stores every ID lower-cased at the next write", func(t *testing.T) {
		tickDir, store := setupMixedCaseStore(t)

		err := store.Mutate(t.Context(), func(tasks []task.Task) ([]task.Task, error) { return tasks, nil })
		if err != nil {
			t.Fatalf("Mutate returned error: %v", err)
		}

		data, err := os.ReadFile(filepath.Join(tickDir, "tasks.jsonl"))
		if err != nil {
			t.Fatalf("read tasks.jsonl: %v", err)
		}
		want := `{"id":"tick-aaa111","title":"a","status":"open","priority":2,"blocked_by":["tick-bbb222"],"parent":"tick-ppp000","seq":1,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}
{"id":"tick-bbb222","title":"b","status":"open","priority":2,"seq":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}
{"id":"tick-ppp000","title":"p","status":"open","priority":2,"seq":3,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}
`
		if string(data) != want {
			t.Errorf("tasks.jsonl after a write =\n%s\nwant:\n%s", data, want)
		}
	})

	t.Run("it rebuilds a cache of the version that held IDs as written", func(t *testing.T) {
		tickDir, store := setupMixedCaseStore(t)
		if err := store.query(t.Context(), func(*sql.DB) error { return nil }); err != nil {
			t.Fatalf("priming Query returned error: %v", err)
		}
		store.Close()

		db, err := sql.Open("sqlite", filepath.Join(tickDir, "cache.db"))
		if err != nil {
			t.Fatalf("open cache: %v", err)
		}
		_, err = db.ExecContext(t.Context(), `UPDATE tasks SET id = upper(id); UPDATE metadata SET value = '3' WHERE key = 'schema_version'`)
		_ = db.Close()
		if err != nil {
			t.Fatalf("stage a v3 cache holding IDs as written: %v", err)
		}

		reopened, err := NewStore(tickDir)
		if err != nil {
			t.Fatalf("NewStore returned error: %v", err)
		}
		defer reopened.Close()

		if got := detailOf(t, reopened, "aaa111").Task.ID; got != "tick-aaa111" {
			t.Errorf("Detail(%q) = %q, want %q", "aaa111", got, "tick-aaa111")
		}
	})
}
