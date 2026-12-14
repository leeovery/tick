package task

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

func TestPlanRemoval(t *testing.T) {
	tasks := []Task{
		seeded("tick-par001", StatusOpen),
		seeded("tick-kid002", StatusOpen, childOf("tick-par001")),
		seeded("tick-gkd001", StatusOpen, childOf("tick-kid001")),
		seeded("tick-kid001", StatusOpen, childOf("tick-par001")),
		seeded("tick-dep001", StatusOpen, blockedBy("tick-kid001", "tick-oth001")),
		seeded("tick-oth001", StatusOpen),
		seeded("tick-dep002", StatusOpen, blockedBy("tick-oth002")),
		seeded("tick-oth002", StatusOpen),
	}
	tests := []struct {
		name        string
		ids         []PartialID
		targets     []ID
		descendants []ID
		depsUpdated []ID
	}{
		{"it plans a task alone", []PartialID{"tick-oth001"}, []ID{"tick-oth001"}, nil, []ID{"tick-dep001"}},
		{"it lists the descendants in the order stored", []PartialID{"tick-par001"}, []ID{"tick-par001"}, []ID{"tick-kid002", "tick-gkd001", "tick-kid001"}, []ID{"tick-dep001"}},
		{"it lists the targets in the order named", []PartialID{"tick-oth002", "tick-oth001"}, []ID{"tick-oth002", "tick-oth001"}, nil, []ID{"tick-dep001", "tick-dep002"}},
		{"it names a target once however often it is given", []PartialID{"oth001", "tick-oth001"}, []ID{"tick-oth001"}, nil, []ID{"tick-dep001"}},
		{"it leaves a named descendant a target", []PartialID{"tick-par001", "tick-kid001"}, []ID{"tick-par001", "tick-kid001"}, []ID{"tick-kid002", "tick-gkd001"}, []ID{"tick-dep001"}},
		{"it removes nothing up the tree", []PartialID{"tick-kid001"}, []ID{"tick-kid001"}, []ID{"tick-gkd001"}, []ID{"tick-dep001"}},
		{"it leaves a dependent that is removed out of those updated", []PartialID{"tick-oth001", "tick-dep001"}, []ID{"tick-oth001", "tick-dep001"}, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			given := deepCopyTasks(tasks)

			plan, err := PlanRemoval(given, tt.ids)
			if err != nil {
				t.Fatalf("PlanRemoval(%v) error = %v", tt.ids, err)
			}

			if got := idsOf(plan.Targets); !slices.Equal(got, tt.targets) {
				t.Errorf("PlanRemoval(%v) targets = %v, want %v", tt.ids, got, tt.targets)
			}
			if got := idsOf(plan.Descendants); !slices.Equal(got, tt.descendants) {
				t.Errorf("PlanRemoval(%v) descendants = %v, want %v", tt.ids, got, tt.descendants)
			}
			if got := idsOf(plan.DepsUpdated); !slices.Equal(got, tt.depsUpdated) {
				t.Errorf("PlanRemoval(%v) deps updated = %v, want %v", tt.ids, got, tt.depsUpdated)
			}
			if !reflect.DeepEqual(given, tasks) {
				t.Errorf("PlanRemoval(%v) changed tasks to %+v, want %+v", tt.ids, given, tasks)
			}
		})
	}
}

func TestPlanRemovalGivesTheTasksAsTheyStand(t *testing.T) {
	tasks := []Task{
		seeded("tick-par001", StatusOpen),
		seeded("tick-kid001", StatusDone, childOf("tick-par001")),
		seeded("tick-dep001", StatusOpen, blockedBy("tick-par001")),
	}

	plan, err := PlanRemoval(tasks, []PartialID{"tick-par001"})
	if err != nil {
		t.Fatalf("PlanRemoval error = %v", err)
	}

	want := Removal{Targets: tasks[:1], Descendants: tasks[1:2], DepsUpdated: tasks[2:]}
	if !reflect.DeepEqual(plan, want) {
		t.Errorf("PlanRemoval = %+v, want %+v", plan, want)
	}
}

func TestPlanRemovalEndsItsDescendantWalkAtAStoredParentCycle(t *testing.T) {
	tasks := []Task{
		seeded("tick-cy1001", StatusOpen, childOf("tick-cy2001")),
		seeded("tick-cy2001", StatusOpen, childOf("tick-cy1001")),
		seeded("tick-kid001", StatusOpen, childOf("tick-cy2001")),
	}

	plan, err := PlanRemoval(tasks, []PartialID{"tick-cy1001"})
	if err != nil {
		t.Fatalf("PlanRemoval error = %v", err)
	}

	if got, want := idsOf(plan.Descendants), []ID{"tick-cy2001", "tick-kid001"}; !slices.Equal(got, want) {
		t.Errorf("PlanRemoval descendants = %v, want %v", got, want)
	}
}

func TestPlanRemovalRefuses(t *testing.T) {
	tasks := []Task{
		seeded("tick-aaa111", StatusOpen),
		seeded("tick-dup001", StatusOpen),
		seeded("tick-dup002", StatusOpen),
	}
	tests := []struct {
		name string
		ids  []PartialID
		want string
	}{
		{"it refuses a task that names none", []PartialID{"tick-aaa111", "tick-fff999"}, `task "tick-fff999" not found`},
		{"it refuses an ambiguous task", []PartialID{"tick-dup"}, `ambiguous ID "tick-dup" matches: tick-dup001, tick-dup002`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := PlanRemoval(tasks, tt.ids)

			if err == nil || err.Error() != tt.want {
				t.Errorf("PlanRemoval(%v) error = %v, want %q", tt.ids, err, tt.want)
			}
		})
	}
}

func TestRemove(t *testing.T) {
	par := seeded("tick-par001", StatusOpen)
	kid := seeded("tick-kid001", StatusOpen, childOf("tick-par001"))
	oth := seeded("tick-oth001", StatusOpen)
	dep := seeded("tick-dep001", StatusOpen, blockedBy("tick-oth001", "tick-kid001", "tick-par001"))
	tasks := []Task{par, kid, oth, dep}

	got, removal, err := Remove(deepCopyTasks(tasks), RemoveInput{IDs: []PartialID{"tick-par001"}, Now: writeAt})
	if err != nil {
		t.Fatalf("Remove error = %v", err)
	}

	stripped := seeded("tick-dep001", StatusOpen, blockedBy("tick-oth001"))
	stripped.Updated = writeAt
	if want := []Task{oth, stripped}; !reflect.DeepEqual(got, want) {
		t.Errorf("Remove tasks = %+v, want %+v", got, want)
	}
	if want := (Removal{Targets: []Task{par}, Descendants: []Task{kid}, DepsUpdated: []Task{dep}}); !reflect.DeepEqual(removal, want) {
		t.Errorf("Remove removal = %+v, want %+v", removal, want)
	}
	if got, want := idsOf(removal.Removed()), []ID{"tick-par001", "tick-kid001"}; !slices.Equal(got, want) {
		t.Errorf("Remove removed = %v, want %v", got, want)
	}
}

func TestRemoveLeavesTheTasksItWasGivenAsTheyWere(t *testing.T) {
	tasks := []Task{
		seeded("tick-aaa111", StatusOpen),
		seeded("tick-bbb222", StatusOpen, blockedBy("tick-aaa111")),
	}
	given := deepCopyTasks(tasks)

	if _, _, err := Remove(given, RemoveInput{IDs: []PartialID{"tick-aaa111"}}); err != nil {
		t.Fatalf("Remove error = %v", err)
	}

	if !reflect.DeepEqual(given, tasks) {
		t.Errorf("Remove changed the tasks it was given to %+v, want %+v", given, tasks)
	}
}

func TestRemoveRemovesTheConfirmedScope(t *testing.T) {
	tasks := []Task{
		seeded("tick-par001", StatusOpen),
		seeded("tick-kid001", StatusOpen, childOf("tick-par001")),
		seeded("tick-dep001", StatusOpen, blockedBy("tick-par001")),
	}
	plan, err := PlanRemoval(tasks, []PartialID{"tick-par001"})
	if err != nil {
		t.Fatalf("PlanRemoval error = %v", err)
	}
	reordered := []Task{tasks[2], tasks[1], tasks[0]}

	got, _, err := Remove(reordered, RemoveInput{IDs: []PartialID{"par"}, Confirmed: new(plan.Scope())})
	if err != nil {
		t.Fatalf("Remove error = %v, want the confirmed scope removed whatever the order stored", err)
	}

	if len(got) != 1 || got[0].ID != "tick-dep001" || len(got[0].BlockedBy) != 0 {
		t.Errorf("Remove tasks = %+v, want tick-dep001 alone, blocked by none", got)
	}
}

func TestRemoveRefusesAScopeChangedAfterConfirmation(t *testing.T) {
	par := seeded("tick-par001", StatusOpen)
	kid := seeded("tick-kid001", StatusOpen, childOf("tick-par001"))
	dep := seeded("tick-dep001", StatusOpen, blockedBy("tick-par001"))
	confirmedOver := []Task{par, kid, dep}
	tests := []struct {
		name string
		now  []Task
	}{
		{"it refuses a child added", []Task{par, kid, dep, seeded("tick-kid002", StatusOpen, childOf("tick-par001"))}},
		{"it refuses a descendant gone", []Task{par, dep}},
		{"it refuses a dependent added", []Task{par, kid, dep, seeded("tick-dep002", StatusOpen, blockedBy("tick-kid001"))}},
		{"it refuses a dependency gone", []Task{par, kid, seeded("tick-dep001", StatusOpen)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := PlanRemoval(confirmedOver, []PartialID{"tick-par001"})
			if err != nil {
				t.Fatalf("PlanRemoval error = %v", err)
			}
			given := deepCopyTasks(tt.now)

			_, _, err = Remove(given, RemoveInput{IDs: []PartialID{"tick-par001"}, Confirmed: new(plan.Scope())})

			if !errors.Is(err, ErrRemovalChanged) {
				t.Errorf("Remove error = %v, want %v", err, ErrRemovalChanged)
			}
			if !reflect.DeepEqual(given, tt.now) {
				t.Errorf("Remove left tasks %+v after refusing, want %+v", given, tt.now)
			}
		})
	}
}

func TestRemoveWorksFromTheConfirmedTargets(t *testing.T) {
	confirmedOver := []Task{seeded("tick-hhh111", StatusOpen)}
	plan, err := PlanRemoval(confirmedOver, []PartialID{"hhh"})
	if err != nil {
		t.Fatalf("PlanRemoval error = %v", err)
	}
	newcomer := seeded("tick-hhh222", StatusOpen)
	given := []Task{confirmedOver[0], newcomer}

	got, removal, err := Remove(given, RemoveInput{IDs: []PartialID{"hhh"}, Confirmed: new(plan.Scope()), Now: writeAt})
	if err != nil {
		t.Fatalf("Remove error = %v, want the confirmed tick-hhh111 removed though hhh now names two tasks", err)
	}

	if want := []Task{newcomer}; !reflect.DeepEqual(got, want) {
		t.Errorf("Remove tasks = %+v, want %+v", got, want)
	}
	if got, want := idsOf(removal.Removed()), []ID{"tick-hhh111"}; !slices.Equal(got, want) {
		t.Errorf("Remove removed = %v, want %v", got, want)
	}
}

func TestRemoveRefusesAConfirmedTargetGone(t *testing.T) {
	confirmedOver := []Task{seeded("tick-hhh111", StatusOpen), seeded("tick-aaa111", StatusOpen)}
	tests := []struct {
		name string
		now  []Task
	}{
		{"it refuses a target gone", []Task{seeded("tick-aaa111", StatusOpen)}},
		{"it refuses a target its typed ID now names another task in place of", []Task{seeded("tick-aaa111", StatusOpen), seeded("tick-hhh222", StatusOpen)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := PlanRemoval(confirmedOver, []PartialID{"hhh"})
			if err != nil {
				t.Fatalf("PlanRemoval error = %v", err)
			}
			given := deepCopyTasks(tt.now)

			_, _, err = Remove(given, RemoveInput{IDs: []PartialID{"hhh"}, Confirmed: new(plan.Scope()), Now: writeAt})

			if !errors.Is(err, ErrRemovalChanged) {
				t.Errorf("Remove error = %v, want %v", err, ErrRemovalChanged)
			}
			if !reflect.DeepEqual(given, tt.now) {
				t.Errorf("Remove left tasks %+v after refusing, want %+v", given, tt.now)
			}
		})
	}
}

func TestRemoveWithNoConfirmedScopeRemovesWhatItFinds(t *testing.T) {
	tasks := []Task{
		seeded("tick-par001", StatusOpen),
		seeded("tick-kid001", StatusOpen, childOf("tick-par001")),
		seeded("tick-kid002", StatusOpen, childOf("tick-par001")),
	}

	got, removal, err := Remove(tasks, RemoveInput{IDs: []PartialID{"tick-par001"}})
	if err != nil {
		t.Fatalf("Remove error = %v", err)
	}

	if len(got) != 0 {
		t.Errorf("Remove tasks = %+v, want none", got)
	}
	if got, want := idsOf(removal.Removed()), []ID{"tick-par001", "tick-kid001", "tick-kid002"}; !slices.Equal(got, want) {
		t.Errorf("Remove removed = %v, want %v", got, want)
	}
}

func TestRemoveRefusesATaskThatNamesNone(t *testing.T) {
	tasks := []Task{seeded("tick-aaa111", StatusOpen)}
	given := deepCopyTasks(tasks)

	_, _, err := Remove(given, RemoveInput{IDs: []PartialID{"tick-aaa111", "tick-fff999"}})

	if want := `task "tick-fff999" not found`; err == nil || err.Error() != want {
		t.Errorf("Remove error = %v, want %q", err, want)
	}
	if !reflect.DeepEqual(given, tasks) {
		t.Errorf("Remove left tasks %+v after refusing, want %+v", given, tasks)
	}
}
