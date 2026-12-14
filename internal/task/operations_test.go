package task

import (
	"reflect"
	"slices"
	"testing"
)

func TestOperationsLeaveTheTasksTheyWereGivenAsTheyWere(t *testing.T) {
	tests := []struct {
		name string
		run  func(tasks []Task) error
	}{
		{"Create", func(tasks []Task) error {
			_, _, err := Create(tasks, CreateInput{Title: "New", Parent: "tick-par001", BlockedBy: []PartialID{"tick-bbb222"}, Blocks: []PartialID{"tick-ccc333"}, Now: writeAt})
			return err
		}},
		{"Update", func(tasks []Task) error {
			_, _, err := Update(tasks, UpdateInput{ID: "tick-ccc333", Title: new("New"), Parent: new(PartialID("tick-par001")), Blocks: []PartialID{"tick-bbb222"}, Now: writeAt})
			return err
		}},
		{"AddDep", func(tasks []Task) error {
			_, _, err := AddDep(tasks, DepInput{ID: "tick-aaa111", BlockedBy: "tick-ccc333", Now: writeAt})
			return err
		}},
		{"RemoveDep", func(tasks []Task) error {
			_, _, err := RemoveDep(tasks, DepInput{ID: "tick-aaa111", BlockedBy: "tick-bbb222", Now: writeAt})
			return err
		}},
		{"AddNote", func(tasks []Task) error {
			_, _, err := AddNote(tasks, AddNoteInput{ID: "tick-aaa111", Text: "Note", Now: writeAt})
			return err
		}},
		{"RemoveNote", func(tasks []Task) error {
			_, _, err := RemoveNote(tasks, RemoveNoteInput{ID: "tick-aaa111", Index: 1, Now: writeAt})
			return err
		}},
		{"Transition", func(tasks []Task) error {
			_, _, err := Transition(tasks, TransitionInput{ID: "tick-aaa111", Action: ActionReopen, Now: writeAt})
			return err
		}},
		{"Remove", func(tasks []Task) error {
			_, _, err := Remove(tasks, RemoveInput{IDs: []PartialID{"tick-bbb222"}, Now: writeAt})
			return err
		}},
	}
	for _, tt := range tests {
		t.Run("it leaves them as they were after "+tt.name, func(t *testing.T) {
			fixture := func() []Task {
				return []Task{
					seeded("tick-par001", StatusDone, withHistory),
					seeded("tick-aaa111", StatusDone, childOf("tick-par001"), blockedBy("tick-bbb222"), withNotes("First", "Second"), withHistory),
					seeded("tick-bbb222", StatusOpen, withHistory),
					seeded("tick-ccc333", StatusOpen, withHistory),
				}
			}
			tasks, given := fixture(), fixture()

			if err := tt.run(given); err != nil {
				t.Fatalf("%s error = %v", tt.name, err)
			}

			if !reflect.DeepEqual(given, tasks) {
				t.Errorf("%s changed the tasks it was given to %+v, want %+v", tt.name, given, tasks)
			}
			for _, g := range given {
				assertRoomUnwritten(t, g.ID+" tags", g.Tags)
				assertRoomUnwritten(t, g.ID+" refs", g.Refs)
				assertRoomUnwritten(t, g.ID+" transitions", g.Transitions)
				assertRoomUnwritten(t, g.ID+" notes", g.Notes)
				assertRoomUnwritten(t, g.ID+" blocked_by", g.BlockedBy)
			}
		})
	}
}

// withHistory gives t tags, refs and a transition, and leaves every list t
// holds room to grow, so an operation appending to one in place writes where
// the tasks it was given can see.
func withHistory(t *Task) {
	t.Tags = slices.Grow([]string{"tag"}, 4)
	t.Refs = slices.Grow([]string{"ref"}, 4)
	t.Transitions = slices.Grow([]TransitionRecord{{From: StatusOpen, To: t.Status, At: seededAt}}, 4)
	t.Notes = slices.Grow(t.Notes, 4)
	t.BlockedBy = slices.Grow(t.BlockedBy, 4)
}

// assertRoomUnwritten checks nothing was written past the end of list, in the
// room withHistory left it: an append that shared it would have.
func assertRoomUnwritten[E comparable](t *testing.T, name ID, list []E) {
	t.Helper()
	var zero E
	for i, e := range list[len(list):cap(list)] {
		if e != zero {
			t.Errorf("%s written past its end at %d: %v", name, len(list)+i, e)
		}
	}
}

func TestCloneTasksSharesNothingWithTheTasksItCopies(t *testing.T) {
	tasks := []Task{seeded("tick-aaa111", StatusDone, blockedBy("tick-bbb222"), withNotes("First"), withHistory)}
	before := deepCopyTasks(tasks)

	cloned := cloneTasks(tasks)
	c := &cloned[0]
	c.Tags[0], c.Refs[0], c.Notes[0].Text, c.BlockedBy[0] = "changed", "changed", "changed", "tick-ccc333"
	c.Transitions[0].Auto = true
	*c.Closed = writeAt

	if !reflect.DeepEqual(tasks, before) {
		t.Errorf("a write to the clone changed the tasks it copies to %+v, want %+v", tasks, before)
	}
}
