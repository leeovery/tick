package storage

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gofrs/flock"
	"github.com/leeovery/tick/internal/task"
)

// concurrentReaders is how many stores read one .tick/ at once. Each store
// opens .tick/lock for itself, and a flock lock belongs to the open file, not
// the process, so the stores exclude each other as tick processes do; SQLite
// shares its own locks out among one process's connections to a file as it
// does among processes.
const concurrentReaders = 8

// staleCache is a .tick/ whose cache.db a read must bring up to date: seed
// makes it and returns its path.
type staleCache struct {
	name string
	seed func(t *testing.T) string
}

// staleCaches are the caches a read rebuilds: one missing, one of another
// schema version, one built from another tasks.jsonl, and one corrupt.
func staleCaches() []staleCache {
	return []staleCache{
		{name: "no cache.db", seed: func(t *testing.T) string {
			return setupTickDirWithTasks(t, warningsTestTasks())
		}},
		{name: "a cache.db of another schema version", seed: func(t *testing.T) string {
			return builtCacheStore(t, `UPDATE metadata SET value = '3' WHERE key = 'schema_version'`)
		}},
		{name: "a cache.db built from another tasks.jsonl", seed: func(t *testing.T) string {
			tickDir := builtCacheStore(t)
			staleTasks(t, tickDir)
			return tickDir
		}},
		{name: "a corrupt cache.db", seed: func(t *testing.T) string {
			tickDir := setupTickDirWithTasks(t, warningsTestTasks())
			corruptCache(t, tickDir)
			return tickDir
		}},
	}
}

// listResult is what one reader's List returned.
type listResult struct {
	titles []string
	err    error
}

// listConcurrently runs List over tickDir from n stores at once, each its own
// Store as each tick process has, and returns what each returned.
func listConcurrently(t *testing.T, tickDir string, n int, opts ...StoreOption) []listResult {
	t.Helper()
	results := make([]listResult, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			store, err := NewStore(tickDir, opts...)
			if err != nil {
				results[i].err = err
				return
			}
			defer store.Close()
			<-start
			summaries, err := store.List(t.Context(), ListFilter{})
			titles := make([]string, len(summaries))
			for j, s := range summaries {
				titles[j] = s.Title
			}
			results[i] = listResult{titles: titles, err: err}
		})
	}
	close(start)
	wg.Wait()
	return results
}

// jsonlTitles is the titles of the tasks tasks.jsonl holds, in file order.
func jsonlTitles(t *testing.T, tickDir string) []string {
	t.Helper()
	tasks, err := ReadJSONL(filepath.Join(tickDir, "tasks.jsonl"))
	if err != nil {
		t.Fatalf("read tasks.jsonl: %v", err)
	}
	titles := make([]string, len(tasks))
	for i, tk := range tasks {
		titles[i] = tk.Title
	}
	return titles
}

// freshStamp is the stamp of a cache.db the store built from tickDir's
// tasks.jsonl as it stands.
func freshStamp(t *testing.T, tickDir string) CacheStamp {
	t.Helper()
	jsonl, err := os.ReadFile(filepath.Join(tickDir, "tasks.jsonl"))
	if err != nil {
		t.Fatalf("read tasks.jsonl: %v", err)
	}
	return CacheStamp{Hash: computeHash(jsonl), SchemaVersion: CurrentSchemaVersion()}
}

// cacheFile is what is at cache.db's path: whether there is a file, and its
// content.
type cacheFile struct {
	exists bool
	data   []byte
}

func (f cacheFile) equal(g cacheFile) bool {
	return f.exists == g.exists && bytes.Equal(f.data, g.data)
}

// readCacheFile reads what is at tickDir's cache.db path.
func readCacheFile(t *testing.T, tickDir string) cacheFile {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(tickDir, "cache.db"))
	if errors.Is(err, fs.ErrNotExist) {
		return cacheFile{}
	}
	if err != nil {
		t.Fatalf("read cache.db: %v", err)
	}
	return cacheFile{exists: true, data: data}
}

// holdSharedLock takes a shared lock on tickDir's .tick/lock, as another
// reader does, until the test ends.
func holdSharedLock(t *testing.T, tickDir string) {
	t.Helper()
	held := flock.New(filepath.Join(tickDir, "lock"))
	if err := held.RLock(); err != nil {
		t.Fatalf("hold a shared lock: %v", err)
	}
	t.Cleanup(func() { _ = held.Unlock() })
}

func TestConcurrentReadsAnswerFromAStaleCacheBroughtUpToDate(t *testing.T) {
	for _, tt := range staleCaches() {
		t.Run(tt.name, func(t *testing.T) {
			tickDir := tt.seed(t)
			want := jsonlTitles(t, tickDir)

			results := listConcurrently(t, tickDir, concurrentReaders)

			for i, r := range results {
				if r.err != nil || !slices.Equal(r.titles, want) {
					t.Errorf("reader %d of %d: List = %q, %v; want %q", i, concurrentReaders, r.titles, r.err, want)
				}
			}
			if got, err := ReadCacheStamp(t.Context(), filepath.Join(tickDir, "cache.db")); err != nil || got != freshStamp(t, tickDir) {
				t.Errorf("cache.db's stamp after the reads = %+v, %v; want %+v", got, err, freshStamp(t, tickDir))
			}
		})
	}
}

func TestConcurrentReadsRebuildAStaleCacheOnce(t *testing.T) {
	for _, tt := range staleCaches() {
		t.Run(tt.name, func(t *testing.T) {
			tickDir := tt.seed(t)
			var rebuilds atomic.Int64
			countRebuilds := WithVerbose(func(msg string) {
				if msg == "rebuilding cache from JSONL" {
					rebuilds.Add(1)
				}
			})

			listConcurrently(t, tickDir, concurrentReaders, countRebuilds)

			if got := rebuilds.Load(); got != 1 {
				t.Errorf("%d concurrent reads rebuilt cache.db %d times, want once", concurrentReaders, got)
			}
		})
	}
}

func TestReadOfAFreshCacheRunsBesideAnotherReader(t *testing.T) {
	tickDir := builtCacheStore(t)
	holdSharedLock(t, tickDir)
	store, err := NewStore(tickDir, WithLockTimeout(100*time.Millisecond))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer store.Close()

	summaries, err := store.List(t.Context(), ListFilter{})

	if err != nil || len(summaries) != 1 {
		t.Errorf("List of a fresh cache beside another reader = %v, %v; want its one task", summaries, err)
	}
}

func TestReadOfAStaleCacheWritesNothingUnderTheSharedLock(t *testing.T) {
	for _, tt := range staleCaches() {
		t.Run(tt.name, func(t *testing.T) {
			tickDir := tt.seed(t)
			before := readCacheFile(t, tickDir)
			holdSharedLock(t, tickDir)
			store, err := NewStore(tickDir, WithLockTimeout(100*time.Millisecond))
			if err != nil {
				t.Fatalf("NewStore: %v", err)
			}
			defer store.Close()

			_, err = store.List(t.Context(), ListFilter{})

			if err == nil || err.Error() != lockErrMsg {
				t.Errorf("List of a stale cache beside another reader = %v, want %q: it waits for the exclusive lock", err, lockErrMsg)
			}
			if after := readCacheFile(t, tickDir); !after.equal(before) {
				t.Errorf("cache.db after a read that waited for the exclusive lock: present %t, %d bytes; want it as it was, present %t, %d bytes",
					after.exists, len(after.data), before.exists, len(before.data))
			}
		})
	}
}

func TestReadInterruptedCheckingTheCacheAsksForNoExclusiveLock(t *testing.T) {
	tickDir := builtCacheStore(t)
	before := readCacheFile(t, tickDir)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var exclusive atomic.Bool
	var warnings []string
	store, err := NewStore(tickDir,
		WithVerbose(func(msg string) {
			switch msg {
			case "lock acquired":
				cancel()
			case "acquiring exclusive lock":
				exclusive.Store(true)
			}
		}),
		WithWarnings(func(msg string) { warnings = append(warnings, msg) }),
	)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer store.Close()

	err = store.query(ctx, noopQuery)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("query(interrupted checking the cache) = %v, want context.Canceled", err)
	}
	if exclusive.Load() || len(warnings) != 0 {
		t.Errorf("query(interrupted checking the cache) asked for the exclusive lock: %t, warned %q; want neither: the cache was interrupted, not stale", exclusive.Load(), warnings)
	}
	if after := readCacheFile(t, tickDir); !after.equal(before) {
		t.Error("cache.db changed under an interrupted read, want it as it was")
	}
}

func TestReadRebuildsTheCacheAtItsPathNotOneReplacedSinceItOpened(t *testing.T) {
	tickDir := builtCacheStore(t)
	store, err := NewStore(tickDir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer store.Close()
	if _, err := store.List(t.Context(), ListFilter{}); err != nil {
		t.Fatalf("List to open the cache: %v", err)
	}
	if err := os.Remove(filepath.Join(tickDir, "cache.db")); err != nil {
		t.Fatalf("remove cache.db, as another tick replacing it does: %v", err)
	}
	staleTasks(t, tickDir)

	summaries, err := store.List(t.Context(), ListFilter{})

	if err != nil || len(summaries) != 1 || summaries[0].Title != "Retitled" {
		t.Errorf("List after cache.db was replaced = %v, %v; want the one task, retitled", summaries, err)
	}
	if got, err := ReadCacheStamp(t.Context(), filepath.Join(tickDir, "cache.db")); err != nil || got != freshStamp(t, tickDir) {
		t.Errorf("cache.db's stamp after the read = %+v, %v; want %+v", got, err, freshStamp(t, tickDir))
	}
}

// holdCacheReadLock reads tickDir's cache.db as doctor does, holding no flock,
// inside a transaction it keeps open, so SQLite's read lock stays on the file
// until the returned release, or the test's end, gives it up.
func holdCacheReadLock(t *testing.T, tickDir string) (release func()) {
	t.Helper()
	db, err := sql.Open("sqlite", sqliteURI(filepath.Join(tickDir, "cache.db"), "mode=ro"))
	if err != nil {
		t.Fatalf("open cache.db: %v", err)
	}
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatalf("begin a read of cache.db: %v", err)
	}
	var count int
	if err := tx.QueryRowContext(t.Context(), "SELECT count(*) FROM tasks").Scan(&count); err != nil {
		t.Fatalf("read cache.db: %v", err)
	}
	release = sync.OnceFunc(func() {
		_ = tx.Rollback()
		_ = db.Close()
	})
	t.Cleanup(release)
	return release
}

func TestReadUpdatingTheCacheWaitsOutAReaderHoldingNoFlock(t *testing.T) {
	tickDir := builtCacheStore(t)
	staleTasks(t, tickDir)
	release := holdCacheReadLock(t, tickDir)
	store, err := NewStore(tickDir, WithVerbose(func(msg string) {
		if msg == "rebuilding cache from JSONL" {
			time.AfterFunc(50*time.Millisecond, release)
		}
	}))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer store.Close()

	summaries, err := store.List(t.Context(), ListFilter{})

	if err != nil || len(summaries) != 1 || summaries[0].Title != "Retitled" {
		t.Errorf("List rebuilding a cache another connection is reading = %v, %v; want the one task, retitled", summaries, err)
	}
}

func TestReadWaitingForTheExclusiveLockAnswersOnceTheCacheIsFresh(t *testing.T) {
	tickDir := builtCacheStore(t)
	jsonlPath := filepath.Join(tickDir, "tasks.jsonl")
	builtFrom, err := os.ReadFile(jsonlPath)
	if err != nil {
		t.Fatalf("read tasks.jsonl: %v", err)
	}
	staleTasks(t, tickDir)
	// The shared lock, held throughout as a run of reads with no gap holds it,
	// keeps the exclusive lock from the read; putting back the tasks.jsonl the
	// cache was built from, once the read has found the cache stale, makes it
	// fresh as another reader's rebuild would.
	holdSharedLock(t, tickDir)
	restored := false
	store, err := NewStore(tickDir, WithLockTimeout(time.Second), WithVerbose(func(msg string) {
		if msg != "cache is not fresh" || restored {
			return
		}
		restored = true
		if err := os.WriteFile(jsonlPath, builtFrom, 0o644); err != nil {
			t.Errorf("put back tasks.jsonl: %v", err)
		}
	}))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer store.Close()

	summaries, err := store.List(t.Context(), ListFilter{})

	if err != nil || len(summaries) != 1 || summaries[0].Title != "Task" {
		t.Errorf("List waiting for the exclusive lock while the cache became fresh = %v, %v; want the one task, %q", summaries, err, "Task")
	}
}

func TestStaleReadGivesUpAtOneLockLimitAcrossItsWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tickDir := builtCacheStore(t)
		staleTasks(t, tickDir)
		lockPath := filepath.Join(tickDir, "lock")
		writer, reader := flock.New(lockPath), flock.New(lockPath)
		if err := writer.Lock(); err != nil {
			t.Fatalf("hold the exclusive lock: %v", err)
		}
		// A write holds the lock until 725ms, when a reader takes it shared
		// until 1325ms: a read given a second for the shared lock, then a
		// second of its own for the exclusive one, gets it at 1350ms.
		handOver := time.AfterFunc(725*time.Millisecond, func() {
			_ = writer.Unlock()
			_ = reader.RLock()
		})
		release := time.AfterFunc(1325*time.Millisecond, func() { _ = reader.Unlock() })
		t.Cleanup(func() {
			handOver.Stop()
			release.Stop()
			_ = writer.Unlock()
			_ = reader.Unlock()
		})
		store, err := NewStore(tickDir, WithLockTimeout(time.Second))
		if err != nil {
			t.Fatalf("NewStore: %v", err)
		}
		defer store.Close()

		_, err = store.List(t.Context(), ListFilter{})

		if err == nil || err.Error() != lockErrMsg {
			t.Errorf("List of a stale cache given a second for the lock = %v, want %q at the second's end", err, lockErrMsg)
		}
	})
}

func TestMutateRebuildsTheCacheAtItsPathNotOneReplacedSinceAReadOpenedIt(t *testing.T) {
	tickDir := builtCacheStore(t)
	store, err := NewStore(tickDir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer store.Close()
	if _, err := store.List(t.Context(), ListFilter{}); err != nil {
		t.Fatalf("List to open the cache: %v", err)
	}
	if err := os.Remove(filepath.Join(tickDir, "cache.db")); err != nil {
		t.Fatalf("remove cache.db, as another tick replacing it does: %v", err)
	}
	staleTasks(t, tickDir)

	err = store.Mutate(t.Context(), func(tasks []task.Task) ([]task.Task, error) { return tasks, nil })

	if err != nil {
		t.Errorf("Mutate after cache.db was replaced = %v, want nil", err)
	}
	if got, err := ReadCacheStamp(t.Context(), filepath.Join(tickDir, "cache.db")); err != nil || got != freshStamp(t, tickDir) {
		t.Errorf("cache.db's stamp after the write = %+v, %v; want %+v", got, err, freshStamp(t, tickDir))
	}
}
