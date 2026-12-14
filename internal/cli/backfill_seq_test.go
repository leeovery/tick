package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/storage"
)

// bareLine renders one stored task record with no seq field, created and
// updated at sameSecond with priority 2.
func bareLine(id, title string) string {
	return `{"id":"` + id + `","title":"` + title + `","status":"open","priority":2,"created":"` +
		sameSecond + `","updated":"` + sameSecond + `"}`
}

// storedRecord is the identity and sequence one tasks.jsonl record carries on
// disk, Seq 0 where it carries none.
type storedRecord struct {
	ID  string `json:"id"`
	Seq int    `json:"seq"`
}

// rawRecords decodes each record in tasks.jsonl, in record order, without the
// read-time backfill.
func rawRecords(t *testing.T, tickDir string) []storedRecord {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(tickDir, "tasks.jsonl"))
	if err != nil {
		t.Fatalf("failed to read tasks.jsonl: %v", err)
	}
	var records []storedRecord
	for line := range strings.SplitSeq(string(data), "\n") {
		if line == "" {
			continue
		}
		var record storedRecord
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("failed to decode tasks.jsonl line %q: %v", line, err)
		}
		records = append(records, record)
	}
	return records
}

// rawSeqs returns the seq each record in tasks.jsonl carries on disk, in
// record order, 0 where the record carries none.
func rawSeqs(t *testing.T, tickDir string) []int {
	t.Helper()
	var seqs []int
	for _, record := range rawRecords(t, tickDir) {
		seqs = append(seqs, record.Seq)
	}
	return seqs
}

func assertSeqsFollowRecordOrder(t *testing.T, tickDir string) {
	t.Helper()
	seqs := rawSeqs(t, tickDir)
	for i, seq := range seqs {
		if seq == 0 {
			t.Errorf("tasks.jsonl record %d carries no seq; seqs = %v", i+1, seqs)
			return
		}
		if i > 0 && seq <= seqs[i-1] {
			t.Errorf("tasks.jsonl seqs = %v, want ascending in record order", seqs)
			return
		}
	}
}

// Merge shape: a, b, c at 1–3, then x and y with none, then d and e at 4 and
// 5. IDs descend through the expected order a, b, c, d, e, x, y.
const (
	mergeA = "tick-a00007"
	mergeB = "tick-a00006"
	mergeC = "tick-a00005"
	mergeD = "tick-a00004"
	mergeE = "tick-a00003"
	mergeX = "tick-a00002"
	mergeY = "tick-a00001"
)

func mergeShapeLines(t *testing.T) []string {
	t.Helper()
	return []string{
		fixtureTask{id: mergeA, title: "a", seq: 1}.line(t),
		fixtureTask{id: mergeB, title: "b", seq: 2}.line(t),
		fixtureTask{id: mergeC, title: "c", seq: 3}.line(t),
		bareLine(mergeX, "x"),
		bareLine(mergeY, "y"),
		fixtureTask{id: mergeD, title: "d", seq: 4}.line(t),
		fixtureTask{id: mergeE, title: "e", seq: 5}.line(t),
	}
}

var mergeShapeSeqs = map[string]int{
	mergeA: 1, mergeB: 2, mergeC: 3, mergeD: 4, mergeE: 5, mergeX: 6, mergeY: 7,
}

// Three records authored first, second, third; IDs descend, so ascending-ID
// order is the reverse of line order.
const (
	legacyFirstID  = "tick-c00003"
	legacySecondID = "tick-b00002"
	legacyThirdID  = "tick-a00001"
)

func legacyLines() []string {
	return []string{
		bareLine(legacyFirstID, "first"),
		bareLine(legacySecondID, "second"),
		bareLine(legacyThirdID, "third"),
	}
}

func TestBackfillSequence(t *testing.T) {
	t.Run("it lists a file with no sequences in line order through update, remove and create", func(t *testing.T) {
		dir, tickDir := setupRawProject(t, jsonlOf(legacyLines()...))

		assertIDOrder(t, "tick list IDs", listedIDs(t, dir, "list"), []string{legacyFirstID, legacySecondID, legacyThirdID})

		runTickOK(t, dir, "update", legacySecondID, "--title", "second renamed")
		assertIDOrder(t, "tick list IDs", listedIDs(t, dir, "list"), []string{legacyFirstID, legacySecondID, legacyThirdID})
		assertSeqsFollowRecordOrder(t, tickDir)

		runTickOK(t, dir, "remove", legacySecondID, "--force")
		assertIDOrder(t, "tick list IDs", listedIDs(t, dir, "list"), []string{legacyFirstID, legacyThirdID})
		assertSeqsFollowRecordOrder(t, tickDir)

		newID := createTaskID(t, dir, tickDir, "fourth")
		assertIDOrder(t, "tick list IDs", listedIDs(t, dir, "list"), []string{legacyFirstID, legacyThirdID, newID})
		assertSeqsFollowRecordOrder(t, tickDir)
	})

	t.Run("it leaves tasks.jsonl byte-identical on list", func(t *testing.T) {
		dir, tickDir := setupRawProject(t, jsonlOf(legacyLines()...))
		path := filepath.Join(tickDir, "tasks.jsonl")
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read tasks.jsonl: %v", err)
		}

		runTickOK(t, dir, "list")

		after, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("failed to read tasks.jsonl: %v", err)
		}
		if !bytes.Equal(before, after) {
			t.Errorf("tasks.jsonl changed on list:\n before = %q\n  after = %q", before, after)
		}
	})

	t.Run("it numbers a task created in a three-record file with no sequences 4", func(t *testing.T) {
		dir, tickDir := setupRawProject(t, jsonlOf(legacyLines()...))

		createTaskID(t, dir, tickDir, "new")

		seqs := rawSeqs(t, tickDir)
		if got := seqs[len(seqs)-1]; got != 4 {
			t.Errorf("new task seq = %d, want 4; seqs = %v", got, seqs)
		}
	})

	t.Run("it lists a newest unnumbered record after records numbered above their line positions", func(t *testing.T) {
		const newestID = "tick-a00001"
		dir, _ := setupRawProject(t, jsonlOf(
			fixtureTask{id: "tick-d00004", title: "one", seq: 5}.line(t),
			fixtureTask{id: "tick-c00003", title: "two", seq: 6}.line(t),
			fixtureTask{id: "tick-b00002", title: "three", seq: 7}.line(t),
			bareLine(newestID, "newest"),
		))

		assertIDOrder(t, "tick list IDs", listedIDs(t, dir, "list"), []string{"tick-d00004", "tick-c00003", "tick-b00002", newestID})
	})

	t.Run("it numbers a merge's unnumbered records above every carried sequence", func(t *testing.T) {
		dir, _ := setupRawProject(t, jsonlOf(mergeShapeLines(t)...))

		assertIDOrder(t, "tick list IDs", listedIDs(t, dir, "list"), []string{mergeA, mergeB, mergeC, mergeD, mergeE, mergeX, mergeY})
	})

	t.Run("it restores order to a file stripped of sequences with an appended record last", func(t *testing.T) {
		const appendedID = "tick-000001"
		dir, _ := setupRawProject(t, jsonlOf(append(legacyLines(), bareLine(appendedID, "appended"))...))

		assertIDOrder(t, "tick list IDs", listedIDs(t, dir, "list"), []string{legacyFirstID, legacySecondID, legacyThirdID, appendedID})
	})

	t.Run("it numbers by record order across blank lines", func(t *testing.T) {
		dir, tickDir := setupRawProject(t, jsonlOf(
			bareLine(legacyFirstID, "first"), "",
			bareLine(legacySecondID, "second"), "", "",
			bareLine(legacyThirdID, "third"),
		))

		assertIDOrder(t, "tick list IDs", listedIDs(t, dir, "list"), []string{legacyFirstID, legacySecondID, legacyThirdID})

		runTickOK(t, dir, "update", legacyFirstID, "--title", "first renamed")
		if got := rawSeqs(t, tickDir); len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 3 {
			t.Errorf("tasks.jsonl seqs = %v, want [1 2 3]", got)
		}
	})

	t.Run("it treats seq 0 exactly as an absent seq", func(t *testing.T) {
		zeroDir, _ := setupRawProject(t, jsonlOf(
			fixtureTask{id: mergeA, title: "a", seq: 0}.line(t),
			fixtureTask{id: mergeB, title: "b", seq: 2}.line(t),
			fixtureTask{id: mergeC, title: "c", seq: 0}.line(t),
		))
		bareDir, _ := setupRawProject(t, jsonlOf(
			bareLine(mergeA, "a"),
			fixtureTask{id: mergeB, title: "b", seq: 2}.line(t),
			bareLine(mergeC, "c"),
		))

		want := []string{mergeB, mergeA, mergeC}
		assertIDOrder(t, "tick list IDs", listedIDs(t, zeroDir, "list"), want)
		assertIDOrder(t, "tick list IDs", listedIDs(t, bareDir, "list"), want)
	})

	t.Run("it assigns the same sequences through ReadTasks, and the same order through rebuild and list", func(t *testing.T) {
		_, readTickDir := setupRawProject(t, jsonlOf(mergeShapeLines(t)...))
		store, err := storage.NewStore(readTickDir)
		if err != nil {
			t.Fatalf("NewStore returned error: %v", err)
		}
		defer store.Close()
		tasks, err := store.ReadTasks(t.Context())
		if err != nil {
			t.Fatalf("ReadTasks returned error: %v", err)
		}
		for _, tk := range tasks {
			if want := mergeShapeSeqs[string(tk.ID)]; tk.Seq != want {
				t.Errorf("ReadTasks seq for %s = %d, want %d", tk.ID, tk.Seq, want)
			}
		}

		mergeOrder := []string{mergeA, mergeB, mergeC, mergeD, mergeE, mergeX, mergeY}
		rebuildDir, _ := setupRawProject(t, jsonlOf(mergeShapeLines(t)...))
		runTickOK(t, rebuildDir, "rebuild")
		assertIDOrder(t, "tick list IDs", listedIDs(t, rebuildDir, "list"), mergeOrder)

		listDir, _ := setupRawProject(t, jsonlOf(mergeShapeLines(t)...))
		assertIDOrder(t, "tick list IDs", listedIDs(t, listDir, "list"), mergeOrder)
	})
}
