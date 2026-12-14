package doctor

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/storage/storagetest"
	"github.com/leeovery/tick/internal/task"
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

// jsonlOf is tasks as the store writes them to tasks.jsonl, a line each.
func jsonlOf(t *testing.T, tasks ...task.Task) string {
	t.Helper()
	data, err := storage.MarshalJSONL(tasks)
	if err != nil {
		t.Fatalf("marshal tasks: %v", err)
	}
	return string(data)
}

// writeCacheStamp writes the tick directory's cache.db, recording stamp.
func writeCacheStamp(t *testing.T, tickDir string, stamp storage.CacheStamp) {
	t.Helper()
	storagetest.WriteStampedEmptyCache(t, filepath.Join(tickDir, "cache.db"), stamp)
}

// createCacheWithHash writes a cache.db recording hash, built for the current
// schema version.
func createCacheWithHash(t *testing.T, tickDir string, hash string) {
	t.Helper()
	writeCacheStamp(t, tickDir, storage.CacheStamp{Hash: hash, SchemaVersion: storage.CurrentSchemaVersion()})
}

// createCacheWithoutHash writes a cache.db recording no hash and no schema
// version.
func createCacheWithoutHash(t *testing.T, tickDir string) {
	t.Helper()
	writeCacheStamp(t, tickDir, storage.CacheStamp{})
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

// The results the cache staleness check gives, each its whole verdict.
var (
	freshCache = CheckResult{Name: "Cache", Passed: true}
	staleHash  = CheckResult{
		Name:       "Cache",
		Severity:   SeverityError,
		Details:    "cache.db is stale — hash mismatch between tasks.jsonl and cache",
		Suggestion: "Run tick rebuild to refresh cache",
	}
	staleSchema = CheckResult{
		Name:       "Cache",
		Severity:   SeverityError,
		Details:    "cache.db is stale — schema version mismatch between cache and tick",
		Suggestion: "Run tick rebuild to refresh cache",
	}
	noCache = CheckResult{
		Name:       "Cache",
		Severity:   SeverityError,
		Details:    "cache.db not found — cache has not been built",
		Suggestion: "Run tick rebuild to refresh cache",
	}
	noTasksFile = CheckResult{
		Name:       "Cache",
		Severity:   SeverityError,
		Details:    "tasks.jsonl not found",
		Suggestion: "Run tick init or verify .tick directory",
	}
)

func TestCacheStalenessCheck(t *testing.T) {
	const loadable = `{"id":"tick-aaa111","title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
	content := []byte(`{"id":"abc","title":"Test"}`)
	tests := []struct {
		name string
		seed func(t *testing.T) string
		want CheckResult
	}{
		{
			name: "it passes when tasks.jsonl and cache.db hashes match",
			seed: func(t *testing.T) string {
				tickDir := setupTickDir(t)
				writeJSONL(t, tickDir, content)
				createCacheWithHash(t, tickDir, computeTestHash(content))
				return tickDir
			},
			want: freshCache,
		},
		{
			name: "it passes an empty tasks.jsonl with a matching hash",
			seed: func(t *testing.T) string {
				tickDir := setupTickDir(t)
				writeJSONL(t, tickDir, nil)
				createCacheWithHash(t, tickDir, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")
				return tickDir
			},
			want: freshCache,
		},
		{
			name: "it fails a hash mismatch as stale, advising a rebuild",
			seed: func(t *testing.T) string {
				tickDir := setupTickDir(t)
				writeJSONL(t, tickDir, []byte(loadable))
				createCacheWithHash(t, tickDir, "stale-hash-value")
				return tickDir
			},
			want: staleHash,
		},
		{
			name: "it fails a cache recording no jsonl_hash as stale",
			seed: func(t *testing.T) string {
				tickDir := setupTickDir(t)
				writeJSONL(t, tickDir, []byte(loadable))
				createCacheWithoutHash(t, tickDir)
				return tickDir
			},
			want: staleHash,
		},
		{
			name: "it fails a cache.db it cannot read as stale",
			seed: func(t *testing.T) string {
				tickDir := setupTickDir(t)
				writeJSONL(t, tickDir, []byte(loadable))
				if err := os.WriteFile(filepath.Join(tickDir, "cache.db"), []byte("not a sqlite database"), 0644); err != nil {
					t.Fatalf("failed to write corrupted cache.db: %v", err)
				}
				return tickDir
			},
			want: staleHash,
		},
		{
			name: "it fails a missing cache.db, advising a rebuild",
			seed: func(t *testing.T) string {
				tickDir := setupTickDir(t)
				writeJSONL(t, tickDir, []byte(loadable))
				return tickDir
			},
			want: noCache,
		},
		{
			name: "it fails a missing tasks.jsonl, advising init",
			seed: setupTickDir,
			want: noTasksFile,
		},
		{
			name: "it fails an empty tick directory as having no tasks.jsonl",
			seed: func(*testing.T) string { return "" },
			want: noTasksFile,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tickDir := tt.seed(t)

			got := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

			if want := []CheckResult{tt.want}; !reflect.DeepEqual(got, want) {
				t.Errorf("Run(%q) = %+v, want %+v", tickDir, got, want)
			}
		})
	}
}

func TestCacheStalenessCheckJudgesTheBytesTheScanRead(t *testing.T) {
	line := func(title string) []byte {
		return []byte(`{"id":"tick-aaa111","title":"` + title + `","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n")
	}
	read, written := line("Read"), line("Written since")
	scanned := func(tickDir string) Scan {
		return ScanJSONLines(tickDir, func(string) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(read)), nil
		})
	}
	tests := []struct {
		name       string
		cachedHash string
		want       CheckResult
	}{
		{"a cache built from the bytes read is fresh", computeTestHash(read), freshCache},
		{"a cache built from the file on disk is stale", computeTestHash(written), staleHash},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tickDir := setupTickDir(t)
			writeJSONL(t, tickDir, written)
			createCacheWithHash(t, tickDir, tt.cachedHash)

			got := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scanned(tickDir))

			if want := []CheckResult{tt.want}; !reflect.DeepEqual(got, want) {
				t.Errorf("Run over a scan read before tasks.jsonl changed = %+v, want %+v", got, want)
			}
		})
	}
}

func TestCacheStalenessCheckChangesNothing(t *testing.T) {
	tickDir := setupTickDir(t)
	content := []byte(`{"id":"abc","title":"Test"}`)
	writeJSONL(t, tickDir, content)
	createCacheWithHash(t, tickDir, computeTestHash(content))
	paths := []string{filepath.Join(tickDir, "tasks.jsonl"), filepath.Join(tickDir, "cache.db")}
	before := make([][]byte, len(paths))
	for i, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read %s before the check: %v", path, err)
		}
		before[i] = data
	}

	(&CacheStalenessCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

	for i, path := range paths {
		after, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read %s after the check: %v", path, err)
		}
		if !bytes.Equal(after, before[i]) {
			t.Errorf("Run changed %s", filepath.Base(path))
		}
	}
}

func TestCacheStalenessCheckReadsAnOldSchemaCacheAsStale(t *testing.T) {
	tests := []struct {
		name    string
		version int
	}{
		{"an older schema version", storage.CurrentSchemaVersion() - 1},
		{"no schema version", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tickDir := setupTickDir(t)
			content := []byte(`{"id":"tick-aaa111","title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n")
			writeJSONL(t, tickDir, content)
			writeCacheStamp(t, tickDir, storage.CacheStamp{Hash: computeTestHash(content), SchemaVersion: tt.version})

			got := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

			if want := []CheckResult{staleSchema}; !reflect.DeepEqual(got, want) {
				t.Errorf("Run on a cache with a matching hash and %s = %+v, want %+v", tt.name, got, want)
			}
		})
	}
}

func TestCacheStalenessCheckJudgesTheHashFirst(t *testing.T) {
	content := []byte(`{"id":"tick-aaa111","title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n")

	t.Run("it reports the hash mismatch when the hash is stale and the schema version old", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, content)
		writeCacheStamp(t, tickDir, storage.CacheStamp{Hash: "stale", SchemaVersion: storage.CurrentSchemaVersion() - 1})

		got := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

		if want := []CheckResult{staleHash}; !reflect.DeepEqual(got, want) {
			t.Errorf("Run = %+v, want %+v", got, want)
		}
	})

	t.Run("it reports the hash mismatch for a cache recording no hash, whatever the read's hash", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, content)
		createCacheWithoutHash(t, tickDir)
		scan := scanOf(tickDir)
		scan.Hash = ""

		got := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scan)

		if want := []CheckResult{staleHash}; !reflect.DeepEqual(got, want) {
			t.Errorf("Run with an empty read hash = %+v, want %+v", got, want)
		}
	})
}

func TestCacheStalenessCheckWhileALineFailsToLoad(t *testing.T) {
	const (
		loadable  = `{"id":"tick-aaa111","title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
		fixAdvice = "Fix the tasks.jsonl lines the JSONL syntax check names, then run tick doctor again"
	)
	content := []byte(loadable + "\nnull\n")

	t.Run("it passes when the stored hash matches the file bytes, the failing line included", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, content)
		createCacheWithHash(t, tickDir, computeTestHash(content))

		got := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

		if want := []CheckResult{freshCache}; !reflect.DeepEqual(got, want) {
			t.Errorf("Run = %+v, want %+v", got, want)
		}
	})

	t.Run("it keeps the verdict and details it gives today and changes only the suggestion", func(t *testing.T) {
		tests := []struct {
			name  string
			seed  func(t *testing.T, tickDir string)
			today CheckResult
		}{
			{
				name:  "stale hash",
				seed:  func(t *testing.T, tickDir string) { createCacheWithHash(t, tickDir, "stale-hash") },
				today: staleHash,
			},
			{name: "no jsonl_hash key", seed: createCacheWithoutHash, today: staleHash},
			{name: "no cache.db", seed: func(*testing.T, string) {}, today: noCache},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				tickDir := setupTickDir(t)
				writeJSONL(t, tickDir, content)
				tt.seed(t, tickDir)

				got := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

				want := tt.today
				want.Suggestion = fixAdvice
				if !reflect.DeepEqual(got, []CheckResult{want}) {
					t.Errorf("Run = %+v, want [%+v]", got, want)
				}
			})
		}
	})

	t.Run("it keeps the rebuild advice when every line loads", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(loadable+"\n"))
		createCacheWithHash(t, tickDir, "stale-hash")

		got := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

		if want := []CheckResult{staleHash}; !reflect.DeepEqual(got, want) {
			t.Errorf("Run = %+v, want %+v", got, want)
		}
	})
}

func TestCacheStalenessCheckAsksInTheOrderTheStoreRefuses(t *testing.T) {
	line := func(id, seq string) string {
		return `{"id":"` + id + `","title":"T","status":"open","priority":2,` + seq + `"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
	}
	noRoom := line("tick-aaa111", `"seq":`+strconv.Itoa(math.MaxInt-1)+`,`) + line("tick-bbb222", "")
	tests := []struct {
		name           string
		content        string
		wantSuggestion string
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

			got := (&CacheStalenessCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

			want := staleHash
			want.Suggestion = tt.wantSuggestion
			if !reflect.DeepEqual(got, []CheckResult{want}) {
				t.Errorf("Run = %+v, want [%+v]", got, want)
			}
		})
	}
}
