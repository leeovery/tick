package doctor

import (
	"testing"

	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestChildBlockedByParentCheck(t *testing.T) {
	t.Run("it returns passing result when no child tasks are blocked by their parent", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.ChildOf("tick-bbb222"), tasktest.BlockedBy("tick-ccc333")),
			tasktest.New("tick-bbb222"),
			tasktest.New("tick-ccc333"),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &ChildBlockedByParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("ChildBlockedByParentCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns passing result for empty file (zero bytes)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte{})

		check := &ChildBlockedByParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("ChildBlockedByParentCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", "", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for empty file", results[0].Details)
		}
	})

	t.Run("it returns passing result when tasks have parents and blocked_by but no overlap", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.ChildOf("tick-bbb222"), tasktest.BlockedBy("tick-ccc333", "tick-ddd444")),
			tasktest.New("tick-bbb222"),
			tasktest.New("tick-ccc333"),
			tasktest.New("tick-ddd444"),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &ChildBlockedByParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("ChildBlockedByParentCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns passing result when task has parent but empty blocked_by (no dependencies)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-bbb222","blocked_by":[]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ChildBlockedByParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("ChildBlockedByParentCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns passing result when task has blocked_by but no parent (root task)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222"),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &ChildBlockedByParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("ChildBlockedByParentCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for root task", results[0].Details)
		}
	})

	t.Run("it returns failing result when a child has its direct parent in blocked_by", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.ChildOf("tick-bbb222"), tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222"),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &ChildBlockedByParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("ChildBlockedByParentCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for child blocked by parent", results[0].Details)
		}
	})

	t.Run("it returns failing result when child is blocked by parent among other valid deps", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.ChildOf("tick-bbb222"), tasktest.BlockedBy("tick-ccc333", "tick-bbb222", "tick-ddd444")),
			tasktest.New("tick-bbb222"),
			tasktest.New("tick-ccc333"),
			tasktest.New("tick-ddd444"),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &ChildBlockedByParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("ChildBlockedByParentCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for child blocked by parent among other deps", results[0].Details)
		}
	})

	t.Run("it returns one failing result per child when multiple children are blocked by the same parent", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.ChildOf("tick-ccc333"), tasktest.BlockedBy("tick-ccc333")),
			tasktest.New("tick-bbb222", tasktest.ChildOf("tick-ccc333"), tasktest.BlockedBy("tick-ccc333")),
			tasktest.New("tick-ccc333"),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &ChildBlockedByParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 2 {
			t.Fatalf("ChildBlockedByParentCheck.Run over tasks.jsonl %q: len(results) = %d, want 2 results", content, len(results))
		}
		for i, r := range results {
			if r.Passed {
				t.Errorf("results[%d].Passed = true, want false", i)
			}
		}
	})

	t.Run("it does not flag child blocked by grandparent (only direct parent checked)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// tick-aaa111's parent is tick-bbb222, grandparent is tick-ccc333
		// tick-aaa111 is blocked by tick-ccc333 (grandparent) — should NOT be flagged
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.ChildOf("tick-bbb222"), tasktest.BlockedBy("tick-ccc333")),
			tasktest.New("tick-bbb222", tasktest.ChildOf("tick-ccc333")),
			tasktest.New("tick-ccc333"),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &ChildBlockedByParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("ChildBlockedByParentCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true (grandparent not flagged)", results[0].Details)
		}
	})

	t.Run("it includes child ID and parent ID in error details", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-abc123", tasktest.ChildOf("tick-def456"), tasktest.BlockedBy("tick-def456")),
			tasktest.New("tick-def456"),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &ChildBlockedByParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("ChildBlockedByParentCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		expected := "tick-abc123 is blocked by its parent tick-def456"
		if results[0].Details != expected {
			t.Errorf("Details = %q, want %q", results[0].Details, expected)
		}
	})

	t.Run("it follows wording 'tick-{child} is blocked by its parent tick-{parent}' in details", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-111aaa", tasktest.ChildOf("tick-222bbb"), tasktest.BlockedBy("tick-222bbb")),
			tasktest.New("tick-222bbb"),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &ChildBlockedByParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("ChildBlockedByParentCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		expected := "tick-111aaa is blocked by its parent tick-222bbb"
		if results[0].Details != expected {
			t.Errorf("Details = %q, want %q", results[0].Details, expected)
		}
	})

	t.Run("it reports one error per child even if parent appears multiple times in blocked_by", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-bbb222","blocked_by":["tick-bbb222","tick-bbb222"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ChildBlockedByParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("ChildBlockedByParentCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result (deduplicated)", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for child blocked by parent", results[0].Details)
		}
	})

	t.Run("it skips unparseable lines - does not report them as child-blocked-by-parent", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t, tasktest.New("tick-aaa111", tasktest.ChildOf("tick-bbb222"), tasktest.BlockedBy("tick-ccc333"))) +
			"not json\n" +
			storedJSONL(t,
				tasktest.New("tick-bbb222"),
				tasktest.New("tick-ccc333"),
			)
		writeJSONL(t, tickDir, []byte(content))

		check := &ChildBlockedByParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("ChildBlockedByParentCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns failing result when tasks.jsonl does not exist", func(t *testing.T) {
		tickDir := setupTickDir(t)

		check := &ChildBlockedByParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("ChildBlockedByParentCheck.Run with no tasks.jsonl: len(results) = %d, want 1 result", len(results))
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

	t.Run("it suggests fix mentioning deadlock with leaf-only ready rule", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.ChildOf("tick-bbb222"), tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222"),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &ChildBlockedByParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("ChildBlockedByParentCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		expected := "Manual fix required: a parent is ready only once its children are done, so neither task can start"
		if results[0].Suggestion != expected {
			t.Errorf("Suggestion = %q, want %q", results[0].Suggestion, expected)
		}
	})

	t.Run("it uses CheckResult Name 'Child blocked by parent' for all results", func(t *testing.T) {
		tests := []struct {
			name string
			seed func(t *testing.T) string
		}{
			{
				name: "passing",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(storedJSONL(t, tasktest.New("tick-aaa111"))))
					return tickDir
				},
			},
			{
				name: "child blocked by parent",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					content := storedJSONL(t,
						tasktest.New("tick-aaa111", tasktest.ChildOf("tick-bbb222"), tasktest.BlockedBy("tick-bbb222")),
						tasktest.New("tick-bbb222"),
					)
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
				check := &ChildBlockedByParentCheck{}
				results := check.Run(t.Context(), tickDir, scanOf(tickDir))

				for i, r := range results {
					if r.Name != "Child blocked by parent" {
						t.Errorf("result %d: Name = %q, want %q", i, r.Name, "Child blocked by parent")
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
				name: "child blocked by parent",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					content := storedJSONL(t,
						tasktest.New("tick-aaa111", tasktest.ChildOf("tick-bbb222"), tasktest.BlockedBy("tick-bbb222")),
						tasktest.New("tick-bbb222"),
					)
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
				check := &ChildBlockedByParentCheck{}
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
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","parent":"tick-AAA222","blocked_by":["tick-aaa222"]}` + "\n" +
			`{"id":"tick-AAA222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &ChildBlockedByParentCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("ChildBlockedByParentCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if want := "tick-aaa111 is blocked by its parent tick-aaa222"; results[0].Passed || results[0].Details != want {
			t.Errorf("result = {Passed: %v, Details: %q}, want {Passed: false, Details: %q}", results[0].Passed, results[0].Details, want)
		}
	})

	t.Run("it does not modify tasks.jsonl (read-only verification)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte(storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.ChildOf("tick-bbb222"), tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222"),
		))
		assertReadOnly(t, tickDir, content, func() {
			check := &ChildBlockedByParentCheck{}
			check.Run(t.Context(), tickDir, scanOf(tickDir))
		})
	})
}
