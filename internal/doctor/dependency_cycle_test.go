package doctor

import (
	"testing"

	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestDependencyCycleCheck(t *testing.T) {
	t.Run("it returns passing result when no dependency cycles exist", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222"),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns passing result for empty file (zero bytes)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		writeJSONL(t, tickDir, []byte{})

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", "", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for empty file", results[0].Details)
		}
	})

	t.Run("it returns passing result when tasks have dependencies but no cycles (valid DAG)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111"),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-aaa111")),
			tasktest.New("tick-ccc333", tasktest.BlockedBy("tick-bbb222")),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for valid DAG", results[0].Details)
		}
	})

	t.Run("it returns passing result when tasks have no dependencies (all empty blocked_by)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":[]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for no dependencies", results[0].Details)
		}
	})

	t.Run("it detects a simple 2-node cycle (A depends on B, B depends on A)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-aaa111")),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for 2-node cycle", results[0].Details)
		}
		expected := "Dependency cycle: tick-aaa111 \u2192 tick-bbb222 \u2192 tick-aaa111"
		if results[0].Details != expected {
			t.Errorf("Details = %q, want %q", results[0].Details, expected)
		}
	})

	t.Run("it detects a 3-node cycle (A\u2192B\u2192C\u2192A)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-ccc333")),
			tasktest.New("tick-ccc333", tasktest.BlockedBy("tick-aaa111")),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for 3-node cycle", results[0].Details)
		}
		expected := "Dependency cycle: tick-aaa111 \u2192 tick-bbb222 \u2192 tick-ccc333 \u2192 tick-aaa111"
		if results[0].Details != expected {
			t.Errorf("Details = %q, want %q", results[0].Details, expected)
		}
	})

	t.Run("it detects a longer cycle (4+ nodes)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-ccc333")),
			tasktest.New("tick-ccc333", tasktest.BlockedBy("tick-ddd444")),
			tasktest.New("tick-ddd444", tasktest.BlockedBy("tick-aaa111")),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for 4-node cycle", results[0].Details)
		}
		expected := "Dependency cycle: tick-aaa111 \u2192 tick-bbb222 \u2192 tick-ccc333 \u2192 tick-ddd444 \u2192 tick-aaa111"
		if results[0].Details != expected {
			t.Errorf("Details = %q, want %q", results[0].Details, expected)
		}
	})

	t.Run("it detects multiple independent cycles in the same graph", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-aaa111")),
			tasktest.New("tick-ccc333", tasktest.BlockedBy("tick-ddd444")),
			tasktest.New("tick-ddd444", tasktest.BlockedBy("tick-ccc333")),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 2 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 2 results", content, len(results))
		}
		for i, r := range results {
			if r.Passed {
				t.Errorf("results[%d].Passed = true, want false", i)
			}
		}
	})

	t.Run("it does not report a chain that is not a cycle (A\u2192B\u2192C with no back-edge)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-ccc333")),
			tasktest.New("tick-ccc333"),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for chain without cycle", results[0].Details)
		}
	})

	t.Run("it does not report self-references (handled by task 3-3)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t, tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-aaa111")))
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true (self-references excluded)", results[0].Details)
		}
	})

	t.Run("it excludes self-references from adjacency list to avoid false cycle detection", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// A has self-ref and depends on B, B depends on A — only A→B→A is a real cycle
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-aaa111", "tick-bbb222")),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-aaa111")),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result (self-ref excluded from graph)", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for the real 2-node cycle", results[0].Details)
		}
		expected := "Dependency cycle: tick-aaa111 \u2192 tick-bbb222 \u2192 tick-aaa111"
		if results[0].Details != expected {
			t.Errorf("Details = %q, want %q", results[0].Details, expected)
		}
	})

	t.Run("it excludes orphaned dependency references from adjacency list (non-existent targets)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// A depends on non-existent tick-missing — should not affect cycle detection
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-missing")),
			tasktest.New("tick-bbb222"),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true (orphaned refs excluded)", results[0].Details)
		}
	})

	t.Run("it handles complex graph with both cycles and valid chains - reports only cycles", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// Cycle: aaa→bbb→ccc→aaa
		// Valid chain: ddd→eee→fff (no cycle)
		// Another cycle: ggg→hhh→ggg
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-ccc333")),
			tasktest.New("tick-ccc333", tasktest.BlockedBy("tick-aaa111")),
			tasktest.New("tick-ddd444", tasktest.BlockedBy("tick-eee555")),
			tasktest.New("tick-eee555", tasktest.BlockedBy("tick-fff666")),
			tasktest.New("tick-fff666"),
			tasktest.New("tick-ggg777", tasktest.BlockedBy("tick-hhh888")),
			tasktest.New("tick-hhh888", tasktest.BlockedBy("tick-ggg777")),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 2 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 2 results (two cycles)", content, len(results))
		}
		for i, r := range results {
			if r.Passed {
				t.Errorf("results[%d].Passed = true, want false", i)
			}
		}
	})

	t.Run("it reports each unique cycle as a separate failing CheckResult", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-aaa111")),
			tasktest.New("tick-ccc333", tasktest.BlockedBy("tick-ddd444")),
			tasktest.New("tick-ddd444", tasktest.BlockedBy("tick-ccc333")),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 2 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 2 results", content, len(results))
		}
		for i, r := range results {
			if r.Passed {
				t.Errorf("results[%d].Passed = true, want false", i)
			}
			if r.Name != "Dependency cycles" {
				t.Errorf("result %d: Name = %q, want %q", i, r.Name, "Dependency cycles")
			}
		}
	})

	t.Run("it deduplicates cycles found from different starting nodes", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// A→B→A is the same cycle whether discovered starting from A or B
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-aaa111")),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result (deduplicated)", content, len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for cycle", results[0].Details)
		}
	})

	t.Run("it formats cycle details as 'Dependency cycle: tick-A \u2192 tick-B \u2192 tick-C \u2192 tick-A'", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-ccc333")),
			tasktest.New("tick-ccc333", tasktest.BlockedBy("tick-aaa111")),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		expected := "Dependency cycle: tick-aaa111 \u2192 tick-bbb222 \u2192 tick-ccc333 \u2192 tick-aaa111"
		if results[0].Details != expected {
			t.Errorf("Details = %q, want %q", results[0].Details, expected)
		}
	})

	t.Run("it uses deterministic ordering in cycle output (lexicographically smallest ID first)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// Write tasks in non-alphabetical order, cycle should still normalize to tick-aaa111 first
		content := storedJSONL(t,
			tasktest.New("tick-ccc333", tasktest.BlockedBy("tick-aaa111")),
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-ccc333")),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		expected := "Dependency cycle: tick-aaa111 \u2192 tick-bbb222 \u2192 tick-ccc333 \u2192 tick-aaa111"
		if results[0].Details != expected {
			t.Errorf("Details = %q, want %q", results[0].Details, expected)
		}
	})

	t.Run("it finds a cycle through references in another case, printing it lower-cased", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"TICK-AAA111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["Tick-Aaa111"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		results := (&DependencyCycleCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

		want := "Dependency cycle: tick-aaa111 \u2192 tick-bbb222 \u2192 tick-aaa111"
		if len(results) != 1 || results[0].Passed || results[0].Details != want {
			t.Errorf("results = %+v, want one failure with Details %q", results, want)
		}
	})

	t.Run("it skips unparseable lines - does not include them in dependency graph", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t, tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222"))) +
			"not json\n" +
			storedJSONL(t, tasktest.New("tick-bbb222"))
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true", results[0].Details)
		}
	})

	t.Run("it returns failing result when tasks.jsonl does not exist", func(t *testing.T) {
		tickDir := setupTickDir(t)

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run with no tasks.jsonl: len(results) = %d, want 1 result", len(results))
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

	t.Run("it suggests 'Manual fix required' for cycle errors", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-aaa111")),
		)
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("DependencyCycleCheck.Run over tasks.jsonl %q: len(results) = %d, want 1 result", content, len(results))
		}
		if results[0].Suggestion != "Manual fix required" {
			t.Errorf("Suggestion = %q, want %q", results[0].Suggestion, "Manual fix required")
		}
	})

	t.Run("it uses CheckResult Name 'Dependency cycles' for all results", func(t *testing.T) {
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
				name: "cycle",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					content := storedJSONL(t,
						tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
						tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-aaa111")),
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
				check := &DependencyCycleCheck{}
				results := check.Run(t.Context(), tickDir, scanOf(tickDir))

				for i, r := range results {
					if r.Name != "Dependency cycles" {
						t.Errorf("result %d: Name = %q, want %q", i, r.Name, "Dependency cycles")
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
				name: "cycle",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					content := storedJSONL(t,
						tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
						tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-aaa111")),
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
				check := &DependencyCycleCheck{}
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

	t.Run("it does not modify tasks.jsonl (read-only verification)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := []byte(storedJSONL(t,
			tasktest.New("tick-aaa111", tasktest.BlockedBy("tick-bbb222")),
			tasktest.New("tick-bbb222", tasktest.BlockedBy("tick-aaa111")),
		))
		assertReadOnly(t, tickDir, content, func() {
			check := &DependencyCycleCheck{}
			check.Run(t.Context(), tickDir, scanOf(tickDir))
		})
	})
}
