package doctor

import (
	"slices"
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
		content := "{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DuplicateIDCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns passing result for a single task", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DuplicateIDCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for single task", results[0].Details)
		}
	})

	t.Run("it returns passing result for empty file (zero bytes)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte{})

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DuplicateIDCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", "", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for empty file", results[0].Details)
		}
	})

	t.Run("it detects exact-case duplicates (tick-abc123 appears twice)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DuplicateIDCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for exact-case duplicates", results[0].Details)
		}
	})

	t.Run("it detects mixed-case duplicates (tick-ABC123 and tick-abc123)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-ABC123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DuplicateIDCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for mixed-case duplicates", results[0].Details)
		}
	})

	t.Run("it reports more than two duplicates of the same ID in a single result", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DuplicateIDCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result for single duplicate group", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for triple duplicate", results[0].Details)
		}
		// All three occurrences should be listed
		if want := "Duplicate ID tick-abc123: tick-abc123 (line 1), tick-abc123 (line 2), tick-abc123 (line 3)"; results[0].Details != want {
			t.Errorf("Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it reports multiple distinct duplicate groups as separate results", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-aaa111\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-bbb222\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-aaa111\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-bbb222\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 2 {
			t.Fatalf("DuplicateIDCheck.Run over tasks.jsonl %q: len(results) = %d, want 2 results (one per duplicate group)", content, len(results))
		}
		for i, r := range results {
			if r.Passed {
				t.Errorf("results[%d].Passed = true, want false", i)
			}
		}
	})

	t.Run("it includes line numbers in the details for each duplicate occurrence", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DuplicateIDCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if want := "Duplicate ID tick-abc123: tick-abc123 (line 1), tick-abc123 (line 3)"; results[0].Details != want {
			t.Errorf("Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it includes original-case ID forms in the details", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-ABC123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DuplicateIDCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if want := "Duplicate ID tick-abc123: tick-ABC123 (line 1), tick-abc123 (line 2)"; results[0].Details != want {
			t.Errorf("Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it skips blank and whitespace-only lines", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n\n   \n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DuplicateIDCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it skips lines with invalid JSON silently", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\nnot json at all\n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DuplicateIDCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true (invalid JSON skipped)", results[0].Details)
		}
	})

	t.Run("it skips lines with missing or empty id field", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\",\"title\":\"no id\"}\n{\"id\":\"\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DuplicateIDCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true (missing/empty id skipped)", results[0].Details)
		}
	})

	t.Run("it returns failing result when tasks.jsonl does not exist", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// No tasks.jsonl created

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DuplicateIDCheck.Run with no tasks.jsonl: len(results) = %d, want 1 result", len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false when tasks.jsonl is missing", results[0].Details)
		}
		if results[0].Details != "tasks.jsonl not found" {
			t.Errorf("Details = %q, want %q", results[0].Details, "tasks.jsonl not found")
		}
		if results[0].Suggestion != "Run tick init or verify .tick directory" {
			t.Errorf("Suggestion = %q, want %q", results[0].Suggestion, "Run tick init or verify .tick directory")
		}
	})

	t.Run("it suggests Manual fix required for duplicate ID errors", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-abc123\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DuplicateIDCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DuplicateIDCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Suggestion != "Manual fix required" {
			t.Errorf("Suggestion = %q, want %q", results[0].Suggestion, "Manual fix required")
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
						t.Errorf("result %d: Name = %q, want %q", i, r.Name, "ID uniqueness")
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
						t.Errorf("results[%d].Passed = true, want false", i)
					}
					if r.Severity != SeverityError {
						t.Errorf("result %d: Severity = %q, want %q", i, r.Severity, SeverityError)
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
			t.Fatalf("DuplicateIDCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if want := "Duplicate ID tick-abc123: tick-abc123 (line 1), tick-abc123 (line 4)"; results[0].Details != want {
			t.Errorf("Details = %q, want %q", results[0].Details, want)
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
