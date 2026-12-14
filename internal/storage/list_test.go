package storage

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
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
		{ID: "tick-a00001", Title: "Epic", Status: task.StatusOpen, Priority: 1, Type: task.TypeFeature, Tags: []string{"backend"}, Created: sec(0), Updated: sec(0)},
		{ID: "tick-a00002", Title: "Login", Status: task.StatusOpen, Priority: 2, Type: task.TypeBug, Tags: []string{"api", "backend"}, Parent: "tick-a00001", Created: sec(1), Updated: sec(1)},
		{ID: "tick-a00003", Title: "Search", Status: task.StatusInProgress, Priority: 2, Type: task.TypeFeature, Tags: []string{"frontend"}, Parent: "tick-a00001", Created: sec(2), Updated: sec(2)},
		{ID: "tick-a00004", Title: "Form", Status: task.StatusDone, Priority: 3, Type: task.TypeTask, Tags: []string{"api"}, Parent: "tick-a00002", Created: sec(3), Updated: sec(3), Closed: new(sec(3))},
		{ID: "tick-a00005", Title: "Deploy", Status: task.StatusOpen, Priority: 0, Type: task.TypeChore, BlockedBy: []task.ID{"tick-a00006"}, Created: sec(4), Updated: sec(4)},
		{ID: "tick-a00006", Title: "Infra", Status: task.StatusOpen, Priority: 2, Created: sec(5), Updated: sec(5)},
		{ID: "tick-a00007", Title: "Gated epic", Status: task.StatusOpen, Priority: 2, BlockedBy: []task.ID{"tick-a00006"}, Created: sec(6), Updated: sec(6)},
		{ID: "tick-a00008", Title: "Under gated", Status: task.StatusOpen, Priority: 2, Parent: "tick-a00007", Created: sec(7), Updated: sec(7)},
		{ID: "tick-a00009", Title: "Old", Status: task.StatusCancelled, Priority: 4, Created: sec(8), Updated: sec(8), Closed: new(sec(8))},
		{ID: "tick-a00010", Title: "Unblocked", Status: task.StatusOpen, Priority: 3, BlockedBy: []task.ID{"tick-a00004"}, Created: sec(9), Updated: sec(9)},
		{ID: "tick-a00011", Title: "Deep", Status: task.StatusOpen, Priority: 3, Parent: "tick-a00012", Created: sec(10), Updated: sec(10)},
		{ID: "tick-a00012", Title: "Middle", Status: task.StatusOpen, Priority: 3, Parent: "tick-a00007", Created: sec(11), Updated: sec(11)},
		{ID: "tick-a00013", Title: "Started", Status: task.StatusInProgress, Priority: 1, BlockedBy: []task.ID{"tick-a00006"}, Created: sec(12), Updated: sec(12)},
		{ID: "tick-a00014", Title: "Done held", Status: task.StatusDone, Priority: 4, BlockedBy: []task.ID{"tick-a00006"}, Created: sec(13), Updated: sec(13), Closed: new(sec(13))},
		{ID: "tick-a00015", Title: "Dropped held", Status: task.StatusCancelled, Priority: 4, BlockedBy: []task.ID{"tick-a00006"}, Created: sec(14), Updated: sec(14), Closed: new(sec(14))},
		{ID: "tick-a00016", Title: "Done gated", Status: task.StatusDone, Priority: 4, Parent: "tick-a00007", Created: sec(15), Updated: sec(15), Closed: new(sec(15))},
		{ID: "tick-a00017", Title: "Closed epic", Status: task.StatusDone, Priority: 4, Created: sec(16), Updated: sec(16), Closed: new(sec(16))},
		{ID: "tick-a00018", Title: "Live child", Status: task.StatusOpen, Priority: 4, Parent: "tick-a00017", Created: sec(17), Updated: sec(17)},
		{ID: "tick-a00019", Title: "Past dropped", Status: task.StatusOpen, Priority: 4, BlockedBy: []task.ID{"tick-a00009"}, Created: sec(18), Updated: sec(18)},
		{ID: "tick-a00020", Title: "Dropped gate", Status: task.StatusOpen, Priority: 4, BlockedBy: []task.ID{"tick-a00009"}, Created: sec(19), Updated: sec(19)},
		{ID: "tick-a00021", Title: "Under dropped", Status: task.StatusOpen, Priority: 4, Parent: "tick-a00020", Created: sec(20), Updated: sec(20)},
		{ID: "tick-a00022", Title: "Done gate", Status: task.StatusOpen, Priority: 4, BlockedBy: []task.ID{"tick-a00004"}, Created: sec(21), Updated: sec(21)},
		{ID: "tick-a00023", Title: "Under done", Status: task.StatusOpen, Priority: 4, Parent: "tick-a00022", Created: sec(22), Updated: sec(22)},
		{ID: "tick-a00024", Title: "Busy epic", Status: task.StatusInProgress, Priority: 4, Created: sec(23), Updated: sec(23)},
		{ID: "tick-a00025", Title: "Busy child", Status: task.StatusInProgress, Priority: 4, Parent: "tick-a00024", Created: sec(24), Updated: sec(24)},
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
			{ID: "tick-ccc001", Title: "Second made", Status: task.StatusOpen, Priority: 2, Seq: 2, Created: at, Updated: at},
			{ID: "tick-ccc009", Title: "First made", Status: task.StatusOpen, Priority: 2, Seq: 1, Created: at, Updated: at},
			{ID: "tick-bbb009", Title: "Same seq, later ID", Status: task.StatusOpen, Priority: 3, Seq: 5, Created: at, Updated: at},
			{ID: "tick-bbb001", Title: "Same seq, earlier ID", Status: task.StatusOpen, Priority: 3, Seq: 5, Created: at, Updated: at},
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
			{ID: "tick-ddd001", Title: "Loop start", Status: task.StatusOpen, Priority: 2, Parent: "tick-ddd002", Created: at, Updated: at},
			{ID: "tick-ddd002", Title: "Loop end", Status: task.StatusOpen, Priority: 2, Parent: "tick-ddd001", Created: at, Updated: at},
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
