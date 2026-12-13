package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/task"
)

// mixedCaseLine is a hand-edited tasks.jsonl line, its ID, parent and
// blocked_by written as given.
func mixedCaseLine(id, title, parent string, blockedBy ...string) string {
	line := `{"id":"` + id + `","title":"` + title + `","status":"open","priority":2,`
	if parent != "" {
		line += `"parent":"` + parent + `",`
	}
	if len(blockedBy) > 0 {
		line += `"blocked_by":["` + strings.Join(blockedBy, `","`) + `"],`
	}
	return line + `"created":"` + sameSecond + `","updated":"` + sameSecond + `"}`
}

// setupMixedCaseProject is a project whose tasks.jsonl names its tasks in
// mixed case: A under P, B blocked by A, C blocked by B, and X on its own.
func setupMixedCaseProject(t *testing.T) (dir, tickDir string) {
	t.Helper()
	return setupRawProject(t,
		mixedCaseLine("TICK-FFF000", "P", ""),
		mixedCaseLine("TICK-AAA111", "A", "Tick-FFF000"),
		mixedCaseLine("tick-bbb222", "B", "", "TICK-AAA111"),
		mixedCaseLine("Tick-Ccc333", "C", "", "tick-BBB222"),
		mixedCaseLine("TICK-EEE999", "X", ""),
	)
}

// persistedTask returns the stored task with the given ID, failing the test
// when there is none.
func persistedTask(t *testing.T, tickDir string, id task.ID) task.Task {
	t.Helper()
	tasks := readPersistedTasks(t, tickDir)
	i, found := task.Find(tasks, id)
	if !found {
		t.Fatalf("task %s not in tasks.jsonl", id)
	}
	return tasks[i]
}

// runMixedCaseFailure runs args against a fresh mixed-case project and returns
// its stderr, failing the test unless the command exits 1.
func runMixedCaseFailure(t *testing.T, args ...string) string {
	t.Helper()
	dir, _ := setupMixedCaseProject(t)
	_, stderr, exitCode := runTick(t, dir, args...)
	if exitCode != 1 {
		t.Fatalf("tick %v exit code = %d, want 1; stderr = %q", args, exitCode, stderr)
	}
	return stderr
}

func TestStoreHeldInMixedCase(t *testing.T) {
	t.Run("it lists every ID lower-cased", func(t *testing.T) {
		dir, _ := setupMixedCaseProject(t)

		got := listedIDs(t, dir, "list")
		slices.Sort(got)

		want := []string{"tick-aaa111", "tick-bbb222", "tick-ccc333", "tick-eee999", "tick-fff000"}
		if !slices.Equal(got, want) {
			t.Errorf("list IDs = %v, want %v", got, want)
		}
	})

	t.Run("it lists a parent's descendants through a parent written in another case", func(t *testing.T) {
		dir, _ := setupMixedCaseProject(t)

		if got, want := listedIDs(t, dir, "list", "--parent", "TICK-FFF000"), []string{"tick-aaa111"}; !slices.Equal(got, want) {
			t.Errorf("list --parent IDs = %v, want %v", got, want)
		}
	})

	t.Run("it resolves and shows a task stored in upper case, lower-cased", func(t *testing.T) {
		dir, _ := setupMixedCaseProject(t)

		doc := decodeToonDoc(t, runToonCommand(t, dir, "show", "aaa"))

		assertToonFields(t, doc, map[string]any{"id": "tick-aaa111", "parent": "tick-fff000"})
	})

	t.Run("it shows a blocker and a child named in another case as the tasks they name", func(t *testing.T) {
		dir, _ := setupMixedCaseProject(t)

		blockers := toonRows(t, decodeToonDoc(t, runToonCommand(t, dir, "show", "tick-bbb222")), "blocked_by")
		children := toonRows(t, decodeToonDoc(t, runToonCommand(t, dir, "show", "tick-fff000")), "children")

		if len(blockers) != 1 || blockers[0]["id"] != "tick-aaa111" || blockers[0]["title"] != "A" {
			t.Errorf("show tick-bbb222 blocked_by = %v, want one row for tick-aaa111 titled A", blockers)
		}
		if len(children) != 1 || children[0]["id"] != "tick-aaa111" {
			t.Errorf("show tick-fff000 children = %v, want one row for tick-aaa111", children)
		}
	})

	t.Run("it treats a blocked_by written in another case as the task it names in ready and blocked", func(t *testing.T) {
		dir, _ := setupMixedCaseProject(t)

		if got := listedIDs(t, dir, "ready"); slices.Contains(got, "tick-bbb222") || !slices.Contains(got, "tick-aaa111") {
			t.Errorf("ready IDs = %v, want tick-aaa111 and not tick-bbb222, which tick-aaa111 blocks", got)
		}
		if got := listedIDs(t, dir, "blocked"); !slices.Contains(got, "tick-bbb222") || !slices.Contains(got, "tick-ccc333") {
			t.Errorf("blocked IDs = %v, want tick-bbb222 and tick-ccc333", got)
		}

		runToonCommand(t, dir, "done", "tick-aaa111")

		if got := listedIDs(t, dir, "ready"); !slices.Contains(got, "tick-bbb222") {
			t.Errorf("ready IDs after tick-aaa111 is done = %v, want tick-bbb222", got)
		}
	})

	t.Run("it refuses a dependency closing a cycle through references in another case, printing it lower-cased", func(t *testing.T) {
		stderr := runMixedCaseFailure(t, "dep", "add", "tick-aaa111", "tick-ccc333")

		want := "Error: cannot add dependency - creates cycle: tick-aaa111 → tick-ccc333 → tick-bbb222 → tick-aaa111\n"
		if stderr != want {
			t.Errorf("stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it refuses a child blocked by its parent written in another case", func(t *testing.T) {
		stderr := runMixedCaseFailure(t, "dep", "add", "tick-aaa111", "tick-fff000")

		if !strings.Contains(stderr, "tick-aaa111 cannot be blocked by its parent tick-fff000") {
			t.Errorf("stderr = %q, want the child-blocked-by-parent refusal", stderr)
		}
	})

	t.Run("it creates a task naming upper-case tasks as parent, blocker and blocked", func(t *testing.T) {
		dir, tickDir := setupMixedCaseProject(t)

		id := runToonCommand(t, dir, "create", "New", "--parent", "TICK-FFF000", "--blocked-by", "TICK-AAA111", "--blocks", "Tick-Eee999", "--quiet")

		created := persistedTask(t, tickDir, task.ID(strings.TrimSpace(id)))
		if created.Parent != "tick-fff000" || !slices.Equal(created.BlockedBy, []task.ID{"tick-aaa111"}) {
			t.Errorf("created = {Parent: %q, BlockedBy: %q}, want {Parent: tick-fff000, BlockedBy: [tick-aaa111]}", created.Parent, created.BlockedBy)
		}
		if got := persistedTask(t, tickDir, "tick-eee999").BlockedBy; !slices.Equal(got, []task.ID{created.ID}) {
			t.Errorf("tick-eee999 blocked_by = %q, want [%s]", got, created.ID)
		}
	})

	t.Run("it updates a task's parent and blocks to upper-case tasks", func(t *testing.T) {
		dir, tickDir := setupMixedCaseProject(t)

		runToonCommand(t, dir, "update", "TICK-EEE999", "--parent", "TICK-FFF000", "--blocks", "Tick-Ccc333")

		if got := persistedTask(t, tickDir, "tick-eee999").Parent; got != "tick-fff000" {
			t.Errorf("tick-eee999 parent = %q, want tick-fff000", got)
		}
		if got, want := persistedTask(t, tickDir, "tick-ccc333").BlockedBy, []task.ID{"tick-bbb222", "tick-eee999"}; !slices.Equal(got, want) {
			t.Errorf("tick-ccc333 blocked_by = %q, want %q", got, want)
		}
	})

	t.Run("it adds no repeat when --blocks names a task already blocked in another case", func(t *testing.T) {
		dir, tickDir := setupMixedCaseProject(t)

		runToonCommand(t, dir, "update", "tick-aaa111", "--blocks", "tick-bbb222")

		if got, want := persistedTask(t, tickDir, "tick-bbb222").BlockedBy, []task.ID{"tick-aaa111"}; !slices.Equal(got, want) {
			t.Errorf("tick-bbb222 blocked_by = %q, want %q", got, want)
		}
	})

	t.Run("it removes a dependency written in another case", func(t *testing.T) {
		dir, tickDir := setupMixedCaseProject(t)

		runToonCommand(t, dir, "dep", "remove", "tick-bbb222", "tick-aaa111")

		if got := persistedTask(t, tickDir, "tick-bbb222").BlockedBy; len(got) != 0 {
			t.Errorf("tick-bbb222 blocked_by = %q, want none", got)
		}
	})

	t.Run("it removes an upper-case task with its descendants and the references to it", func(t *testing.T) {
		dir, tickDir := setupMixedCaseProject(t)

		runToonCommand(t, dir, "remove", "TICK-FFF000", "--force")

		got := listedIDs(t, dir, "list")
		slices.Sort(got)
		if want := []string{"tick-bbb222", "tick-ccc333", "tick-eee999"}; !slices.Equal(got, want) {
			t.Errorf("list IDs after remove = %v, want %v", got, want)
		}
		if got := persistedTask(t, tickDir, "tick-bbb222").BlockedBy; len(got) != 0 {
			t.Errorf("tick-bbb222 blocked_by = %q, want none", got)
		}
	})

	t.Run("it stores every ID lower-cased at the next write", func(t *testing.T) {
		dir, tickDir := setupMixedCaseProject(t)

		runToonCommand(t, dir, "note", "add", "tick-eee999", "touched")

		data, err := os.ReadFile(filepath.Join(tickDir, "tasks.jsonl"))
		if err != nil {
			t.Fatalf("read tasks.jsonl: %v", err)
		}
		if strings.Contains(string(data), "TICK-") || strings.Contains(string(data), "Tick-") {
			t.Errorf("tasks.jsonl after a write =\n%s\nwant every ID lower-cased", data)
		}
	})

	t.Run("it passes doctor, every command reading it", func(t *testing.T) {
		dir, _ := setupMixedCaseProject(t)
		runToonCommand(t, dir, "list")

		stdout, stderr, exitCode := runDoctor(t, dir)

		if exitCode != 0 {
			t.Errorf("doctor exit code = %d, want 0; stdout = %q, stderr = %q", exitCode, stdout, stderr)
		}
	})
}

func TestUpperCaseIDNamingNoTask(t *testing.T) {
	const want = "Error: task \"tick-fff999\" not found\n"
	commands := [][]string{
		{"show", "TICK-FFF999"},
		{"start", "TICK-FFF999"},
		{"done", "TICK-FFF999"},
		{"cancel", "TICK-FFF999"},
		{"reopen", "TICK-FFF999"},
		{"update", "TICK-FFF999", "--title", "T"},
		{"update", "tick-aaa111", "--parent", "TICK-FFF999"},
		{"update", "tick-aaa111", "--blocks", "TICK-FFF999"},
		{"create", "T", "--parent", "TICK-FFF999"},
		{"create", "T", "--blocked-by", "TICK-FFF999"},
		{"create", "T", "--blocks", "TICK-FFF999"},
		{"dep", "add", "TICK-FFF999", "tick-aaa111"},
		{"dep", "add", "tick-aaa111", "TICK-FFF999"},
		{"dep", "remove", "TICK-FFF999", "tick-aaa111"},
		{"dep", "tree", "TICK-FFF999"},
		{"note", "add", "TICK-FFF999", "text"},
		{"note", "remove", "TICK-FFF999", "1"},
		{"list", "--parent", "TICK-FFF999"},
		{"ready", "--parent", "TICK-FFF999"},
		{"blocked", "--parent", "TICK-FFF999"},
		{"remove", "TICK-FFF999", "--force"},
	}
	for _, args := range commands {
		t.Run("tick "+strings.Join(args, " ")+" quotes the ID lower-cased", func(t *testing.T) {
			dir, _ := setupRawProject(t, mixedCaseLine("tick-aaa111", "A", ""))

			_, stderr, exitCode := runTick(t, dir, args...)

			if exitCode != 1 || stderr != want {
				t.Errorf("tick %v = (exit %d, stderr %q), want (exit 1, stderr %q)", args, exitCode, stderr, want)
			}
		})
	}
}

func TestCaseOnlyDuplicateID(t *testing.T) {
	lines := []string{mixedCaseLine("tick-aaa111", "a", ""), mixedCaseLine("TICK-AAA111", "b", "")}

	t.Run("it refuses to open a store holding one ID in two cases", func(t *testing.T) {
		dir, _ := setupRawProject(t, lines...)

		_, stderr, exitCode := runTick(t, dir, "list")

		const wantPrefix = "Error: could not rebuild cache.db: insert task tick-aaa111: "
		if exitCode != 1 || !strings.HasPrefix(stderr, wantPrefix) || !strings.Contains(stderr, "UNIQUE constraint failed: tasks.id") {
			t.Errorf("tick list = (exit %d, stderr %q), want exit 1 and the duplicate refused", exitCode, stderr)
		}
	})

	t.Run("it has doctor report the duplicate, naming each ID as written", func(t *testing.T) {
		dir, _ := setupRawProject(t, lines...)

		stdout, _, exitCode := runDoctor(t, dir)

		const want = "Duplicate ID tick-aaa111: tick-aaa111 (line 1), TICK-AAA111 (line 2)"
		if exitCode != 1 || !strings.Contains(stdout, want) {
			t.Errorf("doctor = (exit %d, stdout %q), want exit 1 reporting %q", exitCode, stdout, want)
		}
	})
}
