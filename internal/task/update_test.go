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

			got, out := mustUpdate(t, []Task{newTask("tick-aaa111", full)}, tt.in)

			want := newTask("tick-aaa111", full, tt.want)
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

	_, out := mustUpdate(t, []Task{newTask("tick-aaa111")}, UpdateInput{ID: "tick-aaa111", Tags: &tags, Now: writeAt})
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
			old := newTask("tick-old001", inProgress())
			tasks := []Task{
				old,
				newTask("tick-sib001", inStatus(tt.sibling), childOf("tick-old001")),
				newTask("tick-aaa111", childOf("tick-old001")),
				newTask("tick-new001"),
			}

			got, out := mustUpdate(t, tasks, UpdateInput{ID: "tick-aaa111", Parent: new(PartialID(tt.newParent)), Now: writeAt})

			wantCascades := []Cascade{{
				Change: Change{ID: "tick-old001", Title: "Task tick-old001", From: StatusInProgress, To: tt.want},
				Auto:   true,
			}}
			if !reflect.DeepEqual(out.Cascades, wantCascades) {
				t.Errorf("Update cascades = %+v, want %+v", out.Cascades, wantCascades)
			}
			assertTask(t, got, autoClosed(old, tt.want))
			if p := findTask(t, got, "tick-aaa111").Parent; p != tt.newParent {
				t.Errorf("Update parent = %q, want %q", p, tt.newParent)
			}
		})
	}
}

func TestUpdateLeavesAParentWithALiveChildAsItIs(t *testing.T) {
	old := newTask("tick-old001", inProgress())
	tasks := []Task{
		old,
		newTask("tick-sib001", childOf("tick-old001")),
		newTask("tick-aaa111", childOf("tick-old001")),
	}

	got, out := mustUpdate(t, tasks, UpdateInput{ID: "tick-aaa111", Parent: new(PartialID("")), Now: writeAt})

	if out.Cascades != nil {
		t.Errorf("Update cascades = %+v, want none", out.Cascades)
	}
	assertTask(t, got, old)
}

func TestUpdateCompletesNoParentTheTaskStaysUnder(t *testing.T) {
	tests := []struct {
		name   string
		parent Status
		in     UpdateInput
		want   []Cascade
	}{
		{
			"it leaves a reopened parent of closed children open when the parent isn't given",
			StatusOpen,
			UpdateInput{ID: "tick-aaa111", Title: new("New")},
			nil,
		},
		{
			"it reopens a done parent given again and leaves it open",
			StatusDone,
			UpdateInput{ID: "tick-aaa111", Parent: new(PartialID("tick-par001"))},
			[]Cascade{{Change: Change{ID: "tick-par001", Title: "Task tick-par001", From: StatusDone, To: StatusOpen}, Auto: true}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.in.Now = writeAt
			tasks := []Task{
				newTask("tick-par001", inStatus(tt.parent)),
				newTask("tick-aaa111", done(), childOf("tick-par001")),
			}

			got, out := mustUpdate(t, tasks, tt.in)

			if !reflect.DeepEqual(out.Cascades, tt.want) {
				t.Errorf("Update(%+v) cascades = %+v, want %+v", tt.in, out.Cascades, tt.want)
			}
			if s := findTask(t, got, "tick-par001").Status; s != StatusOpen {
				t.Errorf("Update(%+v) parent status = %q, want %q", tt.in, s, StatusOpen)
			}
		})
	}
}

func TestUpdateReopensADoneNewParentBeforeCompletingTheOldOne(t *testing.T) {
	old := newTask("tick-old001", inProgress())
	newParent := newTask("tick-new001", done())
	tasks := []Task{
		old,
		newTask("tick-sib001", done(), childOf("tick-old001")),
		newTask("tick-aaa111", childOf("tick-old001")),
		newParent,
	}

	got, out := mustUpdate(t, tasks, UpdateInput{ID: "tick-aaa111", Parent: new(PartialID("tick-new001")), Now: writeAt})

	wantCascades := []Cascade{
		{Change: Change{ID: "tick-new001", Title: "Task tick-new001", From: StatusDone, To: StatusOpen}, Auto: true},
		{Change: Change{ID: "tick-old001", Title: "Task tick-old001", From: StatusInProgress, To: StatusDone}, Auto: true},
	}
	if !reflect.DeepEqual(out.Cascades, wantCascades) {
		t.Errorf("Update cascades = %+v, want %+v", out.Cascades, wantCascades)
	}
	assertTask(t, got, autoReopened(newParent))
}

func TestUpdateMakesTheTaskABlockerOfEachItBlocks(t *testing.T) {
	fresh := newTask("tick-bbb222")
	already := newTask("tick-ccc333", blockedBy("tick-aaa111"))
	tasks := []Task{newTask("tick-aaa111"), fresh, already}

	got, _ := mustUpdate(t, tasks, UpdateInput{ID: "tick-aaa111", Blocks: []PartialID{"tick-bbb222", "tick-ccc333"}, Now: writeAt})

	fresh.BlockedBy = []ID{"tick-aaa111"}
	fresh.Updated = writeAt
	assertTask(t, got, fresh)
	assertTask(t, got, already)
}

func TestUpdateRefuses(t *testing.T) {
	tasks := []Task{
		newTask("tick-aaa111", blockedBy("tick-bbb222")),
		newTask("tick-bbb222"),
		newTask("tick-kid001", childOf("tick-aaa111")),
		newTask("tick-can001", cancelled()),
	}
	tests := []struct {
		name string
		in   UpdateInput
		want string
	}{
		{"it refuses a task that names none", UpdateInput{ID: "tick-fff999"}, `task "tick-fff999" not found`},
		{"it refuses the task as its own parent", UpdateInput{ID: "tick-aaa111", Parent: new(PartialID("tick-aaa111"))}, "task tick-aaa111 cannot be its own parent"},
		{"it refuses a parent that names no task", UpdateInput{ID: "tick-aaa111", Parent: new(PartialID("tick-fff999"))}, `task "tick-fff999" not found`},
		{"it refuses a cancelled parent", UpdateInput{ID: "tick-aaa111", Parent: new(PartialID("tick-can001"))}, "cannot add child to cancelled task"},
		{"it refuses a task to block that names no task", UpdateInput{ID: "tick-aaa111", Blocks: []PartialID{"tick-fff999"}}, `task "tick-fff999" not found`},
		{"it refuses blocking its own blocker", UpdateInput{ID: "tick-aaa111", Blocks: []PartialID{"tick-bbb222"}}, "cannot add dependency: it would make the cycle tick-bbb222 → tick-aaa111 → tick-bbb222"},
		{"it refuses blocking its own child", UpdateInput{ID: "tick-aaa111", Blocks: []PartialID{"tick-kid001"}}, "cannot add dependency: tick-aaa111 is the parent of tick-kid001, and a parent is ready only once its children are done, so neither could start"},
		{"it refuses a cancelled task as a blocker", UpdateInput{ID: "tick-can001", Blocks: []PartialID{"tick-bbb222"}}, "cannot add dependency on cancelled task"},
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

func TestUpdateRefusesADescendantAsTheNewParent(t *testing.T) {
	tasks := []Task{
		newTask("tick-aaa111"),
		newTask("tick-kid001", childOf("tick-aaa111")),
		newTask("tick-gkd001", childOf("tick-kid001")),
	}
	tests := []struct {
		name   string
		parent PartialID
		want   string
	}{
		{"it refuses its child", "tick-kid001", "task tick-aaa111 cannot be a child of its own descendant tick-kid001"},
		{"it refuses a deeper descendant", "gkd", "task tick-aaa111 cannot be a child of its own descendant tick-gkd001"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := UpdateInput{ID: "tick-aaa111", Parent: new(tt.parent), Now: writeAt}

			_, _, err := Update(slices.Clone(tasks), in)

			if err == nil || err.Error() != tt.want {
				t.Errorf("Update(%+v) error = %v, want %q", in, err, tt.want)
			}
		})
	}
}

func TestUpdateEndsItsDescendantWalkAtAStoredParentCycle(t *testing.T) {
	tasks := []Task{
		newTask("tick-aaa111"),
		newTask("tick-cy1001", childOf("tick-cy2001")),
		newTask("tick-cy2001", childOf("tick-cy1001")),
	}

	got, _ := mustUpdate(t, tasks, UpdateInput{ID: "tick-aaa111", Parent: new(PartialID("tick-cy1001")), Now: writeAt})

	if p := findTask(t, got, "tick-aaa111").Parent; p != "tick-cy1001" {
		t.Errorf("Update parent = %q, want tick-cy1001", p)
	}
}

func TestUpdateResolvesTheTasksItNamesAsTyped(t *testing.T) {
	tasks := []Task{
		newTask("tick-aaa111"),
		newTask("tick-par001"),
		newTask("tick-blk001"),
	}
	in := UpdateInput{ID: "aaa", Parent: new(PartialID("par")), Blocks: []PartialID{"blk", "tick-blk001"}, Now: writeAt}

	got, out := mustUpdate(t, tasks, in)

	if out.Task.ID != "tick-aaa111" || out.Task.Parent != "tick-par001" {
		t.Errorf("Update task, parent = %q, %q, want tick-aaa111, tick-par001", out.Task.ID, out.Task.Parent)
	}
	if blocked := findTask(t, got, "tick-blk001").BlockedBy; !slices.Equal(blocked, []ID{"tick-aaa111"}) {
		t.Errorf("Update blocked task's blocked_by = %v, want [tick-aaa111], the blocker once", blocked)
	}
}

func TestUpdateRefusesADoneParentUnderACancelledOne(t *testing.T) {
	tests := []struct {
		name  string
		tasks []Task
		want  ID
	}{
		{
			"it refuses a done parent under a cancelled one",
			[]Task{
				newTask("tick-aaa111", blockedBy("tick-bbb222")),
				newTask("tick-bbb222"),
				newTask("tick-gpa001", cancelled()),
				newTask("tick-par001", done(), childOf("tick-gpa001")),
			},
			"tick-gpa001",
		},
		{
			"it refuses one whose reopen would reopen a done grandparent under a cancelled task",
			[]Task{
				newTask("tick-aaa111", blockedBy("tick-bbb222")),
				newTask("tick-bbb222"),
				newTask("tick-top001", cancelled()),
				newTask("tick-gpa001", done(), childOf("tick-top001")),
				newTask("tick-par001", done(), childOf("tick-gpa001")),
			},
			"tick-top001",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := UpdateInput{ID: "tick-aaa111", Parent: new(PartialID("tick-par001")), Blocks: []PartialID{"tick-bbb222"}, Now: writeAt}

			_, _, err := Update(tt.tasks, in)

			assertCancelledTask(t, err, "cannot reopen task under cancelled ancestor", tt.want)
		})
	}
}

func TestUpdateLeavesTheTasksItWasGivenAsTheyWereWhenItRefuses(t *testing.T) {
	tasks := []Task{
		newTask("tick-aaa111", blockedBy("tick-bbb222")),
		newTask("tick-bbb222"),
		newTask("tick-par001", done()),
	}
	before := deepCopyTasks(tasks)
	in := UpdateInput{ID: "tick-aaa111", Title: new("New"), Parent: new(PartialID("tick-par001")), Blocks: []PartialID{"tick-bbb222"}, Now: writeAt}

	if _, _, err := Update(tasks, in); err == nil {
		t.Fatalf("Update(%+v) error = nil, want a cycle", in)
	}

	if !reflect.DeepEqual(tasks, before) {
		t.Errorf("Update left tasks %+v after refusing, want %+v", tasks, before)
	}
}

func TestUpdateReopensADoneParentWithATaskOffItsChainCancelled(t *testing.T) {
	for _, tt := range cancelledKin() {
		t.Run("it reopens the chain with "+tt.name+" cancelled", func(t *testing.T) {
			tasks := append(doneChainBeside(tt.kin), newTask("tick-aaa111"))

			got, _ := mustUpdate(t, tasks, UpdateInput{ID: "tick-aaa111", Parent: new(PartialID("tick-kid001")), Now: writeAt})

			assertChainReopened(t, "Update(tick-aaa111 under tick-kid001)", got)
		})
	}
}
