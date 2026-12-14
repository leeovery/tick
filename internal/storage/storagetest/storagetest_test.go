package storagetest_test

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/storage/storagetest"
	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestWriteCacheStampRecordsTheStampReadCacheStampReads(t *testing.T) {
	tests := []struct {
		name  string
		stamp storage.CacheStamp
	}{
		{"a hash and the current schema version", storage.CacheStamp{Hash: "abc123", SchemaVersion: storage.CurrentSchemaVersion()}},
		{"a hash and an older schema version", storage.CacheStamp{Hash: "abc123", SchemaVersion: storage.CurrentSchemaVersion() - 1}},
		{"a hash and no schema version", storage.CacheStamp{Hash: "abc123"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "cache.db")

			storagetest.WriteCacheStamp(t, path, tt.stamp)

			got, err := storage.ReadCacheStamp(t.Context(), path)
			if err != nil {
				t.Fatalf("ReadCacheStamp(%s) error = %v", path, err)
			}
			if got != tt.stamp {
				t.Errorf("ReadCacheStamp(%s) = %+v, want %+v", path, got, tt.stamp)
			}
		})
	}
}

func TestWriteCacheStampWithNoHashRecordsNone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")

	storagetest.WriteCacheStamp(t, path, storage.CacheStamp{})

	got, err := storage.ReadCacheStamp(t.Context(), path)
	if err == nil {
		t.Errorf("ReadCacheStamp(%s) = %+v, nil; want an error for a cache recording no hash", path, got)
	}
}

func TestWriteCacheStampWritesACacheTheStoreTakesAsFresh(t *testing.T) {
	tickDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(tickDir, "tasks.jsonl"), nil, 0o644); err != nil {
		t.Fatalf("write tasks.jsonl: %v", err)
	}
	empty := sha256.Sum256(nil)
	storagetest.WriteCacheStamp(t, filepath.Join(tickDir, "cache.db"), storage.CacheStamp{
		Hash:          hex.EncodeToString(empty[:]),
		SchemaVersion: storage.CurrentSchemaVersion(),
	})
	var logged []string
	store, err := storage.NewStore(tickDir, storage.WithVerbose(func(msg string) { logged = append(logged, msg) }))
	if err != nil {
		t.Fatalf("NewStore(%s) error = %v", tickDir, err)
	}
	defer store.Close()

	tasks, err := store.List(t.Context(), storage.ListFilter{View: storage.ListViewAll})
	if err != nil {
		t.Fatalf("List over the stamped cache error = %v", err)
	}
	if len(tasks) != 0 {
		t.Errorf("List over the stamped cache = %v, want none", tasks)
	}
	if !slices.Contains(logged, "cache is fresh") {
		t.Errorf("List over the stamped cache logged %q, want %q among them", logged, "cache is fresh")
	}
}

func TestWriteCacheStampReplacesAFileAtPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	if err := os.WriteFile(path, []byte("not a sqlite database"), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	want := storage.CacheStamp{Hash: "abc123", SchemaVersion: storage.CurrentSchemaVersion()}

	storagetest.WriteCacheStamp(t, path, want)

	got, err := storage.ReadCacheStamp(t.Context(), path)
	if err != nil || got != want {
		t.Errorf("ReadCacheStamp(%s) = %+v, %v; want %+v, nil", path, got, err, want)
	}
}

func TestCachedSeqsReadsTheSequenceTheStoreCachedForEachTask(t *testing.T) {
	tickDir := t.TempDir()
	tasks := []task.Task{
		tasktest.New("tick-aaa111", tasktest.Sequenced(7)),
		tasktest.New("tick-bbb222", tasktest.Sequenced(3)),
	}
	data, err := storage.MarshalJSONL(tasks)
	if err != nil {
		t.Fatalf("MarshalJSONL: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tickDir, "tasks.jsonl"), data, 0o644); err != nil {
		t.Fatalf("write tasks.jsonl: %v", err)
	}
	store, err := storage.NewStore(tickDir)
	if err != nil {
		t.Fatalf("NewStore(%s) error = %v", tickDir, err)
	}
	if _, err := store.Rebuild(t.Context()); err != nil {
		t.Fatalf("Rebuild error = %v", err)
	}
	store.Close()
	path := filepath.Join(tickDir, "cache.db")

	got := storagetest.CachedSeqs(t, path)

	want := map[task.ID]int{"tick-aaa111": 7, "tick-bbb222": 3}
	if !maps.Equal(got, want) {
		t.Errorf("CachedSeqs(%s) = %v, want %v", path, got, want)
	}
}
