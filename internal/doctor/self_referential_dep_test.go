package doctor

import (
	"testing"

	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestSelfReferentialDepCheck(t *testing.T) {
	t.Run("it returns passing result when no tasks have self-referential deps", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222"),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &SelfReferentialDepCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("SelfReferentialDepCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns passing result for empty file", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte{})

		check := &SelfReferentialDepCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("SelfReferentialDepCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", "", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for empty file", results[0].Details)
		}
	})

	t.Run("it returns passing result when tasks have deps but none self-referential", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111"),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-aaa111")),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &SelfReferentialDepCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("SelfReferentialDepCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns failing result when task lists itself in blocked_by", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t, tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-aaa111")))
		writeJSONL(t, tickDir, []byte(content))

		check := &SelfReferentialDepCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("SelfReferentialDepCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for self-referential dependency", results[0].Details)
		}
	})

	t.Run("it detects self-ref among other valid deps", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111"),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-aaa111", "tick-bbb222")),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &SelfReferentialDepCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("SelfReferentialDepCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for self-referential dependency among valid deps", results[0].Details)
		}
	})

	t.Run("it returns one result per self-referential task when multiple tasks self-ref", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-aaa111")),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-ccc333"),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &SelfReferentialDepCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 2 {
			t.Fatalf("SelfReferentialDepCheck.Run over tasks.jsonl %q: len(results) = %d, want 2 results", content, len(results))
		}
		for i, r := range results {
			if r.Passed {
				t.Errorf("results[%d].Passed = true, want false", i)
			}
		}
	})

	t.Run("it includes task ID in details", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t, tasktest.New("tick-abc123", tasktest.BlockedBy("tick-abc123")))
		writeJSONL(t, tickDir, []byte(content))

		check := &SelfReferentialDepCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("SelfReferentialDepCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		expected := "tick-abc123 depends on itself"
		if results[0].Details != expected {
			t.Errorf("Details = %q, want %q", results[0].Details, expected)
		}
	})

	t.Run("it reports one error per task even with duplicate self-refs in blocked_by", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111","tick-aaa111"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &SelfReferentialDepCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("SelfReferentialDepCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result (deduplicated)", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for self-referential dependency", results[0].Details)
		}
	})

	t.Run("it skips unparseable lines", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t, tasktest.New("tick-aaa111")) +
			"not json\n" +
			storedJSONL(t, tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-aaa111")))
		writeJSONL(t, tickDir, []byte(content))

		check := &SelfReferentialDepCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("SelfReferentialDepCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns failing result with init suggestion when file is missing", func(t *testing.T) {
		tickDir := setupTickDir(t)

		check := &SelfReferentialDepCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("SelfReferentialDepCheck.Run with no tasks.jsonl: len(results) = %d, want 1 result", len(results))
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

	t.Run("it suggests Manual fix required for self-referential errors", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t, tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-aaa111")))
		writeJSONL(t, tickDir, []byte(content))

		check := &SelfReferentialDepCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("SelfReferentialDepCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Suggestion != "Manual fix required" {
			t.Errorf("Suggestion = %q, want %q", results[0].Suggestion, "Manual fix required")
		}
	})

	t.Run("it uses Name Self-referential dependencies for all results", func(t *testing.T) {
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
				name: "self-ref",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(storedJSONL(t, tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-aaa111")))))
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
				check := &SelfReferentialDepCheck{}
				results := check.Run(t.Context(), tickDir, scanOf(tickDir))

				for i, r := range results {
					if r.Name != "Self-referential dependencies" {
						t.Errorf("result %d: Name = %q, want %q", i, r.Name, "Self-referential dependencies")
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
				name: "self-ref",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					writeJSONL(t, tickDir, []byte(storedJSONL(t, tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-aaa111")))))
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
				check := &SelfReferentialDepCheck{}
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

	t.Run("it skips empty blocked_by", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":[]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &SelfReferentialDepCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("SelfReferentialDepCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for empty blocked_by", results[0].Details)
		}
	})

	t.Run("it compares IDs as loading reads them, lower-cased", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-AAA111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &SelfReferentialDepCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("SelfReferentialDepCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if want := "tick-aaa111 depends on itself"; results[0].Passed || results[0].Details != want {
			t.Errorf("result = {Passed: %v, Details: %q}, want {Passed: false, Details: %q}", results[0].Passed, results[0].Details, want)
		}
	})

	t.Run("it does not modify tasks.jsonl (read-only verification)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte(storedJSONL(t, tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-aaa111"))))
		assertReadOnly(t, tickDir, content, func() {
			check := &SelfReferentialDepCheck{}
			check.Run(t.Context(), tickDir, scanOf(tickDir))
		})
	})
}
