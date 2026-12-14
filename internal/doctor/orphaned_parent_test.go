package doctor

import (
	"testing"
)

func TestOrphanedParentCheck(t *testing.T) {
	t.Run("it returns passing result when all parents are valid", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns passing result for empty file", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte{})

		check := &OrphanedParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for empty file", results[0].Details)
		}
	})

	t.Run("it returns passing result when no tasks have parents", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns failing result when task references non-existent parent", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-missing"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for orphaned parent", results[0].Details)
		}
		if want := "tick-aaa111 references non-existent parent tick-missing"; results[0].Details != want {
			t.Errorf("Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it returns one failing result per orphaned parent reference", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-missing1"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-missing2"}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 2 {
			t.Fatalf("len(results) = %d, want 2 results", len(results))
		}
		for i, r := range results {
			if r.Passed {
				t.Errorf("results[%d].Passed = true, want false", i)
			}
		}
	})

	t.Run("it includes child ID and missing parent ID in details", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-child1","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-parent1"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if want := "tick-child1 references non-existent parent tick-parent1"; results[0].Details != want {
			t.Errorf("Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it follows spec wording for details", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-child1","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-parent1"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		expected := "tick-child1 references non-existent parent tick-parent1"
		if results[0].Details != expected {
			t.Errorf("Details = %q, want %q", results[0].Details, expected)
		}
	})

	t.Run("it treats null parent as valid root task (not flagged)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":null}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for null parent", results[0].Details)
		}
	})

	t.Run("it treats absent parent as valid root task (not flagged)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for absent parent", results[0].Details)
		}
	})

	t.Run("it skips unparseable lines", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n" +
			"not json\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns failing result with init suggestion when file is missing", func(t *testing.T) {
		tickDir := setupTickDir(t)

		check := &OrphanedParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for missing file", results[0].Details)
		}
		if results[0].Details != "tasks.jsonl not found" {
			t.Errorf("Details = %q, want %q", results[0].Details, "tasks.jsonl not found")
		}
		if results[0].Suggestion != "Run tick init or verify .tick directory" {
			t.Errorf("Suggestion = %q, want %q", results[0].Suggestion, "Run tick init or verify .tick directory")
		}
	})

	t.Run("it suggests Manual fix required for orphaned parent errors", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-missing"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if results[0].Suggestion != "Manual fix required" {
			t.Errorf("Suggestion = %q, want %q", results[0].Suggestion, "Manual fix required")
		}
	})

	t.Run("it uses Name Orphaned parents for all results", func(t *testing.T) {
		tests := []struct {
			name string
			seed func(t *testing.T) string
		}{
			{
				name: "passing",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(`{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`+"\n"))
					return tickDir
				},
			},
			{
				name: "orphaned parent",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(`{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-missing"}`+"\n"))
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
				check := &OrphanedParentCheck{}
				results := check.Run(t.Context(), tickDir, scanOf(tickDir))

				for i, r := range results {
					if r.Name != "Orphaned parents" {
						t.Errorf("result %d: Name = %q, want %q", i, r.Name, "Orphaned parents")
					}
				}
			})
		}
	})

	t.Run("it uses SeverityError for all failures", func(t *testing.T) {
		tests := []struct {
			name string
			seed func(t *testing.T) string
		}{
			{
				name: "orphaned parent",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(`{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-missing"}`+"\n"))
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
				check := &OrphanedParentCheck{}
				results := check.Run(t.Context(), tickDir, scanOf(tickDir))

				for i, r := range results {
					if r.Passed {
						t.Errorf("results[%d].Passed = true, want false", i)
					}
					if r.Severity != SeverityError {
						t.Errorf("result %d: Severity = %q, want %q", i, r.Severity, SeverityError)
					}
				}
			})
		}
	})

	t.Run("it compares IDs as loading reads them, lower-cased", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-AAA111"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true (tick-AAA111 loads as tick-aaa111)", results[0].Details)
		}
	})

	t.Run("it does not modify tasks.jsonl (read-only verification)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte(`{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-missing"}` + "\n")
		assertReadOnly(t, tickDir, content, func() {
			check := &OrphanedParentCheck{}
			check.Run(t.Context(), tickDir, scanOf(tickDir))
		})
	})
}
