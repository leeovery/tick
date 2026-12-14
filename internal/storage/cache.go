package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"

	"github.com/leeovery/tick/internal/task"
	_ "modernc.org/sqlite"
)

// schemaVersion is the cache's version. A cache of another version is
// rebuilt, so it moves when the tables change or when loading reads the same
// tasks.jsonl differently: v4 holds IDs lower-cased, as loading now reads them.
const schemaVersion = 4

// schemaSQL takes its column defaults from the task package, so the cache
// holds no copy of them.
var schemaSQL = fmt.Sprintf(`
CREATE TABLE IF NOT EXISTS tasks (
  id TEXT PRIMARY KEY,
  title TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT '%s',
  priority INTEGER NOT NULL DEFAULT %d,
  description TEXT,
  type TEXT,
  parent TEXT,
  created TEXT NOT NULL,
  updated TEXT NOT NULL,
  closed TEXT,
  seq INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS dependencies (
  task_id TEXT NOT NULL,
  blocked_by TEXT NOT NULL,
  ordinal INTEGER NOT NULL,
  PRIMARY KEY (task_id, blocked_by)
);

CREATE TABLE IF NOT EXISTS task_tags (
  task_id TEXT NOT NULL,
  tag TEXT NOT NULL,
  PRIMARY KEY (task_id, tag)
);

CREATE TABLE IF NOT EXISTS task_refs (
  task_id TEXT NOT NULL,
  ref TEXT NOT NULL,
  PRIMARY KEY (task_id, ref)
);

CREATE TABLE IF NOT EXISTS task_notes (
  task_id TEXT NOT NULL,
  text TEXT NOT NULL,
  created TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS task_transitions (
  task_id TEXT NOT NULL,
  from_status TEXT NOT NULL,
  to_status TEXT NOT NULL,
  at TEXT NOT NULL,
  auto INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS metadata (
  key TEXT PRIMARY KEY,
  value TEXT
);

CREATE INDEX IF NOT EXISTS idx_tasks_status ON tasks(status);
CREATE INDEX IF NOT EXISTS idx_tasks_priority ON tasks(priority);
CREATE INDEX IF NOT EXISTS idx_tasks_parent ON tasks(parent);
CREATE INDEX IF NOT EXISTS idx_task_tags_tag ON task_tags(tag);
CREATE INDEX IF NOT EXISTS idx_task_notes_task_id ON task_notes(task_id);
CREATE INDEX IF NOT EXISTS idx_task_transitions_task_id ON task_transitions(task_id);
`, task.StatusOpen, task.PriorityDefault)

// cache wraps a SQLite database used as a query cache for Tick tasks.
type cache struct {
	db   *sql.DB
	path string
}

// sqliteURI is the SQLite URI of the database file at path, with query as
// its parameters. The path is escaped, so a "#", "?" or "%" in it names the
// file rather than ending the path or being decoded. With no authority, a
// relative path stays relative.
func sqliteURI(path, query string) string {
	u := url.URL{Scheme: "file", OmitHost: true, Path: filepath.ToSlash(path), RawQuery: query}
	return u.String()
}

// waitForLocks is the URI parameter that has a connection to the cache wait
// up to a second for another's SQLite lock on it to go, rather than fail with
// SQLITE_BUSY at once. Every writer of cache.db holds the exclusive flock, but
// a reader holding none, as an older tick's doctor or a person's sqlite3 does,
// still takes SQLite's read lock, which a commit cannot pass; and an older
// tick rebuilds the cache under the shared flock, which a read meets.
const waitForLocks = "_pragma=busy_timeout(1000)"

// newCache opens or creates a SQLite cache at the given path and ensures the schema exists.
func newCache(ctx context.Context, path string) (*cache, error) {
	db, err := sql.Open("sqlite", sqliteURI(path, waitForLocks))
	if err != nil {
		return nil, err
	}

	if _, err := db.ExecContext(ctx, schemaSQL); err != nil {
		_ = db.Close() // nothing was written; the schema's error is the one to report
		return nil, fmt.Errorf("create schema: %w", err)
	}

	return &cache{db: db, path: path}, nil
}

// openExistingCache opens the cache at path as it stands, creating neither
// the file nor its tables: a missing file fails the first query, never made.
func openExistingCache(path string) (*cache, error) {
	db, err := sql.Open("sqlite", sqliteURI(path, "mode=rw&"+waitForLocks))
	if err != nil {
		return nil, err
	}
	return &cache{db: db, path: path}, nil
}

// close closes the underlying database connection.
func (c *cache) close() error {
	if err := c.db.Close(); err != nil {
		return fmt.Errorf("could not close cache.db: %w", err)
	}
	return nil
}

// rebuild clears all existing data and repopulates the cache from the given tasks and raw JSONL content.
// The entire operation runs in a single transaction for atomicity.
func (c *cache) rebuild(ctx context.Context, tasks []task.Task, rawJSONL []byte) error {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, "DELETE FROM task_transitions"); err != nil {
		return fmt.Errorf("clear task_transitions: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM task_notes"); err != nil {
		return fmt.Errorf("clear task_notes: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM task_refs"); err != nil {
		return fmt.Errorf("clear task_refs: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM task_tags"); err != nil {
		return fmt.Errorf("clear task_tags: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM dependencies"); err != nil {
		return fmt.Errorf("clear dependencies: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM tasks"); err != nil {
		return fmt.Errorf("clear tasks: %w", err)
	}

	insertTask, err := tx.PrepareContext(ctx, `INSERT INTO tasks (id, title, status, priority, description, type, parent, created, updated, closed, seq) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare task insert: %w", err)
	}
	defer func() { _ = insertTask.Close() }()

	insertDep, err := tx.PrepareContext(ctx, `INSERT INTO dependencies (task_id, blocked_by, ordinal) VALUES (?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare dependency insert: %w", err)
	}
	defer func() { _ = insertDep.Close() }()

	insertTag, err := tx.PrepareContext(ctx, `INSERT INTO task_tags (task_id, tag) VALUES (?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare tag insert: %w", err)
	}
	defer func() { _ = insertTag.Close() }()

	insertRef, err := tx.PrepareContext(ctx, `INSERT INTO task_refs (task_id, ref) VALUES (?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare ref insert: %w", err)
	}
	defer func() { _ = insertRef.Close() }()

	insertNote, err := tx.PrepareContext(ctx, `INSERT INTO task_notes (task_id, text, created) VALUES (?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare note insert: %w", err)
	}
	defer func() { _ = insertNote.Close() }()

	insertTransition, err := tx.PrepareContext(ctx, `INSERT INTO task_transitions (task_id, from_status, to_status, at, auto) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare transition insert: %w", err)
	}
	defer func() { _ = insertTransition.Close() }()

	for _, t := range tasks {
		id := string(t.ID)

		var closedStr *string
		if t.Closed != nil {
			s := task.FormatTimestamp(*t.Closed)
			closedStr = &s
		}

		var parentStr *string
		if t.Parent != "" {
			parentStr = new(string(t.Parent))
		}

		var typeStr *string
		if t.Type != "" {
			typeStr = new(string(t.Type))
		}

		var descStr *string
		if t.Description != "" {
			descStr = &t.Description
		}

		if _, err := insertTask.ExecContext(
			ctx,
			id,
			t.Title,
			string(t.Status),
			int(t.Priority),
			descStr,
			typeStr,
			parentStr,
			task.FormatTimestamp(t.Created),
			task.FormatTimestamp(t.Updated),
			closedStr,
			t.Seq,
		); err != nil {
			return fmt.Errorf("insert task %s: %w", t.ID, err)
		}

		for i, dep := range t.BlockedBy {
			if _, err := insertDep.ExecContext(ctx, id, string(dep), i); err != nil {
				return fmt.Errorf("insert dependency %s -> %s: %w", t.ID, dep, err)
			}
		}

		for _, tag := range t.Tags {
			if _, err := insertTag.ExecContext(ctx, id, tag); err != nil {
				return fmt.Errorf("insert tag %s -> %s: %w", t.ID, tag, err)
			}
		}

		for _, ref := range t.Refs {
			if _, err := insertRef.ExecContext(ctx, id, ref); err != nil {
				return fmt.Errorf("insert ref %s -> %s: %w", t.ID, ref, err)
			}
		}

		for _, note := range t.Notes {
			if _, err := insertNote.ExecContext(ctx, id, note.Text, task.FormatTimestamp(note.Created)); err != nil {
				return fmt.Errorf("insert note for %s: %w", t.ID, err)
			}
		}

		for _, tr := range t.Transitions {
			autoInt := 0
			if tr.Auto {
				autoInt = 1
			}
			if _, err := insertTransition.ExecContext(ctx, id, string(tr.From), string(tr.To), task.FormatTimestamp(tr.At), autoInt); err != nil {
				return fmt.Errorf("insert transition for %s: %w", t.ID, err)
			}
		}
	}

	hash := computeHash(rawJSONL)
	if _, err := tx.ExecContext(
		ctx,
		`INSERT OR REPLACE INTO metadata (key, value) VALUES ('jsonl_hash', ?)`,
		hash,
	); err != nil {
		return fmt.Errorf("store JSONL hash: %w", err)
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT OR REPLACE INTO metadata (key, value) VALUES ('schema_version', ?)`,
		fmt.Sprintf("%d", schemaVersion),
	); err != nil {
		return fmt.Errorf("store schema version: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}

// isFresh checks whether the cache is up-to-date with the given raw JSONL content.
// Returns true if the stored hash matches the computed hash of rawJSONL.
func (c *cache) isFresh(ctx context.Context, rawJSONL []byte) (bool, error) {
	storedHash, err := readStoredHash(ctx, c.db)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return storedHash == computeHash(rawJSONL), nil
}

// builtFrom reports whether the cache is of the current schema version and
// was built from rawJSONL. A cache it cannot read was not.
func (c *cache) builtFrom(ctx context.Context, rawJSONL []byte) bool {
	if ver, err := c.schemaVersion(ctx); err != nil || ver != schemaVersion {
		return false
	}
	fresh, err := c.isFresh(ctx, rawJSONL)
	return err == nil && fresh
}

// rowQuerier reads one row: a cache database, or a transaction on one.
type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// readStoredHash reads the hash of the tasks.jsonl a cache database was built
// from. A cache recording none is sql.ErrNoRows.
func readStoredHash(ctx context.Context, db rowQuerier) (string, error) {
	var hash string
	if err := db.QueryRowContext(ctx, "SELECT value FROM metadata WHERE key = 'jsonl_hash'").Scan(&hash); err != nil {
		return "", fmt.Errorf("read JSONL hash: %w", err)
	}
	return hash, nil
}

// schemaVersion reads the schema version from the metadata table.
// Returns 0, nil when the row is missing (pre-versioning cache).
func (c *cache) schemaVersion(ctx context.Context) (int, error) {
	return readSchemaVersion(ctx, c.db)
}

// readSchemaVersion reads the schema version a cache database records in its
// metadata table. Returns 0, nil when the row is missing (pre-versioning cache).
func readSchemaVersion(ctx context.Context, db rowQuerier) (int, error) {
	var value string
	err := db.QueryRowContext(ctx, "SELECT value FROM metadata WHERE key = 'schema_version'").Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("read schema version: %w", err)
	}
	v, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("schema version: %w", err)
	}
	return v, nil
}

// CacheStamp is what a cache.db records of how it was built: the hash of the
// tasks.jsonl it holds, and the schema version it was built for.
type CacheStamp struct {
	Hash string
	// SchemaVersion is 0 for a cache that records none, from before versioning.
	SchemaVersion int
}

// ReadCacheStamp opens the cache.db at path read-only and reads its stamp in
// one read transaction, so the hash and the version come from one state of the
// file, changing nothing, and waiting out a commit as waitForLocks says. It
// reads the hash first: a cache it cannot open or whose hash it cannot read
// returns a zero stamp and the error; one whose schema version it cannot read
// returns the stamp with its Hash set, and the error.
func ReadCacheStamp(ctx context.Context, path string) (CacheStamp, error) {
	db, err := sql.Open("sqlite", sqliteURI(path, "mode=ro&"+waitForLocks))
	if err != nil {
		return CacheStamp{}, fmt.Errorf("open cache: %w", err)
	}
	defer func() { _ = db.Close() }()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return CacheStamp{}, fmt.Errorf("open cache: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // it read; there is nothing to commit

	hash, err := readStoredHash(ctx, tx)
	if err != nil {
		return CacheStamp{}, err
	}
	stamp := CacheStamp{Hash: hash}
	if stamp.SchemaVersion, err = readSchemaVersion(ctx, tx); err != nil {
		return stamp, err
	}
	return stamp, nil
}

// CurrentSchemaVersion returns the compiled-in schema version constant.
func CurrentSchemaVersion() int {
	return schemaVersion
}

// computeHash returns the hex-encoded SHA256 hash of the given data.
func computeHash(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}
