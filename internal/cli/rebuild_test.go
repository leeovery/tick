package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/gofrs/flock"
	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

// assertCacheStamp fails the test unless the project's cache.db records the
// hash of tasks.jsonl as it stands and the current schema version: a cache
// the store reads as fresh, rather than rebuilding it.
func assertCacheStamp(t *testing.T, tickDir string) {
	t.Helper()
	jsonl, err := os.ReadFile(filepath.Join(tickDir, "tasks.jsonl"))
	if err != nil {
		t.Fatalf("failed to read tasks.jsonl: %v", err)
	}
	hash := sha256.Sum256(jsonl)
	want := storage.CacheStamp{Hash: hex.EncodeToString(hash[:]), SchemaVersion: storage.CurrentSchemaVersion()}
	got, err := storage.ReadCacheStamp(t.Context(), filepath.Join(tickDir, "cache.db"))
	if err != nil || got != want {
		t.Fatalf("ReadCacheStamp = %+v, %v; want %+v, nil", got, err, want)
	}
}

// assertCacheHolds fails the test unless the project's cache.db is fresh and
// holds the tasks ids, and no others: a list over a fresh cache reads it as
// it stands.
func assertCacheHolds(t *testing.T, dir, tickDir string, ids ...string) {
	t.Helper()
	assertCacheStamp(t, tickDir)
	got := listedIDs(t, dir, "list")
	slices.Sort(got)
	if !slices.Equal(got, ids) {
		t.Errorf("list over the rebuilt cache = %v, want %v", got, ids)
	}
}

func TestRebuild(t *testing.T) {
	now := tasktest.Built

	t.Run("it rebuilds cache from JSONL", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task one")),
			tasktest.New(
				"tick-bbb222",
				tasktest.Titled("Task two"),
				tasktest.Done(),
				tasktest.Prioritised(1),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		stdout := runTickOK(t, dir, "rebuild")

		if want := "Cache rebuilt: 2 tasks\n"; stdout != want {
			t.Errorf("rebuild stdout = %q, want %q", stdout, want)
		}
		assertCacheHolds(t, dir, tickDir, "tick-aaa111", "tick-bbb222")
	})

	t.Run("it handles missing cache.db (fresh build)", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task one")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		// Ensure no cache.db exists.
		cachePath := filepath.Join(tickDir, "cache.db")
		_ = os.Remove(cachePath)
		if _, err := os.Stat(cachePath); !errors.Is(err, fs.ErrNotExist) {
			t.Fatal("cache.db should not exist before rebuild")
		}

		stdout := runTickOK(t, dir, "rebuild")

		if want := "Cache rebuilt: 1 tasks\n"; stdout != want {
			t.Errorf("rebuild stdout = %q, want %q", stdout, want)
		}
		assertCacheHolds(t, dir, tickDir, "tick-aaa111")
	})

	t.Run("it overwrites valid existing cache", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task one")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		runTickOK(t, dir, "rebuild")

		// Add another task to JSONL.
		tasks = append(tasks, tasktest.New(
			"tick-bbb222",
			tasktest.Titled("Task two"),
			tasktest.Prioritised(1),
			tasktest.CreatedAt(now.Add(time.Second)),
		))
		jsonlPath := filepath.Join(tickDir, "tasks.jsonl")
		data, err := storage.MarshalJSONL(tasks)
		if err != nil {
			t.Fatalf("failed to marshal tasks: %v", err)
		}
		if err := os.WriteFile(jsonlPath, data, 0644); err != nil {
			t.Fatalf("failed to write tasks.jsonl: %v", err)
		}

		runTickOK(t, dir, "rebuild")

		assertCacheHolds(t, dir, tickDir, "tick-aaa111", "tick-bbb222")
	})

	t.Run("it updates hash in metadata table after rebuild", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task one")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		runTickOK(t, dir, "rebuild")

		assertCacheStamp(t, tickDir)
	})

	t.Run("it acquires exclusive lock during rebuild", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task one")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		// Hold the lock to simulate concurrent access.
		lockPath := filepath.Join(tickDir, "lock")
		fl := flock.New(lockPath)
		locked, err := fl.TryLock()
		if err != nil || !locked {
			t.Fatalf("failed to acquire test lock: %v", err)
		}
		defer func() { _ = fl.Unlock() }()

		// Rebuild should fail because the lock is held.
		_, stderr, exitCode := runTick(t, dir, "rebuild")
		if exitCode != 1 {
			t.Errorf("rebuild under a held lock exit code = %d, want 1", exitCode)
		}
		if want := "Error: could not acquire lock on .tick/lock - another process may be using tick\n"; stderr != want {
			t.Errorf("rebuild under a held lock stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it outputs confirmation message with task count", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task one")),
			tasktest.New(
				"tick-bbb222",
				tasktest.Titled("Task two"),
				tasktest.Prioritised(1),
				tasktest.CreatedAt(now.Add(time.Second)),
			),
			tasktest.New(
				"tick-ccc333",
				tasktest.Titled("Task three"),
				tasktest.Done(),
				tasktest.CreatedAt(now.Add(2*time.Second)),
			),
		}
		dir, _ := setupTickProjectWithTasks(t, tasks)

		stdout := runTickOK(t, dir, "rebuild")

		if want := "Cache rebuilt: 3 tasks\n"; stdout != want {
			t.Errorf("rebuild stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("it suppresses output with --quiet", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task one")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		stdout := runTickOK(t, dir, "rebuild", "--quiet")

		if stdout != "" {
			t.Errorf("rebuild --quiet stdout = %q, want none", stdout)
		}
		assertCacheHolds(t, dir, tickDir, "tick-aaa111")
	})

	t.Run("it logs rebuild steps with --verbose", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task one")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		stdout, stderr, exitCode := runTick(t, dir, "rebuild", "--verbose")

		if exitCode != 0 {
			t.Fatalf("rebuild --verbose exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		// The store is read before the cache is touched.
		wantStderr := "verbose: format resolved: toon\n" +
			"verbose: using " + tickDir + "\n" +
			"verbose: acquiring exclusive lock\n" +
			"verbose: lock acquired\n" +
			"verbose: reading JSONL\n" +
			"verbose: deleting cache.db\n" +
			"verbose: rebuilding cache with 1 tasks\n" +
			"verbose: hash updated\n" +
			"verbose: lock released\n"
		if stderr != wantStderr {
			t.Errorf("rebuild --verbose stderr = %q, want %q", stderr, wantStderr)
		}
		if want := "Cache rebuilt: 1 tasks\n"; stdout != want {
			t.Errorf("rebuild --verbose stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("it exits 1 and leaves cache.db unchanged when tasks.jsonl fails to parse", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task one")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		if _, stderr, exitCode := runTick(t, dir, "rebuild"); exitCode != 0 {
			t.Fatalf("initial rebuild exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		cachePath := filepath.Join(tickDir, "cache.db")
		before, err := os.ReadFile(cachePath)
		if err != nil {
			t.Fatalf("failed to read cache.db: %v", err)
		}

		// Hand-edit a wrong-typed field onto line 2.
		broken := `{"id":"tick-aaa111","title":"Task one","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n" +
			`{"id":"tick-bbb222","title":"Task two","status":"open","priority":"high","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		if err := os.WriteFile(filepath.Join(tickDir, "tasks.jsonl"), []byte(broken), 0644); err != nil {
			t.Fatalf("failed to write tasks.jsonl: %v", err)
		}

		stdout, stderr, exitCode := runTick(t, dir, "rebuild")
		if exitCode != 1 {
			t.Fatalf("rebuild exit code = %d, want 1; stderr = %q", exitCode, stderr)
		}
		if want := "Error: could not parse tasks.jsonl: line 2 (tick-bbb222): json: cannot unmarshal string into Go struct field taskJSON.priority of type int\n"; stderr != want {
			t.Errorf("rebuild stderr = %q, want %q", stderr, want)
		}
		if stdout != "" {
			t.Errorf("rebuild stdout = %q, want none on failure", stdout)
		}

		after, err := os.ReadFile(cachePath)
		if err != nil {
			t.Fatalf("cache.db should survive a failed rebuild: %v", err)
		}
		if !bytes.Equal(before, after) {
			t.Error("cache.db changed after a failed rebuild, want byte-for-byte unchanged")
		}
	})

	t.Run("it replaces a corrupt cache.db and the rebuilt cache answers queries", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task one")),
		}
		dir, tickDir := setupTickProjectWithTasks(t, tasks)

		cachePath := filepath.Join(tickDir, "cache.db")
		if err := os.WriteFile(cachePath, []byte("not a sqlite database"), 0644); err != nil {
			t.Fatalf("failed to write corrupt cache.db: %v", err)
		}

		runTickOK(t, dir, "rebuild")

		assertCacheHolds(t, dir, tickDir, "tick-aaa111")
	})

	t.Run("it handles empty JSONL with 0 tasks rebuilt", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)

		stdout := runTickOK(t, dir, "rebuild")

		if want := "Cache rebuilt: 0 tasks\n"; stdout != want {
			t.Errorf("rebuild stdout = %q, want %q", stdout, want)
		}
		assertCacheHolds(t, dir, tickDir)
	})
}
