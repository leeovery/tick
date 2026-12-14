package cli

import "testing"

// Declared blocker order: first, second, third. Creation order: second, third,
// first. Ascending-ID order: second, third, first.
const (
	blockedTaskID    = "tick-f0000f"
	declaredFirstID  = "tick-ccc333"
	declaredSecondID = "tick-aaa111"
	declaredThirdID  = "tick-bbb222"
)

var declaredBlockerIDs = []string{declaredFirstID, declaredSecondID, declaredThirdID}

func declaredBlockersLines(t *testing.T) []string {
	t.Helper()
	return fixtureLines(t,
		fixtureTask{id: declaredSecondID, status: "open", seq: 1},
		fixtureTask{id: declaredThirdID, status: "open", seq: 2},
		fixtureTask{id: declaredFirstID, status: "open", seq: 3},
		fixtureTask{id: blockedTaskID, status: "open", seq: 4, blockedBy: declaredBlockerIDs},
	)
}

func shownBlockerIDs(t *testing.T, dir, id string, args ...string) []string {
	t.Helper()
	doc := decodeToonDoc(t, runTickOK(t, dir, append([]string{"show", id}, args...)...))
	var ids []string
	for _, row := range toonRows(t, doc, "blocked_by") {
		blockerID, ok := row["id"].(string)
		if !ok {
			t.Fatalf("blocked_by row id = %#v, want a string", row["id"])
		}
		ids = append(ids, blockerID)
	}
	return ids
}

func storedBlockedBy(t *testing.T, tickDir, id string) []string {
	t.Helper()
	for _, tk := range readPersistedTasks(t, tickDir) {
		if string(tk.ID) == id {
			ids := make([]string, len(tk.BlockedBy))
			for i, dep := range tk.BlockedBy {
				ids[i] = string(dep)
			}
			return ids
		}
	}
	t.Fatalf("task %s not found in tasks.jsonl", id)
	return nil
}

func depTreeBlockersOf(t *testing.T, dir, id string) []string {
	t.Helper()
	doc := decodeToonDoc(t, runTickOK(t, dir, "dep", "tree"))
	var ids []string
	for _, row := range toonRows(t, doc, "dep_tree") {
		if row["to"] != id {
			continue
		}
		from, ok := row["from"].(string)
		if !ok {
			t.Fatalf("dep_tree row from = %#v, want a string", row["from"])
		}
		ids = append(ids, from)
	}
	return ids
}

func TestShowBlockersOrder(t *testing.T) {
	t.Run("it lists a later-created blocker declared first at the top", func(t *testing.T) {
		dir, _ := setupRawProject(t, declaredBlockersLines(t)...)

		assertIDOrder(t, shownBlockerIDs(t, dir, blockedTaskID), declaredBlockerIDs)
	})

	t.Run("it agrees with the stored blocked_by array and dep tree's edges", func(t *testing.T) {
		dir, tickDir := setupRawProject(t, declaredBlockersLines(t)...)

		shown := shownBlockerIDs(t, dir, blockedTaskID)
		assertIDOrder(t, storedBlockedBy(t, tickDir, blockedTaskID), shown)
		assertIDOrder(t, depTreeBlockersOf(t, dir, blockedTaskID), shown)
	})

	t.Run("it lists same-second same-sequence blockers in declaration order on every run", func(t *testing.T) {
		const sharedSeq = 7
		dir, _ := setupRawProject(t, fixtureLines(t,
			fixtureTask{id: declaredSecondID, status: "open", seq: sharedSeq},
			fixtureTask{id: declaredThirdID, status: "open", seq: sharedSeq},
			fixtureTask{id: declaredFirstID, status: "open", seq: sharedSeq},
			fixtureTask{id: blockedTaskID, status: "open", seq: sharedSeq, blockedBy: declaredBlockerIDs},
		)...)

		for range 3 {
			assertIDOrder(t, shownBlockerIDs(t, dir, blockedTaskID), declaredBlockerIDs)
		}
	})

	t.Run("it selects the first-declared blocker for --field blocked_by.1", func(t *testing.T) {
		dir, _ := setupRawProject(t, declaredBlockersLines(t)...)

		assertIDOrder(t, shownBlockerIDs(t, dir, blockedTaskID, "--field", "blocked_by.1"), []string{declaredFirstID})
	})
}
