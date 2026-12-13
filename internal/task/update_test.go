package task

import (
	"reflect"
	"slices"
	"testing"
)

// mustUpdate runs Update, failing the test on an error.
func mustUpdate(t *testing.T, tasks []Task, in UpdateInput) ([]Task, Outcome) {
	t.Helper()
	got, out, err := Update(tasks, in)
	if err != nil {
		t.Fatalf("Update(%+v) error = %v", in, err)
	}
	return got, out
}

func TestUpdateSetsTheFieldsItGives(t *testing.T) {
	full := func(t *Task) {
		t.Description, t.Type = "Old description", TypeBug
		t.Tags, t.Refs = []string{"old"}, []string{"old-ref"}
	}
	tests := []struct {
		name string
		in   UpdateInput
		want func(*Task)
	}{
		{"it sets the title", UpdateInput{Title: new("New title")}, func(t *Task) { t.Title = "New title" }},
		{"it sets the description", UpdateInput{Description: new("New")}, func(t *Task) { t.Description = "New" }},
		{"it clears the description", UpdateInput{Description: new("")}, func(t *Task) { t.Description = "" }},
		{"it sets the priority", UpdateInput{Priority: new(Priority(0))}, func(t *Task) { t.Priority = 0 }},
		{"it sets the type", UpdateInput{Type: new(TypeChore)}, func(t *Task) { t.Type = TypeChore }},
		{"it clears the type", UpdateInput{Type: new(Type(""))}, func(t *Task) { t.Type = "" }},
		{"it sets the tags", UpdateInput{Tags: &[]string{"a", "b"}}, func(t *Task) { t.Tags = []string{"a", "b"} }},
		{"it clears the tags", UpdateInput{Tags: new([]string(nil))}, func(t *Task) { t.Tags = nil }},
		{"it sets the refs", UpdateInput{Refs: &[]string{"gh-2"}}, func(t *Task) { t.Refs = []string{"gh-2"} }},
		{"it clears the refs", UpdateInput{Refs: new([]string(nil))}, func(t *Task) { t.Refs = nil }},
		{"it stamps the task with no field given", UpdateInput{}, func(*Task) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.in.ID, tt.in.Now = "tick-aaa111", writeAt

			got, out := mustUpdate(t, []Task{seeded("tick-aaa111", StatusOpen, full)}, tt.in)

			want := seeded("tick-aaa111", StatusOpen, full, tt.want)
			want.Updated = writeAt
			assertTask(t, got, want)
			if !reflect.DeepEqual(out.Task, want) {
				t.Errorf("Update(%+v) task = %+v, want %+v", tt.in, out.Task, want)
			}
			if out.Cascades != nil {
				t.Errorf("Update(%+v) cascades = %+v, want none", tt.in, out.Cascades)
			}
		})
	}
}

func TestUpdateLeavesItsInputUnshared(t *testing.T) {
	tags := []string{"a"}

	_, out := mustUpdate(t, []Task{seeded("tick-aaa111", StatusOpen)}, UpdateInput{ID: "tick-aaa111", Tags: &tags, Now: writeAt})
	tags[0] = "changed"

	if out.Task.Tags[0] != "a" {
		t.Errorf("Update task tags = %v after the input changed, want [a]", out.Task.Tags)
	}
}

func TestUpdateCompletesTheParentTheTaskLeaves(t *testing.T) {
	tests := []struct {
		name      string
		sibling   Status
		newParent ID
		want      Status
	}{
		{"it completes it as done when a child left is done", StatusDone, "tick-new001", StatusDone},
		{"it cancels it when every child left is cancelled", StatusCancelled, "tick-new001", StatusCancelled},
		{"it completes it when the parent is cleared", StatusDone, "", StatusDone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			old := seeded("tick-old001", StatusInProgress)
			tasks := []Task{
				old,
				seeded("tick-sib001", tt.sibling, childOf("tick-old001")),
				seeded("tick-aaa111", StatusOpen, childOf("tick-old001")),
				seeded("tick-new001", StatusOpen),
			}

			got, out := mustUpdate(t, tasks, UpdateInput{ID: "tick-aaa111", Parent: new(tt.newParent), Now: writeAt})

			wantCascades := []Cascade{{
				Change: Change{ID: "tick-old001", Title: "Task tick-old001", From: StatusInProgress, To: tt.want},
				Auto:   true,
			}}
			if !reflect.DeepEqual(out.Cascades, wantCascades) {
				t.Errorf("Update cascades = %+v, want %+v", out.Cascades, wantCascades)
			}
			assertTask(t, got, closedAt(old, tt.want))
			if p := findTask(t, got, "tick-aaa111").Parent; p != tt.newParent {
				t.Errorf("Update parent = %q, want %q", p, tt.newParent)
			}
		})
	}
}

func TestUpdateLeavesAParentWithALiveChildAsItIs(t *testing.T) {
	old := seeded("tick-old001", StatusInProgress)
	tasks := []Task{
		old,
		seeded("tick-sib001", StatusOpen, childOf("tick-old001")),
		seeded("tick-aaa111", StatusOpen, childOf("tick-old001")),
	}

	got, out := mustUpdate(t, tasks, UpdateInput{ID: "tick-aaa111", Parent: new(ID("")), Now: writeAt})

	if out.Cascades != nil {
		t.Errorf("Update cascades = %+v, want none", out.Cascades)
	}
	assertTask(t, got, old)
}

func TestUpdateReopensADoneNewParentBeforeCompletingTheOldOne(t *testing.T) {
	old := seeded("tick-old001", StatusInProgress)
	newParent := seeded("tick-new001", StatusDone)
	tasks := []Task{
		old,
		seeded("tick-sib001", StatusDone, childOf("tick-old001")),
		seeded("tick-aaa111", StatusOpen, childOf("tick-old001")),
		newParent,
	}

	got, out := mustUpdate(t, tasks, UpdateInput{ID: "tick-aaa111", Parent: new(ID("tick-new001")), Now: writeAt})

	wantCascades := []Cascade{
		{Change: Change{ID: "tick-new001", Title: "Task tick-new001", From: StatusDone, To: StatusOpen}, Auto: true},
		{Change: Change{ID: "tick-old001", Title: "Task tick-old001", From: StatusInProgress, To: StatusDone}, Auto: true},
	}
	if !reflect.DeepEqual(out.Cascades, wantCascades) {
		t.Errorf("Update cascades = %+v, want %+v", out.Cascades, wantCascades)
	}
	assertTask(t, got, reopenedAt(newParent))
}

func TestUpdateMakesTheTaskABlockerOfEachItBlocks(t *testing.T) {
	fresh := seeded("tick-bbb222", StatusOpen)
	already := seeded("tick-ccc333", StatusOpen, blockedBy("tick-aaa111"))
	tasks := []Task{seeded("tick-aaa111", StatusOpen), fresh, already}

	got, _ := mustUpdate(t, tasks, UpdateInput{ID: "tick-aaa111", Blocks: []ID{"tick-bbb222", "tick-ccc333"}, Now: writeAt})

	fresh.BlockedBy = []ID{"tick-aaa111"}
	fresh.Updated = writeAt
	assertTask(t, got, fresh)
	assertTask(t, got, already)
}

func TestUpdateRefuses(t *testing.T) {
	tasks := []Task{
		seeded("tick-aaa111", StatusOpen, blockedBy("tick-bbb222")),
		seeded("tick-bbb222", StatusOpen),
		seeded("tick-kid001", StatusOpen, childOf("tick-aaa111")),
		seeded("tick-can001", StatusCancelled),
	}
	tests := []struct {
		name string
		in   UpdateInput
		want string
	}{
		{"it refuses a task that names none", UpdateInput{ID: "tick-fff999"}, `task "tick-fff999" not found`},
		{"it refuses the task as its own parent", UpdateInput{ID: "tick-aaa111", Parent: new(ID("tick-aaa111"))}, "task tick-aaa111 cannot be its own parent"},
		{"it refuses a parent that names no task", UpdateInput{ID: "tick-aaa111", Parent: new(ID("tick-fff999"))}, `task "tick-fff999" not found`},
		{"it refuses a cancelled parent", UpdateInput{ID: "tick-aaa111", Parent: new(ID("tick-can001"))}, "cannot add child to cancelled task"},
		{"it refuses a task to block that names no task", UpdateInput{ID: "tick-aaa111", Blocks: []ID{"tick-fff999"}}, `task "tick-fff999" not found`},
		{"it refuses blocking its own blocker", UpdateInput{ID: "tick-aaa111", Blocks: []ID{"tick-bbb222"}}, "cannot add dependency - creates cycle: tick-bbb222 → tick-aaa111 → tick-bbb222"},
		{"it refuses blocking its own child", UpdateInput{ID: "tick-aaa111", Blocks: []ID{"tick-kid001"}}, "cannot add dependency - tick-kid001 cannot be blocked by its parent tick-aaa111 (would create unworkable task due to leaf-only ready rule)"},
		{"it refuses a cancelled task as a blocker", UpdateInput{ID: "tick-can001", Blocks: []ID{"tick-bbb222"}}, "cannot add dependency on cancelled task"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.in.Now = writeAt

			_, _, err := Update(slices.Clone(tasks), tt.in)

			if err == nil || err.Error() != tt.want {
				t.Errorf("Update(%+v) error = %v, want %q", tt.in, err, tt.want)
			}
		})
	}
}
