package storage

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/leeovery/tick/internal/testutil"
)

// awkwardDir returns a new empty directory whose name holds every character a
// SQLite URI reads specially: "#", "?", "%" and a space.
func awkwardDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "a#b?c%20d e")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	return dir
}

// builtCacheStoreAt makes a tick directory in dir and has the store build its
// cache, returning the tick directory.
func builtCacheStoreAt(t *testing.T, dir string) string {
	t.Helper()
	tickDir := filepath.Join(dir, ".tick")
	if err := os.Mkdir(tickDir, 0o755); err != nil {
		t.Fatalf("mkdir .tick: %v", err)
	}
	if err := WriteJSONL(filepath.Join(tickDir, "tasks.jsonl"), warningsTestTasks()); err != nil {
		t.Fatalf("write tasks: %v", err)
	}
	store, err := NewStore(tickDir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer store.Close()
	if _, err := store.List(t.Context(), ListFilter{}); err != nil {
		t.Fatalf("List to build the cache: %v", err)
	}
	return tickDir
}

func TestStoreCacheUnderAnAwkwardPath(t *testing.T) {
	t.Run("it builds cache.db in .tick under a path holding a hash, a question mark, a percent and a space", func(t *testing.T) {
		dir := awkwardDir(t)
		tickDir := builtCacheStoreAt(t, dir)

		testutil.AssertDirHolds(t, filepath.Dir(dir), filepath.Base(dir))
		testutil.AssertDirHolds(t, dir, ".tick")
		testutil.AssertDirHolds(t, tickDir, "cache.db", "lock", "tasks.jsonl")
	})
}
