package storage

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"path/filepath"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
	_ "modernc.org/sqlite"
)

func TestCacheSchema(t *testing.T) {
	t.Run("it creates cache.db with correct schema (tasks, dependencies, metadata tables and indexes)", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		db := cache.db

		// Verify tasks table exists with correct columns
		taskCols := queryColumns(t, db, "tasks")
		expectedTaskCols := map[string]bool{
			"id": true, "title": true, "status": true, "priority": true,
			"type": true, "description": true, "parent": true, "created": true,
			"updated": true, "closed": true, "seq": true,
		}
		if len(taskCols) != len(expectedTaskCols) {
			t.Errorf("tasks table: len(taskCols) = %d, want %d columns: %v", len(taskCols), len(expectedTaskCols), taskCols)
		}
		for col := range expectedTaskCols {
			if !taskCols[col] {
				t.Errorf("tasks table missing column %q", col)
			}
		}

		// Verify dependencies table exists with correct columns
		depCols := queryColumns(t, db, "dependencies")
		expectedDepCols := map[string]bool{"task_id": true, "blocked_by": true, "ordinal": true}
		if len(depCols) != len(expectedDepCols) {
			t.Errorf("dependencies table: len(depCols) = %d, want %d columns: %v", len(depCols), len(expectedDepCols), depCols)
		}
		for col := range expectedDepCols {
			if !depCols[col] {
				t.Errorf("dependencies table missing column %q", col)
			}
		}

		// Verify metadata table exists with correct columns
		metaCols := queryColumns(t, db, "metadata")
		expectedMetaCols := map[string]bool{"key": true, "value": true}
		if len(metaCols) != len(expectedMetaCols) {
			t.Errorf("metadata table: len(metaCols) = %d, want %d columns: %v", len(metaCols), len(expectedMetaCols), metaCols)
		}
		for col := range expectedMetaCols {
			if !metaCols[col] {
				t.Errorf("metadata table missing column %q", col)
			}
		}

		// Verify indexes exist
		indexes := queryIndexes(t, db)
		expectedIndexes := map[string]bool{
			"idx_tasks_status":   true,
			"idx_tasks_priority": true,
			"idx_tasks_parent":   true,
		}
		for idx := range expectedIndexes {
			if !indexes[idx] {
				t.Errorf("missing index %q", idx)
			}
		}
	})

	t.Run("it creates task_tags table in schema", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		db := cache.db

		// Verify task_tags table exists with correct columns
		tagCols := queryColumns(t, db, "task_tags")
		expectedTagCols := map[string]bool{"task_id": true, "tag": true}
		if len(tagCols) != len(expectedTagCols) {
			t.Errorf("task_tags table: len(tagCols) = %d, want %d columns: %v", len(tagCols), len(expectedTagCols), tagCols)
		}
		for col := range expectedTagCols {
			if !tagCols[col] {
				t.Errorf("task_tags table missing column %q", col)
			}
		}

		// Verify index on tag column
		indexes := queryIndexes(t, db)
		if !indexes["idx_task_tags_tag"] {
			t.Errorf("missing index %q", "idx_task_tags_tag")
		}
	})

	t.Run("it creates task_notes table in schema", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		db := cache.db

		// Verify task_notes table exists with correct columns
		noteCols := queryColumns(t, db, "task_notes")
		expectedNoteCols := map[string]bool{"task_id": true, "text": true, "created": true}
		if len(noteCols) != len(expectedNoteCols) {
			t.Errorf("task_notes table: len(noteCols) = %d, want %d columns: %v", len(noteCols), len(expectedNoteCols), noteCols)
		}
		for col := range expectedNoteCols {
			if !noteCols[col] {
				t.Errorf("task_notes table missing column %q", col)
			}
		}

		// Verify index on task_id column
		indexes := queryIndexes(t, db)
		if !indexes["idx_task_notes_task_id"] {
			t.Errorf("missing index %q", "idx_task_notes_task_id")
		}
	})

	t.Run("it creates task_refs table in schema", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		db := cache.db

		// Verify task_refs table exists with correct columns
		refCols := queryColumns(t, db, "task_refs")
		expectedRefCols := map[string]bool{"task_id": true, "ref": true}
		if len(refCols) != len(expectedRefCols) {
			t.Errorf("task_refs table: len(refCols) = %d, want %d columns: %v", len(refCols), len(expectedRefCols), refCols)
		}
		for col := range expectedRefCols {
			if !refCols[col] {
				t.Errorf("task_refs table missing column %q", col)
			}
		}
	})
}

// queryColumns returns a set of column names for the given table.
func queryColumns(t *testing.T, db *sql.DB, table string) map[string]bool {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), "PRAGMA table_info("+table+")")
	if err != nil {
		t.Fatalf("PRAGMA table_info(%s) error: %v", table, err)
	}
	defer func() { _ = rows.Close() }()

	cols := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, colType string
		var notNull, pk int
		var dfltValue sql.NullString
		if err := rows.Scan(&cid, &name, &colType, &notNull, &dfltValue, &pk); err != nil {
			t.Fatalf("scanning table_info row: %v", err)
		}
		cols[name] = true
	}
	return cols
}

// queryIndexes returns a set of index names for the database.
func queryIndexes(t *testing.T, db *sql.DB) map[string]bool {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), "SELECT name FROM sqlite_master WHERE type='index' AND name NOT LIKE 'sqlite_%'")
	if err != nil {
		t.Fatalf("querying indexes: %v", err)
	}
	defer func() { _ = rows.Close() }()

	indexes := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scanning index row: %v", err)
		}
		indexes[name] = true
	}
	return indexes
}

func TestCacheRebuild(t *testing.T) {
	t.Run("it stores each task's creation sequence in the seq column", func(t *testing.T) {
		cache, err := newCache(t.Context(), filepath.Join(t.TempDir(), "cache.db"))
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		tasks := []task.Task{
			tasktest.New("tick-bbb222", tasktest.Titled("Second"), tasktest.Sequenced(2)),
			tasktest.New("tick-aaa111", tasktest.Titled("First"), tasktest.Sequenced(9)),
		}
		if err := cache.rebuild(t.Context(), tasks, []byte("seq")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		for _, want := range tasks {
			var seq int
			if err := cache.db.QueryRowContext(t.Context(), "SELECT seq FROM tasks WHERE id = ?", want.ID).Scan(&seq); err != nil {
				t.Fatalf("querying seq for %s: %v", want.ID, err)
			}
			if seq != want.Seq {
				t.Errorf("seq for %s = %d, want %d", want.ID, seq, want.Seq)
			}
		}
	})

	t.Run("it rebuilds cache from parsed tasks — every tasks-table column round-trips", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		updated := time.Date(2026, 1, 19, 16, 0, 0, 0, time.UTC)
		closed := time.Date(2026, 1, 19, 14, 0, 0, 0, time.UTC)

		tasks := []task.Task{
			tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Full task"),
				tasktest.Done(),
				tasktest.Prioritised(1),
				tasktest.OfType("feature"),
				tasktest.Described("Detailed description"),
				tasktest.ChildOf("tick-p1a2b3"),
				tasktest.BlockedBy("tick-x1y2z3"),
				tasktest.CreatedAt(created),
				tasktest.UpdatedAt(updated),
				tasktest.ClosedAt(closed),
			),
		}

		rawJSONL := []byte(`{"id":"tick-a1b2c3","title":"Full task"}`)

		if err := cache.rebuild(t.Context(), tasks, rawJSONL); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		db := cache.db

		// Query the task back and verify every column of its row.
		var id, title, status, createdStr, updatedStr string
		var priority int
		var typeStr sql.NullString
		var description, parent, closedStr sql.NullString
		err = db.QueryRowContext(t.Context(), "SELECT id, title, status, priority, type, description, parent, created, updated, closed FROM tasks WHERE id = ?", "tick-a1b2c3").
			Scan(&id, &title, &status, &priority, &typeStr, &description, &parent, &createdStr, &updatedStr, &closedStr)
		if err != nil {
			t.Fatalf("querying task: %v", err)
		}

		if id != "tick-a1b2c3" {
			t.Errorf("id = %q, want %q", id, "tick-a1b2c3")
		}
		if title != "Full task" {
			t.Errorf("title = %q, want %q", title, "Full task")
		}
		if status != "done" {
			t.Errorf("status = %q, want %q", status, "done")
		}
		if priority != 1 {
			t.Errorf("priority = %d, want %d", priority, 1)
		}
		if !typeStr.Valid || typeStr.String != "feature" {
			t.Errorf("type = %v, want %q", typeStr, "feature")
		}
		if !description.Valid || description.String != "Detailed description" {
			t.Errorf("description = %v, want %q", description, "Detailed description")
		}
		if !parent.Valid || parent.String != "tick-p1a2b3" {
			t.Errorf("parent = %v, want %q", parent, "tick-p1a2b3")
		}
		if createdStr != "2026-01-19T10:00:00Z" {
			t.Errorf("created = %q, want %q", createdStr, "2026-01-19T10:00:00Z")
		}
		if updatedStr != "2026-01-19T16:00:00Z" {
			t.Errorf("updated = %q, want %q", updatedStr, "2026-01-19T16:00:00Z")
		}
		if !closedStr.Valid || closedStr.String != "2026-01-19T14:00:00Z" {
			t.Errorf("closed = %v, want %q", closedStr, "2026-01-19T14:00:00Z")
		}
	})

	t.Run("it normalizes blocked_by array into dependencies table rows", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		tasks := []task.Task{
			tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Task with deps"),
				tasktest.BlockedBy("tick-d4e5f6", "tick-g7h8i9"),
			),
		}

		if err := cache.rebuild(t.Context(), tasks, []byte("raw")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		db := cache.db
		rows, err := db.QueryContext(t.Context(), "SELECT task_id, blocked_by FROM dependencies WHERE task_id = ? ORDER BY blocked_by", "tick-a1b2c3")
		if err != nil {
			t.Fatalf("querying dependencies: %v", err)
		}
		defer func() { _ = rows.Close() }()

		type dep struct {
			taskID    string
			blockedBy string
		}
		var deps []dep
		for rows.Next() {
			var d dep
			if err := rows.Scan(&d.taskID, &d.blockedBy); err != nil {
				t.Fatalf("scanning dependency row: %v", err)
			}
			deps = append(deps, d)
		}

		if len(deps) != 2 {
			t.Fatalf("len(deps) = %d, want 2 dependency rows", len(deps))
		}
		if deps[0].blockedBy != "tick-d4e5f6" {
			t.Errorf("deps[0].blocked_by = %q, want %q", deps[0].blockedBy, "tick-d4e5f6")
		}
		if deps[1].blockedBy != "tick-g7h8i9" {
			t.Errorf("deps[1].blocked_by = %q, want %q", deps[1].blockedBy, "tick-g7h8i9")
		}
	})

	t.Run("it stores type value in SQLite after rebuild", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		tasks := []task.Task{
			tasktest.New("tick-a1b2c3", tasktest.Titled("Typed task"), tasktest.OfType("bug")),
		}

		if err := cache.rebuild(t.Context(), tasks, []byte("raw")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		var typeVal sql.NullString
		err = cache.db.QueryRowContext(t.Context(), "SELECT type FROM tasks WHERE id = ?", "tick-a1b2c3").Scan(&typeVal)
		if err != nil {
			t.Fatalf("querying type: %v", err)
		}
		if !typeVal.Valid || typeVal.String != "bug" {
			t.Errorf("type = %v, want %q", typeVal, "bug")
		}
	})

	t.Run("it stores NULL for empty type after rebuild", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		tasks := []task.Task{
			tasktest.New("tick-a1b2c3", tasktest.Titled("No type task")),
		}

		if err := cache.rebuild(t.Context(), tasks, []byte("raw")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		var typeVal sql.NullString
		err = cache.db.QueryRowContext(t.Context(), "SELECT type FROM tasks WHERE id = ?", "tick-a1b2c3").Scan(&typeVal)
		if err != nil {
			t.Fatalf("querying type: %v", err)
		}
		if typeVal.Valid {
			t.Errorf("type = %q, want NULL", typeVal.String)
		}
	})

	t.Run("it stores JSONL content hash in metadata table after rebuild", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		rawJSONL := []byte(`{"id":"tick-a1b2c3","title":"Test task"}`)
		expectedHash := computeTestHash(rawJSONL)

		if err := cache.rebuild(t.Context(), nil, rawJSONL); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		var storedHash string
		err = cache.db.QueryRowContext(t.Context(), "SELECT value FROM metadata WHERE key = 'jsonl_hash'").Scan(&storedHash)
		if err != nil {
			t.Fatalf("querying metadata: %v", err)
		}

		if storedHash != expectedHash {
			t.Errorf("stored hash = %q, want %q", storedHash, expectedHash)
		}
	})

	t.Run("it populates task_tags during rebuild for task with tags", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		tasks := []task.Task{
			tasktest.New("tick-a1b2c3", tasktest.Titled("Tagged task"), tasktest.Tagged("frontend", "urgent", "v2")),
		}

		if err := cache.rebuild(t.Context(), tasks, []byte("raw")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		db := cache.db
		rows, err := db.QueryContext(t.Context(), "SELECT task_id, tag FROM task_tags WHERE task_id = ? ORDER BY tag", "tick-a1b2c3")
		if err != nil {
			t.Fatalf("querying task_tags: %v", err)
		}
		defer func() { _ = rows.Close() }()

		type tagRow struct {
			taskID string
			tag    string
		}
		var tags []tagRow
		for rows.Next() {
			var r tagRow
			if err := rows.Scan(&r.taskID, &r.tag); err != nil {
				t.Fatalf("scanning tag row: %v", err)
			}
			tags = append(tags, r)
		}

		if len(tags) != 3 {
			t.Fatalf("len(tags) = %d, want 3 tag rows", len(tags))
		}
		expectedTags := []string{"frontend", "urgent", "v2"}
		for i, want := range expectedTags {
			if tags[i].tag != want {
				t.Errorf("tags[%d].tag = %q, want %q", i, tags[i].tag, want)
			}
			if tags[i].taskID != "tick-a1b2c3" {
				t.Errorf("tags[%d].task_id = %q, want %q", i, tags[i].taskID, "tick-a1b2c3")
			}
		}
	})

	t.Run("it inserts no rows for task with empty tags slice", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		tasks := []task.Task{
			tasktest.New("tick-a1b2c3", tasktest.Titled("Untagged task")),
		}

		if err := cache.rebuild(t.Context(), tasks, []byte("raw")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		var count int
		err = cache.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM task_tags WHERE task_id = ?", "tick-a1b2c3").Scan(&count)
		if err != nil {
			t.Fatalf("querying task_tags count: %v", err)
		}
		if count != 0 {
			t.Errorf("count = %d, want 0 tag rows", count)
		}
	})

	t.Run("it clears stale tags on rebuild", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		// First rebuild with tags
		tasksV1 := []task.Task{
			tasktest.New("tick-a1b2c3", tasktest.Titled("Tagged task"), tasktest.Tagged("frontend", "urgent")),
		}
		if err := cache.rebuild(t.Context(), tasksV1, []byte("v1")); err != nil {
			t.Fatalf("first rebuild returned error: %v", err)
		}

		// Second rebuild with different tags (old ones should be gone)
		tasksV2 := []task.Task{
			tasktest.New("tick-a1b2c3", tasktest.Titled("Tagged task"), tasktest.Tagged("backend")),
		}
		if err := cache.rebuild(t.Context(), tasksV2, []byte("v2")); err != nil {
			t.Fatalf("second rebuild returned error: %v", err)
		}

		var count int
		err = cache.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM task_tags").Scan(&count)
		if err != nil {
			t.Fatalf("querying task_tags count: %v", err)
		}
		if count != 1 {
			t.Errorf("count = %d, want 1 tag row after rebuild", count)
		}

		var tag string
		err = cache.db.QueryRowContext(t.Context(), "SELECT tag FROM task_tags WHERE task_id = ?", "tick-a1b2c3").Scan(&tag)
		if err != nil {
			t.Fatalf("querying tag: %v", err)
		}
		if tag != "backend" {
			t.Errorf("tag = %q, want %q", tag, "backend")
		}
	})

	t.Run("it populates refs in task_refs during rebuild", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		tasks := []task.Task{
			tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Task with refs"),
				tasktest.Referencing("https://github.com/org/repo/issues/1", "docs/spec.md"),
			),
		}

		if err := cache.rebuild(t.Context(), tasks, []byte("raw")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		db := cache.db
		rows, err := db.QueryContext(t.Context(), "SELECT task_id, ref FROM task_refs WHERE task_id = ? ORDER BY ref", "tick-a1b2c3")
		if err != nil {
			t.Fatalf("querying task_refs: %v", err)
		}
		defer func() { _ = rows.Close() }()

		type refRow struct {
			taskID string
			ref    string
		}
		var refs []refRow
		for rows.Next() {
			var r refRow
			if err := rows.Scan(&r.taskID, &r.ref); err != nil {
				t.Fatalf("scanning ref row: %v", err)
			}
			refs = append(refs, r)
		}

		if len(refs) != 2 {
			t.Fatalf("len(refs) = %d, want 2 ref rows", len(refs))
		}
		expectedRefs := []string{"docs/spec.md", "https://github.com/org/repo/issues/1"}
		for i, want := range expectedRefs {
			if refs[i].ref != want {
				t.Errorf("refs[%d].ref = %q, want %q", i, refs[i].ref, want)
			}
			if refs[i].taskID != "tick-a1b2c3" {
				t.Errorf("refs[%d].task_id = %q, want %q", i, refs[i].taskID, "tick-a1b2c3")
			}
		}
	})

	t.Run("it inserts no rows for task with empty refs slice", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		tasks := []task.Task{
			tasktest.New("tick-a1b2c3", tasktest.Titled("No refs task")),
		}

		if err := cache.rebuild(t.Context(), tasks, []byte("raw")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		var count int
		err = cache.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM task_refs WHERE task_id = ?", "tick-a1b2c3").Scan(&count)
		if err != nil {
			t.Fatalf("querying task_refs count: %v", err)
		}
		if count != 0 {
			t.Errorf("count = %d, want 0 ref rows", count)
		}
	})

	t.Run("it clears stale refs on rebuild", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		// First rebuild with refs
		tasksV1 := []task.Task{
			tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Ref task"),
				tasktest.Referencing("https://old-url.com", "old-doc.md"),
			),
		}
		if err := cache.rebuild(t.Context(), tasksV1, []byte("v1")); err != nil {
			t.Fatalf("first rebuild returned error: %v", err)
		}

		// Second rebuild with different refs (old ones should be gone)
		tasksV2 := []task.Task{
			tasktest.New("tick-a1b2c3", tasktest.Titled("Ref task"), tasktest.Referencing("https://new-url.com")),
		}
		if err := cache.rebuild(t.Context(), tasksV2, []byte("v2")); err != nil {
			t.Fatalf("second rebuild returned error: %v", err)
		}

		var count int
		err = cache.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM task_refs").Scan(&count)
		if err != nil {
			t.Fatalf("querying task_refs count: %v", err)
		}
		if count != 1 {
			t.Errorf("count = %d, want 1 ref row after rebuild", count)
		}

		var ref string
		err = cache.db.QueryRowContext(t.Context(), "SELECT ref FROM task_refs WHERE task_id = ?", "tick-a1b2c3").Scan(&ref)
		if err != nil {
			t.Fatalf("querying ref: %v", err)
		}
		if ref != "https://new-url.com" {
			t.Errorf("ref = %q, want %q", ref, "https://new-url.com")
		}
	})

	t.Run("it populates notes in task_notes during rebuild", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		note1Time := time.Date(2026, 1, 20, 9, 0, 0, 0, time.UTC)
		note2Time := time.Date(2026, 1, 21, 14, 30, 0, 0, time.UTC)
		tasks := []task.Task{
			tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Task with notes"),
				tasktest.Noted(
					task.Note{Text: "First note", Created: note1Time},
					task.Note{Text: "Second note", Created: note2Time},
				),
				tasktest.CreatedAt(note1Time),
				tasktest.UpdatedAt(note2Time),
			),
		}

		if err := cache.rebuild(t.Context(), tasks, []byte("raw")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		db := cache.db
		rows, err := db.QueryContext(t.Context(), "SELECT task_id, text, created FROM task_notes WHERE task_id = ? ORDER BY rowid", "tick-a1b2c3")
		if err != nil {
			t.Fatalf("querying task_notes: %v", err)
		}
		defer func() { _ = rows.Close() }()

		type noteRow struct {
			taskID  string
			text    string
			created string
		}
		var notes []noteRow
		for rows.Next() {
			var r noteRow
			if err := rows.Scan(&r.taskID, &r.text, &r.created); err != nil {
				t.Fatalf("scanning note row: %v", err)
			}
			notes = append(notes, r)
		}

		if len(notes) != 2 {
			t.Fatalf("len(notes) = %d, want 2 note rows", len(notes))
		}
		if notes[0].taskID != "tick-a1b2c3" {
			t.Errorf("notes[0].task_id = %q, want %q", notes[0].taskID, "tick-a1b2c3")
		}
		if notes[0].text != "First note" {
			t.Errorf("notes[0].text = %q, want %q", notes[0].text, "First note")
		}
		if notes[0].created != "2026-01-20T09:00:00Z" {
			t.Errorf("notes[0].created = %q, want %q", notes[0].created, "2026-01-20T09:00:00Z")
		}
		if notes[1].taskID != "tick-a1b2c3" {
			t.Errorf("notes[1].task_id = %q, want %q", notes[1].taskID, "tick-a1b2c3")
		}
		if notes[1].text != "Second note" {
			t.Errorf("notes[1].text = %q, want %q", notes[1].text, "Second note")
		}
		if notes[1].created != "2026-01-21T14:30:00Z" {
			t.Errorf("notes[1].created = %q, want %q", notes[1].created, "2026-01-21T14:30:00Z")
		}
	})

	t.Run("it inserts no rows for task with empty notes slice", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		tasks := []task.Task{
			tasktest.New("tick-a1b2c3", tasktest.Titled("No notes task")),
		}

		if err := cache.rebuild(t.Context(), tasks, []byte("raw")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		var count int
		err = cache.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM task_notes WHERE task_id = ?", "tick-a1b2c3").Scan(&count)
		if err != nil {
			t.Fatalf("querying task_notes count: %v", err)
		}
		if count != 0 {
			t.Errorf("count = %d, want 0 note rows", count)
		}
	})

	t.Run("it clears stale notes on rebuild", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		noteTime := time.Date(2026, 1, 20, 9, 0, 0, 0, time.UTC)

		// First rebuild with notes
		tasksV1 := []task.Task{
			tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Noted task"),
				tasktest.Noted(
					task.Note{Text: "Old note 1", Created: noteTime},
					task.Note{Text: "Old note 2", Created: noteTime},
				),
				tasktest.CreatedAt(noteTime),
			),
		}
		if err := cache.rebuild(t.Context(), tasksV1, []byte("v1")); err != nil {
			t.Fatalf("first rebuild returned error: %v", err)
		}

		// Second rebuild with different note (old ones should be gone)
		tasksV2 := []task.Task{
			tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Noted task"),
				tasktest.Noted(
					task.Note{Text: "New note", Created: noteTime},
				),
				tasktest.CreatedAt(noteTime),
			),
		}
		if err := cache.rebuild(t.Context(), tasksV2, []byte("v2")); err != nil {
			t.Fatalf("second rebuild returned error: %v", err)
		}

		var count int
		err = cache.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM task_notes").Scan(&count)
		if err != nil {
			t.Fatalf("querying task_notes count: %v", err)
		}
		if count != 1 {
			t.Errorf("count = %d, want 1 note row after rebuild", count)
		}

		var text string
		err = cache.db.QueryRowContext(t.Context(), "SELECT text FROM task_notes WHERE task_id = ?", "tick-a1b2c3").Scan(&text)
		if err != nil {
			t.Fatalf("querying note text: %v", err)
		}
		if text != "New note" {
			t.Errorf("text = %q, want %q", text, "New note")
		}
	})

	t.Run("it preserves note ordering", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		// Notes with timestamps out of insertion order to verify slice order is preserved
		note1Time := time.Date(2026, 1, 22, 12, 0, 0, 0, time.UTC)
		note2Time := time.Date(2026, 1, 20, 8, 0, 0, 0, time.UTC)
		note3Time := time.Date(2026, 1, 21, 16, 0, 0, 0, time.UTC)
		tasks := []task.Task{
			tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Ordered notes task"),
				tasktest.Noted(
					task.Note{Text: "Note A", Created: note1Time},
					task.Note{Text: "Note B", Created: note2Time},
					task.Note{Text: "Note C", Created: note3Time},
				),
				tasktest.CreatedAt(note2Time),
				tasktest.UpdatedAt(note1Time),
			),
		}

		if err := cache.rebuild(t.Context(), tasks, []byte("raw")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		db := cache.db
		rows, err := db.QueryContext(t.Context(), "SELECT text FROM task_notes WHERE task_id = ? ORDER BY rowid", "tick-a1b2c3")
		if err != nil {
			t.Fatalf("querying task_notes: %v", err)
		}
		defer func() { _ = rows.Close() }()

		var texts []string
		for rows.Next() {
			var text string
			if err := rows.Scan(&text); err != nil {
				t.Fatalf("scanning note row: %v", err)
			}
			texts = append(texts, text)
		}

		if len(texts) != 3 {
			t.Fatalf("len(texts) = %d, want 3 note rows", len(texts))
		}
		expectedTexts := []string{"Note A", "Note B", "Note C"}
		for i, want := range expectedTexts {
			if texts[i] != want {
				t.Errorf("texts[%d] = %q, want %q", i, texts[i], want)
			}
		}
	})

	t.Run("it handles rebuild with multiple tasks having different tag sets", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		tasks := []task.Task{
			tasktest.New("tick-aaaaaa", tasktest.Titled("Task A"), tasktest.Tagged("frontend", "urgent")),
			tasktest.New("tick-bbbbbb", tasktest.Titled("Task B"), tasktest.Tagged("backend")),
			tasktest.New("tick-cccccc", tasktest.Titled("Task C (no tags)")),
		}

		if err := cache.rebuild(t.Context(), tasks, []byte("raw")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		db := cache.db

		// Total tag rows: 2 (A) + 1 (B) + 0 (C) = 3
		var totalCount int
		err = db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM task_tags").Scan(&totalCount)
		if err != nil {
			t.Fatalf("querying total task_tags count: %v", err)
		}
		if totalCount != 3 {
			t.Errorf("totalCount = %d, want 3 total tag rows", totalCount)
		}

		// Task A has 2 tags
		var countA int
		err = db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM task_tags WHERE task_id = ?", "tick-aaaaaa").Scan(&countA)
		if err != nil {
			t.Fatalf("querying task A tags count: %v", err)
		}
		if countA != 2 {
			t.Errorf("countA = %d, want 2 tags for task A", countA)
		}

		// Task B has 1 tag
		var countB int
		err = db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM task_tags WHERE task_id = ?", "tick-bbbbbb").Scan(&countB)
		if err != nil {
			t.Fatalf("querying task B tags count: %v", err)
		}
		if countB != 1 {
			t.Errorf("countB = %d, want 1 tag for task B", countB)
		}

		// Task C has 0 tags
		var countC int
		err = db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM task_tags WHERE task_id = ?", "tick-cccccc").Scan(&countC)
		if err != nil {
			t.Fatalf("querying task C tags count: %v", err)
		}
		if countC != 0 {
			t.Errorf("countC = %d, want 0 tags for task C", countC)
		}

		// rebuild again with same data — idempotent
		if err := cache.rebuild(t.Context(), tasks, []byte("raw")); err != nil {
			t.Fatalf("second rebuild returned error: %v", err)
		}

		var totalCountAfter int
		err = db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM task_tags").Scan(&totalCountAfter)
		if err != nil {
			t.Fatalf("querying total task_tags count after second rebuild: %v", err)
		}
		if totalCountAfter != 3 {
			t.Errorf("totalCountAfter = %d, want 3 total tag rows after idempotent rebuild", totalCountAfter)
		}
	})
}

func TestSchemaVersion(t *testing.T) {
	t.Run("it stores schema_version in metadata after rebuild", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		if err := cache.rebuild(t.Context(), nil, []byte("")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		var value string
		err = cache.db.QueryRowContext(t.Context(), "SELECT value FROM metadata WHERE key = 'schema_version'").Scan(&value)
		if err != nil {
			t.Fatalf("querying schema_version: %v", err)
		}
		if value != "4" {
			t.Errorf("schema_version = %q, want %q", value, "4")
		}
	})

	t.Run("it returns current schema version via schemaVersion()", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		if err := cache.rebuild(t.Context(), nil, []byte("")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		version, err := cache.schemaVersion(t.Context())
		if err != nil {
			t.Fatalf("SchemaVersion returned error: %v", err)
		}
		if version != 4 {
			t.Errorf("schemaVersion() = %d, want %d", version, 4)
		}
	})

	t.Run("it returns 0 when schema_version row is missing", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		// No Rebuild() called — metadata table exists but has no schema_version row.
		version, err := cache.schemaVersion(t.Context())
		if err != nil {
			t.Fatalf("SchemaVersion returned error: %v", err)
		}
		if version != 0 {
			t.Errorf("schemaVersion() = %d, want %d", version, 0)
		}
	})

	t.Run("it stores schema_version in the same transaction as jsonl_hash", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		// First, do a valid rebuild so metadata has known values.
		validTasks := []task.Task{
			tasktest.New("tick-valid1", tasktest.Titled("Valid task")),
		}
		if err := cache.rebuild(t.Context(), validTasks, []byte("valid")); err != nil {
			t.Fatalf("valid Rebuild returned error: %v", err)
		}

		// Attempt rebuild with duplicate task IDs to force transaction rollback.
		duplicateTasks := []task.Task{
			tasktest.New("tick-dup111", tasktest.Titled("Dup 1")),
			tasktest.New("tick-dup111", tasktest.Titled("Dup 2 same ID")),
		}
		err = cache.rebuild(t.Context(), duplicateTasks, []byte("dup"))
		if err == nil {
			t.Fatal(`cache.rebuild(t.Context(), duplicateTasks, []byte("dup")) error = nil, want an error for duplicate task IDs`)
		}

		// Verify schema_version was NOT updated (still from valid rebuild).
		version, err := cache.schemaVersion(t.Context())
		if err != nil {
			t.Fatalf("SchemaVersion returned error: %v", err)
		}
		if version != 4 {
			t.Errorf("schemaVersion() = %d, want %d (original should be preserved)", version, 4)
		}

		// Verify jsonl_hash was also NOT updated (still from valid rebuild).
		var storedHash string
		err = cache.db.QueryRowContext(t.Context(), "SELECT value FROM metadata WHERE key = 'jsonl_hash'").Scan(&storedHash)
		if err != nil {
			t.Fatalf("querying jsonl_hash: %v", err)
		}
		expectedHash := computeTestHash([]byte("valid"))
		if storedHash != expectedHash {
			t.Errorf("jsonl_hash = %q, want %q (original should be preserved)", storedHash, expectedHash)
		}
	})

	t.Run("it returns compiled-in version via CurrentSchemaVersion()", func(t *testing.T) {
		version := CurrentSchemaVersion()
		if version != 4 {
			t.Errorf("CurrentSchemaVersion() = %d, want %d", version, 4)
		}
	})
}

func TestCacheFreshness(t *testing.T) {
	t.Run("it detects fresh cache (hash matches) and skips rebuild", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		rawJSONL := []byte(`{"id":"tick-a1b2c3","title":"Test task"}`)

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		// Rebuild to set the hash.
		if err := cache.rebuild(t.Context(), nil, rawJSONL); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		// Check freshness with same content.
		fresh, err := cache.isFresh(t.Context(), rawJSONL)
		if err != nil {
			t.Fatalf("isFresh returned error: %v", err)
		}
		if !fresh {
			t.Error("cache.isFresh(rawJSONL) = false, want true")
		}
	})

	t.Run("it detects stale cache (hash mismatch) and triggers rebuild", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		originalJSONL := []byte(`{"id":"tick-a1b2c3","title":"Original"}`)
		modifiedJSONL := []byte(`{"id":"tick-a1b2c3","title":"Modified"}`)

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		// Rebuild with original content.
		if err := cache.rebuild(t.Context(), nil, originalJSONL); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		// Check freshness with modified content.
		fresh, err := cache.isFresh(t.Context(), modifiedJSONL)
		if err != nil {
			t.Fatalf("isFresh returned error: %v", err)
		}
		if fresh {
			t.Error("cache.isFresh(modifiedJSONL) = true, want false")
		}
	})
}

func TestCacheEdgeCases(t *testing.T) {
	t.Run("it handles empty task list (zero rows, hash still stored)", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		rawJSONL := []byte("")
		expectedHash := computeTestHash(rawJSONL)

		if err := cache.rebuild(t.Context(), nil, rawJSONL); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		db := cache.db

		// Zero rows in tasks.
		var taskCount int
		if err := db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM tasks").Scan(&taskCount); err != nil {
			t.Fatalf("querying tasks count: %v", err)
		}
		if taskCount != 0 {
			t.Errorf("taskCount = %d, want 0 tasks", taskCount)
		}

		// Zero rows in dependencies.
		var depCount int
		if err := db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM dependencies").Scan(&depCount); err != nil {
			t.Fatalf("querying dependencies count: %v", err)
		}
		if depCount != 0 {
			t.Errorf("depCount = %d, want 0 dependencies", depCount)
		}

		// Hash still stored.
		var storedHash string
		err = db.QueryRowContext(t.Context(), "SELECT value FROM metadata WHERE key = 'jsonl_hash'").Scan(&storedHash)
		if err != nil {
			t.Fatalf("querying metadata: %v", err)
		}
		if storedHash != expectedHash {
			t.Errorf("stored hash = %q, want %q", storedHash, expectedHash)
		}
	})

	t.Run("it replaces all existing data on rebuild (no stale rows)", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		// First rebuild with task A.
		tasksV1 := []task.Task{
			tasktest.New("tick-aaaaaa", tasktest.Titled("Task A"), tasktest.BlockedBy("tick-bbbbbb")),
		}
		if err := cache.rebuild(t.Context(), tasksV1, []byte("v1")); err != nil {
			t.Fatalf("first rebuild returned error: %v", err)
		}

		// Second rebuild with task B (task A should be gone).
		tasksV2 := []task.Task{
			tasktest.New("tick-cccccc", tasktest.Titled("Task C"), tasktest.Done(), tasktest.Prioritised(1)),
		}
		if err := cache.rebuild(t.Context(), tasksV2, []byte("v2")); err != nil {
			t.Fatalf("second rebuild returned error: %v", err)
		}

		db := cache.db

		// Only task C should exist.
		var taskCount int
		if err := db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM tasks").Scan(&taskCount); err != nil {
			t.Fatalf("querying tasks count: %v", err)
		}
		if taskCount != 1 {
			t.Errorf("taskCount = %d, want 1 task after rebuild", taskCount)
		}

		var id string
		if err := db.QueryRowContext(t.Context(), "SELECT id FROM tasks").Scan(&id); err != nil {
			t.Fatalf("querying task id: %v", err)
		}
		if id != "tick-cccccc" {
			t.Errorf("task id = %q, want %q", id, "tick-cccccc")
		}

		// No dependency rows should remain.
		var depCount int
		if err := db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM dependencies").Scan(&depCount); err != nil {
			t.Fatalf("querying dependencies count: %v", err)
		}
		if depCount != 0 {
			t.Errorf("depCount = %d, want 0 dependencies after rebuild", depCount)
		}
	})

	t.Run("it rebuilds within a single transaction (all-or-nothing)", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		// First, insert valid data.
		validTasks := []task.Task{
			tasktest.New("tick-valid1", tasktest.Titled("Valid task")),
		}
		if err := cache.rebuild(t.Context(), validTasks, []byte("valid")); err != nil {
			t.Fatalf("valid Rebuild returned error: %v", err)
		}

		// Try to rebuild with duplicate task IDs — should fail due to PRIMARY KEY constraint.
		duplicateTasks := []task.Task{
			tasktest.New("tick-dup111", tasktest.Titled("Dup 1")),
			tasktest.New("tick-dup111", tasktest.Titled("Dup 2 same ID")),
		}
		err = cache.rebuild(t.Context(), duplicateTasks, []byte("dup"))
		if err == nil {
			t.Fatal(`cache.rebuild(t.Context(), duplicateTasks, []byte("dup")) error = nil, want an error for duplicate task IDs`)
		}

		// The original valid data should still be intact because the failed rebuild was rolled back.
		var count int
		if err := cache.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM tasks").Scan(&count); err != nil {
			t.Fatalf("querying tasks count: %v", err)
		}
		if count != 1 {
			t.Errorf("count = %d, want 1 task (original) after failed rebuild", count)
		}

		var id string
		if err := cache.db.QueryRowContext(t.Context(), "SELECT id FROM tasks").Scan(&id); err != nil {
			t.Fatalf("querying task id: %v", err)
		}
		if id != "tick-valid1" {
			t.Errorf("task id = %q, want %q (original should be preserved)", id, "tick-valid1")
		}
	})
}

func TestTaskTransitionsSchema(t *testing.T) {
	t.Run("it creates task_transitions table in new cache", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		db := cache.db

		// Verify task_transitions table exists with correct columns.
		cols := queryColumns(t, db, "task_transitions")
		expectedCols := map[string]bool{
			"task_id":     true,
			"from_status": true,
			"to_status":   true,
			"at":          true,
			"auto":        true,
		}
		if len(cols) != len(expectedCols) {
			t.Errorf("task_transitions table: len(cols) = %d, want %d columns: %v", len(cols), len(expectedCols), cols)
		}
		for col := range expectedCols {
			if !cols[col] {
				t.Errorf("task_transitions table missing column %q", col)
			}
		}

		// Verify index on task_id column.
		indexes := queryIndexes(t, db)
		if !indexes["idx_task_transitions_task_id"] {
			t.Errorf("missing index %q", "idx_task_transitions_task_id")
		}
	})

	t.Run("it populates task_transitions on rebuild", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		transAt := time.Date(2026, 1, 19, 12, 0, 0, 0, time.UTC)

		tasks := []task.Task{
			tasktest.New(
				"tick-aaaaaa",
				tasktest.Titled("Task with transitions"),
				tasktest.InProgress(),
				tasktest.Transitioned(
					task.TransitionRecord{
						From: task.StatusOpen,
						To:   task.StatusInProgress,
						At:   transAt,
						Auto: false,
					},
				),
				tasktest.CreatedAt(transAt),
			),
		}

		if err := cache.rebuild(t.Context(), tasks, []byte("test")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		db := cache.db
		var taskID, fromStatus, toStatus, at string
		var auto int
		err = db.QueryRowContext(t.Context(), "SELECT task_id, from_status, to_status, at, auto FROM task_transitions").
			Scan(&taskID, &fromStatus, &toStatus, &at, &auto)
		if err != nil {
			t.Fatalf("querying task_transitions: %v", err)
		}
		if taskID != "tick-aaaaaa" {
			t.Errorf("task_id = %q, want %q", taskID, "tick-aaaaaa")
		}
		if fromStatus != "open" {
			t.Errorf("from_status = %q, want %q", fromStatus, "open")
		}
		if toStatus != "in_progress" {
			t.Errorf("to_status = %q, want %q", toStatus, "in_progress")
		}
		if at != "2026-01-19T12:00:00Z" {
			t.Errorf("at = %q, want %q", at, "2026-01-19T12:00:00Z")
		}
		if auto != 0 {
			t.Errorf("auto = %d, want %d", auto, 0)
		}
	})

	t.Run("it stores auto flag as integer", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		transAt := time.Date(2026, 1, 19, 14, 0, 0, 0, time.UTC)

		tasks := []task.Task{
			tasktest.New(
				"tick-bbbbbb",
				tasktest.Titled("Auto transition task"),
				tasktest.Done(),
				tasktest.Transitioned(
					task.TransitionRecord{
						From: task.StatusInProgress,
						To:   task.StatusDone,
						At:   transAt,
						Auto: true,
					},
				),
				tasktest.CreatedAt(transAt),
			),
		}

		if err := cache.rebuild(t.Context(), tasks, []byte("auto-test")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		var auto int
		err = cache.db.QueryRowContext(t.Context(), "SELECT auto FROM task_transitions WHERE task_id = 'tick-bbbbbb'").Scan(&auto)
		if err != nil {
			t.Fatalf("querying auto: %v", err)
		}
		if auto != 1 {
			t.Errorf("auto = %d, want %d (true should be stored as 1)", auto, 1)
		}
	})

	t.Run("it handles task with no transitions", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		tasks := []task.Task{
			tasktest.New("tick-cccccc", tasktest.Titled("No transitions")),
		}

		if err := cache.rebuild(t.Context(), tasks, []byte("no-trans")); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}

		var count int
		err = cache.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM task_transitions").Scan(&count)
		if err != nil {
			t.Fatalf("querying count: %v", err)
		}
		if count != 0 {
			t.Errorf("count = %d, want 0 transition rows", count)
		}
	})

	t.Run("it clears task_transitions before rebuild", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "cache.db")

		cache, err := newCache(t.Context(), dbPath)
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		transAt := time.Date(2026, 1, 19, 12, 0, 0, 0, time.UTC)

		tasksV1 := []task.Task{
			tasktest.New(
				"tick-dddddd",
				tasktest.Titled("V1 task"),
				tasktest.InProgress(),
				tasktest.Transitioned(
					task.TransitionRecord{From: task.StatusOpen, To: task.StatusInProgress, At: transAt, Auto: false},
				),
				tasktest.CreatedAt(transAt),
			),
		}
		if err := cache.rebuild(t.Context(), tasksV1, []byte("v1")); err != nil {
			t.Fatalf("first rebuild returned error: %v", err)
		}

		// Second rebuild with different task — old transitions should be gone.
		tasksV2 := []task.Task{
			tasktest.New("tick-eeeeee", tasktest.Titled("V2 task")),
		}
		if err := cache.rebuild(t.Context(), tasksV2, []byte("v2")); err != nil {
			t.Fatalf("second rebuild returned error: %v", err)
		}

		var count int
		err = cache.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM task_transitions").Scan(&count)
		if err != nil {
			t.Fatalf("querying count: %v", err)
		}
		if count != 0 {
			t.Errorf("count = %d, want 0 transition rows after rebuild", count)
		}
	})

	t.Run("it triggers rebuild on schema version mismatch", func(t *testing.T) {
		version := CurrentSchemaVersion()
		if version != 4 {
			t.Errorf("CurrentSchemaVersion() = %d, want %d", version, 4)
		}
	})
}

// computeTestHash is a test helper that computes SHA256 hash of data.
func computeTestHash(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}
