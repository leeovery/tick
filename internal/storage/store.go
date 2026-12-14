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

// lockRetryDelay is how long a wait for the lock pauses between tries.
const lockRetryDelay = 50 * time.Millisecond

const lockErrMsg = "could not acquire lock on .tick/lock: another process may be using tick"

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
func (s *Store) acquireExclusive(ctx context.Context) (func(), error) {
	return s.acquire(ctx, "exclusive", s.fileLock.TryLockContext)
}

// acquireShared acquires a shared file lock and returns an unlock function.
func (s *Store) acquireShared(ctx context.Context) (func(), error) {
	return s.acquire(ctx, "shared", s.fileLock.TryRLockContext)
}

// acquire takes the lock through try within the lock timeout and returns an
// unlock function.
func (s *Store) acquire(ctx context.Context, kind string, try lockAttempt) (func(), error) {
	lockWait, cancel := context.WithTimeout(ctx, s.lockTimeout)
	defer cancel()
	return s.acquireWithin(lockWait, kind, try)
}

// lockAttempt tries for the lock until it is taken or ctx ends, waiting the
// given delay between tries.
type lockAttempt func(ctx context.Context, retryDelay time.Duration) (bool, error)

// acquireWithin takes the lock through try, trying until lockWait ends, and
// returns an unlock function.
func (s *Store) acquireWithin(lockWait context.Context, kind string, try lockAttempt) (func(), error) {
	s.verbose("acquiring " + kind + " lock")
	if err := lockFailure(try(lockWait, lockRetryDelay)); err != nil {
		return nil, err
	}
	s.verbose("lock acquired")
	return s.releaseLock, nil
}

// tryExclusive takes the exclusive lock if no one holds the lock now, without
// waiting for it, and reports whether it did.
func (s *Store) tryExclusive() (func(), bool, error) {
	s.verbose("acquiring exclusive lock")
	locked, err := s.fileLock.TryLock()
	if err != nil {
		return nil, false, lockFailure(false, err)
	}
	if !locked {
		s.verbose("exclusive lock busy")
		return nil, false, nil
	}
	s.verbose("lock acquired")
	return s.releaseLock, true, nil
}

// releaseLock releases the lock the store holds.
func (s *Store) releaseLock() {
	_ = s.fileLock.Unlock()
	s.verbose("lock released")
}

// pauseForLock waits the delay between tries for the lock, failing as a lock
// not taken in time if lockWait ends first.
func pauseForLock(lockWait context.Context) error {
	select {
	case <-lockWait.Done():
		return lockFailure(false, lockWait.Err())
	case <-time.After(lockRetryDelay):
		return nil
	}
}

// WithSharedLock runs read holding the shared lock on tickDir's .tick/lock, as
// the store's reads hold it, so no write lands while read runs. It waits for
// the lock as the store does, up to the store's limit and until ctx ends, and
// fails as the store does when it cannot take it, running read only once it
// has. It never creates the lock file: a .tick/ with none has no write under
// way, as a writer holds the lock, so read runs without it.
func WithSharedLock(ctx context.Context, tickDir string, read func()) error {
	lock := flock.New(filepath.Join(tickDir, "lock"), flock.SetFlag(os.O_RDONLY))
	lockWait, cancel := context.WithTimeout(ctx, defaultLockTimeout)
	defer cancel()
	locked, err := lock.TryRLockContext(lockWait, lockRetryDelay)
	if errors.Is(err, fs.ErrNotExist) {
		read()
		return nil
	}
	if err := lockFailure(locked, err); err != nil {
		return err
	}
	defer func() { _ = lock.Unlock() }()
	read()
	return nil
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

// recreateCache closes the current cache, if one is open, deletes the file, and opens a
// fresh one. Used when the cache is detected as corrupt, schema-incompatible, or otherwise
// unusable.
func (s *Store) recreateCache(ctx context.Context) error {
	if s.cache != nil {
		_ = s.cache.close() // the file is deleted next
		s.cache = nil
	}
	if err := s.removeCache(); err != nil {
		return err
	}
	return s.openCache(ctx)
}

// recoverCache recreates a cache that failed as failure says, warning that it
// did, unless ctx has ended: an interrupt fails the cache's calls as a corrupt
// cache does, and is never taken for one, so the cache is left as it is.
func (s *Store) recoverCache(ctx context.Context, failure string, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	s.warn(fmt.Sprintf("%s, recreating it: %v", failure, err))
	return s.recreateCache(ctx)
}

// openCache opens cache.db as the store's cache.
func (s *Store) openCache(ctx context.Context) error {
	cache, err := newCache(ctx, s.cachePath)
	if err != nil {
		return fmt.Errorf("could not open cache.db: %w", err)
	}
	s.cache = cache
	return nil
}

// openCacheRecovering opens cache.db as the store's cache, deleting and
// recreating a file that won't open, as a corrupt one won't.
func (s *Store) openCacheRecovering(ctx context.Context) error {
	cache, err := newCache(ctx, s.cachePath)
	if err != nil {
		return s.recoverCache(ctx, "could not open cache.db", err)
	}
	s.cache = cache
	return nil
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
func (s *Store) ReadTasks(ctx context.Context) ([]task.Task, error) {
	unlock, err := s.acquireShared(ctx)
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
func (s *Store) Mutate(ctx context.Context, fn func(tasks []task.Task) ([]task.Task, error)) error {
	unlock, err := s.acquireExclusive(ctx)
	if err != nil {
		return err
	}
	defer unlock()

	_, tasks, err := s.readAndEnsureFresh(ctx)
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

	// An interrupt is heeded up to here and no further: once the write starts
	// it runs to its end, so tasks.jsonl is never left half changed.
	if err := ctx.Err(); err != nil {
		return err
	}
	s.verbose("writing JSONL atomically")
	if err := WriteJSONLRaw(s.jsonlPath, newRawJSONL); err != nil {
		return fmt.Errorf("could not write tasks.jsonl: %w", err)
	}

	// Rebuild cache from the same bytes that were written — no re-read needed.
	// The write stands whatever becomes of the cache: one left stale is
	// rebuilt from tasks.jsonl on next use.
	s.verbose("rebuilding cache from JSONL")
	if err := s.cache.rebuild(ctx, mutated, newRawJSONL); err != nil {
		if ctx.Err() != nil {
			s.verbose("cache update interrupted; cache.db is rebuilt on next use")
		} else {
			s.warn(fmt.Sprintf("could not update cache.db after the write: %v", err))
		}
		_ = s.cache.close() // dropped, so the next use opens it afresh
		s.cache = nil
	}
	return nil
}

// Rebuild forces a complete cache rebuild from JSONL under an exclusive lock and returns
// the number of tasks rebuilt. A tasks.jsonl that cannot be read or parsed, or an interrupt
// that comes while it is read, leaves cache.db as it was.
func (s *Store) Rebuild(ctx context.Context) (int, error) {
	unlock, err := s.acquireExclusive(ctx)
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
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	s.verbose("deleting cache.db")
	if err := s.recreateCache(ctx); err != nil {
		return 0, err
	}

	s.verbose("rebuilding cache with " + task.CountOf(len(tasks), "task", "tasks"))
	if err := s.cache.rebuild(ctx, tasks, rawJSONL); err != nil {
		return 0, fmt.Errorf("could not rebuild cache.db: %w", err)
	}
	s.verbose("hash updated")

	return len(tasks), nil
}

// query executes a read query against the cache, fresh with tasks.jsonl.
func (s *Store) query(ctx context.Context, fn func(db *sql.DB) error) error {
	return s.queryWithTasks(ctx, func(db *sql.DB, _ []task.Task) error { return fn(db) })
}

// queryWithTasks executes a read query as query does, handing fn the tasks
// the same read parsed, so an ID resolves against the snapshot fn queries.
// Under the shared lock a read writes nothing, but for the one write of
// SQLite's own that cacheFresh names, so reads run side by side: a cache it
// finds fresh there, it queries there. Any other needs the exclusive
// lock, which every writer of cache.db holds, to be brought up to date. While
// another holds the lock, the read checks the cache again under the shared
// lock each time it misses the exclusive one, so it answers there once another
// has brought the cache up to date, never waiting on a gap in a run of reads
// that may not come. Its waits for the lock share one limit.
func (s *Store) queryWithTasks(ctx context.Context, fn taskQuery) error {
	lockWait, cancel := context.WithTimeout(ctx, s.lockTimeout)
	defer cancel()
	for {
		if answered, err := s.queryIfFresh(ctx, lockWait, fn); answered || err != nil {
			return err
		}
		if answered, err := s.queryRefreshedIfFree(ctx, fn); answered || err != nil {
			return err
		}
		if err := pauseForLock(lockWait); err != nil {
			return err
		}
	}
}

// taskQuery is a read query over the cache's database, handed the tasks of
// the tasks.jsonl the cache is fresh with.
type taskQuery func(db *sql.DB, tasks []task.Task) error

// queryIfFresh runs fn under the shared lock, waited for until lockWait ends,
// if the cache is fresh, and reports whether it ran. It writes nothing but
// what cacheFresh says SQLite may.
func (s *Store) queryIfFresh(ctx, lockWait context.Context, fn taskQuery) (bool, error) {
	unlock, err := s.acquireWithin(lockWait, "shared", s.fileLock.TryRLockContext)
	if err != nil {
		return false, err
	}
	defer unlock()

	rawJSONL, tasks, err := s.readJSONL()
	if err != nil {
		return false, err
	}
	if !s.cacheFresh(ctx, rawJSONL) {
		return false, ctx.Err()
	}
	return true, fn(s.cache.db, tasks)
}

// queryRefreshedIfFree runs fn under the exclusive lock, if no one holds the
// lock now, once the cache is fresh with tasks.jsonl as read under that lock:
// read again, since another process may have changed it, or brought the cache
// up to date, while no lock was held. It reports whether it ran.
func (s *Store) queryRefreshedIfFree(ctx context.Context, fn taskQuery) (bool, error) {
	unlock, locked, err := s.tryExclusive()
	if !locked || err != nil {
		return false, err
	}
	defer unlock()

	_, tasks, err := s.readAndEnsureFresh(ctx)
	if err != nil {
		return false, err
	}
	return true, fn(s.cache.db, tasks)
}

// cacheFresh reports whether the cache is of the current schema version and
// built from rawJSONL. It writes nothing: on first use it opens cache.db as it
// stands, creating neither the file nor its tables, and a cache it can't open
// or read is not fresh. The one write it can cause is SQLite's own: rolling
// back a hot journal a writer that died mid-commit left, which SQLite
// serialises under its own locks before any read. A cache not fresh is
// closed, so what brings it up to date opens the file now at cache.db's path,
// never one another process has since deleted.
func (s *Store) cacheFresh(ctx context.Context, rawJSONL []byte) bool {
	if s.cache == nil {
		c, err := openExistingCache(s.cachePath)
		if err != nil {
			return false
		}
		s.cache = c
	}
	if s.cache.builtFrom(ctx, rawJSONL) {
		s.verbose("hash match: yes")
		s.verbose("cache is fresh")
		return true
	}
	s.verbose("cache is not fresh")
	_ = s.cache.close() // dropped, so the update opens cache.db afresh
	s.cache = nil
	return false
}

// readAndEnsureFresh reads JSONL once, parses tasks, and ensures the SQLite cache is up-to-date.
// The file is read exactly once — the same bytes are used for both parsing and hash computation.
func (s *Store) readAndEnsureFresh(ctx context.Context) ([]byte, []task.Task, error) {
	rawJSONL, tasks, err := s.readJSONL()
	if err != nil {
		return nil, nil, err
	}

	if err := s.ensureFresh(ctx, rawJSONL, tasks); err != nil {
		return nil, nil, err
	}

	return rawJSONL, tasks, nil
}

// ensureFresh brings the cache up to date with rawJSONL, under the exclusive
// lock its callers hold. A cache it finds fresh it leaves as it is. Any other
// it opens afresh, as the store's own handle may hold a file another process
// has since deleted, recreates if it is corrupt or of another schema version,
// and rebuilds from tasks.
func (s *Store) ensureFresh(ctx context.Context, rawJSONL []byte, tasks []task.Task) error {
	if s.cacheFresh(ctx, rawJSONL) {
		return nil
	}
	if err := s.openCacheRecovering(ctx); err != nil {
		return err
	}

	// Schema version check: detect incompatible or pre-versioning caches
	// before querying. A mismatch (or missing row returning 0) triggers
	// delete+reopen; the fresh empty cache has no hash, so isFresh() below
	// will return false and rebuild() will repopulate it.
	ver, err := s.cache.schemaVersion(ctx)
	if err != nil {
		if err := s.recoverCache(ctx, "could not read the cache's schema version", err); err != nil {
			return err
		}
	} else if ver != CurrentSchemaVersion() {
		s.verbose(fmt.Sprintf("schema version mismatch: got %d, want %d", ver, CurrentSchemaVersion()))
		if err := s.recreateCache(ctx); err != nil {
			return err
		}
	}

	fresh, err := s.cache.isFresh(ctx, rawJSONL)
	if err != nil {
		if err := s.recoverCache(ctx, "could not check the cache is fresh", err); err != nil {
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
		if err := s.cache.rebuild(ctx, tasks, rawJSONL); err != nil {
			return fmt.Errorf("could not rebuild cache.db: %w", err)
		}
	}

	return nil
}
