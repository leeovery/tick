package doctor

import "testing"

func TestParentDoneWithOpenChildrenCheck(t *testing.T) {
	t.Run("it returns passing result when no parent is done with open children", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"open"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns passing result for empty file (zero bytes)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte{})

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for empty file", results[0].Details)
		}
	})

	t.Run("it returns passing result when parent is done and all children are done", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"done"}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"done"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns passing result when parent is done and all children are cancelled", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"cancelled"}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"cancelled"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns passing result when parent is done with mix of done and cancelled children (no open)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"done"}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"cancelled"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns passing result when parent is open with open children (not flagged)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"open"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns passing result when parent is in_progress with open children (not flagged)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"in_progress"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"open"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns passing result when parent is cancelled with open children (not flagged)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"cancelled"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"open"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns passing result when parent is done with a child whose status is outside the four (not flagged)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"closed"}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns warning result when parent is done with one open child (status open)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"open"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for done parent with open child", results[0].Details)
		}
		if results[0].Severity != SeverityWarning {
			t.Errorf("Severity = %q, want %q", results[0].Severity, SeverityWarning)
		}
	})

	t.Run("it returns warning result when parent is done with one in_progress child", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"in_progress"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for done parent with in_progress child", results[0].Details)
		}
		if results[0].Severity != SeverityWarning {
			t.Errorf("Severity = %q, want %q", results[0].Severity, SeverityWarning)
		}
	})

	t.Run("it returns one warning per open child when parent is done with multiple open children", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"open"}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"in_progress"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 2 {
			t.Fatalf("len(results) = %d, want 2 results", len(results))
		}
		for i, r := range results {
			if r.Passed {
				t.Errorf("results[%d].Passed = true, want false", i)
			}
			if r.Severity != SeverityWarning {
				t.Errorf("result %d: Severity = %q, want %q", i, r.Severity, SeverityWarning)
			}
		}
	})

	t.Run("it returns warnings only for open children - done and cancelled children of same parent not flagged", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"open"}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"done"}` + "\n" +
			`{"id":"tick-ddd444","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"cancelled"}` + "\n" +
			`{"id":"tick-eee555","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"in_progress"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 2 {
			t.Fatalf("len(results) = %d, want 2 results (open + in_progress)", len(results))
		}
		for i, r := range results {
			if r.Passed {
				t.Errorf("results[%d].Passed = true, want false", i)
			}
		}
	})

	t.Run("it returns warnings across multiple parents - each done parent with open children produces own warnings", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"open"}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-ddd444","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-ccc333","status":"in_progress"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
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

	t.Run("it uses SeverityWarning for parent-done-with-open-children findings", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"open"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if results[0].Severity != SeverityWarning {
			t.Errorf("Severity = %q, want %q", results[0].Severity, SeverityWarning)
		}
	})

	t.Run("it uses SeverityError (not SeverityWarning) when tasks.jsonl does not exist", func(t *testing.T) {
		tickDir := setupTickDir(t)

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for missing file", results[0].Details)
		}
		if results[0].Severity != SeverityError {
			t.Errorf("Severity = %q, want %q", results[0].Severity, SeverityError)
		}
	})

	t.Run("it includes parent ID and child ID in warning details", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-parent1","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-child1","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-parent1","status":"open"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		expected := "tick-parent1 is done but has open child tick-child1"
		if results[0].Details != expected {
			t.Errorf("Details = %q, want %q", results[0].Details, expected)
		}
	})

	t.Run("it follows wording 'tick-{parent} is done but has open child tick-{child}' in details", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"in_progress"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		expected := "tick-aaa111 is done but has open child tick-bbb222"
		if results[0].Details != expected {
			t.Errorf("Details = %q, want %q", results[0].Details, expected)
		}
	})

	t.Run("it suggests 'Review whether parent was completed prematurely' for warnings", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"open"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		expected := "Review whether parent was completed prematurely"
		if results[0].Suggestion != expected {
			t.Errorf("Suggestion = %q, want %q", results[0].Suggestion, expected)
		}
	})

	t.Run("it uses CheckResult Name 'Parent done with open children' for all results", func(t *testing.T) {
		tests := []struct {
			name string
			seed func(t *testing.T) string
		}{
			{
				name: "passing",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(`{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open"}`+"\n"))
					return tickDir
				},
			},
			{
				name: "warning",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
						`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"open"}` + "\n"
					writeJSONL(t, tickDir, []byte(content))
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
				check := &ParentDoneWithOpenChildrenCheck{}
				results := check.Run(t.Context(), tickDir, scanOf(tickDir))

				for i, r := range results {
					if r.Name != "Parent done with open children" {
						t.Errorf("result %d: Name = %q, want %q", i, r.Name, "Parent done with open children")
					}
				}
			})
		}
	})

	t.Run("it skips parent IDs that do not exist as parseable tasks (orphaned parent - handled by task 3-1)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// tick-bbb222 references parent tick-missing which doesn't exist in data
		// The check should skip tick-missing as a parent since it's not in the status map
		content := `{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-missing","status":"open"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true (orphaned parents skipped)", results[0].Details)
		}
	})

	t.Run("it skips unparseable lines - does not report them in parent-child analysis", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			"not json\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"done"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns failing result when tasks.jsonl does not exist", func(t *testing.T) {
		tickDir := setupTickDir(t)

		check := &ParentDoneWithOpenChildrenCheck{}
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

	t.Run("it compares IDs as loading reads them, lower-cased", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-AAA111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"open"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ParentDoneWithOpenChildrenCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if want := "tick-aaa111 is done but has open child tick-bbb222"; results[0].Passed || results[0].Details != want {
			t.Errorf("result = {Passed: %v, Details: %q}, want {Passed: false, Details: %q}", results[0].Passed, results[0].Details, want)
		}
	})

	t.Run("it does not modify tasks.jsonl (read-only verification)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte(`{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"open"}` + "\n")
		assertReadOnly(t, tickDir, content, func() {
			check := &ParentDoneWithOpenChildrenCheck{}
			check.Run(t.Context(), tickDir, scanOf(tickDir))
		})
	})

	t.Run("warnings-only report produces exit code 0 when combined with DiagnosticRunner (integration)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-aaa111","status":"open"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		runner := NewDiagnosticRunner()
		runner.Register(&ParentDoneWithOpenChildrenCheck{})

		report := runner.RunAll(t.Context(), tickDir)

		if report.HasErrors() {
			t.Error("report.HasErrors() = true, want false for warnings-only report")
		}
		if report.WarningCount() != 1 {
			t.Errorf("report.WarningCount() = %d, want 1 warning", report.WarningCount())
		}
	})
}
