package doctor

import (
	"testing"
)

func TestDependencyCycleCheck(t *testing.T) {
	t.Run("it returns passing result when no dependency cycles exist", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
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

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for empty file", results[0].Details)
		}
	})

	t.Run("it returns passing result when tasks have dependencies but no cycles (valid DAG)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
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
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for no dependencies", results[0].Details)
		}
	})

	t.Run("it detects a simple 2-node cycle (A depends on B, B depends on A)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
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
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-ccc333"]}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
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
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-ccc333"]}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-ddd444"]}` + "\n" +
			`{"id":"tick-ddd444","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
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
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-ddd444"]}` + "\n" +
			`{"id":"tick-ddd444","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-ccc333"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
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

	t.Run("it does not report a chain that is not a cycle (A\u2192B\u2192C with no back-edge)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-ccc333"]}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true for chain without cycle", results[0].Details)
		}
	})

	t.Run("it does not report self-references (handled by task 3-3)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		if !results[0].Passed {
			t.Errorf("results[0].Passed = false with details %q, want true (self-references excluded)", results[0].Details)
		}
	})

	t.Run("it excludes self-references from adjacency list to avoid false cycle detection", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// A has self-ref and depends on B, B depends on A — only A→B→A is a real cycle
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111","tick-bbb222"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result (self-ref excluded from graph)", len(results))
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
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-missing"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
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
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-ccc333"]}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n" +
			`{"id":"tick-ddd444","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-eee555"]}` + "\n" +
			`{"id":"tick-eee555","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-fff666"]}` + "\n" +
			`{"id":"tick-fff666","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n" +
			`{"id":"tick-ggg777","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-hhh888"]}` + "\n" +
			`{"id":"tick-hhh888","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-ggg777"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 2 {
			t.Fatalf("len(results) = %d, want 2 results (two cycles)", len(results))
		}
		for i, r := range results {
			if r.Passed {
				t.Errorf("results[%d].Passed = true, want false", i)
			}
		}
	})

	t.Run("it reports each unique cycle as a separate failing CheckResult", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-ddd444"]}` + "\n" +
			`{"id":"tick-ddd444","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-ccc333"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 2 {
			t.Fatalf("len(results) = %d, want 2 results", len(results))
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
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result (deduplicated)", len(results))
		}
		if results[0].Passed {
			t.Errorf("results[0].Passed = true with details %q, want false for cycle", results[0].Details)
		}
	})

	t.Run("it formats cycle details as 'Dependency cycle: tick-A \u2192 tick-B \u2192 tick-C \u2192 tick-A'", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-ccc333"]}` + "\n" +
			`{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
		}
		expected := "Dependency cycle: tick-aaa111 \u2192 tick-bbb222 \u2192 tick-ccc333 \u2192 tick-aaa111"
		if results[0].Details != expected {
			t.Errorf("Details = %q, want %q", results[0].Details, expected)
		}
	})

	t.Run("it uses deterministic ordering in cycle output (lexicographically smallest ID first)", func(t *testing.T) {
		tickDir := setupTickDir(t)
		// Write tasks in non-alphabetical order, cycle should still normalize to tick-aaa111 first
		content := `{"id":"tick-ccc333","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n" +
			`{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-ccc333"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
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
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
			"not json\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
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

		check := &DependencyCycleCheck{}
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

	t.Run("it suggests 'Manual fix required' for cycle errors", func(t *testing.T) {
		tickDir := setupTickDir(t)
		content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n"
		writeJSONL(t, tickDir, []byte(content))

		check := &DependencyCycleCheck{}
		results := check.Run(t.Context(), tickDir, scanOf(tickDir))

		if len(results) != 1 {
			t.Fatalf("len(results) = %d, want 1 result", len(results))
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
					writeJSONL(t, tickDir, []byte(`{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`+"\n"))
					return tickDir
				},
			},
			{
				name: "cycle",
				seed: func(t *testing.T) string {
					tickDir := setupTickDir(t)
					content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
						`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n"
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
					content := `{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
						`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n"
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
		content := []byte(`{"id":"tick-aaa111","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-bbb222"]}` + "\n" +
			`{"id":"tick-bbb222","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","blocked_by":["tick-aaa111"]}` + "\n")
		assertReadOnly(t, tickDir, content, func() {
			check := &DependencyCycleCheck{}
			check.Run(t.Context(), tickDir, scanOf(tickDir))
		})
	})
}
