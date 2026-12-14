package storage

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

// listWorld is a project holding every shape a list filter tells apart:
//
//	a00001 Epic        open p1 feature [backend]       children a00002, a00003  blocked: live children
//	a00002 Login       open p2 bug     [backend api]   child a00004 (done)      ready
//	a00003 Search      in_progress p2 feature [frontend]                        ready
//	a00004 Form        done p3 task    [api]           under a00002
//	a00005 Deploy      open p0 chore   blocked by a00006                        blocked: open blocker
//	a00006 Infra       open p2 (no type)                                        ready
//	a00007 Gated epic  open p2         blocked by a00006, children a00008, a00012  blocked: open blocker
//	a00008 Under gated open p2         under a00007                             blocked: parent's blocker
//	a00009 Old         cancelled p4
//	a00010 Unblocked   open p3         blocked by a00004 (done)                 ready
//	a00011 Deep        open p3         under a00012                             blocked: grandparent's blocker
//	a00012 Middle      open p3         under a00007, child a00011               blocked
//	a00013 Started     in_progress p1  blocked by a00006                        blocked: open blocker
//	a00014 Done held   done p4         blocked by a00006                        closed
//	a00015 Dropped held cancelled p4   blocked by a00006                        closed
//	a00016 Done gated  done p4         under a00007                             closed
//	a00017 Closed epic done p4         child a00018                             closed
//	a00018 Live child  open p4         under a00017                             ready
//	a00019 Past dropped open p4        blocked by a00009 (cancelled)            ready
//	a00020 Dropped gate open p4        blocked by a00009, child a00021          blocked: live child
//	a00021 Under dropped open p4       under a00020                             ready
//	a00022 Done gate   open p4         blocked by a00004 (done), child a00023   blocked: live child
//	a00023 Under done  open p4         under a00022                             ready
//	a00024 Busy epic   in_progress p4  child a00025                             blocked: in-progress child
//	a00025 Busy child  in_progress p4  under a00024                             ready
func listWorld() []task.Task {
	at := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
	sec := func(n int) time.Time { return at.Add(time.Duration(n) * time.Second) }
	return []task.Task{
		tasktest.New(
			"tick-a00001",
			tasktest.Titled("Epic"),
			tasktest.Prioritised(1),
			tasktest.OfType(task.TypeFeature),
			tasktest.Tagged("backend"),
			tasktest.CreatedAt(sec(0)),
		),
		tasktest.New(
			"tick-a00002",
			tasktest.Titled("Login"),
			tasktest.OfType(task.TypeBug),
			tasktest.ChildOf("tick-a00001"),
			tasktest.Tagged("api", "backend"),
			tasktest.CreatedAt(sec(1)),
		),
		tasktest.New(
			"tick-a00003",
			tasktest.Titled("Search"),
			tasktest.InProgress(),
			tasktest.OfType(task.TypeFeature),
			tasktest.ChildOf("tick-a00001"),
			tasktest.Tagged("frontend"),
			tasktest.CreatedAt(sec(2)),
		),
		tasktest.New(
			"tick-a00004",
			tasktest.Titled("Form"),
			tasktest.Done(),
			tasktest.Prioritised(3),
			tasktest.OfType(task.TypeTask),
			tasktest.ChildOf("tick-a00002"),
			tasktest.Tagged("api"),
			tasktest.CreatedAt(sec(3)),
		),
		tasktest.New(
			"tick-a00005",
			tasktest.Titled("Deploy"),
			tasktest.Prioritised(0),
			tasktest.OfType(task.TypeChore),
			tasktest.BlockedBy("tick-a00006"),
			tasktest.CreatedAt(sec(4)),
		),
		tasktest.New("tick-a00006", tasktest.Titled("Infra"), tasktest.CreatedAt(sec(5))),
		tasktest.New(
			"tick-a00007",
			tasktest.Titled("Gated epic"),
			tasktest.BlockedBy("tick-a00006"),
			tasktest.CreatedAt(sec(6)),
		),
		tasktest.New(
			"tick-a00008",
			tasktest.Titled("Under gated"),
			tasktest.ChildOf("tick-a00007"),
			tasktest.CreatedAt(sec(7)),
		),
		tasktest.New(
			"tick-a00009",
			tasktest.Titled("Old"),
			tasktest.Cancelled(),
			tasktest.Prioritised(4),
			tasktest.CreatedAt(sec(8)),
		),
		tasktest.New(
			"tick-a00010",
			tasktest.Titled("Unblocked"),
			tasktest.Prioritised(3),
			tasktest.BlockedBy("tick-a00004"),
			tasktest.CreatedAt(sec(9)),
		),
		tasktest.New(
			"tick-a00011",
			tasktest.Titled("Deep"),
			tasktest.Prioritised(3),
			tasktest.ChildOf("tick-a00012"),
			tasktest.CreatedAt(sec(10)),
		),
		tasktest.New(
			"tick-a00012",
			tasktest.Titled("Middle"),
			tasktest.Prioritised(3),
			tasktest.ChildOf("tick-a00007"),
			tasktest.CreatedAt(sec(11)),
		),
		tasktest.New(
			"tick-a00013",
			tasktest.Titled("Started"),
			tasktest.InProgress(),
			tasktest.Prioritised(1),
			tasktest.BlockedBy("tick-a00006"),
			tasktest.CreatedAt(sec(12)),
		),
		tasktest.New(
			"tick-a00014",
			tasktest.Titled("Done held"),
			tasktest.Done(),
			tasktest.Prioritised(4),
			tasktest.BlockedBy("tick-a00006"),
			tasktest.CreatedAt(sec(13)),
		),
		tasktest.New(
			"tick-a00015",
			tasktest.Titled("Dropped held"),
			tasktest.Cancelled(),
			tasktest.Prioritised(4),
			tasktest.BlockedBy("tick-a00006"),
			tasktest.CreatedAt(sec(14)),
		),
		tasktest.New(
			"tick-a00016",
			tasktest.Titled("Done gated"),
			tasktest.Done(),
			tasktest.Prioritised(4),
			tasktest.ChildOf("tick-a00007"),
			tasktest.CreatedAt(sec(15)),
		),
		tasktest.New(
			"tick-a00017",
			tasktest.Titled("Closed epic"),
			tasktest.Done(),
			tasktest.Prioritised(4),
			tasktest.CreatedAt(sec(16)),
		),
		tasktest.New(
			"tick-a00018",
			tasktest.Titled("Live child"),
			tasktest.Prioritised(4),
			tasktest.ChildOf("tick-a00017"),
			tasktest.CreatedAt(sec(17)),
		),
		tasktest.New(
			"tick-a00019",
			tasktest.Titled("Past dropped"),
			tasktest.Prioritised(4),
			tasktest.BlockedBy("tick-a00009"),
			tasktest.CreatedAt(sec(18)),
		),
		tasktest.New(
			"tick-a00020",
			tasktest.Titled("Dropped gate"),
			tasktest.Prioritised(4),
			tasktest.BlockedBy("tick-a00009"),
			tasktest.CreatedAt(sec(19)),
		),
		tasktest.New(
			"tick-a00021",
			tasktest.Titled("Under dropped"),
			tasktest.Prioritised(4),
			tasktest.ChildOf("tick-a00020"),
			tasktest.CreatedAt(sec(20)),
		),
		tasktest.New(
			"tick-a00022",
			tasktest.Titled("Done gate"),
			tasktest.Prioritised(4),
			tasktest.BlockedBy("tick-a00004"),
			tasktest.CreatedAt(sec(21)),
		),
		tasktest.New(
			"tick-a00023",
			tasktest.Titled("Under done"),
			tasktest.Prioritised(4),
			tasktest.ChildOf("tick-a00022"),
			tasktest.CreatedAt(sec(22)),
		),
		tasktest.New(
			"tick-a00024",
			tasktest.Titled("Busy epic"),
			tasktest.InProgress(),
			tasktest.Prioritised(4),
			tasktest.CreatedAt(sec(23)),
		),
		tasktest.New(
			"tick-a00025",
			tasktest.Titled("Busy child"),
			tasktest.InProgress(),
			tasktest.Prioritised(4),
			tasktest.ChildOf("tick-a00024"),
			tasktest.CreatedAt(sec(24)),
		),
	}
}

// openListStore opens a store over tasks, closed when the test ends.
func openListStore(t *testing.T, tasks []task.Task) *Store {
	t.Helper()
	store, err := NewStore(setupTickDirWithTasks(t, tasks))
	if err != nil {
		t.Fatalf("NewStore returned error: %v", err)
	}
	t.Cleanup(store.Close)
	return store
}

// listIDs returns the IDs store.List(t.Context(), f) lists, in order.
func listIDs(t *testing.T, store *Store, f ListFilter) []task.ID {
	t.Helper()
	summaries, err := store.List(t.Context(), f)
	if err != nil {
		t.Fatalf("List(%+v) returned error: %v", f, err)
	}
	ids := make([]task.ID, len(summaries))
	for i, s := range summaries {
		ids[i] = s.ID
	}
	return ids
}

func TestStoreList(t *testing.T) {
	store := openListStore(t, listWorld())

	tests := []struct {
		name   string
		filter ListFilter
		want   []task.ID
	}{
		{"it lists every task by priority then creation time with no filter", ListFilter{},
			[]task.ID{"tick-a00005", "tick-a00001", "tick-a00013", "tick-a00002", "tick-a00003", "tick-a00006", "tick-a00007", "tick-a00008", "tick-a00004", "tick-a00010", "tick-a00011", "tick-a00012",
				"tick-a00009", "tick-a00014", "tick-a00015", "tick-a00016", "tick-a00017", "tick-a00018", "tick-a00019", "tick-a00020", "tick-a00021", "tick-a00022", "tick-a00023", "tick-a00024", "tick-a00025"}},
		{"it keeps ready tasks, in-progress first: a closed or cancelled blocker, a closed parent and an ancestor's closed or cancelled blocker hold none", ListFilter{View: ListViewReady},
			[]task.ID{"tick-a00003", "tick-a00025", "tick-a00002", "tick-a00006", "tick-a00010", "tick-a00018", "tick-a00019", "tick-a00021", "tick-a00023"}},
		{"it keeps live blocked tasks: open blocker, open or in-progress child, ancestor's blocker", ListFilter{View: ListViewBlocked},
			[]task.ID{"tick-a00005", "tick-a00001", "tick-a00013", "tick-a00007", "tick-a00008", "tick-a00011", "tick-a00012", "tick-a00020", "tick-a00022", "tick-a00024"}},
		{"it keeps an in-progress task with an open blocker or an in-progress child as blocked", ListFilter{View: ListViewBlocked, Status: task.StatusInProgress},
			[]task.ID{"tick-a00013", "tick-a00024"}},
		{"it keeps only unblocked in-progress tasks as ready", ListFilter{View: ListViewReady, Status: task.StatusInProgress},
			[]task.ID{"tick-a00003", "tick-a00025"}},
		{"it lists no closed task as blocked, whatever holds it", ListFilter{View: ListViewBlocked, Status: task.StatusDone},
			nil},
		{"it lists no cancelled task as blocked, whatever holds it", ListFilter{View: ListViewBlocked, Status: task.StatusCancelled},
			nil},
		{"it holds back every descendant of a task with an open blocker", ListFilter{View: ListViewReady, Parent: "tick-a00007"},
			nil},
		{"it keeps one status", ListFilter{Status: task.StatusOpen},
			[]task.ID{"tick-a00005", "tick-a00001", "tick-a00002", "tick-a00006", "tick-a00007", "tick-a00008", "tick-a00010", "tick-a00011", "tick-a00012",
				"tick-a00018", "tick-a00019", "tick-a00020", "tick-a00021", "tick-a00022", "tick-a00023"}},
		{"it keeps one priority", ListFilter{Priority: new(task.Priority(2))},
			[]task.ID{"tick-a00002", "tick-a00003", "tick-a00006", "tick-a00007", "tick-a00008"}},
		{"it keeps priority zero apart from no priority filter", ListFilter{Priority: new(task.Priority(0))},
			[]task.ID{"tick-a00005"}},
		{"it keeps one type", ListFilter{Type: task.TypeBug},
			[]task.ID{"tick-a00002"}},
		{"it keeps tasks holding a tag", ListFilter{TagGroups: [][]string{{"backend"}}},
			[]task.ID{"tick-a00001", "tick-a00002"}},
		{"it keeps tasks holding every tag of a group", ListFilter{TagGroups: [][]string{{"backend", "api"}}},
			[]task.ID{"tick-a00002"}},
		{"it reads a tag repeated in a group as the tag once", ListFilter{TagGroups: [][]string{{"backend", "backend"}}},
			[]task.ID{"tick-a00001", "tick-a00002"}},
		{"it keeps tasks matching any group", ListFilter{TagGroups: [][]string{{"frontend"}, {"api"}}},
			[]task.ID{"tick-a00002", "tick-a00003", "tick-a00004"}},
		{"it keeps a parent's descendants at any depth and not the parent", ListFilter{Parent: "tick-a00001"},
			[]task.ID{"tick-a00002", "tick-a00003", "tick-a00004"}},
		{"it lists nothing under a parent with no children", ListFilter{Parent: "tick-a00004"},
			nil},
		{"it caps the list at the count", ListFilter{Count: new(2)},
			[]task.ID{"tick-a00005", "tick-a00001"}},
		{"it combines filters as AND", ListFilter{View: ListViewReady, Parent: "tick-a00001"},
			[]task.ID{"tick-a00003", "tick-a00002"}},
		{"it counts after filtering and ordering", ListFilter{View: ListViewBlocked, Priority: new(task.Priority(2)), Count: new(1)},
			[]task.ID{"tick-a00007"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := listIDs(t, store, tt.filter); !slices.Equal(got, tt.want) {
				t.Errorf("List(%+v) = %v, want %v", tt.filter, got, tt.want)
			}
		})
	}
}

func TestStoreListRefusesACountBelowOne(t *testing.T) {
	store := openListStore(t, listWorld())

	for _, count := range []int{0, -1} {
		t.Run(fmt.Sprintf("it refuses a count of %d", count), func(t *testing.T) {
			got, err := store.List(t.Context(), ListFilter{Count: new(count)})
			want := fmt.Sprintf("invalid list count %d: must be 1 or more", count)
			if err == nil || err.Error() != want {
				t.Fatalf("List(Count: %d) = %v, %v; want error %q", count, got, err, want)
			}
		})
	}
}

func TestStoreListRefusesAnUnknownView(t *testing.T) {
	t.Run("it refuses a view it doesn't know rather than list every task", func(t *testing.T) {
		store := openListStore(t, listWorld())

		got, err := store.List(t.Context(), ListFilter{View: ListViewBlocked + 1})

		if want := "invalid list view ListView(3)"; err == nil || err.Error() != want {
			t.Errorf("List(View: 3) = %v, %v; want error %q", got, err, want)
		}
	})
}

func TestStoreListSummaries(t *testing.T) {
	t.Run("it fills each summary from its task, an untyped one with no type", func(t *testing.T) {
		store := openListStore(t, listWorld())

		got, err := store.List(t.Context(), ListFilter{Priority: new(task.Priority(2)), Count: new(4)})
		if err != nil {
			t.Fatalf("List returned error: %v", err)
		}
		want := []task.Summary{
			{ID: "tick-a00002", Title: "Login", Status: task.StatusOpen, Priority: 2, Type: task.TypeBug},
			{ID: "tick-a00003", Title: "Search", Status: task.StatusInProgress, Priority: 2, Type: task.TypeFeature},
			{ID: "tick-a00006", Title: "Infra", Status: task.StatusOpen, Priority: 2},
			{ID: "tick-a00007", Title: "Gated epic", Status: task.StatusOpen, Priority: 2},
		}
		if !slices.Equal(got, want) {
			t.Errorf("List = %+v, want %+v", got, want)
		}
	})
}

func TestStoreListOrder(t *testing.T) {
	t.Run("it breaks a creation-time tie by sequence, then by ID", func(t *testing.T) {
		at := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		store := openListStore(t, []task.Task{
			tasktest.New("tick-ccc001", tasktest.Titled("Second made"), tasktest.Sequenced(2), tasktest.CreatedAt(at)),
			tasktest.New("tick-ccc009", tasktest.Titled("First made"), tasktest.Sequenced(1), tasktest.CreatedAt(at)),
			tasktest.New(
				"tick-bbb009",
				tasktest.Titled("Same seq, later ID"),
				tasktest.Prioritised(3),
				tasktest.Sequenced(5),
				tasktest.CreatedAt(at),
			),
			tasktest.New(
				"tick-bbb001",
				tasktest.Titled("Same seq, earlier ID"),
				tasktest.Prioritised(3),
				tasktest.Sequenced(5),
				tasktest.CreatedAt(at),
			),
		})

		got := listIDs(t, store, ListFilter{})
		want := []task.ID{"tick-ccc009", "tick-ccc001", "tick-bbb001", "tick-bbb009"}
		if !slices.Equal(got, want) {
			t.Errorf("List = %v, want %v", got, want)
		}
	})
}

func TestStoreListUnderALoopedParent(t *testing.T) {
	t.Run("it leaves the parent out of its own descendants when a hand edit loops the parent chain", func(t *testing.T) {
		at := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		store := openListStore(t, []task.Task{
			tasktest.New(
				"tick-ddd001",
				tasktest.Titled("Loop start"),
				tasktest.ChildOf("tick-ddd002"),
				tasktest.CreatedAt(at),
			),
			tasktest.New(
				"tick-ddd002",
				tasktest.Titled("Loop end"),
				tasktest.ChildOf("tick-ddd001"),
				tasktest.CreatedAt(at),
			),
		})

		got := listIDs(t, store, ListFilter{Parent: "tick-ddd001"})
		want := []task.ID{"tick-ddd002"}
		if !slices.Equal(got, want) {
			t.Errorf("List = %v, want %v", got, want)
		}
	})
}

func TestReadyAndBlockedAgree(t *testing.T) {
	store := openListStore(t, listWorld())
	ready := listIDs(t, store, ListFilter{View: ListViewReady})
	blocked := listIDs(t, store, ListFilter{View: ListViewBlocked})

	t.Run("it splits the live tasks between ready and blocked, each in one", func(t *testing.T) {
		live := listIDs(t, store, ListFilter{Status: task.StatusOpen})
		live = append(live, listIDs(t, store, ListFilter{Status: task.StatusInProgress})...)

		split := slices.Concat(ready, blocked)
		slices.Sort(live)
		slices.Sort(split)
		if !slices.Equal(split, live) {
			t.Errorf("ready + blocked = %v, want the live tasks %v", split, live)
		}
	})

}
