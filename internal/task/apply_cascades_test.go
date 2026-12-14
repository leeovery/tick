package task

import (
	"reflect"
	"slices"
	"testing"
)

// userTransition is the record of a transition the user asked for, stamped at
// transitionAt.
func userTransition(from, to Status) TransitionRecord {
	return TransitionRecord{From: from, To: to, At: writeAt}
}

// autoTransition is the record of a transition the system made, stamped at
// transitionAt.
func autoTransition(from, to Status) TransitionRecord {
	return TransitionRecord{From: from, To: to, At: writeAt, Auto: true}
}

func assertTransition(t *testing.T, task Task, index int, want TransitionRecord) {
	t.Helper()
	if len(task.Transitions) <= index {
		t.Fatalf("len(task.Transitions) = %d, want at least %d transition(s)", len(task.Transitions), index+1)
	}
	tr := task.Transitions[index]
	if tr.From != want.From {
		t.Errorf("Transitions[%d].From = %q, want %q", index, tr.From, want.From)
	}
	if tr.To != want.To {
		t.Errorf("Transitions[%d].To = %q, want %q", index, tr.To, want.To)
	}
	if tr.Auto != want.Auto {
		t.Errorf("Transitions[%d].Auto = %v, want %v", index, tr.Auto, want.Auto)
	}
	if !tr.At.Equal(want.At) {
		t.Errorf("Transitions[%d].At = %v, want %v", index, tr.At, want.At)
	}
}

func TestApplyUserTransition(t *testing.T) {

	t.Run("it applies primary transition and returns result", func(t *testing.T) {
		child := newTask("tick-child1")
		tasks := []Task{child}

		result, cascades, err := ApplyUserTransition(tasks, &tasks[0], "start", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[0], "start", writeAt) error = %v`, err)
		}

		if result.OldStatus != StatusOpen {
			t.Errorf("OldStatus = %q, want %q", result.OldStatus, StatusOpen)
		}
		if result.NewStatus != StatusInProgress {
			t.Errorf("NewStatus = %q, want %q", result.NewStatus, StatusInProgress)
		}
		if tasks[0].Status != StatusInProgress {
			t.Errorf("task status = %q, want %q", tasks[0].Status, StatusInProgress)
		}
		if len(cascades) != 0 {
			t.Errorf("len(cascades) = %d, want 0 cascades", len(cascades))
		}
	})

	t.Run("it records transition history on primary task", func(t *testing.T) {
		child := newTask("tick-child1")
		tasks := []Task{child}

		_, _, err := ApplyUserTransition(tasks, &tasks[0], "start", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[0], "start", writeAt) error = %v`, err)
		}

		assertTransition(t, tasks[0], 0, userTransition(StatusOpen, StatusInProgress))
	})

	t.Run("it applies single-level upward start cascade", func(t *testing.T) {
		parent := newTask("tick-parent1")
		child := newTask("tick-child1", childOf("tick-parent1"))
		tasks := []Task{parent, child}

		result, cascades, err := ApplyUserTransition(tasks, &tasks[1], "start", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[1], "start", writeAt) error = %v`, err)
		}

		if result.OldStatus != StatusOpen || result.NewStatus != StatusInProgress {
			t.Errorf("primary result = %q->%q, want open->in_progress", result.OldStatus, result.NewStatus)
		}

		if len(cascades) != 1 {
			t.Fatalf("len(cascades) = %d, want 1 cascade", len(cascades))
		}
		if cascades[0].Task.ID != "tick-parent1" {
			t.Errorf("cascade task = %q, want tick-parent1", cascades[0].Task.ID)
		}
		if cascades[0].OldStatus != StatusOpen || cascades[0].NewStatus != StatusInProgress {
			t.Errorf("cascade = %q->%q, want open->in_progress", cascades[0].OldStatus, cascades[0].NewStatus)
		}

		// Parent should actually be mutated
		if tasks[0].Status != StatusInProgress {
			t.Errorf("parent status = %q, want in_progress", tasks[0].Status)
		}
	})

	t.Run("it applies multi-level downward cancel cascade", func(t *testing.T) {
		grandparent := newTask("tick-gp1", inProgress())
		parent := newTask("tick-parent1", inProgress(), childOf("tick-gp1"))
		child := newTask("tick-child1", childOf("tick-parent1"))
		tasks := []Task{grandparent, parent, child}

		_, cascades, err := ApplyUserTransition(tasks, &tasks[0], "cancel", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[0], "cancel", writeAt) error = %v`, err)
		}

		// Should cascade cancel down to parent and child
		if len(cascades) != 2 {
			t.Fatalf("len(cascades) = %d, want 2 cascades", len(cascades))
		}

		// All non-terminal descendants should be cancelled
		if tasks[1].Status != StatusCancelled {
			t.Errorf("parent status = %q, want cancelled", tasks[1].Status)
		}
		if tasks[2].Status != StatusCancelled {
			t.Errorf("child status = %q, want cancelled", tasks[2].Status)
		}

		// Verify transition records on cascaded tasks
		assertTransition(t, tasks[1], 0, autoTransition(StatusInProgress, StatusCancelled))
		assertTransition(t, tasks[2], 0, autoTransition(StatusOpen, StatusCancelled))
	})

	t.Run("it chains upward completion after downward cascade", func(t *testing.T) {
		// grandparent has parent as only child, parent has child1(done) and child2(open)
		// When we done child2, all parent's children become terminal -> parent auto-done
		// Then grandparent's only child (parent) is terminal -> grandparent auto-done
		grandparent := newTask("tick-gp1", inProgress())
		parent := newTask("tick-parent1", inProgress(), childOf("tick-gp1"))
		child1 := newTask("tick-child1", done(), childOf("tick-parent1"))
		child2 := newTask("tick-child2", childOf("tick-parent1"))
		tasks := []Task{grandparent, parent, child1, child2}

		_, cascades, err := ApplyUserTransition(tasks, &tasks[3], "done", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[3], "done", writeAt) error = %v`, err)
		}

		// parent should auto-done (Rule 3), then grandparent should auto-done (Rule 3 chained)
		for _, id := range []ID{"tick-parent1", "tick-gp1"} {
			if !slices.ContainsFunc(cascades, func(c CascadeChange) bool { return c.Task.ID == id && c.NewStatus == StatusDone }) {
				t.Errorf("ApplyUserTransition cascades = %+v, want %s moved to done", cascades, id)
			}
		}

		if tasks[0].Status != StatusDone {
			t.Errorf("grandparent status = %q, want done", tasks[0].Status)
		}
		if tasks[1].Status != StatusDone {
			t.Errorf("parent status = %q, want done", tasks[1].Status)
		}

		// Verify transition records on cascaded tasks
		assertTransition(t, tasks[0], 0, autoTransition(StatusInProgress, StatusDone))
		assertTransition(t, tasks[1], 0, autoTransition(StatusInProgress, StatusDone))
	})

	t.Run("it stamps every task it changes with the time it is given", func(t *testing.T) {
		parent := newTask("tick-parent1", inProgress())
		child := newTask("tick-child1", childOf("tick-parent1"))
		tasks := []Task{parent, child}

		_, _, err := ApplyUserTransition(tasks, &tasks[1], "done", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[1], "done", writeAt) error = %v`, err)
		}

		for _, task := range tasks {
			if !task.Updated.Equal(writeAt) {
				t.Errorf("%s Updated = %v, want %v", task.ID, task.Updated, writeAt)
			}
			if task.Closed == nil || !task.Closed.Equal(writeAt) {
				t.Errorf("%s Closed = %v, want %v", task.ID, task.Closed, writeAt)
			}
		}
	})

	t.Run("it deduplicates via seen-map", func(t *testing.T) {
		// Parent with two children. When parent is cancelled, both children get cancel cascade.
		// The seen-map should prevent processing either child twice even if somehow enqueued again.
		parent := newTask("tick-parent1", inProgress())
		child1 := newTask("tick-child1", childOf("tick-parent1"))
		child2 := newTask("tick-child2", childOf("tick-parent1"))
		tasks := []Task{parent, child1, child2}

		_, cascades, err := ApplyUserTransition(tasks, &tasks[0], "cancel", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[0], "cancel", writeAt) error = %v`, err)
		}

		// Count how many times each child appears
		counts := make(map[ID]int)
		for _, c := range cascades {
			counts[c.Task.ID]++
		}
		for id, count := range counts {
			if count > 1 {
				t.Errorf("ApplyUserTransition cascades %s %d times, want at most once", id, count)
			}
		}
	})

	t.Run("it returns empty cascades for leaf task", func(t *testing.T) {
		leaf := newTask("tick-leaf1")
		tasks := []Task{leaf}

		_, cascades, err := ApplyUserTransition(tasks, &tasks[0], "start", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[0], "start", writeAt) error = %v`, err)
		}

		if len(cascades) != 0 {
			t.Errorf("len(cascades) = %d, want 0 cascades for leaf task", len(cascades))
		}
	})

	t.Run("it returns error for invalid primary transition", func(t *testing.T) {
		task := newTask("tick-task1", done())
		originalStatus := task.Status
		tasks := []Task{task}

		_, _, err := ApplyUserTransition(tasks, &tasks[0], "start", writeAt)
		if err == nil {
			t.Fatal(`ApplyUserTransition(tasks, &tasks[0], "start", writeAt) error = nil, want an error for invalid transition`)
		}
		if want := "cannot start task tick-task1: its status is done"; err.Error() != want {
			t.Errorf(`ApplyUserTransition(tasks, &tasks[0], "start", writeAt) error = %q, want %q`, err, want)
		}

		// Task should not be mutated
		if tasks[0].Status != originalStatus {
			t.Errorf("status after a refused ApplyUserTransition = %q, want %q", tasks[0].Status, originalStatus)
		}
		if len(tasks[0].Transitions) != 0 {
			t.Errorf("transitions after a refused ApplyUserTransition = %+v, want none", tasks[0].Transitions)
		}
	})

	t.Run("it handles reopen cascade chain", func(t *testing.T) {
		// done grandparent -> done parent -> done child
		// Reopen child -> parent should reopen (Rule 5) -> grandparent should reopen (Rule 5)
		grandparent := newTask("tick-gp1", done())
		parent := newTask("tick-parent1", done(), childOf("tick-gp1"))
		child := newTask("tick-child1", done(), childOf("tick-parent1"))
		tasks := []Task{grandparent, parent, child}

		_, cascades, err := ApplyUserTransition(tasks, &tasks[2], "reopen", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[2], "reopen", writeAt) error = %v`, err)
		}

		for _, id := range []ID{"tick-parent1", "tick-gp1"} {
			if !slices.ContainsFunc(cascades, func(c CascadeChange) bool { return c.Task.ID == id && c.NewStatus == StatusOpen }) {
				t.Errorf("ApplyUserTransition cascades = %+v, want %s reopened", cascades, id)
			}
		}

		if tasks[0].Status != StatusOpen {
			t.Errorf("grandparent status = %q, want open", tasks[0].Status)
		}
		if tasks[1].Status != StatusOpen {
			t.Errorf("parent status = %q, want open", tasks[1].Status)
		}
		if tasks[2].Status != StatusOpen {
			t.Errorf("child status = %q, want open", tasks[2].Status)
		}

		// Verify transition records on cascaded tasks
		assertTransition(t, tasks[0], 0, autoTransition(StatusDone, StatusOpen))
		assertTransition(t, tasks[1], 0, autoTransition(StatusDone, StatusOpen))
	})

	t.Run("it records auto transitions on all cascaded tasks", func(t *testing.T) {
		parent := newTask("tick-parent1")
		child := newTask("tick-child1", childOf("tick-parent1"))
		tasks := []Task{parent, child}

		_, _, err := ApplyUserTransition(tasks, &tasks[1], "start", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[1], "start", writeAt) error = %v`, err)
		}

		// Primary task: Auto = false
		assertTransition(t, tasks[1], 0, userTransition(StatusOpen, StatusInProgress))

		// Cascaded parent: Auto = true
		assertTransition(t, tasks[0], 0, autoTransition(StatusOpen, StatusInProgress))
	})

	t.Run("it blocks reopen under cancelled direct parent", func(t *testing.T) {
		parent := newTask("tick-parent1", cancelled())
		child := newTask("tick-child1", cancelled(), childOf("tick-parent1"))
		tasks := []Task{parent, child}

		_, _, err := ApplyUserTransition(tasks, &tasks[1], "reopen", writeAt)
		if err == nil {
			t.Fatal(`ApplyUserTransition(tasks, &tasks[1], "reopen", writeAt) error = nil, want an error for reopen under cancelled parent`)
		}

		assertCancelledTask(t, err, "cannot reopen task under cancelled ancestor", "tick-parent1")

		// Task should not be mutated
		if tasks[1].Status != StatusCancelled {
			t.Errorf("status after a refused ApplyUserTransition = %q, want cancelled", tasks[1].Status)
		}
		if len(tasks[1].Transitions) != 0 {
			t.Errorf("transitions after a refused ApplyUserTransition = %+v, want none", tasks[1].Transitions)
		}
	})

	t.Run("it allows reopen with no parent", func(t *testing.T) {
		child := newTask("tick-child1", cancelled())
		tasks := []Task{child}

		_, _, err := ApplyUserTransition(tasks, &tasks[0], "reopen", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[0], "reopen", writeAt) error = %v`, err)
		}

		if tasks[0].Status != StatusOpen {
			t.Errorf("tasks[0].Status = %q, want open", tasks[0].Status)
		}
	})

	t.Run("it allows reopen under open parent", func(t *testing.T) {
		parent := newTask("tick-parent1")
		child := newTask("tick-child1", done(), childOf("tick-parent1"))
		tasks := []Task{parent, child}

		_, _, err := ApplyUserTransition(tasks, &tasks[1], "reopen", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[1], "reopen", writeAt) error = %v`, err)
		}

		if tasks[1].Status != StatusOpen {
			t.Errorf("tasks[1].Status = %q, want open", tasks[1].Status)
		}
	})

	t.Run("it allows reopen under done parent", func(t *testing.T) {
		parent := newTask("tick-parent1", done())
		child := newTask("tick-child1", done(), childOf("tick-parent1"))
		tasks := []Task{parent, child}

		_, _, err := ApplyUserTransition(tasks, &tasks[1], "reopen", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[1], "reopen", writeAt) error = %v`, err)
		}

		if tasks[1].Status != StatusOpen {
			t.Errorf("tasks[1].Status = %q, want open", tasks[1].Status)
		}
	})

	t.Run("it allows reopen under in_progress parent", func(t *testing.T) {
		parent := newTask("tick-parent1", inProgress())
		child := newTask("tick-child1", done(), childOf("tick-parent1"))
		tasks := []Task{parent, child}

		_, _, err := ApplyUserTransition(tasks, &tasks[1], "reopen", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[1], "reopen", writeAt) error = %v`, err)
		}

		if tasks[1].Status != StatusOpen {
			t.Errorf("tasks[1].Status = %q, want open", tasks[1].Status)
		}
	})

	t.Run("it proceeds with reopen when parent ID references non-existent task", func(t *testing.T) {
		child := newTask("tick-child1", cancelled(), childOf("tick-missing"))
		tasks := []Task{child}

		_, _, err := ApplyUserTransition(tasks, &tasks[0], "reopen", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[0], "reopen", writeAt) error = %v`, err)
		}

		if tasks[0].Status != StatusOpen {
			t.Errorf("tasks[0].Status = %q, want open", tasks[0].Status)
		}
	})

	t.Run("it skips Rule 9 check for non-reopen actions", func(t *testing.T) {
		parent := newTask("tick-parent1", cancelled())
		child := newTask("tick-child1", childOf("tick-parent1"))
		tasks := []Task{parent, child}

		_, _, err := ApplyUserTransition(tasks, &tasks[1], "start", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[1], "start", writeAt) error = %v`, err)
		}

		if tasks[1].Status != StatusInProgress {
			t.Errorf("tasks[1].Status = %q, want in_progress", tasks[1].Status)
		}
	})

	t.Run("it records auto=false on primary target for user transition", func(t *testing.T) {
		parent := newTask("tick-parent1")
		child := newTask("tick-child1", childOf("tick-parent1"))
		tasks := []Task{parent, child}

		_, _, err := ApplyUserTransition(tasks, &tasks[1], "start", writeAt)
		if err != nil {
			t.Fatalf(`ApplyUserTransition(tasks, &tasks[1], "start", writeAt) error = %v`, err)
		}

		assertTransition(t, tasks[1], 0, userTransition(StatusOpen, StatusInProgress))

		// Cascade transitions should still be Auto = true
		assertTransition(t, tasks[0], 0, autoTransition(StatusOpen, StatusInProgress))
	})

	t.Run("it records auto=true on primary target for system transition", func(t *testing.T) {
		// Simulate Rule 6: done parent being reopened by system when child is added.
		parent := newTask("tick-parent1", done())
		child := newTask("tick-child1", childOf("tick-parent1"))
		tasks := []Task{parent, child}

		_, _, err := ApplySystemTransition(tasks, &tasks[0], "reopen", writeAt)
		if err != nil {
			t.Fatalf(`ApplySystemTransition(tasks, &tasks[0], "reopen", writeAt) error = %v`, err)
		}

		assertTransition(t, tasks[0], 0, autoTransition(StatusDone, StatusOpen))
	})
}

func TestReopenIsRefusedUnderACancelledAncestorAtAnyDepth(t *testing.T) {
	tests := []struct {
		name  string
		tasks []Task
		want  ID
	}{
		{
			"it refuses a reopen whose cascade would reopen the parent under a cancelled grandparent",
			[]Task{
				newTask("tick-gpa001", cancelled()),
				newTask("tick-par001", done(), childOf("tick-gpa001")),
				newTask("tick-kid001", done(), childOf("tick-par001")),
			},
			"tick-gpa001",
		},
		{
			"it refuses one whose cascade would climb to a cancelled task further up",
			[]Task{
				newTask("tick-top001", cancelled()),
				newTask("tick-gpa001", done(), childOf("tick-top001")),
				newTask("tick-par001", done(), childOf("tick-gpa001")),
				newTask("tick-kid001", done(), childOf("tick-par001")),
			},
			"tick-top001",
		},
		{
			"it names the nearest of two cancelled ancestors",
			[]Task{
				newTask("tick-top001", cancelled()),
				newTask("tick-gpa001", cancelled(), childOf("tick-top001")),
				newTask("tick-par001", done(), childOf("tick-gpa001")),
				newTask("tick-kid001", done(), childOf("tick-par001")),
			},
			"tick-gpa001",
		},
		{
			"it refuses one under an open parent under a cancelled grandparent",
			[]Task{
				newTask("tick-gpa001", cancelled()),
				newTask("tick-par001", childOf("tick-gpa001")),
				newTask("tick-kid001", done(), childOf("tick-par001")),
			},
			"tick-gpa001",
		},
		{
			"it finds a cancelled ancestor inside a stored parent cycle",
			[]Task{
				newTask("tick-cy1001", done(), childOf("tick-cy2001")),
				newTask("tick-cy2001", cancelled(), childOf("tick-cy1001")),
				newTask("tick-kid001", done(), childOf("tick-cy1001")),
			},
			"tick-cy2001",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			given := deepCopyTasks(tt.tasks)
			i, _ := Find(given, "tick-kid001")

			_, _, err := ApplyUserTransition(given, &given[i], ActionReopen, writeAt)

			assertCancelledTask(t, err, "cannot reopen task under cancelled ancestor", tt.want)
			if !reflect.DeepEqual(given, tt.tasks) {
				t.Errorf("ApplyUserTransition(reopen tick-kid001) left tasks %+v after refusing, want %+v", given, tt.tasks)
			}
		})
	}
}

func TestReopenWhoseCascadeStopsBelowEveryCancelledTaskIsAllowed(t *testing.T) {
	for _, stop := range []Status{StatusOpen, StatusInProgress} {
		t.Run("it reopens up to an ancestor "+string(stop), func(t *testing.T) {
			tasks := []Task{
				newTask("tick-top001"),
				newTask("tick-gpa001", inStatus(stop), childOf("tick-top001")),
				newTask("tick-par001", done(), childOf("tick-gpa001")),
				newTask("tick-kid001", done(), childOf("tick-par001")),
			}

			_, cascades, err := ApplyUserTransition(tasks, &tasks[3], ActionReopen, writeAt)
			if err != nil {
				t.Fatalf("ApplyUserTransition(reopen tick-kid001) error = %v", err)
			}

			if got, want := changedIDs(cascades), []ID{"tick-par001"}; !slices.Equal(got, want) {
				t.Errorf("ApplyUserTransition(reopen tick-kid001) cascaded to %v, want %v", got, want)
			}
		})
	}
}

// kinCase is a kin of tick-kid001 that is none of its ancestors, by name, and
// the tasks that make it one, the kin cancelled.
type kinCase struct {
	name string
	kin  []Task
}

// cancelledKin is each kin a cancelled task can be to tick-kid001 without
// being its ancestor, under doneChainBeside's tasks.
func cancelledKin() []kinCase {
	return []kinCase{
		{"a sibling", []Task{newTask("tick-sib001", cancelled(), childOf("tick-par001"))}},
		{"an uncle", []Task{newTask("tick-unc001", cancelled(), childOf("tick-gpa001"))}},
		{"a cousin", []Task{
			newTask("tick-unc001", done(), childOf("tick-gpa001")),
			newTask("tick-cou001", cancelled(), childOf("tick-unc001")),
		}},
		{"a task in another tree", []Task{newTask("tick-oth001", cancelled())}},
	}
}

// doneChainBeside is tick-kid001 under tick-par001 under tick-gpa001, all
// done, with kin beside them.
func doneChainBeside(kin []Task) []Task {
	return append([]Task{
		newTask("tick-gpa001", done()),
		newTask("tick-par001", done(), childOf("tick-gpa001")),
		newTask("tick-kid001", done(), childOf("tick-par001")),
	}, kin...)
}

// assertChainReopened checks that tick-kid001, tick-par001 and tick-gpa001
// are open in tasks, which call returned.
func assertChainReopened(t *testing.T, call string, tasks []Task) {
	t.Helper()
	for _, id := range []ID{"tick-kid001", "tick-par001", "tick-gpa001"} {
		if got := findTask(t, tasks, id).Status; got != StatusOpen {
			t.Errorf("%s left %s %q, want open", call, id, got)
		}
	}
}

func TestACancelledTaskOffTheChainBlocksNoReopen(t *testing.T) {
	for _, tt := range cancelledKin() {
		t.Run("it reopens the chain with "+tt.name+" cancelled", func(t *testing.T) {
			tasks := doneChainBeside(tt.kin)
			i, _ := Find(tasks, "tick-kid001")

			_, _, err := ApplyUserTransition(tasks, &tasks[i], ActionReopen, writeAt)
			if err != nil {
				t.Fatalf("ApplyUserTransition(reopen tick-kid001) error = %v", err)
			}

			assertChainReopened(t, "ApplyUserTransition(reopen tick-kid001)", tasks)
		})
	}
}
