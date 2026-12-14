package storage

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

// detailWorld is a project around one task, tick-d00001, holding every field,
// with a parent, blockers and children:
//
//	d00001 Whole     in_progress, under d00002, blocked by d00004 then d00003
//	d00002 Parent    open
//	d00003 Second    done, blocker
//	d00004 First     open p0 bug, blocker
//	d00005 Child b   open, under d00001, created second, seq 6
//	d00006 Child a   open, under d00001, created second, seq 5
//	d00007 Child c   open, under d00001, created first, updated last
func detailWorld() []task.Task {
	at := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
	sec := func(n int) time.Time { return at.Add(time.Duration(n) * time.Second) }
	return []task.Task{
		wholeTask(sec),
		tasktest.New("tick-d00002", tasktest.Titled("Parent"), tasktest.Sequenced(2), tasktest.CreatedAt(sec(0))),
		tasktest.New(
			"tick-d00003",
			tasktest.Titled("Second"),
			tasktest.Done(),
			tasktest.Sequenced(3),
			tasktest.CreatedAt(sec(0)),
			tasktest.UpdatedAt(sec(1)),
		),
		tasktest.New(
			"tick-d00004",
			tasktest.Titled("First"),
			tasktest.Prioritised(0),
			tasktest.OfType(task.TypeBug),
			tasktest.Sequenced(4),
			tasktest.CreatedAt(sec(0)),
		),
		tasktest.New(
			"tick-d00005",
			tasktest.Titled("Child b"),
			tasktest.ChildOf("tick-d00001"),
			tasktest.Sequenced(6),
			tasktest.CreatedAt(sec(5)),
		),
		tasktest.New(
			"tick-d00006",
			tasktest.Titled("Child a"),
			tasktest.ChildOf("tick-d00001"),
			tasktest.Sequenced(5),
			tasktest.CreatedAt(sec(5)),
		),
		tasktest.New(
			"tick-d00007",
			tasktest.Titled("Child c"),
			tasktest.ChildOf("tick-d00001"),
			tasktest.Sequenced(7),
			tasktest.CreatedAt(sec(4)),
			tasktest.UpdatedAt(sec(9)),
		),
	}
}

// wholeTask is tick-d00001 with every field set, its tags and refs already in
// sorted order, and its notes and transitions out of time order, so only the
// order the store holds them in reads them back as stored.
func wholeTask(sec func(int) time.Time) task.Task {
	return tasktest.New(
		"tick-d00001",
		tasktest.Titled("Whole"),
		tasktest.InProgress(),
		tasktest.Prioritised(1),
		tasktest.OfType(task.TypeFeature),
		tasktest.Described("All of it."),
		tasktest.ChildOf("tick-d00002"),
		tasktest.BlockedBy("tick-d00004", "tick-d00003"),
		tasktest.Tagged("api", "backend"),
		tasktest.Referencing("gh-1", "https://example.com/a"),
		tasktest.Noted(
			task.Note{Text: "stored first, stamped later", Created: sec(3)},
			task.Note{Text: "stored second, stamped earlier", Created: sec(2)},
		),
		tasktest.Transitioned(
			task.TransitionRecord{From: task.StatusOpen, To: task.StatusInProgress, At: sec(4)},
			task.TransitionRecord{From: task.StatusInProgress, To: task.StatusDone, At: sec(2), Auto: true},
			task.TransitionRecord{From: task.StatusDone, To: task.StatusInProgress, At: sec(3)},
		),
		tasktest.Sequenced(1),
		tasktest.CreatedAt(sec(0)),
		tasktest.UpdatedAt(sec(4)),
	)
}

// detailOf returns store.Detail(t.Context(), id), failing the test on an error.
func detailOf(t *testing.T, store *Store, id task.PartialID) task.Detail {
	t.Helper()
	d, err := store.Detail(t.Context(), id)
	if err != nil {
		t.Fatalf("Detail(%s) returned error: %v", id, err)
	}
	return d
}

func TestStoreDetail(t *testing.T) {
	world := detailWorld()
	store := openListStore(t, world)
	d := detailOf(t, store, "tick-d00001")

	t.Run("it returns the task whole, as the store holds it, notes and transitions in stored order", func(t *testing.T) {
		if !reflect.DeepEqual(d.Task, world[0]) {
			t.Errorf("Task = %+v\nwant %+v", d.Task, world[0])
		}
	})

	t.Run("it returns the parent's title", func(t *testing.T) {
		if d.ParentTitle != "Parent" {
			t.Errorf("ParentTitle = %q, want %q", d.ParentTitle, "Parent")
		}
	})

	t.Run("it returns the blockers as a list shows them, in the order the task names them", func(t *testing.T) {
		want := []task.Summary{
			{ID: "tick-d00004", Title: "First", Status: task.StatusOpen, Priority: 0, Type: task.TypeBug},
			{ID: "tick-d00003", Title: "Second", Status: task.StatusDone, Priority: 2},
		}
		if !slices.Equal(d.Blockers, want) {
			t.Errorf("BlockedBy = %+v, want %+v", d.Blockers, want)
		}
	})

	t.Run("it returns the children by creation time, then creation sequence", func(t *testing.T) {
		want := []task.Summary{
			{ID: "tick-d00007", Title: "Child c", Status: task.StatusOpen, Priority: 2},
			{ID: "tick-d00006", Title: "Child a", Status: task.StatusOpen, Priority: 2},
			{ID: "tick-d00005", Title: "Child b", Status: task.StatusOpen, Priority: 2},
		}
		if !slices.Equal(d.Children, want) {
			t.Errorf("Children = %+v, want %+v", d.Children, want)
		}
	})

	t.Run("it returns a bare task with no lists, parent title, blockers or children", func(t *testing.T) {
		got := detailOf(t, store, "tick-d00004")
		want := task.Detail{Task: world[3]}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Detail = %+v\nwant %+v", got, want)
		}
	})

	t.Run("it refuses a task the store doesn't hold as not found", func(t *testing.T) {
		_, err := store.Detail(t.Context(), "tick-ffffff")
		want := task.NotFound("tick-ffffff").Error()
		if err == nil || err.Error() != want {
			t.Errorf("Detail error = %v, want %q", err, want)
		}
	})
}

func TestStoreDetailOrdersTagsAndRefs(t *testing.T) {
	t.Run("it returns the tags and refs sorted, as the detail document lists them", func(t *testing.T) {
		at := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		store := openListStore(t, []task.Task{tasktest.New(
			"tick-e00001",
			tasktest.Titled("Unsorted"),
			tasktest.Tagged("zeta", "alpha", "mid"),
			tasktest.Referencing("b-ref", "a-ref"),
			tasktest.CreatedAt(at),
		)})

		d := detailOf(t, store, "tick-e00001")
		if want := []string{"alpha", "mid", "zeta"}; !slices.Equal(d.Task.Tags, want) {
			t.Errorf("Tags = %v, want %v", d.Task.Tags, want)
		}
		if want := []string{"a-ref", "b-ref"}; !slices.Equal(d.Task.Refs, want) {
			t.Errorf("Refs = %v, want %v", d.Task.Refs, want)
		}
	})
}

func TestStoreDetailWithMissingRelations(t *testing.T) {
	t.Run("it leaves out the parent's title and a blocker the store doesn't hold", func(t *testing.T) {
		at := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		store := openListStore(t, []task.Task{tasktest.New(
			"tick-f00001",
			tasktest.Titled("Orphan"),
			tasktest.ChildOf("tick-f0000a"),
			tasktest.BlockedBy("tick-f0000b"),
			tasktest.CreatedAt(at),
		)})

		d := detailOf(t, store, "tick-f00001")
		if d.Task.Parent != "tick-f0000a" || d.ParentTitle != "" {
			t.Errorf("Parent = %q, ParentTitle = %q, want %q and no title", d.Task.Parent, d.ParentTitle, "tick-f0000a")
		}
		if !slices.Equal(d.Task.BlockedBy, []task.ID{"tick-f0000b"}) || len(d.Blockers) != 0 {
			t.Errorf("Task.BlockedBy = %v, BlockedBy = %+v, want the ID kept and no blocker row", d.Task.BlockedBy, d.Blockers)
		}
	})
}

func TestStoreDetailRefusesAnUnreadableTimestamp(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want string
	}{
		{"created", `UPDATE tasks SET created = 'not a time'`, "could not read task tick-aaaaaa: created: "},
		{"updated", `UPDATE tasks SET updated = 'not a time'`, "could not read task tick-aaaaaa: updated: "},
		{"closed", `UPDATE tasks SET closed = 'not a time'`, "could not read task tick-aaaaaa: closed: "},
		{"a note's", `INSERT INTO task_notes (task_id, text, created) VALUES ('tick-aaaaaa', 'note', 'not a time')`, "could not query notes of task tick-aaaaaa: note created: "},
		{"a transition's", `INSERT INTO task_transitions (task_id, from_status, to_status, at, auto) VALUES ('tick-aaaaaa', 'open', 'in_progress', 'not a time', 0)`, "could not query transitions of task tick-aaaaaa: transition at: "},
	}
	for _, tt := range tests {
		t.Run("it fails the read on "+tt.name+" timestamp the cache holds unparsable", func(t *testing.T) {
			store, err := NewStore(builtCacheStore(t, tt.sql))
			if err != nil {
				t.Fatalf("NewStore: %v", err)
			}
			defer store.Close()

			_, err = store.Detail(t.Context(), "tick-aaaaaa")
			if err == nil || !strings.HasPrefix(err.Error(), tt.want) {
				t.Errorf("Detail error = %v, want one starting %q", err, tt.want)
			}
		})
	}
}
