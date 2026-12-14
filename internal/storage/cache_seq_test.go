package storage

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

// cachedSeqs reads the creation sequence the project's cache.db holds for
// each task.
func cachedSeqs(t *testing.T, tickDir string) map[task.ID]int {
	t.Helper()
	seqs := map[task.ID]int{}
	for id, values := range cachedRows[int](t, tickDir, `SELECT id, seq FROM tasks`) {
		seqs[id] = values[0]
	}
	return seqs
}

// storedSeqs reads the creation sequence each task in the project's
// tasks.jsonl carries, as the store reads it.
func storedSeqs(t *testing.T, tickDir string) map[task.ID]int {
	t.Helper()
	tasks, err := ReadJSONL(filepath.Join(tickDir, "tasks.jsonl"))
	if err != nil {
		t.Fatalf("ReadJSONL error = %v", err)
	}
	seqs := map[task.ID]int{}
	for _, tk := range tasks {
		seqs[tk.ID] = tk.Seq
	}
	return seqs
}

// seqRecord is one tasks.jsonl line for id, its seq field as seqField gives
// it: empty for none.
func seqRecord(id, seqField string) string {
	return `{"id":"` + id + `","title":"T","status":"open","priority":2,` + seqField +
		`"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
}

func TestStoreCachesTheSequencesItNumbersOnRead(t *testing.T) {
	// Merge shape: a, b, c at 1–3, then x and y with none, then d and e at 4
	// and 5.
	merge := []string{
		seqRecord("tick-a00007", `"seq":1,`), seqRecord("tick-a00006", `"seq":2,`), seqRecord("tick-a00005", `"seq":3,`),
		seqRecord("tick-a00002", ""), seqRecord("tick-a00001", ""),
		seqRecord("tick-a00004", `"seq":4,`), seqRecord("tick-a00003", `"seq":5,`),
	}
	tests := []struct {
		name  string
		lines []string
		want  map[task.ID]int
	}{
		{
			name: "a newest unnumbered record above records numbered past their line positions",
			lines: []string{
				seqRecord("tick-d00004", `"seq":5,`), seqRecord("tick-c00003", `"seq":6,`),
				seqRecord("tick-b00002", `"seq":7,`), seqRecord("tick-a00001", ""),
			},
			want: map[task.ID]int{"tick-d00004": 5, "tick-c00003": 6, "tick-b00002": 7, "tick-a00001": 8},
		},
		{
			name:  "a merge's unnumbered records above every carried sequence",
			lines: merge,
			want: map[task.ID]int{
				"tick-a00007": 1, "tick-a00006": 2, "tick-a00005": 3, "tick-a00004": 4,
				"tick-a00003": 5, "tick-a00002": 6, "tick-a00001": 7,
			},
		},
		{
			name:  "unnumbered records in record order across blank lines",
			lines: []string{seqRecord("tick-c00003", ""), "", seqRecord("tick-b00002", ""), "", "", seqRecord("tick-a00001", "")},
			want:  map[task.ID]int{"tick-c00003": 1, "tick-b00002": 2, "tick-a00001": 3},
		},
		{
			name:  "a seq of 0 as an absent one",
			lines: []string{seqRecord("tick-a00007", `"seq":0,`), seqRecord("tick-a00006", `"seq":2,`), seqRecord("tick-a00005", `"seq":0,`)},
			want:  map[task.ID]int{"tick-a00007": 3, "tick-a00006": 2, "tick-a00005": 4},
		},
		{
			name:  "absent seqs",
			lines: []string{seqRecord("tick-a00007", ""), seqRecord("tick-a00006", `"seq":2,`), seqRecord("tick-a00005", "")},
			want:  map[task.ID]int{"tick-a00007": 3, "tick-a00006": 2, "tick-a00005": 4},
		},
	}
	acts := []struct {
		name string
		run  func(context.Context, *Store) error
	}{
		{"a list", func(ctx context.Context, s *Store) error {
			_, err := s.List(ctx, ListFilter{View: ListViewAll})
			return err
		}},
		{"a rebuild", func(ctx context.Context, s *Store) error {
			_, err := s.Rebuild(ctx)
			return err
		}},
	}
	for _, tt := range tests {
		for _, act := range acts {
			t.Run("it caches "+tt.name+" on "+act.name, func(t *testing.T) {
				tickDir := setupTickDir(t)
				content := strings.Join(tt.lines, "\n") + "\n"
				if err := os.WriteFile(filepath.Join(tickDir, "tasks.jsonl"), []byte(content), 0644); err != nil {
					t.Fatalf("write tasks.jsonl: %v", err)
				}
				store, err := NewStore(tickDir)
				if err != nil {
					t.Fatalf("NewStore error = %v", err)
				}
				defer store.Close()

				if err := act.run(t.Context(), store); err != nil {
					t.Fatalf("%s error = %v", act.name, err)
				}

				if got := cachedSeqs(t, tickDir); !maps.Equal(got, tt.want) {
					t.Errorf("cached seqs after %s = %v, want %v", act.name, got, tt.want)
				}
			})
		}
	}
}

func TestStoreKeepsTheCachedSequenceThroughWrites(t *testing.T) {
	tickDir := setupTickDir(t)
	store, err := NewStore(tickDir)
	if err != nil {
		t.Fatalf("NewStore error = %v", err)
	}
	defer store.Close()
	write := func(step string, fn func([]task.Task) []task.Task) {
		t.Helper()
		if err := store.Mutate(t.Context(), func(tasks []task.Task) ([]task.Task, error) { return fn(tasks), nil }); err != nil {
			t.Fatalf("Mutate (%s) error = %v", step, err)
		}
	}
	assertCacheMatchesStore := func(step string) {
		t.Helper()
		if got, want := cachedSeqs(t, tickDir), storedSeqs(t, tickDir); !maps.Equal(got, want) {
			t.Errorf("after %s: cached seqs = %v, want those tasks.jsonl holds, %v", step, got, want)
		}
	}
	appendTask := func(id task.ID) func([]task.Task) []task.Task {
		return func(tasks []task.Task) []task.Task { return append(tasks, tasktest.New(id)) }
	}

	write("create", appendTask("tick-aaa111"))
	write("create", appendTask("tick-bbb222"))
	assertCacheMatchesStore("creates")
	write("remove", func(tasks []task.Task) []task.Task {
		return slices.DeleteFunc(tasks, func(tk task.Task) bool { return tk.ID == "tick-aaa111" })
	})
	assertCacheMatchesStore("remove")
	write("update", func(tasks []task.Task) []task.Task {
		tasks[0].Title = "renamed"
		return tasks
	})
	assertCacheMatchesStore("update")
	write("create", appendTask("tick-ccc333"))
	write("create", appendTask("tick-ddd444"))
	assertCacheMatchesStore("further creates")
	if _, err := store.Rebuild(t.Context()); err != nil {
		t.Fatalf("Rebuild error = %v", err)
	}
	assertCacheMatchesStore("rebuild")

	if want := map[task.ID]int{"tick-bbb222": 2, "tick-ccc333": 3, "tick-ddd444": 4}; !maps.Equal(storedSeqs(t, tickDir), want) {
		t.Errorf("tasks.jsonl seqs = %v, want %v", storedSeqs(t, tickDir), want)
	}
}

func TestStoreCachesTheSequencesAMutationNumbers(t *testing.T) {
	tickDir := setupTickDir(t)
	store, err := NewStore(tickDir)
	if err != nil {
		t.Fatalf("NewStore error = %v", err)
	}
	defer store.Close()
	// Merge shape: a, b, c at 1–3, then x and y with none, then d and e at 4
	// and 5.
	merged := []task.Task{
		tasktest.New("tick-a00007", tasktest.Sequenced(1)),
		tasktest.New("tick-a00006", tasktest.Sequenced(2)),
		tasktest.New("tick-a00005", tasktest.Sequenced(3)),
		tasktest.New("tick-a00002"),
		tasktest.New("tick-a00001"),
		tasktest.New("tick-a00004", tasktest.Sequenced(4)),
		tasktest.New("tick-a00003", tasktest.Sequenced(5)),
	}

	if err := store.Mutate(t.Context(), func([]task.Task) ([]task.Task, error) { return merged, nil }); err != nil {
		t.Fatalf("Mutate error = %v", err)
	}

	want := map[task.ID]int{
		"tick-a00007": 1, "tick-a00006": 2, "tick-a00005": 3, "tick-a00004": 4,
		"tick-a00003": 5, "tick-a00002": 6, "tick-a00001": 7,
	}
	if got := cachedSeqs(t, tickDir); !maps.Equal(got, want) {
		t.Errorf("cached seqs after a merge-shaped mutation = %v, want %v", got, want)
	}
}
