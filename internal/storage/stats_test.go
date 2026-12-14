package storage

import (
	"testing"

	"github.com/leeovery/tick/internal/task"
)

func TestStoreStats(t *testing.T) {
	t.Run("it counts the tasks in all, by status, by priority, ready and blocked", func(t *testing.T) {
		store := openListStore(t, listWorld())

		got, err := store.Stats(t.Context())
		if err != nil {
			t.Fatalf("Stats returned error: %v", err)
		}
		want := Stats{
			Total:      25,
			Open:       15,
			InProgress: 4,
			Done:       4,
			Cancelled:  2,
			Ready:      9,
			Blocked:    10,
			ByPriority: [task.PriorityMax + 1]int{1, 2, 5, 4, 13},
		}
		if got != want {
			t.Errorf("Stats = %+v, want %+v", got, want)
		}
	})

	t.Run("it counts as ready and blocked what the ready and blocked lists list", func(t *testing.T) {
		store := openListStore(t, listWorld())

		got, err := store.Stats(t.Context())
		if err != nil {
			t.Fatalf("Stats returned error: %v", err)
		}
		if ready := listIDs(t, store, ListFilter{View: ListViewReady}); got.Ready != len(ready) {
			t.Errorf("Ready = %d, want %d, the ready list's length", got.Ready, len(ready))
		}
		if blocked := listIDs(t, store, ListFilter{View: ListViewBlocked}); got.Blocked != len(blocked) {
			t.Errorf("Blocked = %d, want %d, the blocked list's length", got.Blocked, len(blocked))
		}
	})

	t.Run("it counts nothing in an empty store", func(t *testing.T) {
		store := openListStore(t, nil)

		got, err := store.Stats(t.Context())
		if err != nil {
			t.Fatalf("Stats returned error: %v", err)
		}
		if got != (Stats{}) {
			t.Errorf("Stats = %+v, want zero", got)
		}
	})
}
