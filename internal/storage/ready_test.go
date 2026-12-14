package storage

import (
	"strings"
	"testing"
)

func TestReadyConditions(t *testing.T) {
	t.Run("it provides a non-empty no-unclosed-blockers condition", func(t *testing.T) {
		cond := readyNoUnclosedBlockers()
		if cond == "" {
			t.Error("readyNoUnclosedBlockers() returned empty string")
		}
	})

	t.Run("it provides a non-empty no-open-children condition", func(t *testing.T) {
		cond := readyNoOpenChildren()
		if cond == "" {
			t.Error("readyNoOpenChildren() returned empty string")
		}
	})

	t.Run("it provides a non-empty no-blocked-ancestor condition", func(t *testing.T) {
		cond := readyNoBlockedAncestor()
		if cond == "" {
			t.Error("readyNoBlockedAncestor() returned empty string")
		}
		if !strings.Contains(cond, "NOT EXISTS") {
			t.Error("readyNoBlockedAncestor() should contain NOT EXISTS")
		}
		if !strings.Contains(cond, "WITH RECURSIVE") {
			t.Error("readyNoBlockedAncestor() should contain WITH RECURSIVE")
		}
	})

	t.Run("readyConditions returns status open plus all four conditions", func(t *testing.T) {
		conditions := readyConditions()
		if len(conditions) != 4 {
			t.Fatalf("readyConditions() returned %d conditions, want 4", len(conditions))
		}
		if conditions[0] != `t.status IN ('open', 'in_progress')` {
			t.Errorf("conditions[0] = %q, want %q", conditions[0], `t.status IN ('open', 'in_progress')`)
		}
		if conditions[1] != readyNoUnclosedBlockers() {
			t.Errorf("conditions[1] does not match readyNoUnclosedBlockers()")
		}
		if conditions[2] != readyNoOpenChildren() {
			t.Errorf("conditions[2] does not match readyNoOpenChildren()")
		}
		if conditions[3] != readyNoBlockedAncestor() {
			t.Errorf("conditions[3] does not match readyNoBlockedAncestor()")
		}
	})

	t.Run("blockedConditions returns open AND negation of ready subconditions", func(t *testing.T) {
		conditions := blockedConditions()
		if len(conditions) != 2 {
			t.Fatalf("blockedConditions() returned %d conditions, want 2", len(conditions))
		}
		if conditions[0] != `t.status IN ('open', 'in_progress')` {
			t.Errorf("conditions[0] = %q, want %q", conditions[0], `t.status IN ('open', 'in_progress')`)
		}
		// The second condition should be the disjunction (EXISTS blockers OR EXISTS open children)
		if conditions[1] == "" {
			t.Error("conditions[1] is empty")
		}
	})

	t.Run("blockedConditions includes ancestor blocker in OR clause", func(t *testing.T) {
		conditions := blockedConditions()
		if len(conditions) != 2 {
			t.Fatalf("blockedConditions() returned %d conditions, want 2", len(conditions))
		}
		if !strings.Contains(conditions[1], "ancestors") {
			t.Error("conditions[1] should contain 'ancestors' for the ancestor blocker CTE")
		}
	})

	t.Run("blockedConditions derives subqueries from readyNo conditions", func(t *testing.T) {
		conditions := blockedConditions()
		if len(conditions) != 2 {
			t.Fatalf("blockedConditions() returned %d conditions, want 2", len(conditions))
		}
		orClause := conditions[1]

		// Each readyNo*() helper returns "NOT EXISTS (...)". The blocked
		// condition should use "EXISTS (...)" with the identical inner body.
		// Verify by stripping the "NOT " prefix from each helper and checking
		// that the resulting "EXISTS (...)" string appears in the OR clause.
		helpers := []struct {
			name   string
			output string
		}{
			{"readyNoUnclosedBlockers", readyNoUnclosedBlockers()},
			{"readyNoOpenChildren", readyNoOpenChildren()},
			{"readyNoBlockedAncestor", readyNoBlockedAncestor()},
		}
		for _, h := range helpers {
			negated := strings.TrimPrefix(h.output, "NOT ")
			if negated == h.output {
				t.Fatalf("%s() output does not start with 'NOT ': %q", h.name, h.output)
			}
			if !strings.Contains(orClause, negated) {
				t.Errorf("blockedConditions OR clause does not contain negated %s().\nWant substring:\n%s\nGot:\n%s", h.name, negated, orClause)
			}
		}
	})

	t.Run("blockedConditions contains no SQL literals beyond status check", func(t *testing.T) {
		conditions := blockedConditions()
		if len(conditions) != 2 {
			t.Fatalf("blockedConditions() returned %d conditions, want 2", len(conditions))
		}
		// The status condition is the only SQL literal allowed
		if conditions[0] != `t.status IN ('open', 'in_progress')` {
			t.Errorf("conditions[0] = %q, want %q", conditions[0], `t.status IN ('open', 'in_progress')`)
		}
		// The OR clause must not contain SELECT directly — it should be
		// composed from the readyNo*() helpers, not hand-written SQL.
		// If someone adds a hand-written EXISTS subquery, this catches it:
		// count the EXISTS occurrences and ensure they match exactly 3
		// (one per helper).
		orClause := conditions[1]
		existsCount := strings.Count(orClause, "EXISTS")
		// Each helper contributes one "EXISTS" — exactly 3 total
		if existsCount != 3 {
			t.Errorf("expected exactly 3 EXISTS in OR clause, got %d", existsCount)
		}
	})
}
