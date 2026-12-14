package doctor

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/leeovery/tick/internal/storage"
	_ "modernc.org/sqlite"
)

// setupTickDir creates a temp .tick directory and returns its path.
func setupTickDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	tickDir := filepath.Join(dir, ".tick")
	if err := os.Mkdir(tickDir, 0755); err != nil {
		t.Fatalf("failed to create .tick: %v", err)
	}
	return tickDir
}

// writeJSONL writes the given content to tasks.jsonl in the tick directory.
func writeJSONL(t *testing.T, tickDir string, content []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(tickDir, "tasks.jsonl"), content, 0644); err != nil {
		t.Fatalf("failed to write tasks.jsonl: %v", err)
	}
}

// createCacheWithHash creates a cache.db with a metadata table containing the given hash.
func createCacheWithHash(t *testing.T, tickDir string, hash string) {
	t.Helper()
	cachePath := filepath.Join(tickDir, "cache.db")
	db, err := sql.Open("sqlite", cachePath)
	if err != nil {
		t.Fatalf("failed to open cache.db: %v", err)
	}
	defer func() { _ = db.Close() }()

	if _, err := db.ExecContext(t.Context(), `CREATE TABLE IF NOT EXISTS metadata (key TEXT PRIMARY KEY, value TEXT)`); err != nil {
		t.Fatalf("failed to create metadata table: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), `INSERT INTO metadata (key, value) VALUES ('jsonl_hash', ?)`, hash); err != nil {
		t.Fatalf("failed to insert hash: %v", err)
	}
	setCacheSchemaVersion(t, db, storage.CurrentSchemaVersion())
}

// setCacheSchemaVersion records version as the cache's schema version, the
// way storage stores it.
func setCacheSchemaVersion(t *testing.T, db *sql.DB, version int) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), `INSERT OR REPLACE INTO metadata (key, value) VALUES ('schema_version', ?)`, strconv.Itoa(version)); err != nil {
		t.Fatalf("failed to set schema version: %v", err)
	}
}

// createCacheWithoutHash creates a cache.db with an empty metadata table (no jsonl_hash key).
func createCacheWithoutHash(t *testing.T, tickDir string) {
	t.Helper()
	cachePath := filepath.Join(tickDir, "cache.db")
	db, err := sql.Open("sqlite", cachePath)
	if err != nil {
		t.Fatalf("failed to open cache.db: %v", err)
	}
	defer func() { _ = db.Close() }()

	if _, err := db.ExecContext(t.Context(), `CREATE TABLE IF NOT EXISTS metadata (key TEXT PRIMARY KEY, value TEXT)`); err != nil {
		t.Fatalf("failed to create metadata table: %v", err)
	}
}

// computeTestHash returns the hex-encoded SHA256 hash of the given data.
func computeTestHash(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// scanOf returns a scan of tasks.jsonl in tickDir, as the runner takes one
// for the checks to share.
func scanOf(tickDir string) Scan {
	return ScanJSONLines(tickDir, nil)
}

// assertReadOnly verifies that tasks.jsonl is not modified by runCheck.
// It writes content to tasks.jsonl, reads the file before and after running the
// check, and fails the test if the file contents differ.
func assertReadOnly(t *testing.T, tickDir string, content []byte, runCheck func()) {
	t.Helper()
	writeJSONL(t, tickDir, content)

	jsonlPath := filepath.Join(tickDir, "tasks.jsonl")
	before, err := os.ReadFile(jsonlPath)
	if err != nil {
		t.Fatalf("failed to read tasks.jsonl before: %v", err)
	}

	runCheck()

	after, err := os.ReadFile(jsonlPath)
	if err != nil {
		t.Fatalf("failed to read tasks.jsonl after: %v", err)
	}
	if string(before) != string(after) {
		t.Error("tasks.jsonl was modified")
	}
}

func TestCacheStalenessCheck(t *testing.T) {
	t.Run("it returns passing result when tasks.jsonl and cache.db hashes match", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte(`{"id":"abc","title":"Test"}`)
		writeJSONL(t, tickDir, content)
		createCacheWithHash(t, tickDir, computeTestHash(content))

		check := &CacheStalenessCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if !results[0].Passed {
			t.Errorf("expected Passed true, got false; details: %s", results[0].Details)
		}
	})

	t.Run("it returns failing result with stale details when hashes do not match", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte(`{"id":"abc","title":"Test"}`)
		writeJSONL(t, tickDir, content)
		createCacheWithHash(t, tickDir, "stale-hash-value")

		check := &CacheStalenessCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if results[0].Passed {
			t.Error("expected Passed false for stale cache")
		}
		if results[0].Details != "cache.db is stale — hash mismatch between tasks.jsonl and cache" {
			t.Errorf("unexpected Details: %s", results[0].Details)
		}
	})

	t.Run("it judges the bytes the scan read, not tasks.jsonl as it stands after the read", func(t *testing.T) {
		read := []byte(`{"id":"abc","title":"Read"}` + "\n")
		written := []byte(`{"id":"abc","title":"Written since"}` + "\n")
		scanned := func(tickDir string) Scan {
			return ScanJSONLines(tickDir, func(string) (io.ReadCloser, error) {
				return io.NopCloser(bytes.NewReader(read)), nil
			})
		}
		tests := []struct {
			name       string
			cachedHash string
			wantPassed bool
		}{
			{"a cache built from the bytes read is fresh", computeTestHash(read), true},
			{"a cache built from the file on disk is stale", computeTestHash(written), false},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				tickDir := setupTickDir(t)
				writeJSONL(t, tickDir, written)
				createCacheWithHash(t, tickDir, tt.cachedHash)

				results := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scanned(tickDir))

				if len(results) != 1 || results[0].Passed != tt.wantPassed {
					t.Errorf("results = %+v, want one result with Passed %v", results, tt.wantPassed)
				}
			})
		}
	})

	t.Run("it returns failing result when cache.db does not exist", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(`{"id":"abc"}`))

		check := &CacheStalenessCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if results[0].Passed {
			t.Error("expected Passed false when cache.db missing")
		}
		if results[0].Details != "cache.db not found — cache has not been built" {
			t.Errorf("unexpected Details: %s", results[0].Details)
		}
	})

	t.Run("it returns failing result when tasks.jsonl does not exist", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// No tasks.jsonl created

		check := &CacheStalenessCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if results[0].Passed {
			t.Error("expected Passed false when tasks.jsonl missing")
		}
		if results[0].Suggestion != "Run tick init or verify .tick directory" {
			t.Errorf("unexpected Suggestion: %s", results[0].Suggestion)
		}
	})

	t.Run("it returns failing result when metadata table has no jsonl_hash key", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(`{"id":"abc"}`))
		createCacheWithoutHash(t, tickDir)

		check := &CacheStalenessCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if results[0].Passed {
			t.Error("expected Passed false when jsonl_hash key missing")
		}
		if results[0].Details != "cache.db is stale — hash mismatch between tasks.jsonl and cache" {
			t.Errorf("unexpected Details: %s", results[0].Details)
		}
	})

	t.Run("it returns passing result for empty tasks.jsonl with matching hash", func(t *testing.T) {
		tickDir := setupTickDir(t)
		emptyContent := []byte{}
		writeJSONL(t, tickDir, emptyContent)
		// SHA256 of empty content: e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855
		createCacheWithHash(t, tickDir, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")

		check := &CacheStalenessCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if !results[0].Passed {
			t.Errorf("expected Passed true for empty tasks.jsonl with matching hash; details: %s", results[0].Details)
		}
	})

	t.Run("it suggests Run tick rebuild to refresh cache when cache is stale", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(`{"id":"tick-aaa111","title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`))
		createCacheWithHash(t, tickDir, "wrong-hash")

		check := &CacheStalenessCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		expected := "Run tick rebuild to refresh cache"
		if results[0].Suggestion != expected {
			t.Errorf("expected Suggestion %q, got %q", expected, results[0].Suggestion)
		}
	})

	t.Run("it suggests Run tick rebuild to refresh cache when cache.db is missing", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(`{"id":"tick-aaa111","title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`))

		check := &CacheStalenessCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		expected := "Run tick rebuild to refresh cache"
		if results[0].Suggestion != expected {
			t.Errorf("expected Suggestion %q, got %q", expected, results[0].Suggestion)
		}
	})

	t.Run("it uses CheckResult Name Cache for all results", func(t *testing.T) {
		tests := []struct {
			name string
			seed func(t *testing.T) string
		}{
			{
				name: "passing",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					content := []byte(`{"id":"abc"}`)
					writeJSONL(t, tickDir, content)
					createCacheWithHash(t, tickDir, computeTestHash(content))
					return tickDir
				},
			},
			{
				name: "stale hash",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(`{"id":"abc"}`))
					createCacheWithHash(t, tickDir, "wrong")
					return tickDir
				},
			},
			{
				name: "missing cache.db",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(`{"id":"abc"}`))
					return tickDir
				},
			},
			{
				name: "missing tasks.jsonl",
				seed: func(t *testing.T) string {
					return setupTickDir(t)
				},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				tickDir := tc.seed(t)
				check := &CacheStalenessCheck{}
				results := check.Run(t.Context(), tickDir, scanOf(tickDir))

				if len(results) != 1 {
					t.Fatalf("expected 1 result, got %d", len(results))
				}
				if results[0].Name != "Cache" {
					t.Errorf("expected Name %q, got %q", "Cache", results[0].Name)
				}
			})
		}
	})

	t.Run("it uses SeverityError for all failure cases", func(t *testing.T) {
		tests := []struct {
			name string
			seed func(t *testing.T) string
		}{
			{
				name: "stale hash",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(`{"id":"abc"}`))
					createCacheWithHash(t, tickDir, "wrong")
					return tickDir
				},
			},
			{
				name: "missing cache.db",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(`{"id":"abc"}`))
					return tickDir
				},
			},
			{
				name: "missing tasks.jsonl",
				seed: func(t *testing.T) string {
					return setupTickDir(t)
				},
			},
			{
				name: "missing jsonl_hash key",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(`{"id":"abc"}`))
					createCacheWithoutHash(t, tickDir)
					return tickDir
				},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				tickDir := tc.seed(t)
				check := &CacheStalenessCheck{}
				results := check.Run(t.Context(), tickDir, scanOf(tickDir))

				if len(results) != 1 {
					t.Fatalf("expected 1 result, got %d", len(results))
				}
				if results[0].Passed {
					t.Error("expected Passed false for failure case")
				}
				if results[0].Severity != SeverityError {
					t.Errorf("expected Severity %q, got %q", SeverityError, results[0].Severity)
				}
			})
		}
	})

	t.Run("it does not modify tasks.jsonl or cache.db (read-only verification)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte(`{"id":"abc","title":"Test"}`)
		writeJSONL(t, tickDir, content)
		createCacheWithHash(t, tickDir, computeTestHash(content))

		jsonlPath := filepath.Join(tickDir, "tasks.jsonl")
		cachePath := filepath.Join(tickDir, "cache.db")

		jsonlBefore, err := os.ReadFile(jsonlPath)
		if err != nil {
			t.Fatalf("failed to read tasks.jsonl before check: %v", err)
		}
		cacheBefore, err := os.ReadFile(cachePath)
		if err != nil {
			t.Fatalf("failed to read cache.db before check: %v", err)
		}

		check := &CacheStalenessCheck{}
		check.Run(t.Context(), tickDir, scanOf(tickDir))

		jsonlAfter, err := os.ReadFile(jsonlPath)
		if err != nil {
			t.Fatalf("failed to read tasks.jsonl after check: %v", err)
		}
		cacheAfter, err := os.ReadFile(cachePath)
		if err != nil {
			t.Fatalf("failed to read cache.db after check: %v", err)
		}

		if string(jsonlBefore) != string(jsonlAfter) {
			t.Error("tasks.jsonl was modified by the check")
		}
		if string(cacheBefore) != string(cacheAfter) {
			t.Error("cache.db was modified by the check")
		}
	})

	t.Run("it returns exactly one CheckResult (single result, not multiple)", func(t *testing.T) {
		tests := []struct {
			name string
			seed func(t *testing.T) string
		}{
			{
				name: "passing",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					content := []byte(`{"id":"abc"}`)
					writeJSONL(t, tickDir, content)
					createCacheWithHash(t, tickDir, computeTestHash(content))
					return tickDir
				},
			},
			{
				name: "stale",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(`{"id":"abc"}`))
					createCacheWithHash(t, tickDir, "wrong")
					return tickDir
				},
			},
			{
				name: "missing cache",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(`{"id":"abc"}`))
					return tickDir
				},
			},
			{
				name: "missing jsonl",
				seed: func(t *testing.T) string {
					return setupTickDir(t)
				},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				tickDir := tc.seed(t)
				check := &CacheStalenessCheck{}
				results := check.Run(t.Context(), tickDir, scanOf(tickDir))

				if len(results) != 1 {
					t.Errorf("expected exactly 1 result, got %d", len(results))
				}
			})
		}
	})

	t.Run("it handles corrupted cache.db without panicking", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(`{"id":"abc"}`))
		// Write invalid data as cache.db
		cachePath := filepath.Join(tickDir, "cache.db")
		if err := os.WriteFile(cachePath, []byte("not a sqlite database"), 0644); err != nil {
			t.Fatalf("failed to write corrupted cache.db: %v", err)
		}

		check := &CacheStalenessCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if results[0].Passed {
			t.Error("expected Passed false for corrupted cache.db")
		}
		if results[0].Severity != SeverityError {
			t.Errorf("expected SeverityError, got %q", results[0].Severity)
		}
	})

	t.Run("it returns failing result when tick directory is empty string", func(t *testing.T) {
		check := &CacheStalenessCheck{}
		results := check.Run(t.Context(), "", scanOf(""))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if results[0].Passed {
			t.Error("expected Passed false when tick directory is empty")
		}
		if results[0].Severity != SeverityError {
			t.Errorf("expected SeverityError, got %q", results[0].Severity)
		}
		if results[0].Name != "Cache" {
			t.Errorf("expected Name %q, got %q", "Cache", results[0].Name)
		}
	})

	t.Run("it handles cache.db with no metadata table", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(`{"id":"abc"}`))
		// Create a valid SQLite file but without metadata table
		cachePath := filepath.Join(tickDir, "cache.db")
		db, err := sql.Open("sqlite", cachePath)
		if err != nil {
			t.Fatalf("failed to open cache.db: %v", err)
		}
		if _, err := db.ExecContext(t.Context(), `CREATE TABLE tasks (id TEXT)`); err != nil {
			t.Fatalf("failed to create tasks table: %v", err)
		}
		if err := db.Close(); err != nil {
			t.Fatalf("db.Close: %v", err)
		}

		check := &CacheStalenessCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if results[0].Passed {
			t.Error("expected Passed false when metadata table missing")
		}
		if results[0].Details != "cache.db is stale — hash mismatch between tasks.jsonl and cache" {
			t.Errorf("unexpected Details: %s", results[0].Details)
		}
	})
}

func TestCacheStalenessCheckReadsAnOldSchemaCacheAsStale(t *testing.T) {
	tests := []struct {
		name string
		seed func(t *testing.T, db *sql.DB)
	}{
		{
			name: "an older schema version",
			seed: func(t *testing.T, db *sql.DB) {
				setCacheSchemaVersion(t, db, storage.CurrentSchemaVersion()-1)
			},
		},
		{
			name: "no schema version",
			seed: func(t *testing.T, db *sql.DB) {
				if _, err := db.ExecContext(t.Context(), `DELETE FROM metadata WHERE key = 'schema_version'`); err != nil {
					t.Fatalf("failed to delete schema version: %v", err)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tickDir := setupTickDir(t)
			content := []byte(`{"id":"tick-aaa111","title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n")
			writeJSONL(t, tickDir, content)
			createCacheWithHash(t, tickDir, computeTestHash(content))
			db, err := sql.Open("sqlite", filepath.Join(tickDir, "cache.db"))
			if err != nil {
				t.Fatalf("failed to open cache.db: %v", err)
			}
			tt.seed(t, db)
			_ = db.Close()

			results := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

			want := CheckResult{
				Name:       "Cache",
				Passed:     false,
				Severity:   SeverityError,
				Details:    "cache.db is stale — schema version mismatch between cache and tick",
				Suggestion: "Run tick rebuild to refresh cache",
			}
			if len(results) != 1 || results[0] != want {
				t.Errorf("Run on a cache with a matching hash and %s = %+v, want [%+v]", tt.name, results, want)
			}
		})
	}
}

func TestCacheStalenessCheckJudgesTheHashFirst(t *testing.T) {
	staleHash := CheckResult{
		Name:       "Cache",
		Passed:     false,
		Severity:   SeverityError,
		Details:    "cache.db is stale — hash mismatch between tasks.jsonl and cache",
		Suggestion: "Run tick rebuild to refresh cache",
	}
	content := []byte(`{"id":"tick-aaa111","title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n")

	t.Run("it reports the hash mismatch when the hash is stale and the schema version old", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, content)
		createCacheWithHash(t, tickDir, "stale")
		db, err := sql.Open("sqlite", filepath.Join(tickDir, "cache.db"))
		if err != nil {
			t.Fatalf("failed to open cache.db: %v", err)
		}
		setCacheSchemaVersion(t, db, storage.CurrentSchemaVersion()-1)
		_ = db.Close()

		results := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))
		if len(results) != 1 || results[0] != staleHash {
			t.Errorf("Run = %+v, want [%+v]", results, staleHash)
		}
	})

	t.Run("it reports the hash mismatch for a cache recording no hash, whatever the read's hash", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, content)
		createCacheWithoutHash(t, tickDir)
		scan := scanOf(tickDir)
		scan.Hash = ""

		results := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scan)
		if len(results) != 1 || results[0] != staleHash {
			t.Errorf("Run with an empty read hash = %+v, want [%+v]", results, staleHash)
		}
	})
}

func TestCacheStalenessCheckWhileALineFailsToLoad(t *testing.T) {
	const (
		loadable    = `{"id":"tick-aaa111","title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
		fixAdvice   = "Fix the tasks.jsonl lines the JSONL syntax check names, then run tick doctor again"
		staleDetail = "cache.db is stale — hash mismatch between tasks.jsonl and cache"
	)
	content := []byte(loadable + "\nnull\n")

	t.Run("it passes when the stored hash matches the file bytes, the failing line included", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, content)
		createCacheWithHash(t, tickDir, computeTestHash(content))

		results := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

		want := []CheckResult{{Name: "Cache", Passed: true}}
		if len(results) != 1 || results[0] != want[0] {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it keeps the verdict and details it gives today and changes only the suggestion", func(t *testing.T) {
		tests := []struct {
			name    string
			seed    func(t *testing.T, tickDir string)
			details string
		}{
			{
				name:    "stale hash",
				seed:    func(t *testing.T, tickDir string) { createCacheWithHash(t, tickDir, "stale-hash") },
				details: staleDetail,
			},
			{name: "no jsonl_hash key", seed: createCacheWithoutHash, details: staleDetail},
			{name: "no cache.db", seed: func(*testing.T, string) {}, details: "cache.db not found — cache has not been built"},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				tickDir := setupTickDir(t)
				writeJSONL(t, tickDir, content)
				tc.seed(t, tickDir)

				results := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

				want := CheckResult{Name: "Cache", Passed: false, Severity: SeverityError, Details: tc.details, Suggestion: fixAdvice}
				if len(results) != 1 || results[0] != want {
					t.Errorf("results = %+v, want [%+v]", results, want)
				}
			})
		}
	})

	t.Run("it keeps the rebuild advice when every line loads", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(loadable+"\n"))
		createCacheWithHash(t, tickDir, "stale-hash")

		results := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 || results[0].Suggestion != "Run tick rebuild to refresh cache" {
			t.Errorf("results = %+v, want the rebuild suggestion", results)
		}
	})
}

func TestCacheStalenessCheckAsksInTheOrderTheStoreRefuses(t *testing.T) {
	line := func(id, seq string) string {
		return `{"id":"` + id + `","title":"T","status":"open","priority":2,` + seq + `"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
	}
	noRoom := line("tick-aaa111", `"seq":`+strconv.Itoa(math.MaxInt-1)+`,`) + line("tick-bbb222", "")
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{"a line that fails to load before a shared ID", noRoom + line("tick-bbb222", "") + "null\n",
			"Fix the tasks.jsonl lines the JSONL syntax check names, then run tick doctor again"},
		{"a shared ID before a seq with no room", noRoom + line("tick-bbb222", ""),
			"Fix the IDs the ID uniqueness check names, then run tick doctor again"},
		{"a seq with no room", noRoom,
			"Fix the seq the Sequence room check names, then run tick doctor again"},
	}
	for _, tt := range tests {
		t.Run("it points at "+tt.name, func(t *testing.T) {
			tickDir := setupTickDir(t)
			writeJSONL(t, tickDir, []byte(tt.content))
			createCacheWithHash(t, tickDir, "stale-hash")

			results := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

			if len(results) != 1 || results[0].Suggestion != tt.want {
				t.Errorf("results = %+v, want the suggestion %q", results, tt.want)
			}
		})
	}
}
