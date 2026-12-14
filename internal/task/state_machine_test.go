package task

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func makeTask(status Status, closed *time.Time) *Task {
	now := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	return &Task{
		ID:       "tick-a1b2c3",
		Title:    "Test task",
		Status:   status,
		Priority: 2,
		Created:  now,
		Updated:  now,
		Closed:   closed,
	}
}

func closedTime() *time.Time {
	t := time.Date(2026, 1, 16, 12, 0, 0, 0, time.UTC)
	return &t
}

// transitionAt is the time the tests pass to the functions that stamp it.
func transitionAt() time.Time {
	return time.Date(2026, 2, 3, 9, 30, 15, 0, time.UTC)
}

func TestChangeStatus_ValidTransitions(t *testing.T) {
	tests := []struct {
		name       string
		command    Action
		fromStatus Status
		toStatus   Status
		closed     *time.Time
	}{
		{
			name:       "it transitions open to in_progress via start",
			command:    "start",
			fromStatus: StatusOpen,
			toStatus:   StatusInProgress,
			closed:     nil,
		},
		{
			name:       "it transitions open to done via done",
			command:    "done",
			fromStatus: StatusOpen,
			toStatus:   StatusDone,
			closed:     nil,
		},
		{
			name:       "it transitions in_progress to done via done",
			command:    "done",
			fromStatus: StatusInProgress,
			toStatus:   StatusDone,
			closed:     nil,
		},
		{
			name:       "it transitions open to cancelled via cancel",
			command:    "cancel",
			fromStatus: StatusOpen,
			toStatus:   StatusCancelled,
			closed:     nil,
		},
		{
			name:       "it transitions in_progress to cancelled via cancel",
			command:    "cancel",
			fromStatus: StatusInProgress,
			toStatus:   StatusCancelled,
			closed:     nil,
		},
		{
			name:       "it transitions done to open via reopen",
			command:    "reopen",
			fromStatus: StatusDone,
			toStatus:   StatusOpen,
			closed:     closedTime(),
		},
		{
			name:       "it transitions cancelled to open via reopen",
			command:    "reopen",
			fromStatus: StatusCancelled,
			toStatus:   StatusOpen,
			closed:     closedTime(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := makeTask(tt.fromStatus, tt.closed)

			result, err := changeStatus(task, tt.command, transitionAt())
			if err != nil {
				t.Fatalf("changeStatus returned unexpected error: %v", err)
			}

			if task.Status != tt.toStatus {
				t.Errorf("expected status %q, got %q", tt.toStatus, task.Status)
			}
			if result.OldStatus != tt.fromStatus {
				t.Errorf("expected OldStatus %q, got %q", tt.fromStatus, result.OldStatus)
			}
			if result.NewStatus != tt.toStatus {
				t.Errorf("expected NewStatus %q, got %q", tt.toStatus, result.NewStatus)
			}
			if !task.Updated.Equal(transitionAt()) {
				t.Errorf("Updated = %v, want %v", task.Updated, transitionAt())
			}
		})
	}
}

func TestChangeStatus_InvalidTransitions(t *testing.T) {
	tests := []struct {
		name       string
		command    Action
		fromStatus Status
		closed     *time.Time
		want       string
	}{
		{
			name:       "it rejects start on in_progress task",
			command:    "start",
			fromStatus: StatusInProgress,
			want:       "cannot start task tick-a1b2c3 — status is 'in_progress'",
		},
		{
			name:       "it rejects start on done task",
			command:    "start",
			fromStatus: StatusDone,
			want:       "cannot start task tick-a1b2c3 — status is 'done'",
			closed:     closedTime(),
		},
		{
			name:       "it rejects start on cancelled task",
			command:    "start",
			fromStatus: StatusCancelled,
			want:       "cannot start task tick-a1b2c3 — status is 'cancelled'",
			closed:     closedTime(),
		},
		{
			name:       "it rejects done on done task",
			command:    "done",
			fromStatus: StatusDone,
			want:       "cannot complete task tick-a1b2c3 — status is 'done'",
			closed:     closedTime(),
		},
		{
			name:       "it rejects done on cancelled task",
			command:    "done",
			fromStatus: StatusCancelled,
			want:       "cannot complete task tick-a1b2c3 — status is 'cancelled'",
			closed:     closedTime(),
		},
		{
			name:       "it rejects cancel on done task",
			command:    "cancel",
			fromStatus: StatusDone,
			want:       "cannot cancel task tick-a1b2c3 — status is 'done'",
			closed:     closedTime(),
		},
		{
			name:       "it rejects cancel on cancelled task",
			command:    "cancel",
			fromStatus: StatusCancelled,
			want:       "cannot cancel task tick-a1b2c3 — status is 'cancelled'",
			closed:     closedTime(),
		},
		{
			name:       "it rejects reopen on open task",
			command:    "reopen",
			fromStatus: StatusOpen,
			want:       "cannot reopen task tick-a1b2c3 — status is 'open'",
		},
		{
			name:       "it rejects reopen on in_progress task",
			command:    "reopen",
			fromStatus: StatusInProgress,
			want:       "cannot reopen task tick-a1b2c3 — status is 'in_progress'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := makeTask(tt.fromStatus, tt.closed)

			_, err := changeStatus(task, tt.command, transitionAt())
			if err == nil {
				t.Fatalf("expected error for %s on %s task, got nil", tt.command, tt.fromStatus)
			}

			if err.Error() != tt.want {
				t.Errorf("changeStatus(%s) on %s error = %q, want %q", tt.command, tt.fromStatus, err.Error(), tt.want)
			}
		})
	}
}

func TestChangeStatus_NoModificationOnError(t *testing.T) {
	t.Run("it does not modify task on invalid transition", func(t *testing.T) {
		original := makeTask(StatusDone, closedTime())
		originalStatus := original.Status
		originalUpdated := original.Updated
		originalClosed := *original.Closed

		_, err := changeStatus(original, "start", transitionAt())
		if err == nil {
			t.Fatal("expected error, got nil")
		}

		if original.Status != originalStatus {
			t.Errorf("status was modified: expected %q, got %q", originalStatus, original.Status)
		}
		if !original.Updated.Equal(originalUpdated) {
			t.Errorf("updated was modified: expected %v, got %v", originalUpdated, original.Updated)
		}
		if original.Closed == nil {
			t.Error("closed was cleared on invalid transition")
		} else if !original.Closed.Equal(originalClosed) {
			t.Errorf("closed was modified: expected %v, got %v", originalClosed, *original.Closed)
		}
	})
}

func TestChangeStatus_ClosedTimestamp(t *testing.T) {
	t.Run("it sets closed timestamp when transitioning to done", func(t *testing.T) {
		task := makeTask(StatusOpen, nil)

		_, err := changeStatus(task, "done", transitionAt())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if task.Closed == nil {
			t.Fatal("expected closed timestamp to be set, got nil")
		}
		if !task.Closed.Equal(transitionAt()) {
			t.Errorf("Closed = %v, want %v", *task.Closed, transitionAt())
		}
	})

	t.Run("it sets closed timestamp when transitioning to cancelled", func(t *testing.T) {
		task := makeTask(StatusOpen, nil)

		_, err := changeStatus(task, "cancel", transitionAt())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if task.Closed == nil {
			t.Fatal("expected closed timestamp to be set, got nil")
		}
		if !task.Closed.Equal(transitionAt()) {
			t.Errorf("Closed = %v, want %v", *task.Closed, transitionAt())
		}
	})

	t.Run("it clears closed timestamp when reopening", func(t *testing.T) {
		task := makeTask(StatusDone, closedTime())

		_, err := changeStatus(task, "reopen", transitionAt())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if task.Closed != nil {
			t.Errorf("expected closed to be nil after reopen, got %v", *task.Closed)
		}
	})
}

func TestChangeStatus_UpdatedTimestamp(t *testing.T) {
	t.Run("it updates the updated timestamp on every valid transition", func(t *testing.T) {
		commands := []struct {
			command Action
			status  Status
			closed  *time.Time
		}{
			{"start", StatusOpen, nil},
			{"done", StatusOpen, nil},
			{"cancel", StatusInProgress, nil},
			{"reopen", StatusDone, closedTime()},
		}

		for _, cmd := range commands {
			t.Run(string(cmd.command), func(t *testing.T) {
				task := makeTask(cmd.status, cmd.closed)

				_, err := changeStatus(task, cmd.command, transitionAt())
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}

				if !task.Updated.Equal(transitionAt()) {
					t.Errorf("Updated = %v, want %v", task.Updated, transitionAt())
				}
			})
		}
	})
}

func TestValidateAddDepOverAStoreHeldInMixedCase(t *testing.T) {
	line := func(id, status, parent string, blockedBy ...string) string {
		deps, _ := json.Marshal(blockedBy)
		return fmt.Sprintf(`{"id":%q,"title":"T","status":%q,"priority":2,"parent":%q,"blocked_by":%s,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`, id, status, parent, deps)
	}
	tasks := decodeTasks(t,
		line("TICK-AAA111", "open", "", "Tick-Ccc333"),
		line("tick-bbb222", "open", "", "TICK-AAA111"),
		line("Tick-Ccc333", "open", "TICK-PPP000"),
		line("TICK-PPP000", "open", ""),
		line("TICK-XXX999", "cancelled", ""),
	)

	t.Run("it finds a cycle through mixed-case references and prints it lower-cased", func(t *testing.T) {
		err := ValidateAddDep(tasks, ParseID("TICK-CCC333"), ParseID("tick-BBB222"))

		want := "cannot add dependency - creates cycle: tick-ccc333 → tick-bbb222 → tick-aaa111 → tick-ccc333"
		if err == nil || err.Error() != want {
			t.Errorf("ValidateAddDep() = %v, want %q", err, want)
		}
	})

	t.Run("it refuses a child blocked by its mixed-case parent", func(t *testing.T) {
		err := ValidateAddDep(tasks, "tick-ccc333", "tick-ppp000")

		want := "cannot add dependency - tick-ccc333 cannot be blocked by its parent tick-ppp000 (would create unworkable task due to leaf-only ready rule)"
		if err == nil || err.Error() != want {
			t.Errorf("ValidateAddDep() = %v, want %q", err, want)
		}
	})

	t.Run("it refuses a mixed-case cancelled blocker, naming it lower-cased", func(t *testing.T) {
		err := ValidateAddDep(tasks, "tick-bbb222", "tick-xxx999")

		assertCancelledTask(t, err, "cannot add dependency on cancelled task", "tick-xxx999")
	})
}

func TestValidateAddDep(t *testing.T) {
	t.Run("it allows valid dependency between unrelated tasks", func(t *testing.T) {
		tasks := []Task{
			{ID: "tick-aaa"},
			{ID: "tick-bbb"},
		}

		err := ValidateAddDep(tasks, "tick-aaa", "tick-bbb")
		if err != nil {
			t.Errorf("expected no error for valid dependency, got: %v", err)
		}
	})

	t.Run("it rejects direct self-reference", func(t *testing.T) {
		tasks := []Task{
			{ID: "tick-aaa"},
		}

		err := ValidateAddDep(tasks, "tick-aaa", "tick-aaa")
		if err == nil {
			t.Fatal("expected error for self-reference, got nil")
		}

		expected := "cannot add dependency - creates cycle: tick-aaa → tick-aaa"
		if err.Error() != expected {
			t.Errorf("expected error %q, got %q", expected, err.Error())
		}
	})

	t.Run("it rejects 2-node cycle with path", func(t *testing.T) {
		tasks := []Task{
			{ID: "tick-aaa", BlockedBy: []ID{"tick-bbb"}},
			{ID: "tick-bbb"},
		}

		err := ValidateAddDep(tasks, "tick-bbb", "tick-aaa")
		if err == nil {
			t.Fatal("expected error for 2-node cycle, got nil")
		}

		expected := "cannot add dependency - creates cycle: tick-bbb → tick-aaa → tick-bbb"
		if err.Error() != expected {
			t.Errorf("expected error %q, got %q", expected, err.Error())
		}
	})

	t.Run("it rejects 3+ node cycle with full path", func(t *testing.T) {
		tasks := []Task{
			{ID: "tick-aaa", BlockedBy: []ID{"tick-bbb"}},
			{ID: "tick-bbb", BlockedBy: []ID{"tick-ccc"}},
			{ID: "tick-ccc"},
		}

		err := ValidateAddDep(tasks, "tick-ccc", "tick-aaa")
		if err == nil {
			t.Fatal("expected error for 3+ node cycle, got nil")
		}

		expected := "cannot add dependency - creates cycle: tick-ccc → tick-aaa → tick-bbb → tick-ccc"
		if err.Error() != expected {
			t.Errorf("expected error %q, got %q", expected, err.Error())
		}
	})

	t.Run("it rejects child blocked by own parent", func(t *testing.T) {
		tasks := []Task{
			{ID: "tick-parent"},
			{ID: "tick-child", Parent: "tick-parent"},
		}

		err := ValidateAddDep(tasks, "tick-child", "tick-parent")
		if err == nil {
			t.Fatal("expected error for child blocked by parent, got nil")
		}

		expected := "cannot add dependency - tick-child cannot be blocked by its parent tick-parent (would create unworkable task due to leaf-only ready rule)"
		if err.Error() != expected {
			t.Errorf("expected error %q, got %q", expected, err.Error())
		}
	})

	t.Run("it allows parent blocked by own child", func(t *testing.T) {
		tasks := []Task{
			{ID: "tick-parent"},
			{ID: "tick-child", Parent: "tick-parent"},
		}

		err := ValidateAddDep(tasks, "tick-parent", "tick-child")
		if err != nil {
			t.Errorf("expected no error for parent blocked by child, got: %v", err)
		}
	})

	t.Run("it allows sibling dependencies", func(t *testing.T) {
		tasks := []Task{
			{ID: "tick-parent"},
			{ID: "tick-sib1", Parent: "tick-parent"},
			{ID: "tick-sib2", Parent: "tick-parent"},
		}

		err := ValidateAddDep(tasks, "tick-sib1", "tick-sib2")
		if err != nil {
			t.Errorf("expected no error for sibling dependency, got: %v", err)
		}
	})

	t.Run("it allows cross-hierarchy dependencies", func(t *testing.T) {
		tasks := []Task{
			{ID: "tick-p1"},
			{ID: "tick-p2"},
			{ID: "tick-c1", Parent: "tick-p1"},
			{ID: "tick-c2", Parent: "tick-p2"},
		}

		err := ValidateAddDep(tasks, "tick-c1", "tick-c2")
		if err != nil {
			t.Errorf("expected no error for cross-hierarchy dependency, got: %v", err)
		}
	})

	t.Run("it detects cycle through existing multi-hop chain", func(t *testing.T) {
		// Chain: tick-a -> tick-b -> tick-c -> tick-d (existing)
		// Adding tick-d blocked by tick-a would create cycle
		tasks := []Task{
			{ID: "tick-a", BlockedBy: []ID{"tick-b"}},
			{ID: "tick-b", BlockedBy: []ID{"tick-c"}},
			{ID: "tick-c", BlockedBy: []ID{"tick-d"}},
			{ID: "tick-d", BlockedBy: nil},
		}

		err := ValidateAddDep(tasks, "tick-d", "tick-a")
		if err == nil {
			t.Fatal("expected error for multi-hop cycle, got nil")
		}

		expected := "cannot add dependency - creates cycle: tick-d \u2192 tick-a \u2192 tick-b \u2192 tick-c \u2192 tick-d"
		if err.Error() != expected {
			t.Errorf("expected error %q, got %q", expected, err.Error())
		}
	})

	t.Run("it blocks adding dependency on cancelled task", func(t *testing.T) {
		tasks := []Task{
			{ID: "tick-aaa", Status: StatusOpen},
			{ID: "tick-bbb", Status: StatusCancelled},
		}

		err := ValidateAddDep(tasks, "tick-aaa", "tick-bbb")
		if err == nil {
			t.Fatal("expected error for cancelled blocker, got nil")
		}

		assertCancelledTask(t, err, "cannot add dependency on cancelled task", "tick-bbb")
	})

	t.Run("it allows adding dependency on open task", func(t *testing.T) {
		tasks := []Task{
			{ID: "tick-aaa", Status: StatusOpen},
			{ID: "tick-bbb", Status: StatusOpen},
		}

		err := ValidateAddDep(tasks, "tick-aaa", "tick-bbb")
		if err != nil {
			t.Errorf("expected no error for open blocker, got: %v", err)
		}
	})

	t.Run("it allows adding dependency on in_progress task", func(t *testing.T) {
		tasks := []Task{
			{ID: "tick-aaa", Status: StatusOpen},
			{ID: "tick-bbb", Status: StatusInProgress},
		}

		err := ValidateAddDep(tasks, "tick-aaa", "tick-bbb")
		if err != nil {
			t.Errorf("expected no error for in_progress blocker, got: %v", err)
		}
	})

	t.Run("it allows adding dependency on done task", func(t *testing.T) {
		tasks := []Task{
			{ID: "tick-aaa", Status: StatusOpen},
			{ID: "tick-bbb", Status: StatusDone},
		}

		err := ValidateAddDep(tasks, "tick-aaa", "tick-bbb")
		if err != nil {
			t.Errorf("expected no error for done blocker, got: %v", err)
		}
	})

	t.Run("it still detects cycles after cancelled check passes", func(t *testing.T) {
		tasks := []Task{
			{ID: "tick-aaa", Status: StatusOpen, BlockedBy: []ID{"tick-bbb"}},
			{ID: "tick-bbb", Status: StatusOpen},
		}

		err := ValidateAddDep(tasks, "tick-bbb", "tick-aaa")
		if err == nil {
			t.Fatal("expected cycle error, got nil")
		}
		if !strings.Contains(err.Error(), "creates cycle") {
			t.Errorf("expected cycle error, got: %v", err)
		}
	})

}

func TestChangeStatus_DoesNotCheckParentStatus(t *testing.T) {
	t.Run("it allows reopen under cancelled parent when called directly", func(t *testing.T) {
		child := Task{ID: "tick-child", Status: StatusCancelled, Parent: "tick-parent", Closed: closedTime()}

		_, err := changeStatus(&child, "reopen", transitionAt())
		if err != nil {
			t.Fatalf("changeStatus should not check parent status, got error: %v", err)
		}

		if child.Status != StatusOpen {
			t.Errorf("expected status open, got %q", child.Status)
		}
	})
}

func TestValidateAddChild(t *testing.T) {
	t.Run("it blocks adding child to cancelled parent", func(t *testing.T) {
		parent := makeTask(StatusCancelled, closedTime())

		err := ValidateAddChild(parent)
		if err == nil {
			t.Fatal("expected error for cancelled parent, got nil")
		}

		assertCancelledTask(t, err, "cannot add child to cancelled task", "tick-a1b2c3")
	})

	t.Run("it allows adding child to open parent", func(t *testing.T) {
		parent := makeTask(StatusOpen, nil)

		err := ValidateAddChild(parent)
		if err != nil {
			t.Errorf("expected no error for open parent, got: %v", err)
		}
	})

	t.Run("it allows adding child to in_progress parent", func(t *testing.T) {
		parent := makeTask(StatusInProgress, nil)

		err := ValidateAddChild(parent)
		if err != nil {
			t.Errorf("expected no error for in_progress parent, got: %v", err)
		}
	})

	t.Run("it allows adding child to done parent", func(t *testing.T) {
		parent := makeTask(StatusDone, closedTime())

		err := ValidateAddChild(parent)
		if err != nil {
			t.Errorf("expected no error for done parent, got: %v", err)
		}
	})
}
