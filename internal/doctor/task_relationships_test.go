package doctor

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/task"
)

// parseTaskRelationships reads tasks.jsonl from tickDir and returns the
// relationship data of each task line that loads, as the relationship checks
// read it.
func parseTaskRelationships(tickDir string) ([]TaskRelationshipData, error) {
	scan := ScanJSONLines(tickDir, nil)
	lines, err := scan.Lines, scan.Err
	if err != nil {
		return nil, err
	}
	return taskRelationshipsFromLines(lines), nil
}

func TestParseTaskRelationships(t *testing.T) {
	t.Run("it returns empty slice for empty file", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte{})

		data, err := parseTaskRelationships(tickDir)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(data) != 0 {
			t.Errorf("expected 0 entries, got %d", len(data))
		}
	})

	t.Run("it returns error for missing file", func(t *testing.T) {
		tickDir := setupTickDir(t)

		_, err := parseTaskRelationships(tickDir)

		if err == nil {
			t.Fatal("expected error for missing file, got nil")
		}
	})

	t.Run("it extracts id, parent, blocked_by, and status correctly", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-bbb222","blocked_by":["tick-ccc333"],"status":"open"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		data, err := parseTaskRelationships(tickDir)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(data) != 1 {
			t.Fatalf("expected 1 entry, got %d", len(data))
		}
		if data[0].ID != "tick-aaa111" {
			t.Errorf("expected ID %q, got %q", "tick-aaa111", data[0].ID)
		}
		if data[0].Parent != "tick-bbb222" {
			t.Errorf("expected Parent %q, got %q", "tick-bbb222", data[0].Parent)
		}
		if len(data[0].BlockedBy) != 1 || data[0].BlockedBy[0] != "tick-ccc333" {
			t.Errorf("expected BlockedBy [tick-ccc333], got %v", data[0].BlockedBy)
		}
		if data[0].Status != "open" {
			t.Errorf("expected Status %q, got %q", "open", data[0].Status)
		}
	})

	t.Run("it sets parent to empty string when parent is null", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":null}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		data, err := parseTaskRelationships(tickDir)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(data) != 1 {
			t.Fatalf("expected 1 entry, got %d", len(data))
		}
		if data[0].Parent != "" {
			t.Errorf("expected empty Parent for null, got %q", data[0].Parent)
		}
	})

	t.Run("it sets parent to empty string when parent is absent", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		data, err := parseTaskRelationships(tickDir)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(data) != 1 {
			t.Fatalf("expected 1 entry, got %d", len(data))
		}
		if data[0].Parent != "" {
			t.Errorf("expected empty Parent for absent, got %q", data[0].Parent)
		}
	})

	t.Run("it sets blocked_by to empty slice when blocked_by is null", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":null}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		data, err := parseTaskRelationships(tickDir)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(data) != 1 {
			t.Fatalf("expected 1 entry, got %d", len(data))
		}
		if data[0].BlockedBy == nil {
			t.Fatal("expected non-nil empty slice for null blocked_by")
		}
		if len(data[0].BlockedBy) != 0 {
			t.Errorf("expected empty BlockedBy for null, got %v", data[0].BlockedBy)
		}
	})

	t.Run("it sets blocked_by to empty slice when blocked_by is absent", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		data, err := parseTaskRelationships(tickDir)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(data) != 1 {
			t.Fatalf("expected 1 entry, got %d", len(data))
		}
		if data[0].BlockedBy == nil {
			t.Fatal("expected non-nil empty slice for absent blocked_by")
		}
		if len(data[0].BlockedBy) != 0 {
			t.Errorf("expected empty BlockedBy for absent, got %v", data[0].BlockedBy)
		}
	})

	t.Run("it skips blank lines, unparseable JSON, and missing or non-string id", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n" +
			"\n" +
			"   \n" +
			"not json\n" +
			`{"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","title":"no id"}` + "\n" +
			`{"id":42,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n" +
			`{"id":null,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		data, err := parseTaskRelationships(tickDir)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(data) != 2 {
			t.Fatalf("expected 2 entries, got %d", len(data))
		}
		if data[0].ID != "tick-aaa111" {
			t.Errorf("expected first ID %q, got %q", "tick-aaa111", data[0].ID)
		}
		if data[1].ID != "tick-bbb222" {
			t.Errorf("expected second ID %q, got %q", "tick-bbb222", data[1].ID)
		}
	})

	t.Run("it reports correct 1-based line numbers including blank lines", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n" +
			"\n" +
			"\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		data, err := parseTaskRelationships(tickDir)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(data) != 2 {
			t.Fatalf("expected 2 entries, got %d", len(data))
		}
		if data[0].Line != 1 {
			t.Errorf("expected first entry line 1, got %d", data[0].Line)
		}
		if data[1].Line != 4 {
			t.Errorf("expected second entry line 4, got %d", data[1].Line)
		}
	})

	t.Run("it handles trailing newline", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		data, err := parseTaskRelationships(tickDir)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(data) != 1 {
			t.Fatalf("expected 1 entry, got %d", len(data))
		}
	})

	t.Run("it extracts multiple blocked_by IDs correctly", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222","tick-ccc333","tick-ddd444"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		data, err := parseTaskRelationships(tickDir)

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(data) != 1 {
			t.Fatalf("expected 1 entry, got %d", len(data))
		}
		if len(data[0].BlockedBy) != 3 {
			t.Fatalf("expected 3 blocked_by entries, got %d", len(data[0].BlockedBy))
		}
		expected := []task.ID{"tick-bbb222", "tick-ccc333", "tick-ddd444"}
		for i, want := range expected {
			if data[0].BlockedBy[i] != want {
				t.Errorf("BlockedBy[%d] = %q, want %q", i, data[0].BlockedBy[i], want)
			}
		}
	})

	t.Run("it does not modify tasks.jsonl (read-only verification)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte(`{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-bbb222"}` + "\n")
		assertReadOnly(t, tickDir, content, func() {
			_, _ = parseTaskRelationships(tickDir)
		})
	})
}

func TestTaskRelationshipsFromLines(t *testing.T) {
	t.Run("it skips lines that do not load", func(t *testing.T) {
		lines := []JSONLine{
			{LineNum: 1, Task: task.Task{ID: "tick-aaa111", Status: task.StatusOpen}},
			{LineNum: 2, Raw: "not json", LoadErr: errors.New("invalid character")},
			{LineNum: 3, Task: task.Task{ID: "tick-bbb222"}},
		}

		result := taskRelationshipsFromLines(lines)

		if len(result) != 2 {
			t.Fatalf("expected 2 entries (skipping the line that does not load), got %d", len(result))
		}
		if result[0].ID != "tick-aaa111" {
			t.Errorf("expected first ID %q, got %q", "tick-aaa111", result[0].ID)
		}
		if result[0].Line != 1 {
			t.Errorf("expected first Line 1, got %d", result[0].Line)
		}
		if result[0].Status != "open" {
			t.Errorf("expected first Status %q, got %q", "open", result[0].Status)
		}
		if result[1].ID != "tick-bbb222" {
			t.Errorf("expected second ID %q, got %q", "tick-bbb222", result[1].ID)
		}
		if result[1].Line != 3 {
			t.Errorf("expected second Line 3, got %d", result[1].Line)
		}
	})

	t.Run("it skips tasks with no ID", func(t *testing.T) {
		lines := []JSONLine{
			{LineNum: 1, Task: task.Task{Title: "no id", Parent: "tick-bbb222"}},
		}

		result := taskRelationshipsFromLines(lines)

		if len(result) != 0 {
			t.Fatalf("expected 0 entries for a task with no ID, got %d", len(result))
		}
	})

	t.Run("it extracts all fields correctly", func(t *testing.T) {
		lines := []JSONLine{
			{
				LineNum: 5,
				Task: task.Task{
					ID:        "tick-aaa111",
					Parent:    "tick-bbb222",
					BlockedBy: []task.ID{"tick-ccc333"},
					Status:    task.StatusOpen,
				},
			},
		}

		result := taskRelationshipsFromLines(lines)

		if len(result) != 1 {
			t.Fatalf("expected 1 entry, got %d", len(result))
		}
		if result[0].ID != "tick-aaa111" {
			t.Errorf("expected ID %q, got %q", "tick-aaa111", result[0].ID)
		}
		if result[0].Parent != "tick-bbb222" {
			t.Errorf("expected Parent %q, got %q", "tick-bbb222", result[0].Parent)
		}
		if len(result[0].BlockedBy) != 1 || result[0].BlockedBy[0] != "tick-ccc333" {
			t.Errorf("expected BlockedBy [tick-ccc333], got %v", result[0].BlockedBy)
		}
		if result[0].Status != "open" {
			t.Errorf("expected Status %q, got %q", "open", result[0].Status)
		}
		if result[0].Line != 5 {
			t.Errorf("expected Line 5, got %d", result[0].Line)
		}
	})

	t.Run("it returns empty slice for empty input", func(t *testing.T) {
		result := taskRelationshipsFromLines([]JSONLine{})

		if result == nil {
			t.Fatal("expected non-nil empty slice, got nil")
		}
		if len(result) != 0 {
			t.Errorf("expected 0 entries, got %d", len(result))
		}
	})

	t.Run("it initializes BlockedBy to empty slice when absent", func(t *testing.T) {
		lines := []JSONLine{
			{LineNum: 1, Task: task.Task{ID: "tick-aaa111"}},
		}

		result := taskRelationshipsFromLines(lines)

		if len(result) != 1 {
			t.Fatalf("expected 1 entry, got %d", len(result))
		}
		if result[0].BlockedBy == nil {
			t.Fatal("expected non-nil empty slice for absent blocked_by")
		}
		if len(result[0].BlockedBy) != 0 {
			t.Errorf("expected empty BlockedBy, got %v", result[0].BlockedBy)
		}
	})
}

// mixedCaseLine is a loadable task line keyed id, created and updated in
// another case, with fields after them.
func mixedCaseLine(id, fields string) string {
	line := `{"ID":"` + id + `","Created":"2026-01-19T10:00:00Z","Updated":"2026-01-19T10:00:00Z"`
	if fields != "" {
		line += "," + fields
	}
	return line + "}"
}

func TestRelationshipChecksReadKeysInAnyCase(t *testing.T) {
	tests := []struct {
		name        string
		check       Check
		lines       []string
		wantDetails []string
	}{
		{
			name:        "orphaned parents reads a parent keyed Parent",
			check:       &OrphanedParentCheck{},
			lines:       []string{mixedCaseLine("tick-aaa111", `"Parent":"tick-zzz999"`)},
			wantDetails: []string{"tick-aaa111 references non-existent parent tick-zzz999"},
		},
		{
			name:        "orphaned dependencies reads a list keyed Blocked_By",
			check:       &OrphanedDependencyCheck{},
			lines:       []string{mixedCaseLine("tick-aaa111", `"Blocked_By":["tick-zzz999"]`)},
			wantDetails: []string{"tick-aaa111 depends on non-existent task tick-zzz999"},
		},
		{
			name:        "self-referential dependencies reads a list keyed BLOCKED_BY",
			check:       &SelfReferentialDepCheck{},
			lines:       []string{mixedCaseLine("tick-aaa111", `"BLOCKED_BY":["tick-aaa111"]`)},
			wantDetails: []string{"tick-aaa111 depends on itself"},
		},
		{
			name:  "dependency cycles reads lists keyed Blocked_by",
			check: &DependencyCycleCheck{},
			lines: []string{
				mixedCaseLine("tick-aaa111", `"Blocked_by":["tick-bbb222"]`),
				mixedCaseLine("tick-bbb222", `"Blocked_by":["tick-aaa111"]`),
			},
			wantDetails: []string{"Dependency cycle: tick-aaa111 → tick-bbb222 → tick-aaa111"},
		},
		{
			name:  "child blocked by parent reads Parent and Blocked_By",
			check: &ChildBlockedByParentCheck{},
			lines: []string{
				mixedCaseLine("tick-aaa111", ""),
				mixedCaseLine("tick-bbb222", `"Parent":"tick-aaa111","Blocked_By":["tick-aaa111"]`),
			},
			wantDetails: []string{"tick-bbb222 is blocked by its parent tick-aaa111"},
		},
		{
			name:  "parent done with open children reads a status keyed Status",
			check: &ParentDoneWithOpenChildrenCheck{},
			lines: []string{
				mixedCaseLine("tick-aaa111", `"Status":"done"`),
				mixedCaseLine("tick-bbb222", `"PARENT":"tick-aaa111","STATUS":"open"`),
			},
			wantDetails: []string{"tick-aaa111 is done but has open child tick-bbb222"},
		},
		{
			name:  "the last of two spellings of a key wins",
			check: &OrphanedParentCheck{},
			lines: []string{
				mixedCaseLine("tick-aaa111", ""),
				mixedCaseLine("tick-bbb222", `"parent":"tick-zzz999","Parent":"tick-aaa111"`),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tickDir := setupTickDir(t)
			writeJSONL(t, tickDir, []byte(strings.Join(tt.lines, "\n")+"\n"))

			results := tt.check.Run(t.Context(), tickDir, scanOf(tickDir))

			var details []string
			for _, r := range results {
				if !r.Passed {
					details = append(details, r.Details)
				}
			}
			if !slices.Equal(details, tt.wantDetails) {
				t.Errorf("Run on %q failed with %q, want %q", tt.lines, details, tt.wantDetails)
			}
		})
	}
}

func TestRelationshipChecksCountTheIDOfALineThatDoesNotLoad(t *testing.T) {
	const ts = `"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"`
	lines := []string{
		`{"id":"tick-aaa111","created":"not a time","updated":"2026-01-19T10:00:00Z"}`,
		`{"id":"tick-bbb222","priority":"high",` + ts + `}`,
		`{"id":"tick-ccc333",` + ts + `,"parent":"tick-aaa111","blocked_by":["tick-aaa111","tick-bbb222"]}`,
	}
	tests := []struct {
		name  string
		check Check
	}{
		{"orphaned parents takes the parent as known", &OrphanedParentCheck{}},
		{"orphaned dependencies takes the blockers as known", &OrphanedDependencyCheck{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tickDir := setupTickDir(t)
			writeJSONL(t, tickDir, []byte(strings.Join(lines, "\n")+"\n"))

			results := tt.check.Run(t.Context(), tickDir, scanOf(tickDir))

			if len(results) != 1 || !results[0].Passed {
				t.Errorf("Run on %q = %+v, want a single pass", lines, results)
			}
		})
	}
}

func TestRelationshipChecksJudgeATaskWithAnEmptyID(t *testing.T) {
	line := `{"id":"","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-zzz999","blocked_by":["tick-yyy888"]}`
	tests := []struct {
		name        string
		check       Check
		wantDetails string
	}{
		{"orphaned parents reports its parent", &OrphanedParentCheck{}, " references non-existent parent tick-zzz999"},
		{"orphaned dependencies reports its blocker", &OrphanedDependencyCheck{}, " depends on non-existent task tick-yyy888"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tickDir := setupTickDir(t)
			writeJSONL(t, tickDir, []byte(line+"\n"))

			results := tt.check.Run(t.Context(), tickDir, scanOf(tickDir))

			if len(results) != 1 || results[0].Passed || results[0].Details != tt.wantDetails {
				t.Errorf("Run on %s = %+v, want one failure with details %q", line, results, tt.wantDetails)
			}
		})
	}
}
