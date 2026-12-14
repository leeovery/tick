package task

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestChangeStatus_ValidTransitions(t *testing.T) {
	tests := []struct {
		name       string
		command    Action
		fromStatus Status
		toStatus   Status
	}{
		{
			name:       "it transitions open to in_progress via start",
			command:    "start",
			fromStatus: StatusOpen,
			toStatus:   StatusInProgress,
		},
		{
			name:       "it transitions open to done via done",
			command:    "done",
			fromStatus: StatusOpen,
			toStatus:   StatusDone,
		},
		{
			name:       "it transitions in_progress to done via done",
			command:    "done",
			fromStatus: StatusInProgress,
			toStatus:   StatusDone,
		},
		{
			name:       "it transitions open to cancelled via cancel",
			command:    "cancel",
			fromStatus: StatusOpen,
			toStatus:   StatusCancelled,
		},
		{
			name:       "it transitions in_progress to cancelled via cancel",
			command:    "cancel",
			fromStatus: StatusInProgress,
			toStatus:   StatusCancelled,
		},
		{
			name:       "it transitions done to open via reopen",
			command:    "reopen",
			fromStatus: StatusDone,
			toStatus:   StatusOpen,
		},
		{
			name:       "it transitions cancelled to open via reopen",
			command:    "reopen",
			fromStatus: StatusCancelled,
			toStatus:   StatusOpen,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := new(newTask("tick-a1b2c3", inStatus(tt.fromStatus)))

			result, err := changeStatus(task, tt.command, writeAt)
			if err != nil {
				t.Fatalf("changeStatus(%s task, %s) error = %v", tt.fromStatus, tt.command, err)
			}

			if task.Status != tt.toStatus {
				t.Errorf("status = %q, want %q", task.Status, tt.toStatus)
			}
			if result.OldStatus != tt.fromStatus {
				t.Errorf("OldStatus = %q, want %q", result.OldStatus, tt.fromStatus)
			}
			if result.NewStatus != tt.toStatus {
				t.Errorf("NewStatus = %q, want %q", result.NewStatus, tt.toStatus)
			}
			if !task.Updated.Equal(writeAt) {
				t.Errorf("Updated = %v, want %v", task.Updated, writeAt)
			}
		})
	}
}

func TestChangeStatus_InvalidTransitions(t *testing.T) {
	tests := []struct {
		name       string
		command    Action
		fromStatus Status
		want       string
	}{
		{
			name:       "it rejects start on in_progress task",
			command:    "start",
			fromStatus: StatusInProgress,
			want:       "cannot start task tick-a1b2c3: its status is in_progress",
		},
		{
			name:       "it rejects start on done task",
			command:    "start",
			fromStatus: StatusDone,
			want:       "cannot start task tick-a1b2c3: its status is done",
		},
		{
			name:       "it rejects start on cancelled task",
			command:    "start",
			fromStatus: StatusCancelled,
			want:       "cannot start task tick-a1b2c3: its status is cancelled",
		},
		{
			name:       "it rejects done on done task",
			command:    "done",
			fromStatus: StatusDone,
			want:       "cannot complete task tick-a1b2c3: its status is done",
		},
		{
			name:       "it rejects done on cancelled task",
			command:    "done",
			fromStatus: StatusCancelled,
			want:       "cannot complete task tick-a1b2c3: its status is cancelled",
		},
		{
			name:       "it rejects cancel on done task",
			command:    "cancel",
			fromStatus: StatusDone,
			want:       "cannot cancel task tick-a1b2c3: its status is done",
		},
		{
			name:       "it rejects cancel on cancelled task",
			command:    "cancel",
			fromStatus: StatusCancelled,
			want:       "cannot cancel task tick-a1b2c3: its status is cancelled",
		},
		{
			name:       "it rejects reopen on open task",
			command:    "reopen",
			fromStatus: StatusOpen,
			want:       "cannot reopen task tick-a1b2c3: its status is open",
		},
		{
			name:       "it rejects reopen on in_progress task",
			command:    "reopen",
			fromStatus: StatusInProgress,
			want:       "cannot reopen task tick-a1b2c3: its status is in_progress",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task := new(newTask("tick-a1b2c3", inStatus(tt.fromStatus)))

			_, err := changeStatus(task, tt.command, writeAt)
			if err == nil {
				t.Fatalf("changeStatus(task, tt.command, writeAt) error = nil, want an error for %s on %s task", tt.command, tt.fromStatus)
			}

			if err.Error() != tt.want {
				t.Errorf("changeStatus(%s) on %s error = %q, want %q", tt.command, tt.fromStatus, err.Error(), tt.want)
			}
		})
	}
}

func TestChangeStatus_NoModificationOnError(t *testing.T) {
	t.Run("it does not modify task on invalid transition", func(t *testing.T) {
		original := new(newTask("tick-a1b2c3", done()))
		originalStatus := original.Status
		originalUpdated := original.Updated
		originalClosed := *original.Closed

		_, err := changeStatus(original, "start", writeAt)
		if err == nil {
			t.Fatal(`changeStatus(original, "start", writeAt) error = nil, want an error`)
		}
		if want := "cannot start task tick-a1b2c3: its status is done"; err.Error() != want {
			t.Errorf(`changeStatus(original, "start", writeAt) error = %q, want %q`, err, want)
		}

		if original.Status != originalStatus {
			t.Errorf("status was modified: original.Status = %q, want %q", original.Status, originalStatus)
		}
		if !original.Updated.Equal(originalUpdated) {
			t.Errorf("updated was modified: original.Updated = %v, want %v", original.Updated, originalUpdated)
		}
		if original.Closed == nil {
			t.Error("closed was cleared on invalid transition")
		} else if !original.Closed.Equal(originalClosed) {
			t.Errorf("closed was modified: *original.Closed = %v, want %v", *original.Closed, originalClosed)
		}
	})
}

func TestChangeStatus_ClosedTimestamp(t *testing.T) {
	t.Run("it sets closed timestamp when transitioning to done", func(t *testing.T) {
		task := new(newTask("tick-a1b2c3"))

		_, err := changeStatus(task, "done", writeAt)
		if err != nil {
			t.Fatalf(`changeStatus(task, "done", writeAt) error = %v`, err)
		}

		if task.Closed == nil {
			t.Fatal("Closed after changeStatus = nil, want it stamped")
		}
		if !task.Closed.Equal(writeAt) {
			t.Errorf("Closed = %v, want %v", *task.Closed, writeAt)
		}
	})

	t.Run("it sets closed timestamp when transitioning to cancelled", func(t *testing.T) {
		task := new(newTask("tick-a1b2c3"))

		_, err := changeStatus(task, "cancel", writeAt)
		if err != nil {
			t.Fatalf(`changeStatus(task, "cancel", writeAt) error = %v`, err)
		}

		if task.Closed == nil {
			t.Fatal("Closed after changeStatus = nil, want it stamped")
		}
		if !task.Closed.Equal(writeAt) {
			t.Errorf("Closed = %v, want %v", *task.Closed, writeAt)
		}
	})

	t.Run("it clears closed timestamp when reopening", func(t *testing.T) {
		task := new(newTask("tick-a1b2c3", done()))

		_, err := changeStatus(task, "reopen", writeAt)
		if err != nil {
			t.Fatalf(`changeStatus(task, "reopen", writeAt) error = %v`, err)
		}

		if task.Closed != nil {
			t.Errorf("*task.Closed = %v, want closed to be nil after reopen", *task.Closed)
		}
	})
}

func TestChangeStatus_UpdatedTimestamp(t *testing.T) {
	t.Run("it updates the updated timestamp on every valid transition", func(t *testing.T) {
		tests := []struct {
			command Action
			status  Status
		}{
			{"start", StatusOpen},
			{"done", StatusOpen},
			{"cancel", StatusInProgress},
			{"reopen", StatusDone},
		}

		for _, cmd := range tests {
			t.Run(string(cmd.command), func(t *testing.T) {
				task := new(newTask("tick-a1b2c3", inStatus(cmd.status)))

				_, err := changeStatus(task, cmd.command, writeAt)
				if err != nil {
					t.Fatalf("changeStatus(task, cmd.command, writeAt) error = %v", err)
				}

				if !task.Updated.Equal(writeAt) {
					t.Errorf("Updated = %v, want %v", task.Updated, writeAt)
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

		want := "cannot add dependency: it would make the cycle tick-ccc333 → tick-bbb222 → tick-aaa111 → tick-ccc333"
		if err == nil || err.Error() != want {
			t.Errorf("ValidateAddDep() = %v, want %q", err, want)
		}
	})

	t.Run("it refuses a child blocked by its mixed-case parent", func(t *testing.T) {
		err := ValidateAddDep(tasks, "tick-ccc333", "tick-ppp000")

		want := "cannot add dependency: tick-ppp000 is the parent of tick-ccc333, and a parent is ready only once its children are done, so neither could start"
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
			newTask("tick-aaa"),
			newTask("tick-bbb"),
		}

		err := ValidateAddDep(tasks, "tick-aaa", "tick-bbb")
		if err != nil {
			t.Errorf(`ValidateAddDep(tasks, "tick-aaa", "tick-bbb") error = %v`, err)
		}
	})

	t.Run("it rejects direct self-reference", func(t *testing.T) {
		tasks := []Task{
			newTask("tick-aaa"),
		}

		err := ValidateAddDep(tasks, "tick-aaa", "tick-aaa")
		if err == nil {
			t.Fatal(`ValidateAddDep(tasks, "tick-aaa", "tick-aaa") error = nil, want an error for self-reference`)
		}

		expected := "cannot add dependency: it would make the cycle tick-aaa → tick-aaa"
		if err.Error() != expected {
			t.Errorf(`ValidateAddDep(tasks, "tick-aaa", "tick-aaa") error = %q, want %q`, err.Error(), expected)
		}
	})

	t.Run("it rejects 2-node cycle with path", func(t *testing.T) {
		tasks := []Task{
			newTask("tick-aaa", blockedBy("tick-bbb")),
			newTask("tick-bbb"),
		}

		err := ValidateAddDep(tasks, "tick-bbb", "tick-aaa")
		if err == nil {
			t.Fatal(`ValidateAddDep(tasks, "tick-bbb", "tick-aaa") error = nil, want an error for 2-node cycle`)
		}

		expected := "cannot add dependency: it would make the cycle tick-bbb → tick-aaa → tick-bbb"
		if err.Error() != expected {
			t.Errorf(`ValidateAddDep(tasks, "tick-bbb", "tick-aaa") error = %q, want %q`, err.Error(), expected)
		}
	})

	t.Run("it rejects 3+ node cycle with full path", func(t *testing.T) {
		tasks := []Task{
			newTask("tick-aaa", blockedBy("tick-bbb")),
			newTask("tick-bbb", blockedBy("tick-ccc")),
			newTask("tick-ccc"),
		}

		err := ValidateAddDep(tasks, "tick-ccc", "tick-aaa")
		if err == nil {
			t.Fatal(`ValidateAddDep(tasks, "tick-ccc", "tick-aaa") error = nil, want an error for 3+ node cycle`)
		}

		expected := "cannot add dependency: it would make the cycle tick-ccc → tick-aaa → tick-bbb → tick-ccc"
		if err.Error() != expected {
			t.Errorf(`ValidateAddDep(tasks, "tick-ccc", "tick-aaa") error = %q, want %q`, err.Error(), expected)
		}
	})

	t.Run("it rejects child blocked by own parent", func(t *testing.T) {
		tasks := []Task{
			newTask("tick-parent"),
			newTask("tick-child", childOf("tick-parent")),
		}

		err := ValidateAddDep(tasks, "tick-child", "tick-parent")
		if err == nil {
			t.Fatal(`ValidateAddDep(tasks, "tick-child", "tick-parent") error = nil, want an error for child blocked by parent`)
		}

		expected := "cannot add dependency: tick-parent is the parent of tick-child, and a parent is ready only once its children are done, so neither could start"
		if err.Error() != expected {
			t.Errorf(`ValidateAddDep(tasks, "tick-child", "tick-parent") error = %q, want %q`, err.Error(), expected)
		}
	})

	t.Run("it allows parent blocked by own child", func(t *testing.T) {
		tasks := []Task{
			newTask("tick-parent"),
			newTask("tick-child", childOf("tick-parent")),
		}

		err := ValidateAddDep(tasks, "tick-parent", "tick-child")
		if err != nil {
			t.Errorf(`ValidateAddDep(tasks, "tick-parent", "tick-child") error = %v`, err)
		}
	})

	t.Run("it allows sibling dependencies", func(t *testing.T) {
		tasks := []Task{
			newTask("tick-parent"),
			newTask("tick-sib1", childOf("tick-parent")),
			newTask("tick-sib2", childOf("tick-parent")),
		}

		err := ValidateAddDep(tasks, "tick-sib1", "tick-sib2")
		if err != nil {
			t.Errorf(`ValidateAddDep(tasks, "tick-sib1", "tick-sib2") error = %v`, err)
		}
	})

	t.Run("it allows cross-hierarchy dependencies", func(t *testing.T) {
		tasks := []Task{
			newTask("tick-p1"),
			newTask("tick-p2"),
			newTask("tick-c1", childOf("tick-p1")),
			newTask("tick-c2", childOf("tick-p2")),
		}

		err := ValidateAddDep(tasks, "tick-c1", "tick-c2")
		if err != nil {
			t.Errorf(`ValidateAddDep(tasks, "tick-c1", "tick-c2") error = %v`, err)
		}
	})

	t.Run("it detects cycle through existing multi-hop chain", func(t *testing.T) {
		// Chain: tick-a -> tick-b -> tick-c -> tick-d (existing)
		// Adding tick-d blocked by tick-a would create cycle
		tasks := []Task{
			newTask("tick-a", blockedBy("tick-b")),
			newTask("tick-b", blockedBy("tick-c")),
			newTask("tick-c", blockedBy("tick-d")),
			newTask("tick-d"),
		}

		err := ValidateAddDep(tasks, "tick-d", "tick-a")
		if err == nil {
			t.Fatal(`ValidateAddDep(tasks, "tick-d", "tick-a") error = nil, want an error for multi-hop cycle`)
		}

		expected := "cannot add dependency: it would make the cycle tick-d \u2192 tick-a \u2192 tick-b \u2192 tick-c \u2192 tick-d"
		if err.Error() != expected {
			t.Errorf(`ValidateAddDep(tasks, "tick-d", "tick-a") error = %q, want %q`, err.Error(), expected)
		}
	})

	t.Run("it blocks adding dependency on cancelled task", func(t *testing.T) {
		tasks := []Task{
			newTask("tick-aaa"),
			newTask("tick-bbb", cancelled()),
		}

		err := ValidateAddDep(tasks, "tick-aaa", "tick-bbb")
		if err == nil {
			t.Fatal(`ValidateAddDep(tasks, "tick-aaa", "tick-bbb") error = nil, want an error for cancelled blocker`)
		}

		assertCancelledTask(t, err, "cannot add dependency on cancelled task", "tick-bbb")
	})

	t.Run("it allows adding dependency on open task", func(t *testing.T) {
		tasks := []Task{
			newTask("tick-aaa"),
			newTask("tick-bbb"),
		}

		err := ValidateAddDep(tasks, "tick-aaa", "tick-bbb")
		if err != nil {
			t.Errorf(`ValidateAddDep(tasks, "tick-aaa", "tick-bbb") error = %v`, err)
		}
	})

	t.Run("it allows adding dependency on in_progress task", func(t *testing.T) {
		tasks := []Task{
			newTask("tick-aaa"),
			newTask("tick-bbb", inProgress()),
		}

		err := ValidateAddDep(tasks, "tick-aaa", "tick-bbb")
		if err != nil {
			t.Errorf(`ValidateAddDep(tasks, "tick-aaa", "tick-bbb") error = %v`, err)
		}
	})

	t.Run("it allows adding dependency on done task", func(t *testing.T) {
		tasks := []Task{
			newTask("tick-aaa"),
			newTask("tick-bbb", done()),
		}

		err := ValidateAddDep(tasks, "tick-aaa", "tick-bbb")
		if err != nil {
			t.Errorf(`ValidateAddDep(tasks, "tick-aaa", "tick-bbb") error = %v`, err)
		}
	})

	t.Run("it still detects cycles after cancelled check passes", func(t *testing.T) {
		tasks := []Task{
			newTask("tick-aaa", blockedBy("tick-bbb")),
			newTask("tick-bbb"),
		}

		err := ValidateAddDep(tasks, "tick-bbb", "tick-aaa")
		if err == nil {
			t.Fatal(`ValidateAddDep(tasks, "tick-bbb", "tick-aaa") error = nil, want an error`)
		}
		if want := "cannot add dependency: it would make the cycle tick-bbb → tick-aaa → tick-bbb"; err.Error() != want {
			t.Errorf(`ValidateAddDep(tasks, "tick-bbb", "tick-aaa") error = %q, want %q`, err, want)
		}
	})

}

func TestChangeStatus_DoesNotCheckParentStatus(t *testing.T) {
	t.Run("it allows reopen under cancelled parent when called directly", func(t *testing.T) {
		child := newTask("tick-child", cancelled(), childOf("tick-parent"))

		_, err := changeStatus(&child, "reopen", writeAt)
		if err != nil {
			t.Fatalf(`changeStatus(&child, "reopen", writeAt) error = %v, want no check of the parent's status`, err)
		}

		if child.Status != StatusOpen {
			t.Errorf("child.Status = %q, want open", child.Status)
		}
	})
}

func TestValidateAddChild(t *testing.T) {
	t.Run("it blocks adding child to cancelled parent", func(t *testing.T) {
		parent := new(newTask("tick-a1b2c3", cancelled()))

		err := ValidateAddChild(parent)
		if err == nil {
			t.Fatal("ValidateAddChild(parent) error = nil, want an error for cancelled parent")
		}

		assertCancelledTask(t, err, "cannot add child to cancelled task", "tick-a1b2c3")
	})

	t.Run("it allows adding child to open parent", func(t *testing.T) {
		parent := new(newTask("tick-a1b2c3"))

		err := ValidateAddChild(parent)
		if err != nil {
			t.Errorf("ValidateAddChild(parent) error = %v", err)
		}
	})

	t.Run("it allows adding child to in_progress parent", func(t *testing.T) {
		parent := new(newTask("tick-a1b2c3", inProgress()))

		err := ValidateAddChild(parent)
		if err != nil {
			t.Errorf("ValidateAddChild(parent) error = %v", err)
		}
	})

	t.Run("it allows adding child to done parent", func(t *testing.T) {
		parent := new(newTask("tick-a1b2c3", done()))

		err := ValidateAddChild(parent)
		if err != nil {
			t.Errorf("ValidateAddChild(parent) error = %v", err)
		}
	})
}
