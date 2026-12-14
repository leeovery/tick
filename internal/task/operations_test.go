package task

import (
	"reflect"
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
			tasks := []Task{
				seeded("tick-par001", StatusDone),
				seeded("tick-aaa111", StatusDone, childOf("tick-par001"), blockedBy("tick-bbb222"), withNotes("First", "Second")),
				seeded("tick-bbb222", StatusOpen),
				seeded("tick-ccc333", StatusOpen),
			}
			given := deepCopyTasks(tasks)

			if err := tt.run(given); err != nil {
				t.Fatalf("%s error = %v", tt.name, err)
			}

			if !reflect.DeepEqual(given, tasks) {
				t.Errorf("%s changed the tasks it was given to %+v, want %+v", tt.name, given, tasks)
			}
		})
	}
}
