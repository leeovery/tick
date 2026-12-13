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

		err = store.Query(noopQuery)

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
		if err := store.Query(func(*sql.DB) error { return nil }); err != nil {
			t.Fatalf("Query to build the cache: %v", err)
		}
		if err := os.Chmod(tickDir, 0o500); err != nil {
			t.Fatalf("chmod .tick: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(tickDir, 0o755) })

		err = store.Mutate(func(tasks []task.Task) ([]task.Task, error) { return tasks, nil })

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

		_, err = store.Rebuild()

		want := "remove " + cachePath + ": directory not empty"
		if err == nil || err.Error() != want {
			t.Errorf("Rebuild with a non-empty directory at cache.db = %v, want %q", err, want)
		}
	})
}
