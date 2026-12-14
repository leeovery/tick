package cli

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const sameSecond = "2026-01-19T10:00:00Z"

// Authored P, step-1 … step-5; IDs descend, so ascending-ID order is the
// reverse of authoring order.
const (
	phaseParentID = "tick-f0000f"
	phaseStep1ID  = "tick-e00005"
	phaseStep2ID  = "tick-d00004"
	phaseStep3ID  = "tick-c00003"
	phaseStep4ID  = "tick-b00002"
	phaseStep5ID  = "tick-a00001"
)

var phaseStepIDs = []string{phaseStep1ID, phaseStep2ID, phaseStep3ID, phaseStep4ID, phaseStep5ID}

// phaseLines is a parent and five children sharing one creation second and
// one priority, written and sequenced in authoring order.
func phaseLines(t *testing.T) []string {
	t.Helper()
	lines := []string{fixtureTask{id: phaseParentID, title: "Phase P", seq: 1}.line(t)}
	for i, id := range phaseStepIDs {
		lines = append(lines, fixtureTask{id: id, title: "step-" + strconv.Itoa(i+1), parent: phaseParentID, seq: i + 2}.line(t))
	}
	return lines
}

func listedIDs(t *testing.T, dir string, args ...string) []string {
	t.Helper()
	doc := decodeToonDoc(t, runTickOK(t, dir, args...))
	var ids []string
	for _, row := range toonRows(t, doc, "tasks") {
		id, ok := row["id"].(string)
		if !ok {
			t.Fatalf("row id = %#v, want a string", row["id"])
		}
		ids = append(ids, id)
	}
	return ids
}

// assertIDOrder checks that got, the IDs of what names, are want, in order.
func assertIDOrder(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func TestSameSecondOrdering(t *testing.T) {
	t.Run("it lists same-second tasks in sequence order", func(t *testing.T) {
		dir, _ := setupRawProject(t, jsonlOf(phaseLines(t)...))

		want := append([]string{phaseParentID}, phaseStepIDs...)
		assertIDOrder(t, "tick list IDs", listedIDs(t, dir, "list"), want)
	})

	t.Run("it lists a parent's same-second children in sequence order", func(t *testing.T) {
		dir, _ := setupRawProject(t, jsonlOf(phaseLines(t)...))

		assertIDOrder(t, "tick list --parent "+phaseParentID+" IDs", listedIDs(t, dir, "list", "--parent", phaseParentID), phaseStepIDs)
	})

	t.Run("it returns the first-authored child for ready --count 1", func(t *testing.T) {
		dir, _ := setupRawProject(t, jsonlOf(phaseLines(t)...))

		got := listedIDs(t, dir, "ready", "--parent", phaseParentID, "--count", "1")
		assertIDOrder(t, "tick ready --parent "+phaseParentID+" --count 1 IDs", got, []string{phaseStep1ID})
	})

	t.Run("it orders by sequence against both line order and ID order", func(t *testing.T) {
		// Sequence order: first, second, third. Line order: third, first,
		// second. Ascending-ID order: second, third, first.
		const (
			firstID  = "tick-ccc333"
			secondID = "tick-aaa111"
			thirdID  = "tick-bbb222"
		)
		dir, _ := setupRawProject(t, jsonlOf(
			fixtureTask{id: thirdID, title: "third", seq: 3}.line(t),
			fixtureTask{id: firstID, title: "first", seq: 1}.line(t),
			fixtureTask{id: secondID, title: "second", seq: 2}.line(t),
		))

		assertIDOrder(t, "tick list IDs", listedIDs(t, dir, "list"), []string{firstID, secondID, thirdID})
	})
}

// hasKey reports whether key appears as an object key anywhere in v.
func hasKey(v any, key string) bool {
	switch val := v.(type) {
	case map[string]any:
		for k, child := range val {
			if k == key || hasKey(child, key) {
				return true
			}
		}
	case []any:
		for _, child := range val {
			if hasKey(child, key) {
				return true
			}
		}
	}
	return false
}

func TestSequenceNotSurfaced(t *testing.T) {
	t.Run("it carries no seq key in toon show output", func(t *testing.T) {
		dir, _ := setupRawProject(t, jsonlOf(phaseLines(t)...))

		doc := decodeToonDoc(t, runTickOK(t, dir, "show", phaseStep1ID))
		if hasKey(doc, "seq") {
			t.Errorf("toon show output carries a seq key: %v", doc)
		}
	})

	t.Run("it carries no seq key in JSON show output", func(t *testing.T) {
		dir, _ := setupRawProject(t, jsonlOf(phaseLines(t)...))

		stdout := runTickOK(t, dir, "--json", "show", phaseStep1ID)
		var doc any
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatalf("show --json output is not JSON: %v\n%s", err, stdout)
		}
		if hasKey(doc, "seq") {
			t.Errorf("JSON show output carries a seq key: %s", stdout)
		}
	})

	t.Run("it carries no seq line in pretty show output", func(t *testing.T) {
		dir, _ := setupRawProject(t, jsonlOf(phaseLines(t)...))

		stdout, stderr, code := runTick(t, dir, "--pretty", "show", phaseStep1ID)
		if code != 0 {
			t.Fatalf("tick --pretty show %s exit code = %d, want 0; stderr = %q", phaseStep1ID, code, stderr)
		}
		if strings.Contains(strings.ToLower(stdout), "seq") {
			t.Errorf("pretty show output mentions seq:\n%s", stdout)
		}
	})

	t.Run("it rejects seq as an unknown show field", func(t *testing.T) {
		dir, _ := setupRawProject(t, jsonlOf(phaseLines(t)...))

		_, stderr, code := runTick(t, dir, "show", phaseStep1ID, "--field", "seq")
		if code == 0 {
			t.Fatal("exit code = 0, want non-zero")
		}
		want := "Error: unknown field \"seq\" for \"show\"\nRun tick help show for usage.\n"
		if stderr != want {
			t.Errorf("stderr = %q, want %q", stderr, want)
		}
	})
}

// fixtureTask is one stored task record carrying a sequence, for ordering
// fixtures; every record is created and updated at sameSecond with priority 2,
// titled "task <id>" and open unless it says otherwise.
type fixtureTask struct {
	id, title, status, parent string
	blockedBy                 []string
	seq                       int
}

// line is the task's record as one line of tasks.jsonl, its sequence written
// even when zero.
func (f fixtureTask) line(t *testing.T) string {
	t.Helper()
	title := f.title
	if title == "" {
		title = "task " + f.id
	}
	status := f.status
	if status == "" {
		status = "open"
	}
	record := map[string]any{
		"id":       f.id,
		"title":    title,
		"status":   status,
		"priority": 2,
		"seq":      f.seq,
		"created":  sameSecond,
		"updated":  sameSecond,
	}
	if f.parent != "" {
		record["parent"] = f.parent
	}
	if len(f.blockedBy) > 0 {
		record["blocked_by"] = f.blockedBy
	}
	b, err := json.Marshal(record)
	if err != nil {
		t.Fatalf("failed to marshal fixture task: %v", err)
	}
	return string(b)
}

func fixtureLines(t *testing.T, tasks ...fixtureTask) []string {
	t.Helper()
	lines := make([]string, len(tasks))
	for i, f := range tasks {
		lines[i] = f.line(t)
	}
	return lines
}

func TestTotalListFamilyOrdering(t *testing.T) {
	t.Run("it keeps a later-authored in_progress task above tied open tasks in ready", func(t *testing.T) {
		const (
			open1ID      = "tick-e00001"
			open2ID      = "tick-d00002"
			open3ID      = "tick-c00003"
			inProgressID = "tick-a00004"
		)
		dir, _ := setupRawProject(t, jsonlOf(fixtureLines(t,
			fixtureTask{id: open1ID, status: "open", seq: 1},
			fixtureTask{id: open2ID, status: "open", seq: 2},
			fixtureTask{id: open3ID, status: "open", seq: 3},
			fixtureTask{id: inProgressID, status: "in_progress", seq: 4},
		)...))

		want := []string{inProgressID, open1ID, open2ID, open3ID}
		assertIDOrder(t, "tick ready IDs", listedIDs(t, dir, "ready"), want)
	})

	t.Run("it lists same-second blocked tasks in authoring order", func(t *testing.T) {
		const (
			blockerID  = "tick-000b10"
			blocked1ID = "tick-e00001"
			blocked2ID = "tick-d00002"
			blocked3ID = "tick-c00003"
		)
		blockers := []string{blockerID}
		dir, _ := setupRawProject(t, jsonlOf(fixtureLines(t,
			fixtureTask{id: blockerID, status: "open", seq: 1},
			fixtureTask{id: blocked1ID, status: "open", seq: 2, blockedBy: blockers},
			fixtureTask{id: blocked2ID, status: "open", seq: 3, blockedBy: blockers},
			fixtureTask{id: blocked3ID, status: "open", seq: 4, blockedBy: blockers},
		)...))

		want := []string{blocked1ID, blocked2ID, blocked3ID}
		assertIDOrder(t, "tick blocked IDs", listedIDs(t, dir, "blocked"), want)
	})

	t.Run("it falls back to ascending ID order for children sharing a sequence", func(t *testing.T) {
		// Line order c, a, d, b contradicts ascending-ID order a, b, c, d.
		const (
			parentID  = "tick-f00000"
			childA    = "tick-a00000"
			childB    = "tick-b00000"
			childC    = "tick-c00000"
			childD    = "tick-d00000"
			sharedSeq = 7
		)
		dir, _ := setupRawProject(t, jsonlOf(fixtureLines(t,
			fixtureTask{id: parentID, status: "open", seq: 1},
			fixtureTask{id: childC, status: "open", parent: parentID, seq: sharedSeq},
			fixtureTask{id: childA, status: "open", parent: parentID, seq: sharedSeq},
			fixtureTask{id: childD, status: "open", parent: parentID, seq: sharedSeq},
			fixtureTask{id: childB, status: "open", parent: parentID, seq: sharedSeq},
		)...))

		children := []string{childA, childB, childC, childD}
		for run := range 3 {
			assertIDOrder(t, "tick list IDs", listedIDs(t, dir, "list"), append([]string{parentID}, children...))
			assertIDOrder(t, "tick list --parent "+parentID+" IDs", listedIDs(t, dir, "list", "--parent", parentID), children)
			assertIDOrder(t, "tick ready IDs", listedIDs(t, dir, "ready"), children)
			if t.Failed() {
				t.Fatalf("order diverged on run %d", run+1)
			}
		}
	})
}
