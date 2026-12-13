package task

import (
	"testing"
	"time"
)

func TestStateMachine_Cascades(t *testing.T) {
	var sm StateMachine
	now := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)

	makeTestTask := func(id string, status Status, parent string) Task {
		return Task{
			ID:       id,
			Title:    "Task " + id,
			Status:   status,
			Priority: 2,
			Parent:   parent,
			Created:  now,
			Updated:  now,
		}
	}

	t.Run("it cascades start to open parent", func(t *testing.T) {
		child := makeTestTask("tick-child1", StatusInProgress, "tick-parent1")
		parent := makeTestTask("tick-parent1", StatusOpen, "")
		tasks := []Task{child, parent}

		changes := sm.Cascades(tasks, &child, "start")

		if len(changes) != 1 {
			t.Fatalf("expected 1 cascade change, got %d", len(changes))
		}
		if changes[0].Task.ID != "tick-parent1" {
			t.Errorf("expected cascade task tick-parent1, got %s", changes[0].Task.ID)
		}
		if changes[0].Action != "start" {
			t.Errorf("expected action 'start', got %q", changes[0].Action)
		}
		if changes[0].OldStatus != StatusOpen {
			t.Errorf("expected old status open, got %q", changes[0].OldStatus)
		}
		if changes[0].NewStatus != StatusInProgress {
			t.Errorf("expected new status in_progress, got %q", changes[0].NewStatus)
		}
	})

	t.Run("it cascades start through multiple open ancestors", func(t *testing.T) {
		child := makeTestTask("tick-child1", StatusInProgress, "tick-parent1")
		parent := makeTestTask("tick-parent1", StatusOpen, "tick-grandp1")
		grandparent := makeTestTask("tick-grandp1", StatusOpen, "")
		tasks := []Task{child, parent, grandparent}

		changes := sm.Cascades(tasks, &child, "start")

		if len(changes) != 2 {
			t.Fatalf("expected 2 cascade changes, got %d", len(changes))
		}
		if changes[0].Task.ID != "tick-parent1" {
			t.Errorf("expected first cascade tick-parent1, got %s", changes[0].Task.ID)
		}
		if changes[1].Task.ID != "tick-grandp1" {
			t.Errorf("expected second cascade tick-grandp1, got %s", changes[1].Task.ID)
		}
		for i, c := range changes {
			if c.OldStatus != StatusOpen {
				t.Errorf("change[%d]: expected old status open, got %q", i, c.OldStatus)
			}
			if c.NewStatus != StatusInProgress {
				t.Errorf("change[%d]: expected new status in_progress, got %q", i, c.NewStatus)
			}
			if c.Action != "start" {
				t.Errorf("change[%d]: expected action 'start', got %q", i, c.Action)
			}
		}
	})

	t.Run("it skips ancestor already in_progress", func(t *testing.T) {
		child := makeTestTask("tick-child1", StatusInProgress, "tick-parent1")
		parent := makeTestTask("tick-parent1", StatusInProgress, "tick-grandp1")
		grandparent := makeTestTask("tick-grandp1", StatusOpen, "")
		tasks := []Task{child, parent, grandparent}

		changes := sm.Cascades(tasks, &child, "start")

		// Parent is already in_progress, skip it but continue to grandparent
		if len(changes) != 1 {
			t.Fatalf("expected 1 cascade change, got %d", len(changes))
		}
		if changes[0].Task.ID != "tick-grandp1" {
			t.Errorf("expected cascade tick-grandp1, got %s", changes[0].Task.ID)
		}
	})

	t.Run("it stops at done terminal ancestor", func(t *testing.T) {
		child := makeTestTask("tick-child1", StatusInProgress, "tick-parent1")
		parent := makeTestTask("tick-parent1", StatusDone, "tick-grandp1")
		parent.Closed = closedTime()
		grandparent := makeTestTask("tick-grandp1", StatusOpen, "")
		tasks := []Task{child, parent, grandparent}

		changes := sm.Cascades(tasks, &child, "start")

		// Parent is done (terminal), stop the chain — do not cascade to grandparent
		if len(changes) != 0 {
			t.Fatalf("expected 0 cascade changes, got %d", len(changes))
		}
	})

	t.Run("it stops at cancelled terminal ancestor", func(t *testing.T) {
		child := makeTestTask("tick-child1", StatusInProgress, "tick-parent1")
		parent := makeTestTask("tick-parent1", StatusCancelled, "tick-grandp1")
		parent.Closed = closedTime()
		grandparent := makeTestTask("tick-grandp1", StatusOpen, "")
		tasks := []Task{child, parent, grandparent}

		changes := sm.Cascades(tasks, &child, "start")

		// Parent is cancelled (terminal), stop the chain — do not cascade to grandparent
		if len(changes) != 0 {
			t.Fatalf("expected 0 cascade changes, got %d", len(changes))
		}
	})

	t.Run("it stops at an ancestor whose status is outside the four", func(t *testing.T) {
		child := makeTestTask("tick-child1", StatusInProgress, "tick-parent1")
		parent := makeTestTask("tick-parent1", "closed", "tick-grandp1")
		grandparent := makeTestTask("tick-grandp1", StatusOpen, "")
		tasks := []Task{child, parent, grandparent}

		changes := sm.Cascades(tasks, &child, ActionStart)

		if len(changes) != 0 {
			t.Fatalf("expected 0 cascade changes, got %d", len(changes))
		}
	})

	t.Run("it handles deeply nested chain of 5+ levels", func(t *testing.T) {
		level5 := makeTestTask("tick-lv5", StatusInProgress, "tick-lv4")
		level4 := makeTestTask("tick-lv4", StatusOpen, "tick-lv3")
		level3 := makeTestTask("tick-lv3", StatusOpen, "tick-lv2")
		level2 := makeTestTask("tick-lv2", StatusOpen, "tick-lv1")
		level1 := makeTestTask("tick-lv1", StatusOpen, "tick-lv0")
		level0 := makeTestTask("tick-lv0", StatusOpen, "")
		tasks := []Task{level5, level4, level3, level2, level1, level0}

		changes := sm.Cascades(tasks, &level5, "start")

		if len(changes) != 5 {
			t.Fatalf("expected 5 cascade changes, got %d", len(changes))
		}

		expectedIDs := []string{"tick-lv4", "tick-lv3", "tick-lv2", "tick-lv1", "tick-lv0"}
		for i, expected := range expectedIDs {
			if changes[i].Task.ID != expected {
				t.Errorf("change[%d]: expected %s, got %s", i, expected, changes[i].Task.ID)
			}
		}
	})

	t.Run("it returns empty for task with no parent", func(t *testing.T) {
		child := makeTestTask("tick-child1", StatusInProgress, "")
		tasks := []Task{child}

		changes := sm.Cascades(tasks, &child, "start")

		if len(changes) != 0 {
			t.Fatalf("expected 0 cascade changes, got %d", len(changes))
		}
	})

	t.Run("it returns empty for non-start actions", func(t *testing.T) {
		child := makeTestTask("tick-child1", StatusDone, "tick-parent1")
		parent := makeTestTask("tick-parent1", StatusOpen, "")
		tasks := []Task{child, parent}

		actions := []Action{ActionReopen}
		for _, action := range actions {
			t.Run(string(action), func(t *testing.T) {
				changes := sm.Cascades(tasks, &child, action)
				if len(changes) != 0 {
					t.Errorf("expected 0 cascade changes for action %q, got %d", action, len(changes))
				}
			})
		}
	})

	// Downward cascade tests (Rule 4: done/cancel cascade to descendants)

	t.Run("it cascades done to open children", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusDone, "")
		child1 := makeTestTask("tick-child1", StatusOpen, "tick-parent1")
		child2 := makeTestTask("tick-child2", StatusOpen, "tick-parent1")
		tasks := []Task{parent, child1, child2}

		changes := sm.Cascades(tasks, &parent, "done")

		if len(changes) != 2 {
			t.Fatalf("expected 2 cascade changes, got %d", len(changes))
		}
		for _, c := range changes {
			if c.Action != "done" {
				t.Errorf("expected action 'done', got %q", c.Action)
			}
			if c.OldStatus != StatusOpen {
				t.Errorf("expected old status open, got %q", c.OldStatus)
			}
			if c.NewStatus != StatusDone {
				t.Errorf("expected new status done, got %q", c.NewStatus)
			}
		}
	})

	t.Run("it cascades cancel to in_progress children", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusCancelled, "")
		child1 := makeTestTask("tick-child1", StatusInProgress, "tick-parent1")
		child2 := makeTestTask("tick-child2", StatusInProgress, "tick-parent1")
		tasks := []Task{parent, child1, child2}

		changes := sm.Cascades(tasks, &parent, "cancel")

		if len(changes) != 2 {
			t.Fatalf("expected 2 cascade changes, got %d", len(changes))
		}
		for _, c := range changes {
			if c.Action != "cancel" {
				t.Errorf("expected action 'cancel', got %q", c.Action)
			}
			if c.OldStatus != StatusInProgress {
				t.Errorf("expected old status in_progress, got %q", c.OldStatus)
			}
			if c.NewStatus != StatusCancelled {
				t.Errorf("expected new status cancelled, got %q", c.NewStatus)
			}
		}
	})

	t.Run("it cascades cancel to open children", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusCancelled, "")
		child1 := makeTestTask("tick-child1", StatusOpen, "tick-parent1")
		child2 := makeTestTask("tick-child2", StatusOpen, "tick-parent1")
		tasks := []Task{parent, child1, child2}

		changes := sm.Cascades(tasks, &parent, "cancel")

		if len(changes) != 2 {
			t.Fatalf("expected 2 cascade changes, got %d", len(changes))
		}
		for _, c := range changes {
			if c.Action != "cancel" {
				t.Errorf("expected action 'cancel', got %q", c.Action)
			}
			if c.OldStatus != StatusOpen {
				t.Errorf("expected old status open, got %q", c.OldStatus)
			}
			if c.NewStatus != StatusCancelled {
				t.Errorf("expected new status cancelled, got %q", c.NewStatus)
			}
		}
	})

	t.Run("it skips children already done", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusCancelled, "")
		child1 := makeTestTask("tick-child1", StatusDone, "tick-parent1")
		child1.Closed = closedTime()
		child2 := makeTestTask("tick-child2", StatusOpen, "tick-parent1")
		tasks := []Task{parent, child1, child2}

		changes := sm.Cascades(tasks, &parent, "cancel")

		if len(changes) != 1 {
			t.Fatalf("expected 1 cascade change, got %d", len(changes))
		}
		if changes[0].Task.ID != "tick-child2" {
			t.Errorf("expected cascade task tick-child2, got %s", changes[0].Task.ID)
		}
	})

	t.Run("it skips children already cancelled", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusDone, "")
		child1 := makeTestTask("tick-child1", StatusCancelled, "tick-parent1")
		child1.Closed = closedTime()
		child2 := makeTestTask("tick-child2", StatusOpen, "tick-parent1")
		tasks := []Task{parent, child1, child2}

		changes := sm.Cascades(tasks, &parent, "done")

		if len(changes) != 1 {
			t.Fatalf("expected 1 cascade change, got %d", len(changes))
		}
		if changes[0].Task.ID != "tick-child2" {
			t.Errorf("expected cascade task tick-child2, got %s", changes[0].Task.ID)
		}
	})

	t.Run("it handles mixed terminal and non-terminal children", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusDone, "")
		childDone := makeTestTask("tick-child1", StatusDone, "tick-parent1")
		childDone.Closed = closedTime()
		childCancelled := makeTestTask("tick-child2", StatusCancelled, "tick-parent1")
		childCancelled.Closed = closedTime()
		childOpen := makeTestTask("tick-child3", StatusOpen, "tick-parent1")
		childInProgress := makeTestTask("tick-child4", StatusInProgress, "tick-parent1")
		tasks := []Task{parent, childDone, childCancelled, childOpen, childInProgress}

		changes := sm.Cascades(tasks, &parent, "done")

		if len(changes) != 2 {
			t.Fatalf("expected 2 cascade changes, got %d", len(changes))
		}
		ids := map[string]bool{}
		for _, c := range changes {
			ids[c.Task.ID] = true
			if c.Action != "done" {
				t.Errorf("expected action 'done', got %q for %s", c.Action, c.Task.ID)
			}
			if c.NewStatus != StatusDone {
				t.Errorf("expected new status done, got %q for %s", c.NewStatus, c.Task.ID)
			}
		}
		if !ids["tick-child3"] {
			t.Error("expected tick-child3 in cascaded changes")
		}
		if !ids["tick-child4"] {
			t.Error("expected tick-child4 in cascaded changes")
		}
	})

	t.Run("it cascades recursively to grandchildren", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusDone, "")
		child := makeTestTask("tick-child1", StatusOpen, "tick-parent1")
		grandchild1 := makeTestTask("tick-grand1", StatusOpen, "tick-child1")
		grandchild2 := makeTestTask("tick-grand2", StatusInProgress, "tick-child1")
		tasks := []Task{parent, child, grandchild1, grandchild2}

		changes := sm.Cascades(tasks, &parent, "done")

		if len(changes) != 3 {
			t.Fatalf("expected 3 cascade changes, got %d", len(changes))
		}
		ids := map[string]bool{}
		for _, c := range changes {
			ids[c.Task.ID] = true
			if c.Action != "done" {
				t.Errorf("expected action 'done', got %q for %s", c.Action, c.Task.ID)
			}
			if c.NewStatus != StatusDone {
				t.Errorf("expected new status done, got %q for %s", c.NewStatus, c.Task.ID)
			}
		}
		if !ids["tick-child1"] {
			t.Error("expected tick-child1 in cascaded changes")
		}
		if !ids["tick-grand1"] {
			t.Error("expected tick-grand1 in cascaded changes")
		}
		if !ids["tick-grand2"] {
			t.Error("expected tick-grand2 in cascaded changes")
		}
	})

	t.Run("it cascades child with unresolved deps", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusDone, "")
		child := makeTestTask("tick-child1", StatusOpen, "tick-parent1")
		child.BlockedBy = []string{"tick-blocker1"}
		blocker := makeTestTask("tick-blocker1", StatusOpen, "")
		tasks := []Task{parent, child, blocker}

		changes := sm.Cascades(tasks, &parent, "done")

		if len(changes) != 1 {
			t.Fatalf("expected 1 cascade change, got %d", len(changes))
		}
		if changes[0].Task.ID != "tick-child1" {
			t.Errorf("expected cascade task tick-child1, got %s", changes[0].Task.ID)
		}
	})

	t.Run("it returns empty when all children are terminal", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusDone, "")
		child1 := makeTestTask("tick-child1", StatusDone, "tick-parent1")
		child1.Closed = closedTime()
		child2 := makeTestTask("tick-child2", StatusCancelled, "tick-parent1")
		child2.Closed = closedTime()
		tasks := []Task{parent, child1, child2}

		changes := sm.Cascades(tasks, &parent, "done")

		if len(changes) != 0 {
			t.Fatalf("expected 0 cascade changes, got %d", len(changes))
		}
	})

	t.Run("it returns empty for done/cancel on task with no children", func(t *testing.T) {
		leaf := makeTestTask("tick-leaf1", StatusDone, "")
		tasks := []Task{leaf}

		for _, action := range []Action{ActionDone, ActionCancel} {
			t.Run(string(action), func(t *testing.T) {
				changes := sm.Cascades(tasks, &leaf, action)
				if len(changes) != 0 {
					t.Errorf("expected 0 cascade changes for action %q, got %d", action, len(changes))
				}
			})
		}
	})

	t.Run("it does not mutate any task", func(t *testing.T) {
		child := makeTestTask("tick-child1", StatusInProgress, "tick-parent1")
		parent := makeTestTask("tick-parent1", StatusOpen, "tick-grandp1")
		grandparent := makeTestTask("tick-grandp1", StatusOpen, "")
		tasks := []Task{child, parent, grandparent}

		// Capture original states
		childStatus := child.Status
		parentStatus := parent.Status
		grandparentStatus := grandparent.Status
		childUpdated := child.Updated
		parentUpdated := parent.Updated
		grandparentUpdated := grandparent.Updated

		_ = sm.Cascades(tasks, &child, "start")

		// Verify no task was mutated
		if child.Status != childStatus {
			t.Errorf("child status mutated: %q -> %q", childStatus, child.Status)
		}
		if parent.Status != parentStatus {
			t.Errorf("parent status mutated: %q -> %q", parentStatus, parent.Status)
		}
		if grandparent.Status != grandparentStatus {
			t.Errorf("grandparent status mutated: %q -> %q", grandparentStatus, grandparent.Status)
		}
		if tasks[0].Status != childStatus {
			t.Errorf("tasks[0] status mutated: %q -> %q", childStatus, tasks[0].Status)
		}
		if tasks[1].Status != parentStatus {
			t.Errorf("tasks[1] status mutated: %q -> %q", parentStatus, tasks[1].Status)
		}
		if tasks[2].Status != grandparentStatus {
			t.Errorf("tasks[2] status mutated: %q -> %q", grandparentStatus, tasks[2].Status)
		}
		if !child.Updated.Equal(childUpdated) {
			t.Error("child Updated timestamp mutated")
		}
		if !parent.Updated.Equal(parentUpdated) {
			t.Error("parent Updated timestamp mutated")
		}
		if !grandparent.Updated.Equal(grandparentUpdated) {
			t.Error("grandparent Updated timestamp mutated")
		}
	})

	// Upward completion cascade tests (Rule 3)

	t.Run("it cascades parent to done when all children terminal with at least one done", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusInProgress, "")
		child1 := makeTestTask("tick-child1", StatusDone, "tick-parent1")
		child1.Closed = closedTime()
		child2 := makeTestTask("tick-child2", StatusCancelled, "tick-parent1")
		child2.Closed = closedTime()
		child3 := makeTestTask("tick-child3", StatusDone, "tick-parent1")
		child3.Closed = closedTime()
		tasks := []Task{parent, child1, child2, child3}

		// child3 just transitioned to done; all siblings are terminal
		changes := sm.Cascades(tasks, &child3, "done")

		// Should include upward cascade for parent
		var upward []CascadeChange
		for _, c := range changes {
			if c.Task.ID == "tick-parent1" {
				upward = append(upward, c)
			}
		}
		if len(upward) != 1 {
			t.Fatalf("expected 1 upward cascade for parent, got %d", len(upward))
		}
		if upward[0].Action != "done" {
			t.Errorf("expected action 'done', got %q", upward[0].Action)
		}
		if upward[0].OldStatus != StatusInProgress {
			t.Errorf("expected old status in_progress, got %q", upward[0].OldStatus)
		}
		if upward[0].NewStatus != StatusDone {
			t.Errorf("expected new status done, got %q", upward[0].NewStatus)
		}
	})

	t.Run("it cascades parent to cancelled when all children cancelled", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusInProgress, "")
		child1 := makeTestTask("tick-child1", StatusCancelled, "tick-parent1")
		child1.Closed = closedTime()
		child2 := makeTestTask("tick-child2", StatusCancelled, "tick-parent1")
		child2.Closed = closedTime()
		tasks := []Task{parent, child1, child2}

		changes := sm.Cascades(tasks, &child2, "cancel")

		var upward []CascadeChange
		for _, c := range changes {
			if c.Task.ID == "tick-parent1" {
				upward = append(upward, c)
			}
		}
		if len(upward) != 1 {
			t.Fatalf("expected 1 upward cascade for parent, got %d", len(upward))
		}
		if upward[0].Action != "cancel" {
			t.Errorf("expected action 'cancel', got %q", upward[0].Action)
		}
		if upward[0].OldStatus != StatusInProgress {
			t.Errorf("expected old status in_progress, got %q", upward[0].OldStatus)
		}
		if upward[0].NewStatus != StatusCancelled {
			t.Errorf("expected new status cancelled, got %q", upward[0].NewStatus)
		}
	})

	t.Run("it does not cascade when some children still non-terminal", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusInProgress, "")
		child1 := makeTestTask("tick-child1", StatusDone, "tick-parent1")
		child1.Closed = closedTime()
		child2 := makeTestTask("tick-child2", StatusOpen, "tick-parent1")
		tasks := []Task{parent, child1, child2}

		changes := sm.Cascades(tasks, &child1, "done")

		// No upward cascade since child2 is still open
		for _, c := range changes {
			if c.Task.ID == "tick-parent1" {
				t.Errorf("did not expect cascade for parent, got action %q", c.Action)
			}
		}
	})

	t.Run("it handles single child done", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusInProgress, "")
		child := makeTestTask("tick-child1", StatusDone, "tick-parent1")
		child.Closed = closedTime()
		tasks := []Task{parent, child}

		changes := sm.Cascades(tasks, &child, "done")

		var upward []CascadeChange
		for _, c := range changes {
			if c.Task.ID == "tick-parent1" {
				upward = append(upward, c)
			}
		}
		if len(upward) != 1 {
			t.Fatalf("expected 1 upward cascade for parent, got %d", len(upward))
		}
		if upward[0].NewStatus != StatusDone {
			t.Errorf("expected new status done, got %q", upward[0].NewStatus)
		}
	})

	t.Run("it handles single child cancelled", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusInProgress, "")
		child := makeTestTask("tick-child1", StatusCancelled, "tick-parent1")
		child.Closed = closedTime()
		tasks := []Task{parent, child}

		changes := sm.Cascades(tasks, &child, "cancel")

		var upward []CascadeChange
		for _, c := range changes {
			if c.Task.ID == "tick-parent1" {
				upward = append(upward, c)
			}
		}
		if len(upward) != 1 {
			t.Fatalf("expected 1 upward cascade for parent, got %d", len(upward))
		}
		if upward[0].NewStatus != StatusCancelled {
			t.Errorf("expected new status cancelled, got %q", upward[0].NewStatus)
		}
	})

	t.Run("it skips parent already in terminal state", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusDone, "")
		parent.Closed = closedTime()
		child := makeTestTask("tick-child1", StatusDone, "tick-parent1")
		child.Closed = closedTime()
		tasks := []Task{parent, child}

		changes := sm.Cascades(tasks, &child, "done")

		for _, c := range changes {
			if c.Task.ID == "tick-parent1" {
				t.Errorf("did not expect cascade for already-terminal parent")
			}
		}
	})

	t.Run("it does not cascade reopen when parent is in_progress", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusInProgress, "")
		child := makeTestTask("tick-child1", StatusOpen, "tick-parent1")
		tasks := []Task{parent, child}

		changes := sm.Cascades(tasks, &child, "reopen")

		if len(changes) != 0 {
			t.Errorf("expected 0 cascade changes for reopen, got %d", len(changes))
		}
	})

	// Upward reopen cascade tests (Rule 5)

	t.Run("it cascades reopen to done parent", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusDone, "")
		parent.Closed = closedTime()
		child := makeTestTask("tick-child1", StatusOpen, "tick-parent1")
		tasks := []Task{parent, child}

		changes := sm.Cascades(tasks, &child, "reopen")

		if len(changes) != 1 {
			t.Fatalf("expected 1 cascade change, got %d", len(changes))
		}
		if changes[0].Task.ID != "tick-parent1" {
			t.Errorf("expected cascade task tick-parent1, got %s", changes[0].Task.ID)
		}
		if changes[0].Action != "reopen" {
			t.Errorf("expected action 'reopen', got %q", changes[0].Action)
		}
		if changes[0].OldStatus != StatusDone {
			t.Errorf("expected old status done, got %q", changes[0].OldStatus)
		}
		if changes[0].NewStatus != StatusOpen {
			t.Errorf("expected new status open, got %q", changes[0].NewStatus)
		}
	})

	t.Run("it cascades reopen through multiple done ancestors", func(t *testing.T) {
		grandparent := makeTestTask("tick-grandp1", StatusDone, "")
		grandparent.Closed = closedTime()
		parent := makeTestTask("tick-parent1", StatusDone, "tick-grandp1")
		parent.Closed = closedTime()
		child := makeTestTask("tick-child1", StatusOpen, "tick-parent1")
		tasks := []Task{grandparent, parent, child}

		changes := sm.Cascades(tasks, &child, "reopen")

		if len(changes) != 2 {
			t.Fatalf("expected 2 cascade changes, got %d", len(changes))
		}
		if changes[0].Task.ID != "tick-parent1" {
			t.Errorf("expected first cascade tick-parent1, got %s", changes[0].Task.ID)
		}
		if changes[1].Task.ID != "tick-grandp1" {
			t.Errorf("expected second cascade tick-grandp1, got %s", changes[1].Task.ID)
		}
		for i, c := range changes {
			if c.Action != "reopen" {
				t.Errorf("change[%d]: expected action 'reopen', got %q", i, c.Action)
			}
			if c.OldStatus != StatusDone {
				t.Errorf("change[%d]: expected old status done, got %q", i, c.OldStatus)
			}
			if c.NewStatus != StatusOpen {
				t.Errorf("change[%d]: expected new status open, got %q", i, c.NewStatus)
			}
		}
	})

	t.Run("it stops reopen cascade at non-done parent", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusOpen, "")
		child := makeTestTask("tick-child1", StatusOpen, "tick-parent1")
		tasks := []Task{parent, child}

		changes := sm.Cascades(tasks, &child, "reopen")

		if len(changes) != 0 {
			t.Fatalf("expected 0 cascade changes, got %d", len(changes))
		}
	})

	t.Run("it stops reopen cascade at open parent", func(t *testing.T) {
		grandparent := makeTestTask("tick-grandp1", StatusDone, "")
		grandparent.Closed = closedTime()
		parent := makeTestTask("tick-parent1", StatusOpen, "tick-grandp1")
		child := makeTestTask("tick-child1", StatusOpen, "tick-parent1")
		tasks := []Task{grandparent, parent, child}

		changes := sm.Cascades(tasks, &child, "reopen")

		if len(changes) != 0 {
			t.Fatalf("expected 0 cascade changes, got %d", len(changes))
		}
	})

	t.Run("it stops reopen cascade at cancelled ancestor", func(t *testing.T) {
		greatgrandparent := makeTestTask("tick-ggp1", StatusDone, "")
		greatgrandparent.Closed = closedTime()
		grandparent := makeTestTask("tick-grandp1", StatusCancelled, "tick-ggp1")
		grandparent.Closed = closedTime()
		parent := makeTestTask("tick-parent1", StatusDone, "tick-grandp1")
		parent.Closed = closedTime()
		child := makeTestTask("tick-child1", StatusOpen, "tick-parent1")
		tasks := []Task{greatgrandparent, grandparent, parent, child}

		changes := sm.Cascades(tasks, &child, "reopen")

		// Should cascade to parent (done) but stop at grandparent (cancelled)
		if len(changes) != 1 {
			t.Fatalf("expected 1 cascade change, got %d", len(changes))
		}
		if changes[0].Task.ID != "tick-parent1" {
			t.Errorf("expected cascade task tick-parent1, got %s", changes[0].Task.ID)
		}
	})

	t.Run("it handles deeply nested done ancestors for reopen", func(t *testing.T) {
		level0 := makeTestTask("tick-lv0", StatusDone, "")
		level0.Closed = closedTime()
		level1 := makeTestTask("tick-lv1", StatusDone, "tick-lv0")
		level1.Closed = closedTime()
		level2 := makeTestTask("tick-lv2", StatusDone, "tick-lv1")
		level2.Closed = closedTime()
		level3 := makeTestTask("tick-lv3", StatusDone, "tick-lv2")
		level3.Closed = closedTime()
		level4 := makeTestTask("tick-lv4", StatusDone, "tick-lv3")
		level4.Closed = closedTime()
		level5 := makeTestTask("tick-lv5", StatusOpen, "tick-lv4")
		tasks := []Task{level0, level1, level2, level3, level4, level5}

		changes := sm.Cascades(tasks, &level5, "reopen")

		if len(changes) != 5 {
			t.Fatalf("expected 5 cascade changes, got %d", len(changes))
		}

		expectedIDs := []string{"tick-lv4", "tick-lv3", "tick-lv2", "tick-lv1", "tick-lv0"}
		for i, expected := range expectedIDs {
			if changes[i].Task.ID != expected {
				t.Errorf("change[%d]: expected %s, got %s", i, expected, changes[i].Task.ID)
			}
		}
	})

	t.Run("it returns empty reopen cascade for non-reopen actions", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusDone, "")
		parent.Closed = closedTime()
		child := makeTestTask("tick-child1", StatusInProgress, "tick-parent1")
		tasks := []Task{parent, child}

		// start action should not trigger Rule 5 reopen cascade
		// (it triggers Rule 2 instead, but parent is done so it stops)
		changes := sm.Cascades(tasks, &child, "start")

		for _, c := range changes {
			if c.Action == "reopen" {
				t.Errorf("did not expect reopen cascade from start action")
			}
		}
	})

	t.Run("it returns empty reopen cascade when child has no parent", func(t *testing.T) {
		child := makeTestTask("tick-child1", StatusOpen, "")
		tasks := []Task{child}

		changes := sm.Cascades(tasks, &child, "reopen")

		if len(changes) != 0 {
			t.Fatalf("expected 0 cascade changes, got %d", len(changes))
		}
	})

	t.Run("it does not mutate any task on reopen cascade", func(t *testing.T) {
		grandparent := makeTestTask("tick-grandp1", StatusDone, "")
		grandparent.Closed = closedTime()
		parent := makeTestTask("tick-parent1", StatusDone, "tick-grandp1")
		parent.Closed = closedTime()
		child := makeTestTask("tick-child1", StatusOpen, "tick-parent1")
		tasks := []Task{grandparent, parent, child}

		grandparentStatus := grandparent.Status
		parentStatus := parent.Status
		childStatus := child.Status
		grandparentUpdated := grandparent.Updated
		parentUpdated := parent.Updated
		childUpdated := child.Updated

		_ = sm.Cascades(tasks, &child, "reopen")

		if grandparent.Status != grandparentStatus {
			t.Errorf("grandparent status mutated: %q -> %q", grandparentStatus, grandparent.Status)
		}
		if parent.Status != parentStatus {
			t.Errorf("parent status mutated: %q -> %q", parentStatus, parent.Status)
		}
		if child.Status != childStatus {
			t.Errorf("child status mutated: %q -> %q", childStatus, child.Status)
		}
		if !grandparent.Updated.Equal(grandparentUpdated) {
			t.Error("grandparent Updated timestamp mutated")
		}
		if !parent.Updated.Equal(parentUpdated) {
			t.Error("parent Updated timestamp mutated")
		}
		if !child.Updated.Equal(childUpdated) {
			t.Error("child Updated timestamp mutated")
		}
	})

	t.Run("it does not cascade upward for task with no parent", func(t *testing.T) {
		task := makeTestTask("tick-task1", StatusDone, "")
		tasks := []Task{task}

		changes := sm.Cascades(tasks, &task, "done")

		if len(changes) != 0 {
			t.Errorf("expected 0 cascade changes, got %d", len(changes))
		}
	})

	t.Run("it does not mutate any task on downward cascade", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusDone, "")
		child := makeTestTask("tick-child1", StatusOpen, "tick-parent1")
		grandchild := makeTestTask("tick-grand1", StatusInProgress, "tick-child1")
		tasks := []Task{parent, child, grandchild}

		parentStatus := parent.Status
		childStatus := child.Status
		grandchildStatus := grandchild.Status
		parentUpdated := parent.Updated
		childUpdated := child.Updated
		grandchildUpdated := grandchild.Updated

		_ = sm.Cascades(tasks, &parent, "done")

		if parent.Status != parentStatus {
			t.Errorf("parent status mutated: %q -> %q", parentStatus, parent.Status)
		}
		if child.Status != childStatus {
			t.Errorf("child status mutated: %q -> %q", childStatus, child.Status)
		}
		if grandchild.Status != grandchildStatus {
			t.Errorf("grandchild status mutated: %q -> %q", grandchildStatus, grandchild.Status)
		}
		if tasks[0].Status != parentStatus {
			t.Errorf("tasks[0] status mutated: %q -> %q", parentStatus, tasks[0].Status)
		}
		if tasks[1].Status != childStatus {
			t.Errorf("tasks[1] status mutated: %q -> %q", childStatus, tasks[1].Status)
		}
		if tasks[2].Status != grandchildStatus {
			t.Errorf("tasks[2] status mutated: %q -> %q", grandchildStatus, tasks[2].Status)
		}
		if !parent.Updated.Equal(parentUpdated) {
			t.Error("parent Updated timestamp mutated")
		}
		if !child.Updated.Equal(childUpdated) {
			t.Error("child Updated timestamp mutated")
		}
		if !grandchild.Updated.Equal(grandchildUpdated) {
			t.Error("grandchild Updated timestamp mutated")
		}
	})
}

func TestEvaluateParentCompletion(t *testing.T) {
	now := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)

	makeTestTask := func(id string, status Status, parent string) Task {
		t := Task{
			ID:       id,
			Title:    "Task " + id,
			Status:   status,
			Priority: 2,
			Parent:   parent,
			Created:  now,
			Updated:  now,
		}
		if status == StatusDone || status == StatusCancelled {
			closed := now
			t.Closed = &closed
		}
		return t
	}

	t.Run("it returns done when all children terminal with at least one done", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusInProgress, "")
		child1 := makeTestTask("tick-child1", StatusDone, "tick-parent1")
		child2 := makeTestTask("tick-child2", StatusCancelled, "tick-parent1")
		child3 := makeTestTask("tick-child3", StatusDone, "tick-parent1")
		tasks := []Task{parent, child1, child2, child3}

		action, shouldComplete := EvaluateParentCompletion(tasks, "tick-parent1")

		if !shouldComplete {
			t.Fatal("expected shouldComplete to be true")
		}
		if action != "done" {
			t.Errorf("expected action 'done', got %q", action)
		}
	})

	t.Run("it returns cancel when all children cancelled", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusInProgress, "")
		child1 := makeTestTask("tick-child1", StatusCancelled, "tick-parent1")
		child2 := makeTestTask("tick-child2", StatusCancelled, "tick-parent1")
		tasks := []Task{parent, child1, child2}

		action, shouldComplete := EvaluateParentCompletion(tasks, "tick-parent1")

		if !shouldComplete {
			t.Fatal("expected shouldComplete to be true")
		}
		if action != "cancel" {
			t.Errorf("expected action 'cancel', got %q", action)
		}
	})

	t.Run("it returns false when some children non-terminal", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusInProgress, "")
		child1 := makeTestTask("tick-child1", StatusDone, "tick-parent1")
		child2 := makeTestTask("tick-child2", StatusOpen, "tick-parent1")
		tasks := []Task{parent, child1, child2}

		_, shouldComplete := EvaluateParentCompletion(tasks, "tick-parent1")

		if shouldComplete {
			t.Fatal("expected shouldComplete to be false")
		}
	})

	t.Run("it returns false when parent not found", func(t *testing.T) {
		child := makeTestTask("tick-child1", StatusDone, "tick-missing")
		tasks := []Task{child}

		_, shouldComplete := EvaluateParentCompletion(tasks, "tick-missing")

		if shouldComplete {
			t.Fatal("expected shouldComplete to be false")
		}
	})

	t.Run("it returns false when parent is already terminal", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusDone, "")
		child := makeTestTask("tick-child1", StatusDone, "tick-parent1")
		tasks := []Task{parent, child}

		_, shouldComplete := EvaluateParentCompletion(tasks, "tick-parent1")

		if shouldComplete {
			t.Fatal("expected shouldComplete to be false for terminal parent")
		}
	})

	t.Run("it returns false when parent has no children", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusInProgress, "")
		tasks := []Task{parent}

		_, shouldComplete := EvaluateParentCompletion(tasks, "tick-parent1")

		if shouldComplete {
			t.Fatal("expected shouldComplete to be false for parent with no children")
		}
	})

	t.Run("it handles single child done", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusInProgress, "")
		child := makeTestTask("tick-child1", StatusDone, "tick-parent1")
		tasks := []Task{parent, child}

		action, shouldComplete := EvaluateParentCompletion(tasks, "tick-parent1")

		if !shouldComplete {
			t.Fatal("expected shouldComplete to be true")
		}
		if action != "done" {
			t.Errorf("expected action 'done', got %q", action)
		}
	})

	t.Run("it handles single child cancelled", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusInProgress, "")
		child := makeTestTask("tick-child1", StatusCancelled, "tick-parent1")
		tasks := []Task{parent, child}

		action, shouldComplete := EvaluateParentCompletion(tasks, "tick-parent1")

		if !shouldComplete {
			t.Fatal("expected shouldComplete to be true")
		}
		if action != "cancel" {
			t.Errorf("expected action 'cancel', got %q", action)
		}
	})

	t.Run("it normalizes parent ID for case-insensitive matching", func(t *testing.T) {
		parent := makeTestTask("tick-parent1", StatusInProgress, "")
		child := makeTestTask("tick-child1", StatusDone, "tick-parent1")
		tasks := []Task{parent, child}

		action, shouldComplete := EvaluateParentCompletion(tasks, "TICK-PARENT1")

		if !shouldComplete {
			t.Fatal("expected shouldComplete to be true")
		}
		if action != "done" {
			t.Errorf("expected action 'done', got %q", action)
		}
	})
}
