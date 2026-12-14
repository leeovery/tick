package doctor

import (
	"slices"
	"testing"
)

func TestIDFormatCheck(t *testing.T) {
	t.Run("it returns passing result when all IDs match tick-{6 hex} format", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &IDFormatCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("IDFormatCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns passing result for empty file (zero bytes)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte{})

		check := &IDFormatCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("IDFormatCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", "", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for empty file", results[0].Details)
		}
	})

	t.Run("it returns failing result for empty ID field with line number in details", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &IDFormatCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("IDFormatCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for empty ID", results[0].Details)
		}
		if want := "Line 1: invalid ID '' — expected format tick-{6 hex}"; results[0].Details != want {
			t.Errorf("results[0].Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it returns failing result when id field is missing from JSON object", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\",\"title\":\"no id here\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &IDFormatCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("IDFormatCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for missing id key", results[0].Details)
		}
		if want := "Line 1: missing id field"; results[0].Details != want {
			t.Errorf("results[0].Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it passes an ID written in another case, judging it as loading reads it", func(t *testing.T) {
		for _, id := range []string{"tick-A1B2C3", "tick-a1B2c3", "TICK-A1B2C3"} {
			t.Run(id, func(t *testing.T) {
				tickDir := setupTickDir(t)
				writeJSONL(t, tickDir, []byte(`{"id":"`+id+`","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`+"\n"))

				results := (&IDFormatCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

				if len(results) != 1 || !results[0].Passed {
					t.Errorf("ID %s: results = %+v, want one passing result", id, results)
				}
			})
		}
	})

	t.Run("it returns failing result for extra chars beyond 6 hex (e.g., tick-a1b2c3d4)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-a1b2c3d4\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &IDFormatCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("IDFormatCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for extra hex chars", results[0].Details)
		}
		if want := "Line 1: invalid ID 'tick-a1b2c3d4' — expected format tick-{6 hex}"; results[0].Details != want {
			t.Errorf("results[0].Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it returns failing result for fewer than 6 hex chars (e.g., tick-a1b)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-a1b\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &IDFormatCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("IDFormatCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for fewer hex chars", results[0].Details)
		}
		if want := "Line 1: invalid ID 'tick-a1b' — expected format tick-{6 hex}"; results[0].Details != want {
			t.Errorf("results[0].Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it returns failing result for wrong prefix (e.g., task-a1b2c3)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"task-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &IDFormatCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("IDFormatCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for wrong prefix", results[0].Details)
		}
		if want := "Line 1: invalid ID 'task-a1b2c3' — expected format tick-{6 hex}"; results[0].Details != want {
			t.Errorf("results[0].Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it returns failing result for missing prefix (e.g., a1b2c3)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &IDFormatCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("IDFormatCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for missing prefix", results[0].Details)
		}
		if want := "Line 1: invalid ID 'a1b2c3' — expected format tick-{6 hex}"; results[0].Details != want {
			t.Errorf("results[0].Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it returns passing result for numeric-only random part (tick-123456)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-123456\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &IDFormatCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("IDFormatCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for numeric-only hex", results[0].Details)
		}
	})

	t.Run("it returns failing results for each invalid ID when mixed valid and invalid", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"bad\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"also-bad\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &IDFormatCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 2 {
			t.Fatalf("IDFormatCheck.Run over tasks.jsonl %q: len(results) = %d, want 2 failing results", content, len(results))
		}
		for _, r := range results {
			if r.Passed {
				t.Errorf("r.Passed = true with details %q, want false", r.Details)
			}
		}
	})

	t.Run("it reports correct count of failures — one per invalid ID", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"bad1\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"bad2\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"bad3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &IDFormatCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 3 {
			t.Fatalf("IDFormatCheck.Run over tasks.jsonl %q: len(results) = %d, want 3 results (one per invalid ID)", content, len(results))
		}
	})

	t.Run("it skips unparseable lines silently", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\nnot json at all\n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &IDFormatCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("IDFormatCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true (unparseable lines should be skipped)", results[0].Details)
		}
	})

	t.Run("it skips blank lines without error", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n\n\n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &IDFormatCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("IDFormatCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns failing result when tasks.jsonl does not exist", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// No tasks.jsonl created

		check := &IDFormatCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("IDFormatCheck.Run with no tasks.jsonl: len(results) = %d, want 1 result", len(results))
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

	t.Run("it shows actual invalid ID value in error details", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"WRONG-FORMAT\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &IDFormatCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("IDFormatCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if want := "Line 1: invalid ID 'WRONG-FORMAT' — expected format tick-{6 hex}"; results[0].Details != want {
			t.Errorf("Details = %q, want %q, the ID as the line writes it", results[0].Details, want)
		}
	})

	t.Run("it suggests Manual fix required for all format violations", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "{\"id\":\"bad1\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"bad2\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &IDFormatCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		for i, r := range results {
			if r.Suggestion != "Manual fix required" {
				t.Errorf("result %d: Suggestion = %q, want %q", i, r.Suggestion, "Manual fix required")
			}
		}
	})

	t.Run("it uses CheckResult Name ID format for all results", func(t *testing.T) {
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
				name: "format violation",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte("{\"id\":\"bad\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"))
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
				check := &IDFormatCheck{}
				results := check.Run(t.Context(), tickDir, scanOf(tickDir))

				for i, r := range results {
					if r.Name != "ID format" {
						t.Errorf("result %d: Name = %q, want %q", i, r.Name, "ID format")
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
				name: "format violation",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte("{\"id\":\"bad\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n"))
					return tickDir
				},
			},
			{
				name: "missing id key",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte("{\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\",\"title\":\"no id\"}\n"))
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
				check := &IDFormatCheck{}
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

	t.Run("it reports a null id as a missing id field", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(`{"id":null,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`+"\n"))

		results := (&IDFormatCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

		want := []CheckResult{{Name: "ID format", Passed: false, Severity: SeverityError, Details: "Line 1: missing id field", Suggestion: "Manual fix required"}}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it leaves a line whose id is not a string to the JSONL syntax check", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte(`{"id":42,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`+"\n"))

		results := (&IDFormatCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

		want := []CheckResult{{Name: "ID format", Passed: true}}
		if !slices.Equal(results, want) {
			t.Errorf("results = %+v, want %+v", results, want)
		}
	})

	t.Run("it judges the ID the store loads, whatever spelling of the key carried it", func(t *testing.T) {
		tests := []struct {
			name string
			line string
			want []CheckResult
		}{
			{
				name: "a valid ID keyed ID passes",
				line: `{"ID":"tick-a1b2c3","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`,
				want: []CheckResult{{Name: "ID format", Passed: true}},
			},
			{
				name: "an invalid ID keyed Id is named",
				line: `{"Id":"bad","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`,
				want: []CheckResult{{Name: "ID format", Passed: false, Severity: SeverityError, Details: "Line 1: invalid ID 'bad' — expected format tick-{6 hex}", Suggestion: "Manual fix required"}},
			},
			{
				name: "the last of two spellings wins",
				line: `{"id":"bad","ID":"tick-a1b2c3","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`,
				want: []CheckResult{{Name: "ID format", Passed: true}},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				tickDir := setupTickDir(t)
				writeJSONL(t, tickDir, []byte(tt.line+"\n"))

				results := (&IDFormatCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

				if !slices.Equal(results, tt.want) {
					t.Errorf("Run on %s = %+v, want %+v", tt.line, results, tt.want)
				}
			})
		}
	})

	t.Run("it does not modify tasks.jsonl (read-only verification)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte("{\"id\":\"tick-a1b2c3\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"bad\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n{\"id\":\"tick-d4e5f6\",\"created\":\"2026-01-19T10:00:00Z\",\"updated\":\"2026-01-19T10:00:00Z\"}\n")
		assertReadOnly(t, tickDir, content, func() {
			check := &IDFormatCheck{}
			check.Run(t.Context(), tickDir, scanOf(tickDir))
		})
	})
}
