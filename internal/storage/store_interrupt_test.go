package storage

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gofrs/flock"
	"github.com/leeovery/tick/internal/task"
)

// interruptAt returns a verbose sink that calls interrupt when the store logs
// msg, so a test interrupts at that point of an operation.
func interruptAt(msg string, interrupt context.CancelFunc) StoreOption {
	return WithVerbose(func(got string) {
		if got == msg {
			interrupt()
		}
	})
}

// retitled returns tasks with the first one's title changed to title.
func retitled(tasks []task.Task, title string) []task.Task {
	tasks[0].Title = title
	return tasks
}

// titleInStore is the title of the task id as a fresh store reads it, its
// cache rebuilt as needed.
func titleInStore(t *testing.T, tickDir string, id task.ID) string {
	t.Helper()
	store, err := NewStore(tickDir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer store.Close()
	d, err := store.Detail(t.Context(), id.Partial())
	if err != nil {
		t.Fatalf("Detail(%s) after the interrupt: %v", id, err)
	}
	return d.Task.Title
}

func TestStoreInterrupt(t *testing.T) {
	t.Run("it writes nothing when the interrupt comes before the write", func(t *testing.T) {
		tickDir := setupTickDirWithTasks(t, warningsTestTasks())
		jsonlPath := filepath.Join(tickDir, "tasks.jsonl")
		before, _ := os.ReadFile(jsonlPath)
		store, err := NewStore(tickDir)
		if err != nil {
			t.Fatalf("NewStore: %v", err)
		}
		defer store.Close()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		err = store.Mutate(ctx, func(tasks []task.Task) ([]task.Task, error) {
			cancel()
			return retitled(tasks, "Not written"), nil
		})

		if !errors.Is(err, context.Canceled) {
			t.Errorf("Mutate(interrupted before the write) = %v, want context.Canceled", err)
		}
		if after, _ := os.ReadFile(jsonlPath); !bytes.Equal(after, before) {
			t.Errorf("tasks.jsonl after an interrupted Mutate = %q, want it unchanged, %q", after, before)
		}
		if got := titleInStore(t, tickDir, "tick-aaaaaa"); got != "Task" {
			t.Errorf("title after an interrupted Mutate = %q, want %q", got, "Task")
		}
	})

	t.Run("it finishes a write the interrupt comes during, warning of nothing", func(t *testing.T) {
		tickDir := setupTickDirWithTasks(t, warningsTestTasks())
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var warnings []string
		store, err := NewStore(tickDir,
			interruptAt("writing JSONL atomically", cancel),
			WithWarnings(func(msg string) { warnings = append(warnings, msg) }),
		)
		if err != nil {
			t.Fatalf("NewStore: %v", err)
		}
		defer store.Close()

		err = store.Mutate(ctx, func(tasks []task.Task) ([]task.Task, error) {
			return retitled(tasks, "Written"), nil
		})

		if err != nil {
			t.Errorf("Mutate(interrupted during the write) = %v, want nil: the write stands", err)
		}
		if len(warnings) != 0 {
			t.Errorf("warnings = %q, want none: an interrupted cache update is rebuilt on next use", warnings)
		}
		if got := titleInStore(t, tickDir, "tick-aaaaaa"); got != "Written" {
			t.Errorf("title after a write the interrupt came during = %q, want %q", got, "Written")
		}
	})

	t.Run("it leaves tasks.jsonl and the lock as they were when the interrupt cuts a rebuild short", func(t *testing.T) {
		tickDir := setupTickDirWithTasks(t, warningsTestTasks())
		jsonlPath := filepath.Join(tickDir, "tasks.jsonl")
		before, _ := os.ReadFile(jsonlPath)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		store, err := NewStore(tickDir, interruptAt("rebuilding cache with 1 tasks", cancel))
		if err != nil {
			t.Fatalf("NewStore: %v", err)
		}
		defer store.Close()

		_, err = store.Rebuild(ctx)

		if !errors.Is(err, context.Canceled) {
			t.Errorf("Rebuild(interrupted) = %v, want context.Canceled", err)
		}
		if after, _ := os.ReadFile(jsonlPath); !bytes.Equal(after, before) {
			t.Errorf("tasks.jsonl after an interrupted Rebuild = %q, want it unchanged, %q", after, before)
		}
		lock := flock.New(filepath.Join(tickDir, "lock"))
		if locked, err := lock.TryLock(); !locked || err != nil {
			t.Errorf("TryLock after an interrupted Rebuild = %t, %v; want the lock free", locked, err)
		}
		_ = lock.Unlock()
		if got := titleInStore(t, tickDir, "tick-aaaaaa"); got != "Task" {
			t.Errorf("title after an interrupted Rebuild = %q, want %q", got, "Task")
		}
	})

	t.Run("it leaves cache.db as it was when the interrupt comes while a rebuild reads tasks.jsonl", func(t *testing.T) {
		tickDir := setupTickDirWithTasks(t, warningsTestTasks())
		titleInStore(t, tickDir, "tick-aaaaaa") // builds cache.db
		cachePath := filepath.Join(tickDir, "cache.db")
		before, err := ReadCacheStamp(t.Context(), cachePath)
		if err != nil {
			t.Fatalf("ReadCacheStamp before the rebuild: %v", err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		store, err := NewStore(tickDir, interruptAt("reading JSONL", cancel))
		if err != nil {
			t.Fatalf("NewStore: %v", err)
		}
		defer store.Close()

		_, err = store.Rebuild(ctx)

		if !errors.Is(err, context.Canceled) {
			t.Errorf("Rebuild(interrupted while reading) = %v, want context.Canceled", err)
		}
		if after, err := ReadCacheStamp(t.Context(), cachePath); err != nil || after != before {
			t.Errorf("cache.db's stamp after an interrupted Rebuild = %+v, %v; want it as it was, %+v", after, err, before)
		}
	})

	for _, opened := range []bool{false, true} {
		name := "it never takes an interrupt for a corrupt cache, leaving cache.db as it was and warning of nothing"
		if opened {
			name += ", with the cache open already"
		}
		t.Run(name, func(t *testing.T) {
			tickDir := setupTickDirWithTasks(t, warningsTestTasks())
			titleInStore(t, tickDir, "tick-aaaaaa") // builds cache.db
			cachePath := filepath.Join(tickDir, "cache.db")
			before, err := ReadCacheStamp(t.Context(), cachePath)
			if err != nil {
				t.Fatalf("ReadCacheStamp before the interrupt: %v", err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			armed := !opened
			var warnings []string
			store, err := NewStore(tickDir,
				WithVerbose(func(msg string) {
					if armed && msg == "lock acquired" {
						cancel()
					}
				}),
				WithWarnings(func(msg string) { warnings = append(warnings, msg) }),
			)
			if err != nil {
				t.Fatalf("NewStore: %v", err)
			}
			defer store.Close()
			if opened {
				if err := store.query(t.Context(), noopQuery); err != nil {
					t.Fatalf("query to open the cache: %v", err)
				}
				armed = true
			}

			err = store.Mutate(ctx, func(tasks []task.Task) ([]task.Task, error) {
				return retitled(tasks, "Not written"), nil
			})

			if !errors.Is(err, context.Canceled) {
				t.Errorf("Mutate(interrupted opening the cache) = %v, want context.Canceled", err)
			}
			if len(warnings) != 0 {
				t.Errorf("warnings = %q, want none: the cache was interrupted, not corrupt", warnings)
			}
			if after, err := ReadCacheStamp(t.Context(), cachePath); err != nil || after != before {
				t.Errorf("cache.db's stamp after the interrupt = %+v, %v; want it as it was, %+v", after, err, before)
			}
		})
	}

	t.Run("it stops waiting for the lock when the interrupt comes", func(t *testing.T) {
		tickDir := setupTickDirWithTasks(t, warningsTestTasks())
		held := flock.New(filepath.Join(tickDir, "lock"))
		if err := held.Lock(); err != nil {
			t.Fatalf("hold the lock: %v", err)
		}
		defer func() { _ = held.Unlock() }()
		store, err := NewStore(tickDir, WithLockTimeout(time.Minute))
		if err != nil {
			t.Fatalf("NewStore: %v", err)
		}
		defer store.Close()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		time.AfterFunc(50*time.Millisecond, cancel)

		_, err = store.ReadTasks(ctx)

		if !errors.Is(err, context.Canceled) {
			t.Errorf("ReadTasks(interrupted waiting for the lock) = %v, want context.Canceled", err)
		}
	})
}
