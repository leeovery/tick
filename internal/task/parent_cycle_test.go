package task

import (
	"slices"
	"testing"
)

func TestTransitionsEndAtAStoredParentCycle(t *testing.T) {
	tests := []struct {
		name   string
		status Status
		action Action
	}{
		{"it ends a start's walk up the ancestors", StatusOpen, ActionStart},
		{"it ends a reopen's walk up the ancestors", StatusDone, ActionReopen},
		{"it ends a completion's walk down the descendants", StatusOpen, ActionDone},
		{"it ends a cancel's walk down the descendants", StatusOpen, ActionCancel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tasks := []Task{
				newTask("tick-cy1001", inStatus(tt.status), childOf("tick-cy3001")),
				newTask("tick-cy2001", inStatus(tt.status), childOf("tick-cy1001")),
				newTask("tick-cy3001", inStatus(tt.status), childOf("tick-cy2001")),
			}

			_, cascades, err := ApplyUserTransition(tasks, &tasks[0], tt.action, writeAt)

			if err != nil {
				t.Fatalf("ApplyUserTransition(%s) error = %v", tt.action, err)
			}
			if len(cascades) != 2 {
				t.Errorf("ApplyUserTransition(%s) cascaded %d tasks, want the other 2 in the cycle once each", tt.action, len(cascades))
			}
		})
	}
}

// changedIDs is the ID of each task changes moves, in order.
func changedIDs(changes []CascadeChange) []ID {
	ids := make([]ID, len(changes))
	for i, c := range changes {
		ids[i] = c.Task.ID
	}
	return ids
}

func TestCascadesWalkDownAStoredParentCycleOnce(t *testing.T) {
	for _, action := range []Action{ActionDone, ActionCancel} {
		t.Run(string(action), func(t *testing.T) {
			tasks := []Task{
				newTask("tick-cy1001", childOf("tick-cy3001")),
				newTask("tick-cy2001", childOf("tick-cy1001")),
				newTask("tick-cy3001", childOf("tick-cy2001")),
			}

			got := changedIDs(Cascades(tasks, &tasks[0], action))

			if want := []ID{"tick-cy2001", "tick-cy3001"}; !slices.Equal(got, want) {
				t.Errorf("Cascades(open cycle member, %s) moves %v, want %v", action, got, want)
			}
		})
	}
}

// cycleWithAChild is a parent cycle of tick-cy1001 and tick-cy2001, each
// status, with tick-kid001 hanging into it under tick-cy1001.
func cycleWithAChild(status Status) []Task {
	return []Task{
		newTask("tick-cy1001", inStatus(status), childOf("tick-cy2001")),
		newTask("tick-cy2001", inStatus(status), childOf("tick-cy1001")),
		newTask("tick-kid001", inStatus(status), childOf("tick-cy1001")),
	}
}

func TestCascadesWalkUpIntoAStoredParentCycleOnce(t *testing.T) {
	tests := []struct {
		name   string
		status Status
		action Action
	}{
		{"it starts each ancestor in the cycle once", StatusOpen, ActionStart},
		{"it reopens each ancestor in the cycle once", StatusDone, ActionReopen},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tasks := cycleWithAChild(tt.status)

			got := changedIDs(Cascades(tasks, &tasks[2], tt.action))

			if want := []ID{"tick-cy1001", "tick-cy2001"}; !slices.Equal(got, want) {
				t.Errorf("Cascades(child of a cycle, %s) moves %v, want %v", tt.action, got, want)
			}
		})
	}
}

func TestIsAncestorEndsInAStoredParentCycle(t *testing.T) {
	tasks := cycleWithAChild(StatusOpen)
	tests := []struct {
		name     string
		ancestor ID
		want     bool
	}{
		{"it finds an ancestor in the cycle", "tick-cy2001", true},
		{"it finds no task outside the chain", "tick-zzz999", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isAncestor(tasks, tt.ancestor, "tick-kid001"); got != tt.want {
				t.Errorf("isAncestor(%s, tick-kid001) = %v, want %v", tt.ancestor, got, tt.want)
			}
		})
	}
}
