package cli

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestFormatIntegration(t *testing.T) {
	now := tasktest.Built

	t.Run("it formats create as full task detail in each format", func(t *testing.T) {
		run := func(t *testing.T, flag string) string {
			t.Helper()
			dir, _ := setupTickProject(t)
			return runTickOK(t, dir, flag, "create", "Test task")
		}

		t.Run("toon", func(t *testing.T) {
			stdout := run(t, "--toon")

			doc := decodeToonDoc(t, stdout)
			assertToonFields(t, doc, map[string]any{"title": "Test task"})
			assertToonKeysPresent(t, doc, "id", "notes")
		})

		t.Run("pretty", func(t *testing.T) {
			stdout := run(t, "--pretty")

			// Pretty format: key-value with "ID:" prefix
			if !strings.Contains(stdout, "ID:") {
				t.Errorf("tick --pretty create stdout = %q, want it to contain 'ID:'", stdout)
			}
			if !strings.Contains(stdout, "Title:") {
				t.Errorf("tick --pretty create stdout = %q, want it to contain 'Title:'", stdout)
			}
		})

		t.Run("json", func(t *testing.T) {
			stdout := run(t, "--json")

			// JSON format: should be valid JSON with "id" key
			var obj map[string]any
			if err := json.Unmarshal([]byte(stdout), &obj); err != nil {
				t.Errorf("tick --json create stdout = %q, want JSON: %v", stdout, err)
				return
			}
			if _, ok := obj["id"]; !ok {
				t.Errorf("tick --json create = %v, want an id key", obj)
			}
		})
	})

	t.Run("it formats transitions in each format", func(t *testing.T) {
		run := func(t *testing.T, flag string) string {
			t.Helper()
			openTask := tasktest.New("tick-aaa111", tasktest.Titled("Open task"))
			dir, _ := setupTickProjectWithTasks(t, []task.Task{openTask})
			return runTickOK(t, dir, flag, "start", "tick-aaa111")
		}

		t.Run("toon", func(t *testing.T) {
			stdout := run(t, "--toon")

			rows := toonRows(t, decodeToonDoc(t, stdout), "changed")
			if len(rows) != 1 {
				t.Fatalf("changed has %d rows, want 1", len(rows))
			}
			assertToonFields(t, rows[0], map[string]any{
				"id":    "tick-aaa111",
				"title": "Open task",
				"from":  "open",
				"to":    "in_progress",
				"auto":  false,
			})
		})

		t.Run("pretty", func(t *testing.T) {
			stdout := run(t, "--pretty")

			if !strings.Contains(stdout, "tick-aaa111: open \u2192 in_progress") {
				t.Errorf("tick --pretty start stdout = %q, want it to be 'id: old \u2192 new'", stdout)
			}
		})

		t.Run("json", func(t *testing.T) {
			stdout := run(t, "--json")

			rows := changedRows(t, stdout)
			if len(rows) != 1 {
				t.Fatalf("changed has %d rows, want 1", len(rows))
			}
			assertChangedRow(t, rows[0], map[string]any{
				"id":    "tick-aaa111",
				"title": "Open task",
				"from":  "open",
				"to":    "in_progress",
				"auto":  false,
			})
		})
	})

	t.Run("it formats dep confirmations in each format", func(t *testing.T) {
		run := func(t *testing.T, flag string) string {
			t.Helper()
			taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
			taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
			dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})
			return runTickOK(t, dir, flag, "dep", "add", "tick-aaa111", "tick-bbb222")
		}

		t.Run("toon", func(t *testing.T) {
			stdout := run(t, "--toon")

			if !strings.Contains(stdout, "Dependency added: tick-aaa111 blocked by tick-bbb222") {
				t.Errorf("tick --toon dep add stdout = %q, want it to hold %q", stdout, "Dependency added: tick-aaa111 blocked by tick-bbb222")
			}
		})

		t.Run("pretty", func(t *testing.T) {
			stdout := run(t, "--pretty")

			if !strings.Contains(stdout, "Dependency added: tick-aaa111 blocked by tick-bbb222") {
				t.Errorf("tick --pretty dep add stdout = %q, want it to hold %q", stdout, "Dependency added: tick-aaa111 blocked by tick-bbb222")
			}
		})

		t.Run("json", func(t *testing.T) {
			stdout := run(t, "--json")

			var obj map[string]any
			if err := json.Unmarshal([]byte(stdout), &obj); err != nil {
				t.Errorf("tick --json dep add stdout = %q, want JSON: %v", stdout, err)
				return
			}
			if obj["action"] != "added" {
				t.Errorf("tick --json dep add action = %v, want added", obj["action"])
			}
		})
	})

	t.Run("it formats list in each format", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("First task"), tasktest.Prioritised(1)),
			tasktest.New("tick-bbb222", tasktest.Titled("Second task"), tasktest.CreatedAt(now.Add(time.Second))),
		}

		run := func(t *testing.T, flag string) string {
			t.Helper()
			dir, _ := setupTickProjectWithTasks(t, tasks)
			return runTickOK(t, dir, flag, "list")
		}

		t.Run("toon", func(t *testing.T) {
			stdout := run(t, "--toon")

			rows := toonRows(t, decodeToonDoc(t, stdout), "tasks")
			if len(rows) != 2 {
				t.Fatalf("tasks has %d rows, want 2", len(rows))
			}
			assertToonFields(t, rows[0], map[string]any{"id": "tick-aaa111", "title": "First task"})
			assertToonFields(t, rows[1], map[string]any{"id": "tick-bbb222", "title": "Second task"})
		})

		t.Run("pretty", func(t *testing.T) {
			stdout := run(t, "--pretty")

			if !strings.Contains(stdout, "ID") || !strings.Contains(stdout, "STATUS") {
				t.Errorf("tick --pretty list stdout = %q, want it to contain table headers", stdout)
			}
		})

		t.Run("json", func(t *testing.T) {
			stdout := run(t, "--json")

			var arr []map[string]any
			if err := json.Unmarshal([]byte(stdout), &arr); err != nil {
				t.Errorf("tick --json list stdout = %q, want a JSON array: %v", stdout, err)
				return
			}
			if len(arr) != 2 {
				t.Errorf("tick --json list holds %d items, want 2", len(arr))
			}
		})
	})

	t.Run("it formats show in each format", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Show task"), tasktest.Prioritised(1)),
		}

		run := func(t *testing.T, flag string) string {
			t.Helper()
			dir, _ := setupTickProjectWithTasks(t, tasks)
			return runTickOK(t, dir, flag, "show", "tick-aaa111")
		}

		t.Run("toon", func(t *testing.T) {
			stdout := run(t, "--toon")

			doc := decodeToonDoc(t, stdout)
			assertToonFields(t, doc, map[string]any{"id": "tick-aaa111"})
			assertToonKeysPresent(t, doc, "notes")
		})

		t.Run("pretty", func(t *testing.T) {
			stdout := run(t, "--pretty")

			if !strings.Contains(stdout, "ID:") {
				t.Errorf("tick --pretty show stdout = %q, want it to contain 'ID:'", stdout)
			}
		})

		t.Run("json", func(t *testing.T) {
			stdout := run(t, "--json")

			var obj map[string]any
			if err := json.Unmarshal([]byte(stdout), &obj); err != nil {
				t.Errorf("tick --json show stdout = %q, want JSON: %v", stdout, err)
				return
			}
			if obj["id"] != "tick-aaa111" {
				t.Errorf("tick --json show id = %v, want tick-aaa111", obj["id"])
			}
		})
	})

	t.Run("it formats init in each format", func(t *testing.T) {
		run := func(t *testing.T, flag string) string {
			t.Helper()
			dir := t.TempDir()
			return runTickOK(t, dir, flag, "init")
		}

		t.Run("toon", func(t *testing.T) {
			stdout := run(t, "--toon")

			if !strings.Contains(stdout, "Initialized tick") {
				t.Errorf("tick --toon init stdout = %q, want it to hold the init message", stdout)
			}
		})

		t.Run("pretty", func(t *testing.T) {
			stdout := run(t, "--pretty")

			if !strings.Contains(stdout, "Initialized tick") {
				t.Errorf("tick --pretty init stdout = %q, want it to hold the init message", stdout)
			}
		})

		t.Run("json", func(t *testing.T) {
			stdout := run(t, "--json")

			var obj map[string]any
			if err := json.Unmarshal([]byte(stdout), &obj); err != nil {
				t.Errorf("tick --json init stdout = %q, want JSON: %v", stdout, err)
				return
			}
			msg, ok := obj["message"].(string)
			if !ok || !strings.Contains(msg, "Initialized tick") {
				t.Errorf("tick --json init message = %v, want it to hold \"Initialized tick\"", obj["message"])
			}
		})
	})

	t.Run("it applies --quiet override for each command type", func(t *testing.T) {
		t.Run("create outputs ID only when quiet", func(t *testing.T) {
			dir, tickDir := setupTickProject(t)
			stdout, stderr, exitCode := runTick(t, dir, "--quiet", "create", "Quiet task")
			if exitCode != 0 {
				t.Fatalf(`tick --quiet create "Quiet task" exit code = %d, want 0; stderr = %q`, exitCode, stderr)
			}
			tasks := readPersistedTasks(t, tickDir)
			expected := string(tasks[0].ID) + "\n"
			if stdout != expected {
				t.Errorf("stdout = %q, want %q", stdout, expected)
			}
		})

		t.Run("transition outputs nothing when quiet", func(t *testing.T) {
			openTask := tasktest.New("tick-aaa111", tasktest.Titled("Task"))
			dir, _ := setupTickProjectWithTasks(t, []task.Task{openTask})
			stdout, stderr, exitCode := runTick(t, dir, "--quiet", "start", "tick-aaa111")
			if exitCode != 0 {
				t.Fatalf("tick --quiet start tick-aaa111 exit code = %d, want 0; stderr = %q", exitCode, stderr)
			}
			if stdout != "" {
				t.Errorf("quiet transition = %q, want it to produce no output", stdout)
			}
		})

		t.Run("dep add outputs nothing when quiet", func(t *testing.T) {
			taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
			taskB := tasktest.New("tick-bbb222", tasktest.Titled("Task B"))
			dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA, taskB})
			stdout, stderr, exitCode := runTick(t, dir, "--quiet", "dep", "add", "tick-aaa111", "tick-bbb222")
			if exitCode != 0 {
				t.Fatalf("tick --quiet dep add tick-aaa111 tick-bbb222 exit code = %d, want 0; stderr = %q", exitCode, stderr)
			}
			if stdout != "" {
				t.Errorf("quiet dep add = %q, want it to produce no output", stdout)
			}
		})

		t.Run("list outputs IDs only when quiet", func(t *testing.T) {
			tasks := []task.Task{
				tasktest.New("tick-aaa111", tasktest.Titled("First"), tasktest.Prioritised(1)),
				tasktest.New("tick-bbb222", tasktest.Titled("Second"), tasktest.CreatedAt(now.Add(time.Second))),
			}
			dir, _ := setupTickProjectWithTasks(t, tasks)
			stdout, stderr, exitCode := runTick(t, dir, "--quiet", "list")
			if exitCode != 0 {
				t.Fatalf("tick --quiet list exit code = %d, want 0; stderr = %q", exitCode, stderr)
			}
			expected := "tick-aaa111\ntick-bbb222\n"
			if stdout != expected {
				t.Errorf("stdout = %q, want %q", stdout, expected)
			}
		})

		t.Run("show outputs ID only when quiet", func(t *testing.T) {
			tasks := []task.Task{
				tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.Prioritised(1)),
			}
			dir, _ := setupTickProjectWithTasks(t, tasks)
			stdout, stderr, exitCode := runTick(t, dir, "--quiet", "show", "tick-aaa111")
			if exitCode != 0 {
				t.Fatalf("tick --quiet show tick-aaa111 exit code = %d, want 0; stderr = %q", exitCode, stderr)
			}
			expected := "tick-aaa111\n"
			if stdout != expected {
				t.Errorf("stdout = %q, want %q", stdout, expected)
			}
		})

		t.Run("init outputs nothing when quiet", func(t *testing.T) {
			dir := t.TempDir()
			stdout, stderr, exitCode := runTick(t, dir, "--quiet", "init")
			if exitCode != 0 {
				t.Fatalf("tick --quiet init exit code = %d, want 0; stderr = %q", exitCode, stderr)
			}
			if stdout != "" {
				t.Errorf("quiet init = %q, want it to produce no output", stdout)
			}
		})
	})

	t.Run("it handles empty list per format", func(t *testing.T) {
		run := func(t *testing.T, flag string) string {
			t.Helper()
			dir, _ := setupTickProject(t)
			return runTickOK(t, dir, flag, "list")
		}

		t.Run("toon", func(t *testing.T) {
			stdout := run(t, "--toon")

			assertToonRowsEmpty(t, decodeToonDoc(t, stdout), "tasks")
		})

		t.Run("pretty", func(t *testing.T) {
			stdout := run(t, "--pretty")

			expected := "No tasks found.\n"
			if stdout != expected {
				t.Errorf("tick --pretty list stdout = %q, want %q", stdout, expected)
			}
		})

		t.Run("json", func(t *testing.T) {
			stdout := run(t, "--json")

			assertRenderedJSONIsEmptyArray(t, stdout)
		})
	})

	t.Run("it defaults to TOON when piped, Pretty when TTY", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.Prioritised(1)),
		}

		t.Run("non-TTY defaults to toon", func(t *testing.T) {
			dir, _ := setupTickProjectWithTasks(t, tasks)
			stdout, stderr, exitCode := runTick(t, dir, "show", "tick-aaa111")
			if exitCode != 0 {
				t.Fatalf("tick show tick-aaa111 exit code = %d, want 0; stderr = %q", exitCode, stderr)
			}
			doc := decodeToonDoc(t, stdout)
			assertToonFields(t, doc, map[string]any{"id": "tick-aaa111"})
			assertToonKeysPresent(t, doc, "notes")
		})

		t.Run("TTY defaults to pretty", func(t *testing.T) {
			dir, _ := setupTickProjectWithTasks(t, tasks)
			stdout, stderr, exitCode := newTestApp(t, inDir(dir), onTTY).run(t, "show", "tick-aaa111")
			if exitCode != 0 {
				t.Fatalf("tick show tick-aaa111 exit code = %d, want 0; stderr = %q", exitCode, stderr)
			}
			// Pretty format uses "ID:" prefix
			if !strings.Contains(stdout, "ID:") {
				t.Errorf("TTY = %q, want it to default to pretty format", stdout)
			}
		})
	})

	t.Run("it respects --toon/--pretty/--json overrides", func(t *testing.T) {
		tasks := []task.Task{
			tasktest.New("tick-aaa111", tasktest.Titled("Task"), tasktest.Prioritised(1)),
		}

		t.Run("--toon overrides TTY default", func(t *testing.T) {
			dir, _ := setupTickProjectWithTasks(t, tasks)
			stdout, stderr, exitCode := newTestApp(t, inDir(dir), onTTY).run(t, "--toon", "show", "tick-aaa111")
			if exitCode != 0 {
				t.Fatalf("tick --toon show tick-aaa111 exit code = %d, want 0; stderr = %q", exitCode, stderr)
			}
			doc := decodeToonDoc(t, stdout)
			assertToonFields(t, doc, map[string]any{"id": "tick-aaa111"})
			assertToonKeysPresent(t, doc, "notes")
		})

		t.Run("--pretty overrides piped default", func(t *testing.T) {
			dir, _ := setupTickProjectWithTasks(t, tasks)
			stdout, stderr, exitCode := runTick(t, dir, "--pretty", "show", "tick-aaa111")
			if exitCode != 0 {
				t.Fatalf("tick --pretty show tick-aaa111 exit code = %d, want 0; stderr = %q", exitCode, stderr)
			}
			if !strings.Contains(stdout, "ID:") {
				t.Errorf("--pretty = %q, want it to force pretty format", stdout)
			}
		})

		t.Run("--json overrides piped default", func(t *testing.T) {
			dir, _ := setupTickProjectWithTasks(t, tasks)
			stdout, stderr, exitCode := runTick(t, dir, "--json", "show", "tick-aaa111")
			if exitCode != 0 {
				t.Fatalf("tick --json show tick-aaa111 exit code = %d, want 0; stderr = %q", exitCode, stderr)
			}
			var obj map[string]any
			if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &obj); err != nil {
				t.Errorf("tick --json show tick-aaa111 stdout = %q, want JSON: %v", stdout, err)
			}
		})
	})

	t.Run("quiet plus json: quiet wins, no JSON wrapping", func(t *testing.T) {
		openTask := tasktest.New("tick-aaa111", tasktest.Titled("Task"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{openTask})
		// --quiet + --json on a transition => quiet wins, no output
		stdout, stderr, exitCode := runTick(t, dir, "--quiet", "--json", "start", "tick-aaa111")
		if exitCode != 0 {
			t.Fatalf("tick --quiet --json start tick-aaa111 exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		if stdout != "" {
			t.Errorf("--quiet = %q, want it to win over --json for transitions", stdout)
		}
	})

	t.Run("errors remain plain text to stderr regardless of format", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		// --json with a command that errors (show with no args)
		_, stderr, exitCode := runTick(t, dir, "--json", "show")
		if exitCode != 2 {
			t.Fatalf("tick --json show exit code = %d, want 2", exitCode)
		}
		// Error should be plain text, not JSON
		if want := "Error: task ID is required\nUsage: tick show <id> [flags]\n"; stderr != want {
			t.Errorf("tick --json show stderr = %q, want %q", stderr, want)
		}
	})
}
