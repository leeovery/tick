package task

import (
	"reflect"
	"testing"
)

func TestTransitionMovesTheTaskAndTheTasksItCascadesTo(t *testing.T) {
	tests := []struct {
		name string
		in   TransitionInput
	}{
		{"it starts the task and its open parent", TransitionInput{ID: "tick-kid001", Action: ActionStart}},
		{"it resolves the task as typed", TransitionInput{ID: "kid0", Action: ActionStart}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.in.Now = writeAt
			par := seeded("tick-par001", StatusOpen)
			kid := seeded("tick-kid001", StatusOpen, childOf("tick-par001"))
			oth := seeded("tick-oth001", StatusOpen)
			tasks := []Task{par, kid, oth}

			got, moved, err := Transition(deepCopyTasks(tasks), tt.in)
			if err != nil {
				t.Fatalf("Transition(%+v) error = %v", tt.in, err)
			}

			want := Cascade{
				Change:   Change{ID: "tick-kid001", Title: "Task tick-kid001", Parent: "tick-par001", From: StatusOpen, To: StatusInProgress},
				Cascaded: []Change{{ID: "tick-par001", Title: "Task tick-par001", From: StatusOpen, To: StatusInProgress}},
			}
			if !reflect.DeepEqual(moved, want) {
				t.Errorf("Transition(%+v) = %+v, want %+v", tt.in, moved, want)
			}
			wantTasks := []Task{startedBySystem(par), startedByUser(kid), oth}
			if !reflect.DeepEqual(got, wantTasks) {
				t.Errorf("Transition(%+v) tasks = %+v, want %+v", tt.in, got, wantTasks)
			}
		})
	}
}

func TestTransitionRefuses(t *testing.T) {
	tasks := []Task{
		seeded("tick-can001", StatusCancelled),
		seeded("tick-kid001", StatusDone, childOf("tick-can001")),
		seeded("tick-dup001", StatusOpen),
		seeded("tick-dup002", StatusOpen),
	}
	tests := []struct {
		name string
		in   TransitionInput
		want string
	}{
		{"it refuses a task that names none", TransitionInput{ID: "tick-fff999", Action: ActionStart}, `task "tick-fff999" not found`},
		{"it refuses an ambiguous task", TransitionInput{ID: "tick-dup", Action: ActionStart}, `ambiguous ID "tick-dup" matches: tick-dup001, tick-dup002`},
		{"it refuses a status the action doesn't move from", TransitionInput{ID: "tick-kid001", Action: ActionDone}, "cannot complete task tick-kid001 — status is 'done'"},
		{"it refuses a reopen under a cancelled parent", TransitionInput{ID: "tick-kid001", Action: ActionReopen}, "cannot reopen task under cancelled parent"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.in.Now = writeAt
			given := deepCopyTasks(tasks)

			_, _, err := Transition(given, tt.in)

			if err == nil || err.Error() != tt.want {
				t.Errorf("Transition(%+v) error = %v, want %q", tt.in, err, tt.want)
			}
			if !reflect.DeepEqual(given, tasks) {
				t.Errorf("Transition(%+v) left tasks %+v after refusing, want %+v", tt.in, given, tasks)
			}
		})
	}
}

// startedByUser is t as a start the user asked for at writeAt leaves it.
func startedByUser(t Task) Task {
	return started(t, TransitionRecord{From: t.Status, To: StatusInProgress, At: writeAt})
}

// startedBySystem is t as a start the system made at writeAt leaves it.
func startedBySystem(t Task) Task {
	return started(t, TransitionRecord{From: t.Status, To: StatusInProgress, At: writeAt, Auto: true})
}

// started is t as the start start records leaves it.
func started(t Task, start TransitionRecord) Task {
	t.Transitions = append(t.Transitions, start)
	t.Status = start.To
	t.Updated = start.At
	return t
}
