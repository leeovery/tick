package doctor

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/leeovery/tick/internal/storage"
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
func (c *CacheStalenessCheck) Run(ctx context.Context, tickDir string, scan Scan) []CheckResult {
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

	// A cache that cannot be read, or records no hash, stamps none: stale,
	// whatever the read's hash.
	stamp, err := storage.ReadCacheStamp(ctx, cachePath)
	if stamp.Hash == "" || stamp.Hash != scan.Hash {
		return staleResult(scan, staleHashDetail)
	}
	if err != nil || stamp.SchemaVersion != storage.CurrentSchemaVersion() {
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
