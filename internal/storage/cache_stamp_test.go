package storage

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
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

	t.Run("it reads the hash and schema version of one commit, never one from each of two", func(t *testing.T) {
		tickDir := builtCacheStore(t)
		writer, err := sql.Open("sqlite", sqliteURI(cachePath(tickDir), "_txlock=exclusive&"+waitForLocks))
		if err != nil {
			t.Fatalf("open cache.db to write: %v", err)
		}
		defer func() { _ = writer.Close() }()
		if err := commitStamp(t.Context(), writer, 0); err != nil {
			t.Fatalf("stamp commit 0: %v", err)
		}
		var written atomic.Bool
		var wg sync.WaitGroup
		wg.Go(func() {
			defer written.Store(true)
			for i := 1; i <= 300; i++ {
				if err := commitStamp(t.Context(), writer, i); err != nil {
					t.Errorf("stamp commit %d: %v", i, err)
					return
				}
			}
		})

		var mixed []CacheStamp
		for !written.Load() {
			stamp, err := ReadCacheStamp(t.Context(), cachePath(tickDir))
			if err != nil {
				t.Errorf("ReadCacheStamp while commits land = %v", err)
				break
			}
			if stamp.Hash != fmt.Sprintf("hash-%d", stamp.SchemaVersion) {
				mixed = append(mixed, stamp)
			}
		}
		wg.Wait()

		if len(mixed) > 0 {
			t.Errorf("ReadCacheStamp read %d stamps mixing two commits, first %+v; want each hash with its own commit's version", len(mixed), mixed[0])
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

// commitStamp commits hash-i and schema version i to the cache db holds, in
// one transaction.
func commitStamp(ctx context.Context, db *sql.DB, i int) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // after a commit, a no-op
	if _, err := tx.ExecContext(ctx, `UPDATE metadata SET value = ? WHERE key = 'jsonl_hash'`, fmt.Sprintf("hash-%d", i)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE metadata SET value = ? WHERE key = 'schema_version'`, strconv.Itoa(i)); err != nil {
		return err
	}
	return tx.Commit()
}
