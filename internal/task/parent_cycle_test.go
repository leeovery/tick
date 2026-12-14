package task

import "testing"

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
				seeded("tick-cy1001", tt.status, childOf("tick-cy3001")),
				seeded("tick-cy2001", tt.status, childOf("tick-cy1001")),
				seeded("tick-cy3001", tt.status, childOf("tick-cy2001")),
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
