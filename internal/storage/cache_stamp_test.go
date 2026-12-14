package storage

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/testutil"
)

func TestReadCacheStamp(t *testing.T) {
	cachePath := func(tickDir string) string { return filepath.Join(tickDir, "cache.db") }

	t.Run("it reads the hash of the tasks.jsonl the cache was built from and its schema version", func(t *testing.T) {
		tickDir := builtCacheStore(t)
		jsonl, err := os.ReadFile(filepath.Join(tickDir, "tasks.jsonl"))
		if err != nil {
			t.Fatalf("read tasks.jsonl: %v", err)
		}

		got, err := ReadCacheStamp(t.Context(), cachePath(tickDir))
		if err != nil {
			t.Fatalf("ReadCacheStamp returned error: %v", err)
		}
		want := CacheStamp{Hash: computeHash(jsonl), SchemaVersion: CurrentSchemaVersion()}
		if got != want {
			t.Errorf("ReadCacheStamp = %+v, want %+v", got, want)
		}
	})

	t.Run("it reads schema version 0 from a cache that records none", func(t *testing.T) {
		tickDir := builtCacheStore(t, `DELETE FROM metadata WHERE key = 'schema_version'`)

		got, err := ReadCacheStamp(t.Context(), cachePath(tickDir))
		if err != nil {
			t.Fatalf("ReadCacheStamp returned error: %v", err)
		}
		if got.Hash == "" || got.SchemaVersion != 0 {
			t.Errorf("ReadCacheStamp = %+v, want the hash and version 0", got)
		}
	})

	t.Run("it returns a zero stamp and an error for a cache that records no hash", func(t *testing.T) {
		tickDir := builtCacheStore(t, `DELETE FROM metadata WHERE key = 'jsonl_hash'`)

		got, err := ReadCacheStamp(t.Context(), cachePath(tickDir))
		if err == nil || got != (CacheStamp{}) {
			t.Errorf("ReadCacheStamp = %+v, %v; want a zero stamp and an error", got, err)
		}
	})

	t.Run("it returns a zero stamp and an error for a cache with no metadata table", func(t *testing.T) {
		tickDir := builtCacheStore(t, `DROP TABLE metadata`)

		got, err := ReadCacheStamp(t.Context(), cachePath(tickDir))
		if err == nil || got != (CacheStamp{}) {
			t.Errorf("ReadCacheStamp = %+v, %v; want a zero stamp and an error", got, err)
		}
	})

	t.Run("it returns a zero stamp and an error for a file that is no cache", func(t *testing.T) {
		tickDir := builtCacheStore(t)
		corruptCache(t, tickDir)

		got, err := ReadCacheStamp(t.Context(), cachePath(tickDir))
		if err == nil || got != (CacheStamp{}) {
			t.Errorf("ReadCacheStamp = %+v, %v; want a zero stamp and an error", got, err)
		}
	})

	t.Run("it returns the hash and an error for a schema version it cannot read", func(t *testing.T) {
		tickDir := builtCacheStore(t, `UPDATE metadata SET value = 'four' WHERE key = 'schema_version'`)

		got, err := ReadCacheStamp(t.Context(), cachePath(tickDir))
		if err == nil || got.Hash == "" || got.SchemaVersion != 0 {
			t.Errorf("ReadCacheStamp = %+v, %v; want the hash, no version and an error", got, err)
		}
	})

	t.Run("it changes nothing in the cache it reads", func(t *testing.T) {
		tickDir := builtCacheStore(t)
		before, err := os.ReadFile(cachePath(tickDir))
		if err != nil {
			t.Fatalf("read cache.db: %v", err)
		}
		if _, err := ReadCacheStamp(t.Context(), cachePath(tickDir)); err != nil {
			t.Fatalf("ReadCacheStamp returned error: %v", err)
		}
		after, err := os.ReadFile(cachePath(tickDir))
		if err != nil {
			t.Fatalf("read cache.db: %v", err)
		}
		if string(before) != string(after) {
			t.Error("ReadCacheStamp changed cache.db")
		}
	})

	t.Run("it opens read-only, refusing a missing cache.db rather than creating it", func(t *testing.T) {
		dir := t.TempDir()

		if _, err := ReadCacheStamp(t.Context(), cachePath(dir)); err == nil {
			t.Error("ReadCacheStamp on a missing cache.db returned no error")
		}
		testutil.AssertDirHolds(t, dir)
	})

	t.Run("it waits out a commit under way, and reads the stamp the commit leaves", func(t *testing.T) {
		tickDir := builtCacheStore(t)
		writer, err := sql.Open("sqlite", sqliteURI(cachePath(tickDir), "_txlock=exclusive"))
		if err != nil {
			t.Fatalf("open cache.db to write: %v", err)
		}
		defer func() { _ = writer.Close() }()
		tx, err := writer.BeginTx(t.Context(), nil)
		if err != nil {
			t.Fatalf("begin an exclusive write of cache.db: %v", err)
		}
		if _, err := tx.ExecContext(t.Context(), `UPDATE metadata SET value = 'rewritten' WHERE key = 'jsonl_hash'`); err != nil {
			t.Fatalf("rewrite the hash: %v", err)
		}
		time.AfterFunc(50*time.Millisecond, func() { _ = tx.Commit() })

		got, err := ReadCacheStamp(t.Context(), cachePath(tickDir))

		if err != nil || got.Hash != "rewritten" {
			t.Errorf("ReadCacheStamp during a commit = %+v, %v; want the hash the commit leaves, %q", got, err, "rewritten")
		}
	})

	t.Run("it reads a cache under a path holding a hash, a question mark, a percent and a space", func(t *testing.T) {
		tickDir := builtCacheStoreAt(t, awkwardDir(t))

		got, err := ReadCacheStamp(t.Context(), cachePath(tickDir))
		if err != nil || got.SchemaVersion != CurrentSchemaVersion() {
			t.Errorf("ReadCacheStamp = %+v, %v; want the stamp the store wrote", got, err)
		}
	})
}
