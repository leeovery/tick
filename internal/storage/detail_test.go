package storage

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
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
//	d00007 Child c   open, under d00001, created first
func detailWorld() []task.Task {
	at := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
	sec := func(n int) time.Time { return at.Add(time.Duration(n) * time.Second) }
	return []task.Task{
		wholeTask(sec),
		{ID: "tick-d00002", Title: "Parent", Status: task.StatusOpen, Priority: 2, Created: sec(0), Updated: sec(0), Seq: 2},
		{ID: "tick-d00003", Title: "Second", Status: task.StatusDone, Priority: 2, Created: sec(0), Updated: sec(1), Closed: new(sec(1)), Seq: 3},
		{ID: "tick-d00004", Title: "First", Status: task.StatusOpen, Priority: 0, Type: task.TypeBug, Created: sec(0), Updated: sec(0), Seq: 4},
		{ID: "tick-d00005", Title: "Child b", Status: task.StatusOpen, Priority: 2, Parent: "tick-d00001", Created: sec(5), Updated: sec(5), Seq: 6},
		{ID: "tick-d00006", Title: "Child a", Status: task.StatusOpen, Priority: 2, Parent: "tick-d00001", Created: sec(5), Updated: sec(5), Seq: 5},
		{ID: "tick-d00007", Title: "Child c", Status: task.StatusOpen, Priority: 2, Parent: "tick-d00001", Created: sec(4), Updated: sec(4), Seq: 7},
	}
}

// wholeTask is tick-d00001 with every field set, its tags and refs already in
// sorted order.
func wholeTask(sec func(int) time.Time) task.Task {
	return task.Task{
		ID:          "tick-d00001",
		Title:       "Whole",
		Status:      task.StatusInProgress,
		Priority:    1,
		Type:        task.TypeFeature,
		Tags:        []string{"api", "backend"},
		Refs:        []string{"gh-1", "https://example.com/a"},
		Description: "All of it.",
		Notes: []task.Note{
			{Text: "first note", Created: sec(2)},
			{Text: "second note", Created: sec(3)},
		},
		Transitions: []task.TransitionRecord{
			{From: task.StatusOpen, To: task.StatusInProgress, At: sec(2)},
			{From: task.StatusInProgress, To: task.StatusDone, At: sec(3), Auto: true},
			{From: task.StatusDone, To: task.StatusInProgress, At: sec(4)},
		},
		BlockedBy: []task.ID{"tick-d00004", "tick-d00003"},
		Parent:    "tick-d00002",
		Seq:       1,
		Created:   sec(0),
		Updated:   sec(4),
	}
}

// detailOf returns store.Detail(id), failing the test on an error.
func detailOf(t *testing.T, store *Store, id task.ID) task.Detail {
	t.Helper()
	d, err := store.Detail(id)
	if err != nil {
		t.Fatalf("Detail(%s) returned error: %v", id, err)
	}
	return d
}

func TestStoreDetail(t *testing.T) {
	world := detailWorld()
	store := openListStore(t, world)
	d := detailOf(t, store, "tick-d00001")

	t.Run("it returns the task whole, as the store holds it", func(t *testing.T) {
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
		if !slices.Equal(d.BlockedBy, want) {
			t.Errorf("BlockedBy = %+v, want %+v", d.BlockedBy, want)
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
		_, err := store.Detail("tick-ffffff")
		want := task.NotFound("tick-ffffff").Error()
		if err == nil || err.Error() != want {
			t.Errorf("Detail error = %v, want %q", err, want)
		}
	})
}

func TestStoreDetailOrdersTagsAndRefs(t *testing.T) {
	t.Run("it returns the tags and refs sorted, as the detail document lists them", func(t *testing.T) {
		at := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		store := openListStore(t, []task.Task{{
			ID: "tick-e00001", Title: "Unsorted", Status: task.StatusOpen, Priority: 2,
			Tags: []string{"zeta", "alpha", "mid"}, Refs: []string{"b-ref", "a-ref"},
			Created: at, Updated: at,
		}})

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
		store := openListStore(t, []task.Task{{
			ID: "tick-f00001", Title: "Orphan", Status: task.StatusOpen, Priority: 2,
			Parent: "tick-f0000a", BlockedBy: []task.ID{"tick-f0000b"},
			Created: at, Updated: at,
		}})

		d := detailOf(t, store, "tick-f00001")
		if d.Task.Parent != "tick-f0000a" || d.ParentTitle != "" {
			t.Errorf("Parent = %q, ParentTitle = %q, want %q and no title", d.Task.Parent, d.ParentTitle, "tick-f0000a")
		}
		if !slices.Equal(d.Task.BlockedBy, []task.ID{"tick-f0000b"}) || len(d.BlockedBy) != 0 {
			t.Errorf("Task.BlockedBy = %v, BlockedBy = %+v, want the ID kept and no blocker row", d.Task.BlockedBy, d.BlockedBy)
		}
	})
}
