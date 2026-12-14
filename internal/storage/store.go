package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
	"github.com/leeovery/tick/internal/task"
)

const defaultLockTimeout = 5 * time.Second

const lockErrMsg = "could not acquire lock on .tick/lock - another process may be using tick"

// Store orchestrates JSONL persistence and SQLite cache with file locking.
type Store struct {
	tickDir     string
	jsonlPath   string
	cachePath   string
	lockTimeout time.Duration
	fileLock    *flock.Flock
	cache       *cache
	// verboseLog is an optional logging function for verbose debug output.
	// When non-nil, key operations log debug messages through it.
	verboseLog func(msg string)
	// warnLog receives warnings about the cache the store recovered from.
	// When nil, warnings are dropped.
	warnLog func(msg string)
}

// StoreOption configures a Store.
type StoreOption func(*Store)

// WithVerbose sets a logging function for verbose debug output.
// Key operations (lock, cache, hash, write) will call this function.
func WithVerbose(fn func(msg string)) StoreOption {
	return func(s *Store) {
		s.verboseLog = fn
	}
}

// WithWarnings sets the function that receives a warning whenever the store
// recovers from a cache failure, such as a corrupt cache.db it recreated.
func WithWarnings(fn func(msg string)) StoreOption {
	return func(s *Store) {
		s.warnLog = fn
	}
}

// NewStore creates a Store that orchestrates JSONL and SQLite cache operations.
// The tickDir must be an existing .tick/ directory containing a tasks.jsonl file.
func NewStore(tickDir string, opts ...StoreOption) (*Store, error) {
	jsonlPath := filepath.Join(tickDir, "tasks.jsonl")
	if _, err := os.Stat(jsonlPath); errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("tasks.jsonl not found in %s", tickDir)
	}

	s := &Store{
		tickDir:     tickDir,
		jsonlPath:   jsonlPath,
		cachePath:   filepath.Join(tickDir, "cache.db"),
		lockTimeout: defaultLockTimeout,
		fileLock:    flock.New(filepath.Join(tickDir, "lock")),
	}

	for _, opt := range opts {
		opt(s)
	}

	return s, nil
}

// verbose logs a message if verbose logging is enabled.
func (s *Store) verbose(msg string) {
	if s.verboseLog != nil {
		s.verboseLog(msg)
	}
}

// warn reports a recovered failure if a warning sink is set.
func (s *Store) warn(msg string) {
	if s.warnLog != nil {
		s.warnLog(msg)
	}
}

// Close releases the SQLite cache connection. A cache that fails to close is
// a warning, as a cache that fails to rebuild after a write is: tasks.jsonl,
// already written, is the truth, and a stale cache is rebuilt from it on next
// use, so the command's result stands.
func (s *Store) Close() {
	if s.cache == nil {
		return
	}
	if err := s.cache.close(); err != nil {
		s.warn(err.Error())
	}
	s.cache = nil
}

// acquireExclusive acquires an exclusive file lock and returns an unlock function.
func (s *Store) acquireExclusive() (func(), error) {
	return s.acquire("exclusive", s.fileLock.TryLockContext)
}

// acquireShared acquires a shared file lock and returns an unlock function.
func (s *Store) acquireShared() (func(), error) {
	return s.acquire("shared", s.fileLock.TryRLockContext)
}

// acquire takes the lock through try within the lock timeout and returns an
// unlock function.
func (s *Store) acquire(kind string, try func(context.Context, time.Duration) (bool, error)) (func(), error) {
	ctx, cancel := context.WithTimeout(context.Background(), s.lockTimeout)
	defer cancel()

	s.verbose("acquiring " + kind + " lock")
	locked, err := try(ctx, 50*time.Millisecond)
	if err := lockFailure(locked, err); err != nil {
		return nil, err
	}
	s.verbose("lock acquired")
	return func() {
		_ = s.fileLock.Unlock()
		s.verbose("lock released")
	}, nil
}

// lockFailure reports a lock not acquired within the wait as busy, and any
// other failure with its cause, naming the lock file where the cause doesn't.
func lockFailure(locked bool, err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded), err == nil && !locked:
		return errors.New(lockErrMsg)
	case err != nil:
		if _, ok := errors.AsType[*fs.PathError](err); ok {
			return fmt.Errorf("could not acquire lock: %w", err)
		}
		return fmt.Errorf("could not acquire lock on .tick/lock: %w", err)
	}
	return nil
}

// removeCache removes the cache file, ignoring not-exist errors. Its error is
// os's, which names the file.
func (s *Store) removeCache() error {
	if err := os.Remove(s.cachePath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// recreateCache closes the current cache, deletes the file, and opens a fresh one.
// Used when the cache is detected as corrupt, schema-incompatible, or otherwise unusable.
func (s *Store) recreateCache() error {
	_ = s.cache.close() // the file is deleted next
	s.cache = nil
	if err := s.removeCache(); err != nil {
		return err
	}
	return s.openCache()
}

// openCache opens cache.db as the store's cache.
func (s *Store) openCache() error {
	cache, err := newCache(s.cachePath)
	if err != nil {
		return fmt.Errorf("could not open cache.db: %w", err)
	}
	s.cache = cache
	return nil
}

// openCacheRecovering opens cache.db as the store's cache, deleting and
// recreating a file that won't open, as a corrupt one won't.
func (s *Store) openCacheRecovering() error {
	cache, err := newCache(s.cachePath)
	if err == nil {
		s.cache = cache
		return nil
	}
	s.warn(fmt.Sprintf("could not open cache.db, recreating it: %v", err))
	if err := s.removeCache(); err != nil {
		return err
	}
	return s.openCache()
}

// readJSONL reads tasks.jsonl and parses its tasks, returning the bytes read
// with them.
func (s *Store) readJSONL() ([]byte, []task.Task, error) {
	rawJSONL, err := os.ReadFile(s.jsonlPath)
	if err != nil {
		return nil, nil, err // os names tasks.jsonl
	}
	tasks, err := ParseJSONL(rawJSONL)
	if err != nil {
		return nil, nil, fmt.Errorf("could not parse tasks.jsonl: %w", err)
	}
	return rawJSONL, tasks, nil
}

// ReadTasks reads and parses the JSONL file under a shared lock without writing.
// This is a lightweight read-only operation that does not touch the cache or JSONL file.
func (s *Store) ReadTasks() ([]task.Task, error) {
	unlock, err := s.acquireShared()
	if err != nil {
		return nil, err
	}
	defer unlock()

	s.verbose("reading JSONL (read-only)")
	_, tasks, err := s.readJSONL()
	return tasks, err
}

// Mutate executes a write mutation with exclusive file locking. Tasks fn
// returns without a sequence are numbered, in order, above the highest sequence
// any returned task carries. When the last of them would reach the largest
// int, Mutate refuses with task.BackfillSeqs's error and writes nothing.
func (s *Store) Mutate(fn func(tasks []task.Task) ([]task.Task, error)) error {
	unlock, err := s.acquireExclusive()
	if err != nil {
		return err
	}
	defer unlock()

	_, tasks, err := s.readAndEnsureFresh()
	if err != nil {
		return err
	}

	mutated, err := fn(tasks)
	if err != nil {
		return err
	}
	if err := task.BackfillSeqs(mutated); err != nil {
		return err
	}

	// Marshal to bytes once — used for both atomic write and cache rebuild (no re-read).
	newRawJSONL, err := MarshalJSONL(mutated)
	if err != nil {
		return fmt.Errorf("could not write tasks.jsonl: %w", err)
	}

	s.verbose("writing JSONL atomically")
	if err := WriteJSONLRaw(s.jsonlPath, newRawJSONL); err != nil {
		return fmt.Errorf("could not write tasks.jsonl: %w", err)
	}

	// Rebuild cache from the same bytes that were written — no re-read needed.
	s.verbose("rebuilding cache from JSONL")
	if err := s.cache.rebuild(mutated, newRawJSONL); err != nil {
		s.warn(fmt.Sprintf("could not update cache.db after the write: %v", err))
		// Close the corrupted cache so it will be recreated on next use.
		_ = s.cache.close()
		s.cache = nil
		return nil
	}

	return nil
}

// Rebuild forces a complete cache rebuild from JSONL under an exclusive lock and returns
// the number of tasks rebuilt. A tasks.jsonl that cannot be read or parsed leaves cache.db
// as it was.
func (s *Store) Rebuild() (int, error) {
	unlock, err := s.acquireExclusive()
	if err != nil {
		return 0, err
	}
	defer unlock()

	// Read and parse JSONL before touching the cache.
	s.verbose("reading JSONL")
	rawJSONL, tasks, err := s.readJSONL()
	if err != nil {
		return 0, err
	}

	if s.cache != nil {
		_ = s.cache.close() // the file is deleted next
		s.cache = nil
	}

	s.verbose("deleting cache.db")
	if err := s.removeCache(); err != nil {
		return 0, err
	}

	if err := s.openCache(); err != nil {
		return 0, err
	}

	s.verbose(fmt.Sprintf("rebuilding cache with %d tasks", len(tasks)))
	if err := s.cache.rebuild(tasks, rawJSONL); err != nil {
		return 0, fmt.Errorf("could not rebuild cache.db: %w", err)
	}
	s.verbose("hash updated")

	return len(tasks), nil
}

// query executes a read query with shared file locking.
// The full flow: lock -> read JSONL -> freshness check -> query SQLite -> unlock.
func (s *Store) query(fn func(db *sql.DB) error) error {
	return s.queryWithTasks(func(db *sql.DB, _ []task.Task) error { return fn(db) })
}

// queryWithTasks executes a read query as query does, handing fn the tasks
// the same read parsed, so an ID resolves against the snapshot fn queries.
func (s *Store) queryWithTasks(fn func(db *sql.DB, tasks []task.Task) error) error {
	unlock, err := s.acquireShared()
	if err != nil {
		return err
	}
	defer unlock()

	_, tasks, err := s.readAndEnsureFresh()
	if err != nil {
		return err
	}

	return fn(s.cache.db, tasks)
}

// readAndEnsureFresh reads JSONL once, parses tasks, and ensures the SQLite cache is up-to-date.
// The file is read exactly once — the same bytes are used for both parsing and hash computation.
func (s *Store) readAndEnsureFresh() ([]byte, []task.Task, error) {
	rawJSONL, tasks, err := s.readJSONL()
	if err != nil {
		return nil, nil, err
	}

	if err := s.ensureFresh(rawJSONL, tasks); err != nil {
		return nil, nil, err
	}

	return rawJSONL, tasks, nil
}

// ensureFresh checks if the persistent cache is up-to-date with the given JSONL content.
// It opens the cache on first use (lazy init) and handles corruption by closing, deleting, and reopening.
func (s *Store) ensureFresh(rawJSONL []byte, tasks []task.Task) error {
	// Lazy init: open cache on first use.
	if s.cache == nil {
		if err := s.openCacheRecovering(); err != nil {
			return err
		}
	}

	// Schema version check: detect incompatible or pre-versioning caches
	// before querying. A mismatch (or missing row returning 0) triggers
	// delete+reopen; the fresh empty cache has no hash, so isFresh() below
	// will return false and rebuild() will repopulate it.
	ver, err := s.cache.schemaVersion()
	if err != nil {
		s.warn(fmt.Sprintf("could not read the cache's schema version, recreating it: %v", err))
		if err := s.recreateCache(); err != nil {
			return err
		}
	} else if ver != CurrentSchemaVersion() {
		s.verbose(fmt.Sprintf("schema version mismatch: got %d, want %d", ver, CurrentSchemaVersion()))
		if err := s.recreateCache(); err != nil {
			return err
		}
	}

	fresh, err := s.cache.isFresh(rawJSONL)
	if err != nil {
		s.warn(fmt.Sprintf("could not check the cache is fresh, recreating it: %v", err))
		if err := s.recreateCache(); err != nil {
			return err
		}
		fresh = false
	}

	if fresh {
		s.verbose("hash match: yes")
		s.verbose("cache is fresh")
	} else {
		s.verbose("hash match: no")
		s.verbose("rebuilding cache from JSONL")
		if err := s.cache.rebuild(tasks, rawJSONL); err != nil {
			return fmt.Errorf("could not rebuild cache.db: %w", err)
		}
	}

	return nil
}
