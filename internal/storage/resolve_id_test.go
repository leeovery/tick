package storage

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

// The resolution rules are task.ResolveID's, and its tests pin them; these pin
// that Detail and List hand it the tasks of the read they answer from, and
// return its refusal.
func TestStoreResolvesIDsAsTyped(t *testing.T) {
	stored := func(id task.ID, parent task.ID) task.Task {
		return tasktest.New(id, tasktest.Titled("Task"), tasktest.ChildOf(parent))
	}
	world := []task.Task{stored("tick-a3f1b2", ""), stored("tick-abc111", ""), stored("tick-abc222", "tick-a3f1b2")}

	t.Run("it resolves Detail's ID over tasks.jsonl as it stands", func(t *testing.T) {
		tickDir := setupTickDirWithTasks(t, world)
		store, err := NewStore(tickDir)
		if err != nil {
			t.Fatalf("NewStore returned error: %v", err)
		}
		defer store.Close()
		if got := detailOf(t, store, "a3f").Task.ID; got != "tick-a3f1b2" {
			t.Fatalf("Detail(%q) = %s, want tick-a3f1b2", "a3f", got)
		}
		if err := WriteJSONL(filepath.Join(tickDir, "tasks.jsonl"), append(world, stored("tick-b12345", ""))); err != nil {
			t.Fatalf("WriteJSONL returned error: %v", err)
		}

		if got := detailOf(t, store, "b12").Task.ID; got != "tick-b12345" {
			t.Errorf("Detail(%q) = %s, want tick-b12345", "b12", got)
		}
	})

	t.Run("it resolves List's parent as typed", func(t *testing.T) {
		store := openListStore(t, world)

		got := listIDs(t, store, ListFilter{Parent: "a3f"})

		if want := []task.ID{"tick-abc222"}; !slices.Equal(got, want) {
			t.Errorf("List(Parent: a3f) = %v, want %v", got, want)
		}
	})

	refusals := []struct {
		name string
		id   task.PartialID
		want string
	}{
		{"an ID naming no task", "fff", `task "fff" not found`},
		{"an ID naming several tasks", "abc", `ambiguous ID "abc" matches: tick-abc111, tick-abc222`},
	}
	for _, tt := range refusals {
		t.Run("it returns task.ResolveID's refusal of "+tt.name+" from Detail", func(t *testing.T) {
			store := openListStore(t, world)

			_, err := store.Detail(t.Context(), tt.id)

			if err == nil || err.Error() != tt.want {
				t.Errorf("Detail(%q) error = %v, want %q", tt.id, err, tt.want)
			}
		})

		t.Run("it returns task.ResolveID's refusal of "+tt.name+" from List's parent", func(t *testing.T) {
			store := openListStore(t, world)

			got, err := store.List(t.Context(), ListFilter{Parent: tt.id})

			if err == nil || err.Error() != tt.want {
				t.Errorf("List(Parent: %q) = %v, %v, want error %q", tt.id, got, err, tt.want)
			}
		})
	}
}
