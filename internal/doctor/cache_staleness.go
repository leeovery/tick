package doctor

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/leeovery/tick/internal/storage"
	_ "modernc.org/sqlite"
)

const (
	staleHashDetail   = "cache.db is stale — hash mismatch between tasks.jsonl and cache"
	staleSchemaDetail = "cache.db is stale — schema version mismatch between cache and tick"
)

// CacheStalenessCheck verifies that the SQLite cache (cache.db) is in sync
// with the JSONL source of truth (tasks.jsonl) by comparing SHA256 content
// hashes, and that it was built for the schema version the store expects.
// It implements the Check interface and is read-only — it never modifies any files.
type CacheStalenessCheck struct{}

// Run executes the cache staleness check. It compares the hash of the bytes
// the scan read to the hash stored in cache.db's metadata table, so it judges
// the same read as every other check, then compares the stored schema version
// to the store's. A missing cache.db is reported even when the read stopped
// partway, as it needs no hash; a cache.db present then cannot be judged, and
// the read error stands in for the verdict.
func (c *CacheStalenessCheck) Run(tickDir string, scan Scan) []CheckResult {
	if scan.Err != nil && !errors.Is(scan.Err, errIncompleteRead) {
		return unreadableTasksResult("Cache", scan.Err)
	}
	cachePath := filepath.Join(tickDir, "cache.db")

	if _, err := os.Stat(cachePath); errors.Is(err, fs.ErrNotExist) {
		return []CheckResult{{
			Name:       "Cache",
			Passed:     false,
			Severity:   SeverityError,
			Details:    "cache.db not found — cache has not been built",
			Suggestion: refreshSuggestion(scan),
		}}
	}
	if scan.Err != nil {
		return unreadableTasksResult("Cache", scan.Err)
	}

	db, err := sql.Open("sqlite", fmt.Sprintf("file:%s?mode=ro", cachePath))
	if err != nil {
		return staleResult(scan, staleHashDetail)
	}
	defer db.Close()

	// Corrupted, missing table, missing key — treat as stale.
	if storedHash, err := queryStoredHash(db); err != nil || storedHash != scan.Hash {
		return staleResult(scan, staleHashDetail)
	}
	if v, err := storage.ReadSchemaVersion(db); err != nil || v != storage.CurrentSchemaVersion() {
		return staleResult(scan, staleSchemaDetail)
	}

	return []CheckResult{{
		Name:   "Cache",
		Passed: true,
	}}
}

// staleResult is the failure for a cache the store would rebuild, for the
// reason details gives.
func staleResult(scan Scan, details string) []CheckResult {
	return []CheckResult{{
		Name:       "Cache",
		Passed:     false,
		Severity:   SeverityError,
		Details:    details,
		Suggestion: refreshSuggestion(scan),
	}}
}

// refreshSuggestion advises a rebuild unless the store cannot load, in which
// case a rebuild fails the same way and what stops the load must be fixed
// first. It asks in the order the store refuses: the lines, the IDs, the seqs.
func refreshSuggestion(scan Scan) string {
	if errors.Is(scan.Err, errIncompleteRead) || len(loadFailures(scan.Lines)) > 0 {
		return "Fix the tasks.jsonl lines the JSONL syntax check names, then run tick doctor again"
	}
	if shared, ok := errors.AsType[*storage.SharedIDError](scan.sharedID()); ok {
		if shared.ID == "" {
			return "Fix the lines the ID format check names, then run tick doctor again"
		}
		return "Fix the IDs the ID uniqueness check names, then run tick doctor again"
	}
	if scan.seqRoom() != nil {
		return "Fix the seq the Sequence room check names, then run tick doctor again"
	}
	return "Run tick rebuild to refresh cache"
}

// queryStoredHash returns the jsonl_hash value from the cache's metadata
// table. It returns an error if the metadata table or the key is missing.
func queryStoredHash(db *sql.DB) (string, error) {
	var storedHash string
	if err := db.QueryRow("SELECT value FROM metadata WHERE key = 'jsonl_hash'").Scan(&storedHash); err != nil {
		return "", fmt.Errorf("query jsonl_hash: %w", err)
	}
	return storedHash, nil
}
