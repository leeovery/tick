package task

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// mustCreate runs Create, failing the test on an error.
func mustCreate(t *testing.T, tasks []Task, in CreateInput) ([]Task, Outcome) {
	t.Helper()
	got, out, err := Create(tasks, in)
	if err != nil {
		t.Fatalf("Create(%+v) error = %v", in, err)
	}
	return got, out
}

func TestCreateMakesAnOpenTaskFromItsInput(t *testing.T) {
	tasks := []Task{
		newTask("tick-par001", sequenced(1)),
		newTask("tick-dep001", sequenced(2)),
	}
	in := CreateInput{
		Title:       "Write the docs",
		Description: "All of them",
		Priority:    1,
		Type:        TypeFeature,
		Tags:        []string{"docs"},
		Refs:        []string{"gh-1"},
		Parent:      "tick-par001",
		BlockedBy:   []PartialID{"tick-dep001"},
		Now:         writeAt,
	}

	got, out := mustCreate(t, tasks, in)

	want := Task{
		ID:          out.Task.ID,
		Title:       "Write the docs",
		Status:      StatusOpen,
		Priority:    1,
		Type:        TypeFeature,
		Tags:        []string{"docs"},
		Refs:        []string{"gh-1"},
		Description: "All of them",
		BlockedBy:   []ID{"tick-dep001"},
		Parent:      "tick-par001",
		Seq:         3,
		Created:     writeAt,
		Updated:     writeAt,
	}
	if !reflect.DeepEqual(out.Task, want) {
		t.Errorf("Create task = %+v, want %+v", out.Task, want)
	}
	if !strings.HasPrefix(string(out.Task.ID), "tick-") || len(out.Task.ID) != len("tick-")+6 {
		t.Errorf("Create task ID = %q, want tick- and 6 hex characters", out.Task.ID)
	}
	if wantTasks := append(slices.Clone(tasks), want); !reflect.DeepEqual(got, wantTasks) {
		t.Errorf("Create tasks = %+v, want %+v", got, wantTasks)
	}
	if out.Cascades != nil {
		t.Errorf("Create cascades = %+v, want none", out.Cascades)
	}
}

func TestCreateLeavesItsInputUnshared(t *testing.T) {
	in := CreateInput{Title: "T", Tags: []string{"a"}, Refs: []string{"r"}, Now: writeAt}

	_, out := mustCreate(t, nil, in)
	in.Tags[0], in.Refs[0] = "changed", "changed"

	if out.Task.Tags[0] != "a" || out.Task.Refs[0] != "r" {
		t.Errorf("Create task tags, refs = %v, %v after the input changed, want [a], [r]", out.Task.Tags, out.Task.Refs)
	}
}

func TestCreateNumbersTheTaskAboveTheHighestSeq(t *testing.T) {
	tests := []struct {
		name string
		seqs []int
		want int
	}{
		{"it numbers the first task 1", nil, 1},
		{"it numbers above the highest, wherever it sits", []int{1, 5, 3}, 6},
		{"it numbers above the highest when some carry none", []int{0, 2, 0}, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, out := mustCreate(t, tasksWithSeqs(tt.seqs...), CreateInput{Title: "T", Now: writeAt})

			if out.Task.Seq != tt.want {
				t.Errorf("Create over seqs %v: seq = %d, want %d", tt.seqs, out.Task.Seq, tt.want)
			}
		})
	}
}

func TestCreateReopensADoneParentAndItsDoneAncestors(t *testing.T) {
	grandparent := newTask("tick-gpa001", done())
	parent := newTask("tick-par001", done(), childOf("tick-gpa001"))
	tasks := []Task{grandparent, parent}

	got, out := mustCreate(t, tasks, CreateInput{Title: "T", Parent: "tick-par001", Now: writeAt})

	wantCascades := []Cascade{{
		Change: Change{ID: "tick-par001", Title: "Task tick-par001", Parent: "tick-gpa001", From: StatusDone, To: StatusOpen},
		Auto:   true,
		Cascaded: []Change{
			{ID: "tick-gpa001", Title: "Task tick-gpa001", From: StatusDone, To: StatusOpen},
		},
	}}
	if !reflect.DeepEqual(out.Cascades, wantCascades) {
		t.Errorf("Create cascades = %+v, want %+v", out.Cascades, wantCascades)
	}
	assertTask(t, got, autoReopened(parent))
	assertTask(t, got, autoReopened(grandparent))
}

func TestCreateLeavesALiveParentAsItIs(t *testing.T) {
	for _, status := range []Status{StatusOpen, StatusInProgress} {
		t.Run("it leaves an "+string(status)+" parent as it is", func(t *testing.T) {
			parent := newTask("tick-par001", inStatus(status))

			got, out := mustCreate(t, []Task{parent}, CreateInput{Title: "T", Parent: "tick-par001", Now: writeAt})

			if out.Cascades != nil {
				t.Errorf("Create under an %s parent: cascades = %+v, want none", status, out.Cascades)
			}
			assertTask(t, got, parent)
		})
	}
}

func TestCreateMakesTheTaskABlockerOfEachItBlocks(t *testing.T) {
	first := newTask("tick-aaa111", blockedBy("tick-zzz999"))
	untouched := newTask("tick-bbb222")
	second := newTask("tick-ccc333")
	tasks := []Task{first, untouched, second, newTask("tick-zzz999")}

	got, out := mustCreate(t, tasks, CreateInput{Title: "T", Blocks: []PartialID{"tick-aaa111", "tick-ccc333"}, Now: writeAt})

	first.BlockedBy = []ID{"tick-zzz999", out.Task.ID}
	first.Updated = writeAt
	second.BlockedBy = []ID{out.Task.ID}
	second.Updated = writeAt
	assertTask(t, got, first)
	assertTask(t, got, second)
	assertTask(t, got, untouched)
}

func TestCreateRefuses(t *testing.T) {
	tasks := []Task{
		newTask("tick-aaa111"),
		newTask("tick-can001", cancelled()),
	}
	tests := []struct {
		name string
		in   CreateInput
		want string
	}{
		{"it refuses a blocker that names no task", CreateInput{BlockedBy: []PartialID{"tick-aaa111", "tick-fff999"}}, `task "tick-fff999" not found`},
		{"it refuses a task to block that names no task", CreateInput{Blocks: []PartialID{"tick-fff999"}}, `task "tick-fff999" not found`},
		{"it refuses a parent that names no task", CreateInput{Parent: "tick-fff999"}, `task "tick-fff999" not found`},
		{"it refuses a cancelled parent", CreateInput{Parent: "tick-can001"}, "cannot add child to cancelled task"},
		{"it refuses a cancelled blocker", CreateInput{BlockedBy: []PartialID{"tick-can001"}}, "cannot add dependency on cancelled task"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.in.Title, tt.in.Now = "T", writeAt

			_, _, err := Create(slices.Clone(tasks), tt.in)

			if err == nil || err.Error() != tt.want {
				t.Errorf("Create(%+v) error = %v, want %q", tt.in, err, tt.want)
			}
		})
	}
}

func TestCreateRefusesADependencyCycle(t *testing.T) {
	tasks := []Task{newTask("tick-aaa111")}
	in := CreateInput{Title: "T", BlockedBy: []PartialID{"tick-aaa111"}, Blocks: []PartialID{"tick-aaa111"}, Now: writeAt}

	_, _, err := Create(tasks, in)

	if err == nil || !strings.HasPrefix(err.Error(), "cannot add dependency: it would make the cycle ") {
		t.Errorf("Create(%+v) error = %v, want a cycle", in, err)
	}
}

func TestCreateRefusesATaskBlockedByItsParent(t *testing.T) {
	tasks := []Task{newTask("tick-par001")}
	in := CreateInput{Title: "T", Parent: "tick-par001", BlockedBy: []PartialID{"tick-par001"}, Now: writeAt}

	_, _, err := Create(tasks, in)

	if err == nil {
		t.Fatalf("Create(%+v) error = nil, want a refusal of a task blocked by its parent", in)
	}
	// The new task's ID is random, so the message is matched whole with it left open.
	want := regexp.MustCompile(`^cannot add dependency: tick-par001 is the parent of tick-[0-9a-f]{6}, and a parent is ready only once its children are done, so neither could start$`)
	if !want.MatchString(err.Error()) {
		t.Errorf("Create(%+v) error = %q, want a match for %s", in, err, want)
	}
}

func TestCreateResolvesTheTasksItNamesAsTyped(t *testing.T) {
	tasks := []Task{
		newTask("tick-par001"),
		newTask("tick-dep001"),
		newTask("tick-blk001"),
	}
	in := CreateInput{
		Title:     "T",
		Parent:    "par",
		BlockedBy: []PartialID{"dep", "tick-dep001"},
		Blocks:    []PartialID{"tick-blk", "blk001"},
		Now:       writeAt,
	}

	got, out := mustCreate(t, tasks, in)

	if out.Task.Parent != "tick-par001" {
		t.Errorf("Create parent = %q, want tick-par001", out.Task.Parent)
	}
	if want := []ID{"tick-dep001"}; !slices.Equal(out.Task.BlockedBy, want) {
		t.Errorf("Create blocked_by = %v, want %v, each blocker once", out.Task.BlockedBy, want)
	}
	if blocked := findTask(t, got, "tick-blk001").BlockedBy; !slices.Equal(blocked, []ID{out.Task.ID}) {
		t.Errorf("Create blocked task's blocked_by = %v, want [%s]", blocked, out.Task.ID)
	}
}

func TestCreateRefusesADoneParentUnderACancelledOne(t *testing.T) {
	tests := []struct {
		name  string
		tasks []Task
		want  ID
	}{
		{
			"it refuses a done parent under a cancelled one",
			[]Task{
				newTask("tick-gpa001", cancelled()),
				newTask("tick-par001", done(), childOf("tick-gpa001")),
				newTask("tick-can001", cancelled()),
			},
			"tick-gpa001",
		},
		{
			"it refuses one whose reopen would reopen a done grandparent under a cancelled task",
			[]Task{
				newTask("tick-top001", cancelled()),
				newTask("tick-gpa001", done(), childOf("tick-top001")),
				newTask("tick-par001", done(), childOf("tick-gpa001")),
				newTask("tick-can001", cancelled()),
			},
			"tick-top001",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := CreateInput{Title: "T", Parent: "tick-par001", BlockedBy: []PartialID{"tick-can001"}, Now: writeAt}

			_, _, err := Create(tt.tasks, in)

			assertCancelledTask(t, err, "cannot reopen task under cancelled ancestor", tt.want)
		})
	}
}

func TestCreateLeavesTheTasksItWasGivenAsTheyWereWhenItRefuses(t *testing.T) {
	tasks := []Task{
		newTask("tick-par001", done()),
		newTask("tick-aaa111"),
	}
	before := deepCopyTasks(tasks)
	in := CreateInput{Title: "T", Parent: "tick-par001", BlockedBy: []PartialID{"tick-aaa111"}, Blocks: []PartialID{"tick-aaa111"}, Now: writeAt}

	if _, _, err := Create(tasks, in); err == nil {
		t.Fatalf("Create(%+v) error = nil, want a cycle", in)
	}

	if !reflect.DeepEqual(tasks, before) {
		t.Errorf("Create left tasks %+v after refusing, want %+v", tasks, before)
	}
}

func TestCreateReopensADoneParentWithATaskOffItsChainCancelled(t *testing.T) {
	for _, tt := range cancelledKin() {
		t.Run("it reopens the chain with "+tt.name+" cancelled", func(t *testing.T) {
			got, _ := mustCreate(t, doneChainBeside(tt.kin), CreateInput{Title: "T", Parent: "tick-kid001", Now: writeAt})

			assertChainReopened(t, "Create(T under tick-kid001)", got)
		})
	}
}
