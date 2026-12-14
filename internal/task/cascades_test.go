package task

import (
	"slices"
	"testing"
)

func TestCascades(t *testing.T) {

	t.Run("it cascades start to open parent", func(t *testing.T) {
		child := newTask("tick-child1", inProgress(), childOf("tick-parent1"))
		parent := newTask("tick-parent1")
		tasks := []Task{child, parent}

		changes := Cascades(tasks, &child, "start")

		if len(changes) != 1 {
			t.Fatalf("len(changes) = %d, want 1 cascade change", len(changes))
		}
		if changes[0].Task.ID != "tick-parent1" {
			t.Errorf("changes[0].Task.ID = %s, want cascade task tick-parent1", changes[0].Task.ID)
		}
		if changes[0].Action != "start" {
			t.Errorf("changes[0].Action = %q, want start", changes[0].Action)
		}
		if changes[0].OldStatus != StatusOpen {
			t.Errorf("changes[0].OldStatus = %q, want open", changes[0].OldStatus)
		}
		if changes[0].NewStatus != StatusInProgress {
			t.Errorf("changes[0].NewStatus = %q, want in_progress", changes[0].NewStatus)
		}
	})

	t.Run("it cascades start through multiple open ancestors", func(t *testing.T) {
		child := newTask("tick-child1", inProgress(), childOf("tick-parent1"))
		parent := newTask("tick-parent1", childOf("tick-grandp1"))
		grandparent := newTask("tick-grandp1")
		tasks := []Task{child, parent, grandparent}

		changes := Cascades(tasks, &child, "start")

		if len(changes) != 2 {
			t.Fatalf("len(changes) = %d, want 2 cascade changes", len(changes))
		}
		if changes[0].Task.ID != "tick-parent1" {
			t.Errorf("changes[0].Task.ID = %s, want first cascade tick-parent1", changes[0].Task.ID)
		}
		if changes[1].Task.ID != "tick-grandp1" {
			t.Errorf("changes[1].Task.ID = %s, want second cascade tick-grandp1", changes[1].Task.ID)
		}
		for i, c := range changes {
			if c.OldStatus != StatusOpen {
				t.Errorf("changes[%d].OldStatus = %q, want open", i, c.OldStatus)
			}
			if c.NewStatus != StatusInProgress {
				t.Errorf("changes[%d].NewStatus = %q, want in_progress", i, c.NewStatus)
			}
			if c.Action != "start" {
				t.Errorf("changes[%d].Action = %q, want start", i, c.Action)
			}
		}
	})

	t.Run("it skips ancestor already in_progress", func(t *testing.T) {
		child := newTask("tick-child1", inProgress(), childOf("tick-parent1"))
		parent := newTask("tick-parent1", inProgress(), childOf("tick-grandp1"))
		grandparent := newTask("tick-grandp1")
		tasks := []Task{child, parent, grandparent}

		changes := Cascades(tasks, &child, "start")

		// Parent is already in_progress, skip it but continue to grandparent
		if len(changes) != 1 {
			t.Fatalf("len(changes) = %d, want 1 cascade change", len(changes))
		}
		if changes[0].Task.ID != "tick-grandp1" {
			t.Errorf("changes[0].Task.ID = %s, want cascade tick-grandp1", changes[0].Task.ID)
		}
	})

	t.Run("it stops at done terminal ancestor", func(t *testing.T) {
		child := newTask("tick-child1", inProgress(), childOf("tick-parent1"))
		parent := newTask("tick-parent1", done(), childOf("tick-grandp1"))
		grandparent := newTask("tick-grandp1")
		tasks := []Task{child, parent, grandparent}

		changes := Cascades(tasks, &child, "start")

		// Parent is done (terminal), stop the chain — do not cascade to grandparent
		if len(changes) != 0 {
			t.Fatalf("len(changes) = %d, want 0 cascade changes", len(changes))
		}
	})

	t.Run("it stops at cancelled terminal ancestor", func(t *testing.T) {
		child := newTask("tick-child1", inProgress(), childOf("tick-parent1"))
		parent := newTask("tick-parent1", cancelled(), childOf("tick-grandp1"))
		grandparent := newTask("tick-grandp1")
		tasks := []Task{child, parent, grandparent}

		changes := Cascades(tasks, &child, "start")

		// Parent is cancelled (terminal), stop the chain — do not cascade to grandparent
		if len(changes) != 0 {
			t.Fatalf("len(changes) = %d, want 0 cascade changes", len(changes))
		}
	})

	t.Run("it stops at an ancestor whose status is outside the four", func(t *testing.T) {
		child := newTask("tick-child1", inProgress(), childOf("tick-parent1"))
		parent := newTask("tick-parent1", inStatus("closed"), childOf("tick-grandp1"))
		grandparent := newTask("tick-grandp1")
		tasks := []Task{child, parent, grandparent}

		changes := Cascades(tasks, &child, ActionStart)

		if len(changes) != 0 {
			t.Fatalf("len(changes) = %d, want 0 cascade changes", len(changes))
		}
	})

	t.Run("it handles deeply nested chain of 5+ levels", func(t *testing.T) {
		level5 := newTask("tick-lv5", inProgress(), childOf("tick-lv4"))
		level4 := newTask("tick-lv4", childOf("tick-lv3"))
		level3 := newTask("tick-lv3", childOf("tick-lv2"))
		level2 := newTask("tick-lv2", childOf("tick-lv1"))
		level1 := newTask("tick-lv1", childOf("tick-lv0"))
		level0 := newTask("tick-lv0")
		tasks := []Task{level5, level4, level3, level2, level1, level0}

		changes := Cascades(tasks, &level5, "start")

		if len(changes) != 5 {
			t.Fatalf("len(changes) = %d, want 5 cascade changes", len(changes))
		}

		expectedIDs := []ID{"tick-lv4", "tick-lv3", "tick-lv2", "tick-lv1", "tick-lv0"}
		for i, expected := range expectedIDs {
			if changes[i].Task.ID != expected {
				t.Errorf("changes[%d].Task.ID = %s, want %s", i, changes[i].Task.ID, expected)
			}
		}
	})

	t.Run("it returns empty for task with no parent", func(t *testing.T) {
		child := newTask("tick-child1", inProgress())
		tasks := []Task{child}

		changes := Cascades(tasks, &child, "start")

		if len(changes) != 0 {
			t.Fatalf("len(changes) = %d, want 0 cascade changes", len(changes))
		}
	})

	t.Run("it returns empty for non-start actions", func(t *testing.T) {
		child := newTask("tick-child1", done(), childOf("tick-parent1"))
		parent := newTask("tick-parent1")
		tasks := []Task{child, parent}

		actions := []Action{ActionReopen}
		for _, action := range actions {
			t.Run(string(action), func(t *testing.T) {
				changes := Cascades(tasks, &child, action)
				if len(changes) != 0 {
					t.Errorf("len(changes) = %d, want 0 cascade changes for action %q", len(changes), action)
				}
			})
		}
	})

	// Downward cascade tests (Rule 4: done/cancel cascade to descendants)

	t.Run("it cascades done to open children", func(t *testing.T) {
		parent := newTask("tick-parent1", done())
		child1 := newTask("tick-child1", childOf("tick-parent1"))
		child2 := newTask("tick-child2", childOf("tick-parent1"))
		tasks := []Task{parent, child1, child2}

		changes := Cascades(tasks, &parent, "done")

		if len(changes) != 2 {
			t.Fatalf("len(changes) = %d, want 2 cascade changes", len(changes))
		}
		for _, c := range changes {
			if c.Action != "done" {
				t.Errorf("c.Action = %q, want done", c.Action)
			}
			if c.OldStatus != StatusOpen {
				t.Errorf("c.OldStatus = %q, want open", c.OldStatus)
			}
			if c.NewStatus != StatusDone {
				t.Errorf("c.NewStatus = %q, want done", c.NewStatus)
			}
		}
	})

	t.Run("it cascades cancel to in_progress children", func(t *testing.T) {
		parent := newTask("tick-parent1", cancelled())
		child1 := newTask("tick-child1", inProgress(), childOf("tick-parent1"))
		child2 := newTask("tick-child2", inProgress(), childOf("tick-parent1"))
		tasks := []Task{parent, child1, child2}

		changes := Cascades(tasks, &parent, "cancel")

		if len(changes) != 2 {
			t.Fatalf("len(changes) = %d, want 2 cascade changes", len(changes))
		}
		for _, c := range changes {
			if c.Action != "cancel" {
				t.Errorf("c.Action = %q, want cancel", c.Action)
			}
			if c.OldStatus != StatusInProgress {
				t.Errorf("c.OldStatus = %q, want in_progress", c.OldStatus)
			}
			if c.NewStatus != StatusCancelled {
				t.Errorf("c.NewStatus = %q, want cancelled", c.NewStatus)
			}
		}
	})

	t.Run("it cascades cancel to open children", func(t *testing.T) {
		parent := newTask("tick-parent1", cancelled())
		child1 := newTask("tick-child1", childOf("tick-parent1"))
		child2 := newTask("tick-child2", childOf("tick-parent1"))
		tasks := []Task{parent, child1, child2}

		changes := Cascades(tasks, &parent, "cancel")

		if len(changes) != 2 {
			t.Fatalf("len(changes) = %d, want 2 cascade changes", len(changes))
		}
		for _, c := range changes {
			if c.Action != "cancel" {
				t.Errorf("c.Action = %q, want cancel", c.Action)
			}
			if c.OldStatus != StatusOpen {
				t.Errorf("c.OldStatus = %q, want open", c.OldStatus)
			}
			if c.NewStatus != StatusCancelled {
				t.Errorf("c.NewStatus = %q, want cancelled", c.NewStatus)
			}
		}
	})

	t.Run("it skips children already done", func(t *testing.T) {
		parent := newTask("tick-parent1", cancelled())
		child1 := newTask("tick-child1", done(), childOf("tick-parent1"))
		child2 := newTask("tick-child2", childOf("tick-parent1"))
		tasks := []Task{parent, child1, child2}

		changes := Cascades(tasks, &parent, "cancel")

		if len(changes) != 1 {
			t.Fatalf("len(changes) = %d, want 1 cascade change", len(changes))
		}
		if changes[0].Task.ID != "tick-child2" {
			t.Errorf("changes[0].Task.ID = %s, want cascade task tick-child2", changes[0].Task.ID)
		}
	})

	t.Run("it skips children already cancelled", func(t *testing.T) {
		parent := newTask("tick-parent1", done())
		child1 := newTask("tick-child1", cancelled(), childOf("tick-parent1"))
		child2 := newTask("tick-child2", childOf("tick-parent1"))
		tasks := []Task{parent, child1, child2}

		changes := Cascades(tasks, &parent, "done")

		if len(changes) != 1 {
			t.Fatalf("len(changes) = %d, want 1 cascade change", len(changes))
		}
		if changes[0].Task.ID != "tick-child2" {
			t.Errorf("changes[0].Task.ID = %s, want cascade task tick-child2", changes[0].Task.ID)
		}
	})

	t.Run("it handles mixed terminal and non-terminal children", func(t *testing.T) {
		parent := newTask("tick-parent1", done())
		childDone := newTask("tick-child1", done(), childOf("tick-parent1"))
		childCancelled := newTask("tick-child2", cancelled(), childOf("tick-parent1"))
		childOpen := newTask("tick-child3", childOf("tick-parent1"))
		childInProgress := newTask("tick-child4", inProgress(), childOf("tick-parent1"))
		tasks := []Task{parent, childDone, childCancelled, childOpen, childInProgress}

		changes := Cascades(tasks, &parent, "done")

		if len(changes) != 2 {
			t.Fatalf("len(changes) = %d, want 2 cascade changes", len(changes))
		}
		ids := map[ID]bool{}
		for _, c := range changes {
			ids[c.Task.ID] = true
			if c.Action != "done" {
				t.Errorf("c.Action = %q, want done for %s", c.Action, c.Task.ID)
			}
			if c.NewStatus != StatusDone {
				t.Errorf("c.NewStatus = %q, want done for %s", c.NewStatus, c.Task.ID)
			}
		}
		if !ids["tick-child3"] {
			t.Errorf("Cascades(tasks, parent, done) moves %v, want tick-child3 among them", ids)
		}
		if !ids["tick-child4"] {
			t.Errorf("Cascades(tasks, parent, done) moves %v, want tick-child4 among them", ids)
		}
	})

	t.Run("it cascades recursively to grandchildren", func(t *testing.T) {
		parent := newTask("tick-parent1", done())
		child := newTask("tick-child1", childOf("tick-parent1"))
		grandchild1 := newTask("tick-grand1", childOf("tick-child1"))
		grandchild2 := newTask("tick-grand2", inProgress(), childOf("tick-child1"))
		tasks := []Task{parent, child, grandchild1, grandchild2}

		changes := Cascades(tasks, &parent, "done")

		if len(changes) != 3 {
			t.Fatalf("len(changes) = %d, want 3 cascade changes", len(changes))
		}
		ids := map[ID]bool{}
		for _, c := range changes {
			ids[c.Task.ID] = true
			if c.Action != "done" {
				t.Errorf("c.Action = %q, want done for %s", c.Action, c.Task.ID)
			}
			if c.NewStatus != StatusDone {
				t.Errorf("c.NewStatus = %q, want done for %s", c.NewStatus, c.Task.ID)
			}
		}
		if !ids["tick-child1"] {
			t.Errorf("Cascades(tasks, parent, done) moves %v, want tick-child1 among them", ids)
		}
		if !ids["tick-grand1"] {
			t.Errorf("Cascades(tasks, parent, done) moves %v, want tick-grand1 among them", ids)
		}
		if !ids["tick-grand2"] {
			t.Errorf("Cascades(tasks, parent, done) moves %v, want tick-grand2 among them", ids)
		}
	})

	t.Run("it cascades child with unresolved deps", func(t *testing.T) {
		parent := newTask("tick-parent1", done())
		child := newTask("tick-child1", childOf("tick-parent1"))
		child.BlockedBy = []ID{"tick-blocker1"}
		blocker := newTask("tick-blocker1")
		tasks := []Task{parent, child, blocker}

		changes := Cascades(tasks, &parent, "done")

		if len(changes) != 1 {
			t.Fatalf("len(changes) = %d, want 1 cascade change", len(changes))
		}
		if changes[0].Task.ID != "tick-child1" {
			t.Errorf("changes[0].Task.ID = %s, want cascade task tick-child1", changes[0].Task.ID)
		}
	})

	t.Run("it returns empty when all children are terminal", func(t *testing.T) {
		parent := newTask("tick-parent1", done())
		child1 := newTask("tick-child1", done(), childOf("tick-parent1"))
		child2 := newTask("tick-child2", cancelled(), childOf("tick-parent1"))
		tasks := []Task{parent, child1, child2}

		changes := Cascades(tasks, &parent, "done")

		if len(changes) != 0 {
			t.Fatalf("len(changes) = %d, want 0 cascade changes", len(changes))
		}
	})

	t.Run("it returns empty for done/cancel on task with no children", func(t *testing.T) {
		leaf := newTask("tick-leaf1", done())
		tasks := []Task{leaf}

		for _, action := range []Action{ActionDone, ActionCancel} {
			t.Run(string(action), func(t *testing.T) {
				changes := Cascades(tasks, &leaf, action)
				if len(changes) != 0 {
					t.Errorf("len(changes) = %d, want 0 cascade changes for action %q", len(changes), action)
				}
			})
		}
	})

	t.Run("it does not mutate any task", func(t *testing.T) {
		child := newTask("tick-child1", inProgress(), childOf("tick-parent1"))
		parent := newTask("tick-parent1", childOf("tick-grandp1"))
		grandparent := newTask("tick-grandp1")
		tasks := []Task{child, parent, grandparent}

		// Capture original states
		childStatus := child.Status
		parentStatus := parent.Status
		grandparentStatus := grandparent.Status
		childUpdated := child.Updated
		parentUpdated := parent.Updated
		grandparentUpdated := grandparent.Updated

		_ = Cascades(tasks, &child, "start")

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
		parent := newTask("tick-parent1", inProgress())
		child1 := newTask("tick-child1", done(), childOf("tick-parent1"))
		child2 := newTask("tick-child2", cancelled(), childOf("tick-parent1"))
		child3 := newTask("tick-child3", done(), childOf("tick-parent1"))
		tasks := []Task{parent, child1, child2, child3}

		// child3 just transitioned to done; all siblings are terminal
		changes := Cascades(tasks, &child3, "done")

		// Should include upward cascade for parent
		var upward []CascadeChange
		for _, c := range changes {
			if c.Task.ID == "tick-parent1" {
				upward = append(upward, c)
			}
		}
		if len(upward) != 1 {
			t.Fatalf("len(upward) = %d, want 1 upward cascade for parent", len(upward))
		}
		if upward[0].Action != "done" {
			t.Errorf("upward[0].Action = %q, want done", upward[0].Action)
		}
		if upward[0].OldStatus != StatusInProgress {
			t.Errorf("upward[0].OldStatus = %q, want in_progress", upward[0].OldStatus)
		}
		if upward[0].NewStatus != StatusDone {
			t.Errorf("upward[0].NewStatus = %q, want done", upward[0].NewStatus)
		}
	})

	t.Run("it cascades parent to cancelled when all children cancelled", func(t *testing.T) {
		parent := newTask("tick-parent1", inProgress())
		child1 := newTask("tick-child1", cancelled(), childOf("tick-parent1"))
		child2 := newTask("tick-child2", cancelled(), childOf("tick-parent1"))
		tasks := []Task{parent, child1, child2}

		changes := Cascades(tasks, &child2, "cancel")

		var upward []CascadeChange
		for _, c := range changes {
			if c.Task.ID == "tick-parent1" {
				upward = append(upward, c)
			}
		}
		if len(upward) != 1 {
			t.Fatalf("len(upward) = %d, want 1 upward cascade for parent", len(upward))
		}
		if upward[0].Action != "cancel" {
			t.Errorf("upward[0].Action = %q, want cancel", upward[0].Action)
		}
		if upward[0].OldStatus != StatusInProgress {
			t.Errorf("upward[0].OldStatus = %q, want in_progress", upward[0].OldStatus)
		}
		if upward[0].NewStatus != StatusCancelled {
			t.Errorf("upward[0].NewStatus = %q, want cancelled", upward[0].NewStatus)
		}
	})

	t.Run("it does not cascade when some children still non-terminal", func(t *testing.T) {
		parent := newTask("tick-parent1", inProgress())
		child1 := newTask("tick-child1", done(), childOf("tick-parent1"))
		child2 := newTask("tick-child2", childOf("tick-parent1"))
		tasks := []Task{parent, child1, child2}

		changes := Cascades(tasks, &child1, "done")

		// No upward cascade since child2 is still open
		for _, c := range changes {
			if c.Task.ID == "tick-parent1" {
				t.Errorf("Cascades(tasks, child1, done) moves the parent by %q, want it left while child2 is open", c.Action)
			}
		}
	})

	t.Run("it handles single child done", func(t *testing.T) {
		parent := newTask("tick-parent1", inProgress())
		child := newTask("tick-child1", done(), childOf("tick-parent1"))
		tasks := []Task{parent, child}

		changes := Cascades(tasks, &child, "done")

		var upward []CascadeChange
		for _, c := range changes {
			if c.Task.ID == "tick-parent1" {
				upward = append(upward, c)
			}
		}
		if len(upward) != 1 {
			t.Fatalf("len(upward) = %d, want 1 upward cascade for parent", len(upward))
		}
		if upward[0].NewStatus != StatusDone {
			t.Errorf("upward[0].NewStatus = %q, want done", upward[0].NewStatus)
		}
	})

	t.Run("it handles single child cancelled", func(t *testing.T) {
		parent := newTask("tick-parent1", inProgress())
		child := newTask("tick-child1", cancelled(), childOf("tick-parent1"))
		tasks := []Task{parent, child}

		changes := Cascades(tasks, &child, "cancel")

		var upward []CascadeChange
		for _, c := range changes {
			if c.Task.ID == "tick-parent1" {
				upward = append(upward, c)
			}
		}
		if len(upward) != 1 {
			t.Fatalf("len(upward) = %d, want 1 upward cascade for parent", len(upward))
		}
		if upward[0].NewStatus != StatusCancelled {
			t.Errorf("upward[0].NewStatus = %q, want cancelled", upward[0].NewStatus)
		}
	})

	t.Run("it skips parent already in terminal state", func(t *testing.T) {
		parent := newTask("tick-parent1", done())
		child := newTask("tick-child1", done(), childOf("tick-parent1"))
		tasks := []Task{parent, child}

		changes := Cascades(tasks, &child, "done")

		for _, c := range changes {
			if c.Task.ID == "tick-parent1" {
				t.Errorf("Cascades(tasks, child, done) moves the done parent by %q, want it left", c.Action)
			}
		}
	})

	t.Run("it does not cascade reopen when parent is in_progress", func(t *testing.T) {
		parent := newTask("tick-parent1", inProgress())
		child := newTask("tick-child1", childOf("tick-parent1"))
		tasks := []Task{parent, child}

		changes := Cascades(tasks, &child, "reopen")

		if len(changes) != 0 {
			t.Errorf("len(changes) = %d, want 0 cascade changes for reopen", len(changes))
		}
	})

	// Upward reopen cascade tests (Rule 5)

	t.Run("it cascades reopen to done parent", func(t *testing.T) {
		parent := newTask("tick-parent1", done())
		child := newTask("tick-child1", childOf("tick-parent1"))
		tasks := []Task{parent, child}

		changes := Cascades(tasks, &child, "reopen")

		if len(changes) != 1 {
			t.Fatalf("len(changes) = %d, want 1 cascade change", len(changes))
		}
		if changes[0].Task.ID != "tick-parent1" {
			t.Errorf("changes[0].Task.ID = %s, want cascade task tick-parent1", changes[0].Task.ID)
		}
		if changes[0].Action != "reopen" {
			t.Errorf("changes[0].Action = %q, want reopen", changes[0].Action)
		}
		if changes[0].OldStatus != StatusDone {
			t.Errorf("changes[0].OldStatus = %q, want done", changes[0].OldStatus)
		}
		if changes[0].NewStatus != StatusOpen {
			t.Errorf("changes[0].NewStatus = %q, want open", changes[0].NewStatus)
		}
	})

	t.Run("it cascades reopen through multiple done ancestors", func(t *testing.T) {
		grandparent := newTask("tick-grandp1", done())
		parent := newTask("tick-parent1", done(), childOf("tick-grandp1"))
		child := newTask("tick-child1", childOf("tick-parent1"))
		tasks := []Task{grandparent, parent, child}

		changes := Cascades(tasks, &child, "reopen")

		if len(changes) != 2 {
			t.Fatalf("len(changes) = %d, want 2 cascade changes", len(changes))
		}
		if changes[0].Task.ID != "tick-parent1" {
			t.Errorf("changes[0].Task.ID = %s, want first cascade tick-parent1", changes[0].Task.ID)
		}
		if changes[1].Task.ID != "tick-grandp1" {
			t.Errorf("changes[1].Task.ID = %s, want second cascade tick-grandp1", changes[1].Task.ID)
		}
		for i, c := range changes {
			if c.Action != "reopen" {
				t.Errorf("changes[%d].Action = %q, want reopen", i, c.Action)
			}
			if c.OldStatus != StatusDone {
				t.Errorf("changes[%d].OldStatus = %q, want done", i, c.OldStatus)
			}
			if c.NewStatus != StatusOpen {
				t.Errorf("changes[%d].NewStatus = %q, want open", i, c.NewStatus)
			}
		}
	})

	t.Run("it stops reopen cascade at non-done parent", func(t *testing.T) {
		parent := newTask("tick-parent1")
		child := newTask("tick-child1", childOf("tick-parent1"))
		tasks := []Task{parent, child}

		changes := Cascades(tasks, &child, "reopen")

		if len(changes) != 0 {
			t.Fatalf("len(changes) = %d, want 0 cascade changes", len(changes))
		}
	})

	t.Run("it stops reopen cascade at open parent", func(t *testing.T) {
		grandparent := newTask("tick-grandp1", done())
		parent := newTask("tick-parent1", childOf("tick-grandp1"))
		child := newTask("tick-child1", childOf("tick-parent1"))
		tasks := []Task{grandparent, parent, child}

		changes := Cascades(tasks, &child, "reopen")

		if len(changes) != 0 {
			t.Fatalf("len(changes) = %d, want 0 cascade changes", len(changes))
		}
	})

	t.Run("it stops reopen cascade at cancelled ancestor", func(t *testing.T) {
		greatgrandparent := newTask("tick-ggp1", done())
		grandparent := newTask("tick-grandp1", cancelled(), childOf("tick-ggp1"))
		parent := newTask("tick-parent1", done(), childOf("tick-grandp1"))
		child := newTask("tick-child1", childOf("tick-parent1"))
		tasks := []Task{greatgrandparent, grandparent, parent, child}

		changes := Cascades(tasks, &child, "reopen")

		// Should cascade to parent (done) but stop at grandparent (cancelled)
		if len(changes) != 1 {
			t.Fatalf("len(changes) = %d, want 1 cascade change", len(changes))
		}
		if changes[0].Task.ID != "tick-parent1" {
			t.Errorf("changes[0].Task.ID = %s, want cascade task tick-parent1", changes[0].Task.ID)
		}
	})

	t.Run("it handles deeply nested done ancestors for reopen", func(t *testing.T) {
		level0 := newTask("tick-lv0", done())
		level1 := newTask("tick-lv1", done(), childOf("tick-lv0"))
		level2 := newTask("tick-lv2", done(), childOf("tick-lv1"))
		level3 := newTask("tick-lv3", done(), childOf("tick-lv2"))
		level4 := newTask("tick-lv4", done(), childOf("tick-lv3"))
		level5 := newTask("tick-lv5", childOf("tick-lv4"))
		tasks := []Task{level0, level1, level2, level3, level4, level5}

		changes := Cascades(tasks, &level5, "reopen")

		if len(changes) != 5 {
			t.Fatalf("len(changes) = %d, want 5 cascade changes", len(changes))
		}

		expectedIDs := []ID{"tick-lv4", "tick-lv3", "tick-lv2", "tick-lv1", "tick-lv0"}
		for i, expected := range expectedIDs {
			if changes[i].Task.ID != expected {
				t.Errorf("changes[%d].Task.ID = %s, want %s", i, changes[i].Task.ID, expected)
			}
		}
	})

	t.Run("it returns empty reopen cascade for non-reopen actions", func(t *testing.T) {
		parent := newTask("tick-parent1", done())
		child := newTask("tick-child1", inProgress(), childOf("tick-parent1"))
		tasks := []Task{parent, child}

		// start action should not trigger Rule 5 reopen cascade
		// (it triggers Rule 2 instead, but parent is done so it stops)
		changes := Cascades(tasks, &child, "start")

		for _, c := range changes {
			if c.Action == "reopen" {
				t.Errorf("Cascades(tasks, child, start) reopens %s, want no reopen", c.Task.ID)
			}
		}
	})

	t.Run("it returns empty reopen cascade when child has no parent", func(t *testing.T) {
		child := newTask("tick-child1")
		tasks := []Task{child}

		changes := Cascades(tasks, &child, "reopen")

		if len(changes) != 0 {
			t.Fatalf("len(changes) = %d, want 0 cascade changes", len(changes))
		}
	})

	t.Run("it does not mutate any task on reopen cascade", func(t *testing.T) {
		grandparent := newTask("tick-grandp1", done())
		parent := newTask("tick-parent1", done(), childOf("tick-grandp1"))
		child := newTask("tick-child1", childOf("tick-parent1"))
		tasks := []Task{grandparent, parent, child}

		grandparentStatus := grandparent.Status
		parentStatus := parent.Status
		childStatus := child.Status
		grandparentUpdated := grandparent.Updated
		parentUpdated := parent.Updated
		childUpdated := child.Updated

		_ = Cascades(tasks, &child, "reopen")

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
		task := newTask("tick-task1", done())
		tasks := []Task{task}

		changes := Cascades(tasks, &task, "done")

		if len(changes) != 0 {
			t.Errorf("len(changes) = %d, want 0 cascade changes", len(changes))
		}
	})

	t.Run("it does not mutate any task on downward cascade", func(t *testing.T) {
		parent := newTask("tick-parent1", done())
		child := newTask("tick-child1", childOf("tick-parent1"))
		grandchild := newTask("tick-grand1", inProgress(), childOf("tick-child1"))
		tasks := []Task{parent, child, grandchild}

		parentStatus := parent.Status
		childStatus := child.Status
		grandchildStatus := grandchild.Status
		parentUpdated := parent.Updated
		childUpdated := child.Updated
		grandchildUpdated := grandchild.Updated

		_ = Cascades(tasks, &parent, "done")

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

	t.Run("it returns done when all children terminal with at least one done", func(t *testing.T) {
		parent := newTask("tick-parent1", inProgress())
		child1 := newTask("tick-child1", done(), childOf("tick-parent1"))
		child2 := newTask("tick-child2", cancelled(), childOf("tick-parent1"))
		child3 := newTask("tick-child3", done(), childOf("tick-parent1"))
		tasks := []Task{parent, child1, child2, child3}

		action, shouldComplete := EvaluateParentCompletion(tasks, "tick-parent1")

		if action != "done" || !shouldComplete {
			t.Errorf(`EvaluateParentCompletion(tasks, "tick-parent1") = %q, %t, want "done", true`, action, shouldComplete)
		}
	})

	t.Run("it returns cancel when all children cancelled", func(t *testing.T) {
		parent := newTask("tick-parent1", inProgress())
		child1 := newTask("tick-child1", cancelled(), childOf("tick-parent1"))
		child2 := newTask("tick-child2", cancelled(), childOf("tick-parent1"))
		tasks := []Task{parent, child1, child2}

		action, shouldComplete := EvaluateParentCompletion(tasks, "tick-parent1")

		if action != "cancel" || !shouldComplete {
			t.Errorf(`EvaluateParentCompletion(tasks, "tick-parent1") = %q, %t, want "cancel", true`, action, shouldComplete)
		}
	})

	t.Run("it returns false when some children non-terminal", func(t *testing.T) {
		parent := newTask("tick-parent1", inProgress())
		child1 := newTask("tick-child1", done(), childOf("tick-parent1"))
		child2 := newTask("tick-child2", childOf("tick-parent1"))
		tasks := []Task{parent, child1, child2}

		_, shouldComplete := EvaluateParentCompletion(tasks, "tick-parent1")

		if shouldComplete {
			t.Errorf(`EvaluateParentCompletion(tasks, "tick-parent1") completes the parent, want it left`)
		}
	})

	t.Run("it returns false when parent not found", func(t *testing.T) {
		child := newTask("tick-child1", done(), childOf("tick-missing"))
		tasks := []Task{child}

		_, shouldComplete := EvaluateParentCompletion(tasks, "tick-missing")

		if shouldComplete {
			t.Errorf(`EvaluateParentCompletion(tasks, "tick-missing") completes the parent, want it left`)
		}
	})

	t.Run("it returns false when parent is already terminal", func(t *testing.T) {
		parent := newTask("tick-parent1", done())
		child := newTask("tick-child1", done(), childOf("tick-parent1"))
		tasks := []Task{parent, child}

		_, shouldComplete := EvaluateParentCompletion(tasks, "tick-parent1")

		if shouldComplete {
			t.Errorf(`EvaluateParentCompletion(tasks, "tick-parent1") completes the parent, want it left`)
		}
	})

	t.Run("it returns false when parent has no children", func(t *testing.T) {
		parent := newTask("tick-parent1", inProgress())
		tasks := []Task{parent}

		_, shouldComplete := EvaluateParentCompletion(tasks, "tick-parent1")

		if shouldComplete {
			t.Errorf(`EvaluateParentCompletion(tasks, "tick-parent1") completes the parent, want it left`)
		}
	})

	t.Run("it handles single child done", func(t *testing.T) {
		parent := newTask("tick-parent1", inProgress())
		child := newTask("tick-child1", done(), childOf("tick-parent1"))
		tasks := []Task{parent, child}

		action, shouldComplete := EvaluateParentCompletion(tasks, "tick-parent1")

		if action != "done" || !shouldComplete {
			t.Errorf(`EvaluateParentCompletion(tasks, "tick-parent1") = %q, %t, want "done", true`, action, shouldComplete)
		}
	})

	t.Run("it handles single child cancelled", func(t *testing.T) {
		parent := newTask("tick-parent1", inProgress())
		child := newTask("tick-child1", cancelled(), childOf("tick-parent1"))
		tasks := []Task{parent, child}

		action, shouldComplete := EvaluateParentCompletion(tasks, "tick-parent1")

		if action != "cancel" || !shouldComplete {
			t.Errorf(`EvaluateParentCompletion(tasks, "tick-parent1") = %q, %t, want "cancel", true`, action, shouldComplete)
		}
	})

}

func TestCascadesTakeTheChangedTasksParentFromTheTaskGiven(t *testing.T) {
	tests := []struct {
		name   string
		status Status
		action Action
	}{
		{"it starts the parent the task given names", StatusOpen, ActionStart},
		{"it reopens the parent the task given names", StatusDone, ActionReopen},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tasks := []Task{
				newTask("tick-old001", inStatus(tt.status)),
				newTask("tick-new001", inStatus(tt.status)),
				newTask("tick-kid001", inStatus(tt.status), childOf("tick-old001")),
			}
			moved := tasks[2]
			moved.Parent = "tick-new001"

			got := changedIDs(Cascades(tasks, &moved, tt.action))

			if want := []ID{"tick-new001"}; !slices.Equal(got, want) {
				t.Errorf("Cascades(a copy of tick-kid001 under tick-new001, %s) moves %v, want %v", tt.action, got, want)
			}
		})
	}
}
