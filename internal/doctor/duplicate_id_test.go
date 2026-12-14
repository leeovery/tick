package doctor

import (
	"slices"
	"strings"
	"testing"
)

func TestDuplicateIDCheck(t *testing.T) {
	t.Run("it groups the IDs the store loads, whatever spelling of the key carried each", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(`{"ID":"tick-abc123","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`+"\n"+
			`{"Id":"TICK-ABC123","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`+"\n"+
			`{"id":"tick-zzz999","ID":"tick-def456","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`+"\n"+
			`{"id":"tick-zzz999","ID":"tick-def456","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`+"\n"))

		results := (&DuplicateIDCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

		want := []CheckResult{
			{Name: "ID uniqueness", Passed: false, Severity: SeverityError, Details: "Duplicate ID tick-abc123: tick-abc123 (line 1), TICK-ABC123 (line 2)", Suggestion: "Manual fix required"},
			{Name: "ID uniqueness", Passed: false, Severity: SeverityError, Details: "Duplicate ID tick-def456: tick-def456 (line 3), tick-def456 (line 4)", Suggestion: "Manual fix required"},
		}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it counts the ID of a line that does not load, which is still in the file", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(`{"id":"tick-abc123","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`+"\n"+
			`{"id":"TICK-ABC123","created":"not a time","updated":"2026-01-19T10:00:00Z"}`+"\n"))

		results := (&DuplicateIDCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

		want := []CheckResult{{Name: "ID uniqueness", Passed: false, Severity: SeverityError, Details: "Duplicate ID tick-abc123: tick-abc123 (line 1), TICK-ABC123 (line 2)", Suggestion: "Manual fix required"}}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it returns passing result when no duplicate IDs exist", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte("{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if !results[0].Passed {
			t.Errorf("expected Passed true, got false; details: %s", results[0].Details)
		}
	})

	t.Run("it returns passing result for a single task", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte("{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if !results[0].Passed {
			t.Errorf("expected Passed true for single task; details: %s", results[0].Details)
		}
	})

	t.Run("it returns passing result for empty file (zero bytes)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte{})

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if !results[0].Passed {
			t.Errorf("expected Passed true for empty file; details: %s", results[0].Details)
		}
	})

	t.Run("it detects exact-case duplicates (tick-abc123 appears twice)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte("{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if results[0].Passed {
			t.Error("expected Passed false for exact-case duplicates")
		}
	})

	t.Run("it detects mixed-case duplicates (tick-ABC123 and tick-abc123)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte("{\"id\":\"tick-ABC123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if results[0].Passed {
			t.Error("expected Passed false for mixed-case duplicates")
		}
	})

	t.Run("it reports more than two duplicates of the same ID in a single result", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result for single duplicate group, got %d", len(results))
		}
		if results[0].Passed {
			t.Error("expected Passed false for triple duplicate")
		}
		// All three occurrences should be listed
		if !strings.Contains(results[0].Details, "line 1") {
			t.Errorf("expected Details to mention line 1, got: %s", results[0].Details)
		}
		if !strings.Contains(results[0].Details, "line 2") {
			t.Errorf("expected Details to mention line 2, got: %s", results[0].Details)
		}
		if !strings.Contains(results[0].Details, "line 3") {
			t.Errorf("expected Details to mention line 3, got: %s", results[0].Details)
		}
	})

	t.Run("it reports multiple distinct duplicate groups as separate results", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-aaa111\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-bbb222\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-aaa111\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-bbb222\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 2 {
			t.Fatalf("expected 2 results (one per duplicate group), got %d", len(results))
		}
		for i, r := range results {
			if r.Passed {
				t.Errorf("result %d: expected Passed false", i)
			}
		}
	})

	t.Run("it includes line numbers in the details for each duplicate occurrence", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte("{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if !strings.Contains(results[0].Details, "line 1") {
			t.Errorf("expected Details to contain 'line 1', got: %s", results[0].Details)
		}
		if !strings.Contains(results[0].Details, "line 3") {
			t.Errorf("expected Details to contain 'line 3', got: %s", results[0].Details)
		}
	})

	t.Run("it includes original-case ID forms in the details", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte("{\"id\":\"tick-ABC123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if !strings.Contains(results[0].Details, "tick-ABC123") {
			t.Errorf("expected Details to contain original-case 'tick-ABC123', got: %s", results[0].Details)
		}
		if !strings.Contains(results[0].Details, "tick-abc123") {
			t.Errorf("expected Details to contain original-case 'tick-abc123', got: %s", results[0].Details)
		}
	})

	t.Run("it skips blank and whitespace-only lines", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n\n   \n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if !results[0].Passed {
			t.Errorf("expected Passed true; details: %s", results[0].Details)
		}
	})

	t.Run("it skips lines with invalid JSON silently", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\nnot json at all\n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if !results[0].Passed {
			t.Errorf("expected Passed true (invalid JSON skipped); details: %s", results[0].Details)
		}
	})

	t.Run("it skips lines with missing or empty id field", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\",\"title\":\"no id\"}\n{\"id\":\"\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if !results[0].Passed {
			t.Errorf("expected Passed true (missing/empty id skipped); details: %s", results[0].Details)
		}
	})

	t.Run("it returns failing result when tasks.jsonl does not exist", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// No tasks.jsonl created

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if results[0].Passed {
			t.Error("expected Passed false when tasks.jsonl missing")
		}
		if results[0].Details != "tasks.jsonl not found" {
			t.Errorf("expected Details %q, got %q", "tasks.jsonl not found", results[0].Details)
		}
		if results[0].Suggestion != "Run tick init or verify .tick directory" {
			t.Errorf("expected Suggestion %q, got %q", "Run tick init or verify .tick directory", results[0].Suggestion)
		}
	})

	t.Run("it suggests Manual fix required for duplicate ID errors", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte("{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if results[0].Suggestion != "Manual fix required" {
			t.Errorf("expected Suggestion %q, got %q", "Manual fix required", results[0].Suggestion)
		}
	})

	t.Run("it uses CheckResult Name ID uniqueness for all results", func(t *testing.T) {
		tests := []struct {
			name string
			seed func(t *testing.T) string
		}{
			{
				name: "passing",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte("{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"))
					return tickDir
				},
			},
			{
				name: "duplicate",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte("{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"))
					return tickDir
				},
			},
			{
				name: "missing file",
				seed: func(t *testing.T) string {
					return setupTickDir(t)
				},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				tickDir := tc.seed(t)
				check := &DuplicateIDCheck{}
				results := check.Run(t.Context(), tickDir, scanOf(tickDir))

				for i, r := range results {
					if r.Name != "ID uniqueness" {
						t.Errorf("result %d: expected Name %q, got %q", i, "ID uniqueness", r.Name)
					}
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
				name: "duplicate",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte("{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"))
					return tickDir
				},
			},
			{
				name: "missing file",
				seed: func(t *testing.T) string {
					return setupTickDir(t)
				},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				tickDir := tc.seed(t)
				check := &DuplicateIDCheck{}
				results := check.Run(t.Context(), tickDir, scanOf(tickDir))

				for i, r := range results {
					if r.Passed {
						t.Errorf("result %d: expected Passed false", i)
					}
					if r.Severity != SeverityError {
						t.Errorf("result %d: expected Severity %q, got %q", i, SeverityError, r.Severity)
					}
				}
			})
		}
	})

	t.Run("it reports correct 1-based line numbers", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// Line 1: unique, Line 2: blank, Line 3: blank, Line 4: duplicate of line 1's id, Line 5: unique
		content := "{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n\n\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if !strings.Contains(results[0].Details, "line 1") {
			t.Errorf("expected Details to reference line 1, got: %s", results[0].Details)
		}
		if !strings.Contains(results[0].Details, "line 4") {
			t.Errorf("expected Details to reference line 4, got: %s", results[0].Details)
		}
	})

	t.Run("it does not modify tasks.jsonl (read-only verification)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte("{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n")
		assertReadOnly(t, tickDir, content, func() {
			check := &DuplicateIDCheck{}
			check.Run(t.Context(), tickDir, scanOf(tickDir))
		})
	})
}
