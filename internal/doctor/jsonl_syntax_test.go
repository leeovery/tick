package doctor

import (
	"slices"
	"strings"
	"testing"
)

func loadableLine(id string) string {
	return `{"id":"` + id + `","title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
}

func TestJsonlSyntaxCheck(t *testing.T) {
	t.Run("it returns passing result when every line loads as a task", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := loadableLine("tick-aaa111") + "\n" + loadableLine("tick-bbb222") + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &JsonlSyntaxCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("JsonlSyntaxCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns passing result for empty file (zero bytes)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte{})

		check := &JsonlSyntaxCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("JsonlSyntaxCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", "", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for empty file", results[0].Details)
		}
	})

	t.Run("it returns passing result when file contains only blank lines", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "\n\n\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &JsonlSyntaxCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("JsonlSyntaxCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for blank-lines-only file", results[0].Details)
		}
	})

	t.Run("it fails each whitespace-only line, naming it by number", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "   \n\n  \t  \n"
		writeJSONL(t, tickDir, []byte(content))

		check := &JsonlSyntaxCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 2 {
			t.Fatalf("JsonlSyntaxCheck.Run over tasks.jsonl %q: len(results) = %d, want 2 results", content, len(results))
		}
		for i, want := range []string{"Line 1: unexpected end of JSON input —    ", "Line 3: unexpected end of JSON input —   \t  "} {
			if results[i].Passed || results[i].Details != want {
				t.Errorf("results[%d] = %t, %q, want false, %q", i, results[i].Passed, results[i].Details, want)
			}
		}
	})

	t.Run("it returns failing result for a single malformed line with line number in details", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := loadableLine("tick-aaa111") + "\nnot json\n" + loadableLine("tick-bbb222") + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &JsonlSyntaxCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("JsonlSyntaxCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for malformed line", results[0].Details)
		}
		if want := "Line 2: invalid character 'o' in literal null (expecting 'u') — not json"; results[0].Details != want {
			t.Errorf("Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it returns one failing result per malformed line when all lines are malformed", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "bad1\nbad2\nbad3\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &JsonlSyntaxCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 3 {
			t.Fatalf("JsonlSyntaxCheck.Run over tasks.jsonl %q: len(results) = %d, want 3 results", content, len(results))
		}
		for i, r := range results {
			if r.Passed {
				t.Errorf("results[%d].Passed = true, want false", i)
			}
		}
	})

	t.Run("it returns failing results only for malformed lines when mixed with valid lines", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := loadableLine("tick-aaa111") + "\nnot json\n" + loadableLine("tick-bbb222") + "\nalso bad\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &JsonlSyntaxCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 2 {
			t.Fatalf("JsonlSyntaxCheck.Run over tasks.jsonl %q: len(results) = %d, want 2 failing results", content, len(results))
		}
		for _, r := range results {
			if r.Passed {
				t.Errorf("r.Passed = true with details %q, want false", r.Details)
			}
		}
	})

	t.Run("it skips blank lines without counting them as valid or invalid", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// Line 1: valid, Line 2: blank, Line 3: invalid
		content := loadableLine("tick-aaa111") + "\n\nnot json\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &JsonlSyntaxCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		// Only the invalid line should produce a result
		if len(results) != 1 {
			t.Fatalf("JsonlSyntaxCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false", results[0].Details)
		}
		// Line 3 is the malformed one (blank line at 2 is skipped but still counts)
		if want := "Line 3: invalid character 'o' in literal null (expecting 'u') — not json"; results[0].Details != want {
			t.Errorf("Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it skips trailing newline that produces empty last line", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := loadableLine("tick-aaa111") + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &JsonlSyntaxCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("JsonlSyntaxCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true (trailing newline should not be an error)", results[0].Details)
		}
	})

	t.Run("it returns failing result when tasks.jsonl does not exist", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// No tasks.jsonl created

		check := &JsonlSyntaxCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("JsonlSyntaxCheck.Run with no tasks.jsonl: len(results) = %d, want 1 result", len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false when tasks.jsonl is missing", results[0].Details)
		}
		if results[0].Details != "tasks.jsonl not found" {
			t.Errorf("Details = %q, want %q", results[0].Details, "tasks.jsonl not found")
		}
	})

	t.Run("it suggests Manual fix required for syntax errors", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := "not json\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &JsonlSyntaxCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("JsonlSyntaxCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Suggestion != "Manual fix required" {
			t.Errorf("Suggestion = %q, want %q", results[0].Suggestion, "Manual fix required")
		}
	})

	t.Run("it suggests Run tick init or verify .tick directory when file is missing", func(t *testing.T) {
		tickDir := setupTickDir(t)

		check := &JsonlSyntaxCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("JsonlSyntaxCheck.Run with no tasks.jsonl: len(results) = %d, want 1 result", len(results))
		}
		expected := "Run tick init or verify .tick directory"
		if results[0].Suggestion != expected {
			t.Errorf("Suggestion = %q, want %q", results[0].Suggestion, expected)
		}
	})

	t.Run("it uses CheckResult Name JSONL syntax for all results", func(t *testing.T) {
		tests := []struct {
			name string
			seed func(t *testing.T) string
		}{
			{
				name: "passing",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(loadableLine("tick-aaa111")+"\n"))
					return tickDir
				},
			},
			{
				name: "syntax error",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte("not json\n"))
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
				check := &JsonlSyntaxCheck{}
				results := check.Run(t.Context(), tickDir, scanOf(tickDir))

				for i, r := range results {
					if r.Name != "JSONL syntax" {
						t.Errorf("result %d: Name = %q, want %q", i, r.Name, "JSONL syntax")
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
				name: "syntax error",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte("not json\n"))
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
				check := &JsonlSyntaxCheck{}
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

	t.Run("it reports correct 1-based line numbers (skipped blank lines still count in numbering)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// Line 1: valid, Line 2: blank, Line 3: blank, Line 4: invalid, Line 5: valid
		content := loadableLine("tick-aaa111") + "\n\n\nnot json\n" + loadableLine("tick-bbb222") + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &JsonlSyntaxCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("JsonlSyntaxCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if want := "Line 4: invalid character 'o' in literal null (expecting 'u') — not json"; results[0].Details != want {
			t.Errorf("Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it truncates long malformed line content in details", func(t *testing.T) {
		tickDir := setupTickDir(t)
		longLine := strings.Repeat("x", 200)
		content := longLine + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &JsonlSyntaxCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("JsonlSyntaxCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		// Should contain truncated content (80 chars) with "..."
		if want := "Line 1: invalid character 'x' looking for beginning of value — " + strings.Repeat("x", 80) + "..."; results[0].Details != want {
			t.Errorf("Details = %q, want %q", results[0].Details, want)
		}
	})

	t.Run("it fails a line that does not load as a task, giving the loader's reason", func(t *testing.T) {
		tests := []struct {
			name       string
			line       string
			wantReason string
		}{
			{"whitespace-only", "  \t ", "unexpected end of JSON input"},
			{"null", "null", `invalid created timestamp "": parsing time "" as "2006-01-02T15:04:05Z": cannot parse "" as "2006"`},
			{"array", "[]", "json: cannot unmarshal array into Go value of type task.taskJSON"},
			{"empty object", "{}", `invalid created timestamp "": parsing time "" as "2006-01-02T15:04:05Z": cannot parse "" as "2006"`},
			{"malformed JSON", "{\"id\":", "unexpected end of JSON input"},
			{
				"wrong-typed field",
				`{"id":"tick-ccc333","title":"T","priority":"high"}`,
				"json: cannot unmarshal string into Go struct field taskJSON.priority of type int",
			},
			{
				"unparseable created timestamp",
				`{"id":"tick-ccc333","title":"T","created":"yesterday"}`,
				`invalid created timestamp "yesterday": parsing time "yesterday" as "2006-01-02T15:04:05Z": cannot parse "yesterday" as "2006"`,
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				tickDir := setupTickDir(t)
				content := loadableLine("tick-aaa111") + "\n" + loadableLine("tick-bbb222") + "\n" + tc.line + "\n"
				writeJSONL(t, tickDir, []byte(content))

				results := (&JsonlSyntaxCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

				if len(results) != 1 {
					t.Fatalf("JsonlSyntaxCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result: %+v", content, len(results), results)
				}
				want := CheckResult{
					Name:       "JSONL syntax",
					Passed:     false,
					Severity:   SeverityError,
					Details:    "Line 3: " + tc.wantReason + " — " + tc.line,
					Suggestion: "Manual fix required",
				}
				if results[0] != want {
					t.Errorf("result = %+v, want %+v", results[0], want)
				}
			})
		}
	})

	t.Run("it passes a line that loads but carries values the loader does not restrict", func(t *testing.T) {
		tests := []struct {
			name   string
			fields string
		}{
			{"status outside the allowed values", `"status":"bogus","priority":2`},
			{"type outside the allowed values", `"status":"open","priority":2,"type":"weird"`},
			{"priority above 4", `"status":"open","priority":9`},
			{"priority below 0", `"status":"open","priority":-1`},
			{"repeated tag", `"status":"open","priority":2,"tags":["x","x"]`},
			{"repeated ref", `"status":"open","priority":2,"refs":["gh-1","gh-1"]`},
			{"repeated blocker", `"status":"open","priority":2,"blocked_by":["tick-aaa111","tick-aaa111"]`},
			{"field the task does not define", `"status":"open","priority":2,"bogus_field":999`},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				tickDir := setupTickDir(t)
				line := `{"id":"tick-bbb222","title":"T",` + tc.fields + `,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
				writeJSONL(t, tickDir, []byte(loadableLine("tick-aaa111")+"\n"+line+"\n"))

				results := (&JsonlSyntaxCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

				want := []CheckResult{{Name: "JSONL syntax", Passed: true}}
				if !slices.Equal(results, want) {
					t.Errorf("results = %+v, want %+v", results, want)
				}
			})
		}
	})

	t.Run("it does not modify tasks.jsonl (read-only verification)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte(loadableLine("tick-aaa111") + "\nnot json\n" + loadableLine("tick-bbb222") + "\n")
		assertReadOnly(t, tickDir, content, func() {
			check := &JsonlSyntaxCheck{}
			check.Run(t.Context(), tickDir, scanOf(tickDir))
		})
	})
}
