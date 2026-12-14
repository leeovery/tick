// Package storagetest builds cache.db files for the tests of packages outside
// storage, which hold no SQL and know nothing of the cache's tables. Only
// tests import it.
package storagetest

import (
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/leeovery/tick/internal/storage"
)

// WriteStampedEmptyCache writes a cache.db at path that holds no tasks and
// records stamp, as storage.ReadCacheStamp reads one: built by the store, so
// its tables are the store's own, then stamped. A zero Hash records no hash,
// and a zero SchemaVersion no schema version, as a cache from before
// versioning. The store never writes this: stamped with the hash of a
// tasks.jsonl that holds tasks, it is a cache the store takes as fresh and
// answers from with none of them. It is for a test of what judges a cache by
// its stamp alone, as doctor does, and never for one that reads tasks through
// the store after it.
func WriteStampedEmptyCache(t *testing.T, path string, stamp storage.CacheStamp) {
	t.Helper()
	built := emptyCache(t)
	db, err := sql.Open("sqlite", built)
	if err != nil {
		t.Fatalf("open %s: %v", built, err)
	}
	stampMetadata(t, db, "jsonl_hash", stamp.Hash)
	stampMetadata(t, db, "schema_version", schemaVersionValue(stamp.SchemaVersion))
	if err := db.Close(); err != nil {
		t.Fatalf("close %s: %v", built, err)
	}
	data, err := os.ReadFile(built)
	if err != nil {
		t.Fatalf("read %s: %v", built, err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// emptyCache returns the path of a cache.db the store built from an empty
// tasks.jsonl, in a directory of its own.
func emptyCache(t *testing.T) string {
	t.Helper()
	tickDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(tickDir, "tasks.jsonl"), nil, 0o644); err != nil {
		t.Fatalf("write tasks.jsonl: %v", err)
	}
	store, err := storage.NewStore(tickDir)
	if err != nil {
		t.Fatalf("NewStore(%s): %v", tickDir, err)
	}
	defer store.Close()
	if _, err := store.Rebuild(t.Context()); err != nil {
		t.Fatalf("Rebuild of an empty tasks.jsonl: %v", err)
	}
	return filepath.Join(tickDir, "cache.db")
}

// stampMetadata records value under key in the cache's metadata, or removes
// the key when value is empty.
func stampMetadata(t *testing.T, db *sql.DB, key, value string) {
	t.Helper()
	query, args := `INSERT OR REPLACE INTO metadata (key, value) VALUES (?, ?)`, []any{key, value}
	if value == "" {
		query, args = `DELETE FROM metadata WHERE key = ?`, []any{key}
	}
	if _, err := db.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatalf("stamp %s %q: %v", key, value, err)
	}
}

// schemaVersionValue is version as the metadata records it, empty for none.
func schemaVersionValue(version int) string {
	if version == 0 {
		return ""
	}
	return strconv.Itoa(version)
}
