package cli

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/leeovery/tick/internal/storage/storagetest"
	"github.com/leeovery/tick/internal/task"
)

// createTaskID runs tick create with title and returns the new task's ID.
func createTaskID(t *testing.T, dir, tickDir, title string) string {
	t.Helper()
	runTickOK(t, dir, "create", title)
	for _, tk := range readPersistedTasks(t, tickDir) {
		if tk.Title == title {
			return string(tk.ID)
		}
	}
	t.Fatalf("created task %q not found in tasks.jsonl", title)
	return ""
}

// persistedSeqs maps each task ID to the seq its tasks.jsonl record carries,
// 0 where it carries none.
func persistedSeqs(t *testing.T, tickDir string) map[string]int {
	t.Helper()
	seqs := map[string]int{}
	for _, record := range rawRecords(t, tickDir) {
		seqs[record.ID] = record.Seq
	}
	return seqs
}

// cachedSeq is the creation sequence the project's cache holds for the task
// id.
func cachedSeq(t *testing.T, tickDir, id string) int {
	t.Helper()
	seq, ok := storagetest.CachedSeqs(t, filepath.Join(tickDir, "cache.db"))[task.ID(id)]
	if !ok {
		t.Fatalf("cache.db holds no task %s", id)
	}
	return seq
}

func assertUniqueSeqs(t *testing.T, records []storedRecord) {
	t.Helper()
	seen := map[int]string{}
	for _, record := range records {
		if other, ok := seen[record.Seq]; ok {
			t.Errorf("tasks %s and %s share sequence %d", other, record.ID, record.Seq)
		}
		seen[record.Seq] = record.ID
	}
}

func TestCreateAssignsSequence(t *testing.T) {
	t.Run("it numbers successive creates 1, 2, 3 in an empty project", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		for _, title := range []string{"first", "second", "third"} {
			createTaskID(t, dir, tickDir, title)
		}

		var titles []string
		for _, tk := range readPersistedTasks(t, tickDir) {
			titles = append(titles, tk.Title)
		}
		if !slices.Equal(titles, []string{"first", "second", "third"}) {
			t.Fatalf("tasks.jsonl titles = %v, want %v", titles, []string{"first", "second", "third"})
		}
		if seqs := rawSeqs(t, tickDir); !slices.Equal(seqs, []int{1, 2, 3}) {
			t.Errorf("tasks.jsonl seqs = %v, want [1 2 3]", seqs)
		}
	})

	t.Run("it numbers one above the highest sequence, not the last line or the count", func(t *testing.T) {
		dir, tickDir := setupRawProject(t,
			seqLine("tick-aaa111", "three", "", 3),
			seqLine("tick-bbb222", "seven", "", 7),
			seqLine("tick-ccc333", "five", "", 5),
		)

		id := createTaskID(t, dir, tickDir, "new")

		if got := persistedSeqs(t, tickDir)[id]; got != 8 {
			t.Errorf("created task's seq = %d, want 8", got)
		}
	})

	t.Run("it creates a task at one below the largest int", func(t *testing.T) {
		dir, tickDir := setupRawProject(t, seqLine("tick-aaa111", "top", "", math.MaxInt-2))

		id := createTaskID(t, dir, tickDir, "new")

		if got := persistedSeqs(t, tickDir)[id]; got != math.MaxInt-1 {
			t.Errorf("created task's seq = %d, want %d", got, math.MaxInt-1)
		}
	})

	t.Run("it refuses a create whose sequence would be the largest int, writing nothing", func(t *testing.T) {
		dir, tickDir := setupRawProject(t, seqLine("tick-aaa111", "top", "", math.MaxInt-1))
		before, err := os.ReadFile(filepath.Join(tickDir, "tasks.jsonl"))
		if err != nil {
			t.Fatalf("failed to read tasks.jsonl: %v", err)
		}

		_, stderr, exitCode := runTick(t, dir, "create", "new")

		if exitCode != 1 {
			t.Errorf("create exit code = %d, want 1", exitCode)
		}
		wantErr := fmt.Sprintf("Error: seq %d on task tick-aaa111 leaves no sequence for a new task\n", math.MaxInt-1)
		if stderr != wantErr {
			t.Errorf("create stderr = %q, want %q", stderr, wantErr)
		}
		after, err := os.ReadFile(filepath.Join(tickDir, "tasks.jsonl"))
		if err != nil {
			t.Fatalf("failed to read tasks.jsonl: %v", err)
		}
		if !bytes.Equal(after, before) {
			t.Errorf("tasks.jsonl changed:\nbefore %s\nafter  %s", before, after)
		}
	})

	t.Run("it keeps a created task's sequence through remove, update, create and rebuild", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		otherID := createTaskID(t, dir, tickDir, "other")
		keptID := createTaskID(t, dir, tickDir, "kept")
		const wantSeq = 2

		assertKept := func(step string) {
			t.Helper()
			if got := persistedSeqs(t, tickDir)[keptID]; got != wantSeq {
				t.Errorf("after %s: tasks.jsonl seq = %d, want %d", step, got, wantSeq)
			}
			if got := cachedSeq(t, tickDir, keptID); got != wantSeq {
				t.Errorf("after %s: cache seq = %d, want %d", step, got, wantSeq)
			}
		}

		assertKept("create")
		runTickOK(t, dir, "remove", otherID, "--force")
		assertKept("remove")
		runTickOK(t, dir, "update", keptID, "--title", "kept renamed")
		assertKept("update")
		createTaskID(t, dir, tickDir, "later-1")
		createTaskID(t, dir, tickDir, "later-2")
		assertKept("further creates")
		runTickOK(t, dir, "rebuild")
		assertKept("rebuild")
	})

	t.Run("it reuses a removed highest sequence without duplicating one", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		idA := createTaskID(t, dir, tickDir, "A")
		idB := createTaskID(t, dir, tickDir, "B")
		idC := createTaskID(t, dir, tickDir, "C")

		seqs := persistedSeqs(t, tickDir)
		if got := []int{seqs[idA], seqs[idB], seqs[idC]}; !slices.Equal(got, []int{1, 2, 3}) {
			t.Fatalf("A, B, C seqs = %v, want [1 2 3]", got)
		}

		runTickOK(t, dir, "remove", idC, "--force")
		idD := createTaskID(t, dir, tickDir, "D")

		if got := persistedSeqs(t, tickDir)[idD]; got != 3 {
			t.Errorf("seq after removing C = %d, want 3", got)
		}
		assertUniqueSeqs(t, rawRecords(t, tickDir))
	})

	t.Run("it lists same-second same-priority creates in creation order", func(t *testing.T) {
		// IDs are random and creation reads the wall clock: retry until the
		// batch shares one second and its IDs are not already ascending.
		const batchSize = 5
		const maxAttempts = 20
		for range maxAttempts {
			dir, tickDir := setupTickProject(t)
			var created []string
			for i := range batchSize {
				created = append(created, createTaskID(t, dir, tickDir, "step-"+strconv.Itoa(i+1)))
			}
			if !sameCreatedSecond(readPersistedTasks(t, tickDir)) || slices.IsSorted(created) {
				continue
			}

			assertIDOrder(t, listedIDs(t, dir, "list"), created)
			return
		}
		t.Fatalf("no batch of %d creates tied on one second with non-ascending IDs in %d attempts", batchSize, maxAttempts)
	})
}

func sameCreatedSecond(tasks []task.Task) bool {
	for _, tk := range tasks {
		if !tk.Created.Equal(tasks[0].Created) {
			return false
		}
	}
	return true
}
