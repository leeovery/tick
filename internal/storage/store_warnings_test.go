package storage

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
)

func warningsTestTasks() []task.Task {
	created := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	return []task.Task{
		{ID: "tick-aaaaaa", Title: "Task", Status: task.StatusOpen, Priority: 2, Created: created, Updated: created},
	}
}

func corruptCache(t *testing.T, tickDir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(tickDir, "cache.db"), []byte("this is not a sqlite database"), 0644); err != nil {
		t.Fatalf("corrupt cache.db: %v", err)
	}
}

func noopQuery(*sql.DB) error { return nil }

var errCloseFailed = errors.New("disk I/O error")

// closeFailingConnector is a database that opens no connection and fails to
// close: sql.DB.Close returns the error of a connector's own Close.
type closeFailingConnector struct{}

func (closeFailingConnector) Connect(context.Context) (driver.Conn, error) {
	return nil, errors.New("no connection")
}
func (closeFailingConnector) Driver() driver.Driver { return nil }
func (closeFailingConnector) Close() error          { return errCloseFailed }

// captureGlobalLog sends the log package's output to a buffer until the test
// ends, so a test can see that nothing reaches it.
//
//nolint:forbidigo // watches the global logger to prove storage never writes to it
func captureGlobalLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var global bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&global)
	t.Cleanup(func() { log.SetOutput(prev) })
	return &global
}

func TestStoreWarnings(t *testing.T) {
	t.Run("it sends the warning for a recreated corrupt cache to WithWarnings", func(t *testing.T) {
		tickDir := setupTickDirWithTasks(t, warningsTestTasks())
		corruptCache(t, tickDir)
		var warnings []string
		store, err := NewStore(tickDir, WithWarnings(func(msg string) { warnings = append(warnings, msg) }))
		if err != nil {
			t.Fatalf("NewStore: %v", err)
		}
		defer store.Close()

		if err := store.query(t.Context(), noopQuery); err != nil {
			t.Fatalf("Query with a corrupt cache = %v, want nil", err)
		}

		want := "could not open cache.db, recreating it: create schema: file is not a database (26)"
		if len(warnings) != 1 || warnings[0] != want {
			t.Errorf("warnings = %q, want [%q]", warnings, want)
		}
	})

	t.Run("it sends the warning for a failed cache update after a write to WithWarnings", func(t *testing.T) {
		tickDir := setupTickDirWithTasks(t, warningsTestTasks())
		var warnings []string
		store, err := NewStore(tickDir, WithWarnings(func(msg string) { warnings = append(warnings, msg) }))
		if err != nil {
			t.Fatalf("NewStore: %v", err)
		}
		defer store.Close()
		cachePath := filepath.Join(tickDir, "cache.db")

		err = store.Mutate(t.Context(), func(tasks []task.Task) ([]task.Task, error) {
			_ = os.Remove(cachePath)
			if err := os.MkdirAll(cachePath, 0755); err != nil {
				t.Fatalf("make a directory at the cache path: %v", err)
			}
			return tasks, nil
		})
		if err != nil {
			t.Fatalf("Mutate with a failing cache update = %v, want nil", err)
		}

		want := "could not update cache.db after the write: clear task_transitions: attempt to write a readonly database (1032)"
		if len(warnings) != 1 || warnings[0] != want {
			t.Errorf("warnings = %q, want [%q]", warnings, want)
		}
	})

	t.Run("it warns of a cache that fails to close after a write, and the write stands", func(t *testing.T) {
		tickDir := setupTickDirWithTasks(t, warningsTestTasks())
		var warnings []string
		store, err := NewStore(tickDir, WithWarnings(func(msg string) { warnings = append(warnings, msg) }))
		if err != nil {
			t.Fatalf("NewStore: %v", err)
		}
		added := task.Task{ID: "tick-bbbbbb", Title: "Added", Status: task.StatusOpen, Priority: 2,
			Created: time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC), Updated: time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)}
		err = store.Mutate(t.Context(), func(tasks []task.Task) ([]task.Task, error) {
			return append(tasks, added), nil
		})
		if err != nil {
			t.Fatalf("Mutate = %v, want nil", err)
		}
		if err := store.cache.close(); err != nil {
			t.Fatalf("close the real cache: %v", err)
		}
		store.cache = &cache{db: sql.OpenDB(closeFailingConnector{}), path: store.cachePath}

		store.Close()

		want := "could not close cache.db: disk I/O error"
		if len(warnings) != 1 || warnings[0] != want {
			t.Errorf("warnings = %q, want [%q]", warnings, want)
		}
		_, tasks, err := store.readJSONL()
		if err != nil {
			t.Fatalf("read tasks.jsonl: %v", err)
		}
		if len(tasks) != 2 || tasks[1].ID != added.ID {
			t.Errorf("tasks.jsonl holds %v, want the added task kept", tasks)
		}
	})

	t.Run("it writes warnings nowhere when no sink is given", func(t *testing.T) {
		global := captureGlobalLog(t)
		tickDir := setupTickDirWithTasks(t, warningsTestTasks())
		corruptCache(t, tickDir)
		store, err := NewStore(tickDir)
		if err != nil {
			t.Fatalf("NewStore: %v", err)
		}
		defer store.Close()

		if err := store.query(t.Context(), noopQuery); err != nil {
			t.Fatalf("Query with a corrupt cache = %v, want nil", err)
		}

		if global.Len() != 0 {
			t.Errorf("global log got %q, want nothing", global.String())
		}
	})
}
