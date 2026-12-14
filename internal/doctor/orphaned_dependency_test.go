package doctor

import (
	"testing"
)

func TestOrphanedDependencyCheck(t *testing.T) {
	t.Run("it returns passing result when all blocked_by refs are valid", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedDependencyCheck{}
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

		check := &OrphanedDependencyCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for empty file", results[0].Details)
		}
	})

	t.Run("it returns passing result when no tasks have blocked_by", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedDependencyCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns failing result when task refs non-existent dep", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-missing"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedDependencyCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for orphaned dependency", results[0].Details)
		}
	})

	t.Run("it returns one result per orphaned dep when single task has multiple orphaned deps", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-missing1","tick-missing2"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedDependencyCheck{}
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

	t.Run("it returns one result per orphaned dep across multiple tasks", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-missing1"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-missing2"]}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedDependencyCheck{}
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

	t.Run("it includes task ID and missing dep ID in details", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-child1","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-dep1"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedDependencyCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if want := "tick-child1 depends on non-existent task tick-dep1"; results[0].Details != want {
			t.Errorf("Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it follows spec wording for details pattern", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-child1","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-dep1"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedDependencyCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		expected := "tick-child1 depends on non-existent task tick-dep1"
		if results[0].Details != expected {
			t.Errorf("Details = %q, want %q", results[0].Details, expected)
		}
	})

	t.Run("it treats empty blocked_by array as valid", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":[]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedDependencyCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for empty blocked_by array", results[0].Details)
		}
	})

	t.Run("it treats null blocked_by as valid", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":null}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedDependencyCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for null blocked_by", results[0].Details)
		}
	})

	t.Run("it treats absent blocked_by as valid", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedDependencyCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for absent blocked_by", results[0].Details)
		}
	})

	t.Run("it only flags invalid refs in mix of valid and invalid", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111","tick-missing"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedDependencyCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result (only invalid ref)", len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for orphaned dependency", results[0].Details)
		}
		if want := "tick-bbb222 depends on non-existent task tick-missing"; results[0].Details != want {
			t.Errorf("Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it skips unparseable lines", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n" +
			"not json\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedDependencyCheck{}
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

		check := &OrphanedDependencyCheck{}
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

	t.Run("it suggests Manual fix required for orphaned dependency errors", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-missing"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedDependencyCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if results[0].Suggestion != "Manual fix required" {
			t.Errorf("Suggestion = %q, want %q", results[0].Suggestion, "Manual fix required")
		}
	})

	t.Run("it uses Name Orphaned dependencies for all results", func(t *testing.T) {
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
				name: "orphaned dep",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(`{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-missing"]}`+"\n"))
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
				check := &OrphanedDependencyCheck{}
				results := check.Run(t.Context(), tickDir, scanOf(tickDir))

				for i, r := range results {
					if r.Name != "Orphaned dependencies" {
						t.Errorf("result %d: Name = %q, want %q", i, r.Name, "Orphaned dependencies")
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
				name: "orphaned dep",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(`{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-missing"]}`+"\n"))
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
				check := &OrphanedDependencyCheck{}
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
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-AAA111"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedDependencyCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true (tick-AAA111 loads as tick-aaa111)", results[0].Details)
		}
	})

	t.Run("it reads the ID of a line that does not load as loading reads an ID", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"TICK-AAA111","created":"not a time","updated":"2026-01-19T10:00:00Z"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &OrphanedDependencyCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 || !results[0].Passed {
			t.Errorf("results = %+v, want one passing result", results)
		}
	})

	t.Run("it does not modify tasks.jsonl (read-only verification)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte(`{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-missing"]}` + "\n")
		assertReadOnly(t, tickDir, content, func() {
			check := &OrphanedDependencyCheck{}
			check.Run(t.Context(), tickDir, scanOf(tickDir))
		})
	})
}
