package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gofrs/flock"
	"github.com/leeovery/tick/internal/task"
)

// The resolution rules are task.ResolveID's, and its tests pin them; these pin
// that the store hands them its tasks.jsonl, and refuses a too-short ID first.
func TestResolveID(t *testing.T) {
	created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
	stored := func(id task.ID) task.Task {
		return task.Task{ID: id, Title: "Task", Status: task.StatusOpen, Priority: 2, Created: created, Updated: created}
	}

	t.Run("it resolves an ID as typed over tasks.jsonl as it stands", func(t *testing.T) {
		tickDir := setupTickDirWithTasks(t, []task.Task{stored("tick-a3f1b2")})
		store, err := NewStore(tickDir)
		if err != nil {
			t.Fatalf("NewStore returned error: %v", err)
		}
		defer store.Close()
		if _, err := store.ResolveID("a3f"); err != nil {
			t.Fatalf("ResolveID(%q) returned error: %v", "a3f", err)
		}
		if err := WriteJSONL(filepath.Join(tickDir, "tasks.jsonl"), []task.Task{stored("tick-a3f1b2"), stored("tick-b12345")}); err != nil {
			t.Fatalf("WriteJSONL returned error: %v", err)
		}

		got, err := store.ResolveID("B12")

		if err != nil || got != "tick-b12345" {
			t.Errorf("ResolveID(%q) = %q, %v, want %q", "B12", got, err, "tick-b12345")
		}
	})

	t.Run("it returns task.ResolveID's refusal", func(t *testing.T) {
		store, err := NewStore(setupTickDirWithTasks(t, []task.Task{stored("tick-a3f1b2")}))
		if err != nil {
			t.Fatalf("NewStore returned error: %v", err)
		}
		defer store.Close()

		_, err = store.ResolveID("FFF")

		if want := `task "fff" not found`; err == nil || err.Error() != want {
			t.Errorf("ResolveID(%q) error = %v, want %q", "FFF", err, want)
		}
	})

	t.Run("it refuses a too-short ID before reading or locking the store", func(t *testing.T) {
		tickDir := setupTickDir(t)
		if err := os.WriteFile(filepath.Join(tickDir, "tasks.jsonl"), []byte("not json\n"), 0644); err != nil {
			t.Fatalf("failed to write tasks.jsonl: %v", err)
		}
		held := flock.New(filepath.Join(tickDir, "lock"))
		if err := held.Lock(); err != nil {
			t.Fatalf("failed to hold the lock: %v", err)
		}
		defer func() { _ = held.Unlock() }()
		store, err := NewStore(tickDir, WithLockTimeout(100*time.Millisecond))
		if err != nil {
			t.Fatalf("NewStore returned error: %v", err)
		}
		defer store.Close()

		_, err = store.ResolveID("ab")

		if !errors.Is(err, task.ErrIDTooShort) {
			t.Errorf("ResolveID(%q) error = %v, want %v", "ab", err, task.ErrIDTooShort)
		}
	})
}
