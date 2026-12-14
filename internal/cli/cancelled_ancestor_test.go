package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestNothingReopensUnderACancelledAncestor(t *testing.T) {
	tests := []struct {
		name  string
		tasks []task.Task
		args  []string
		want  string
	}{
		{
			"reopen refuses a child whose cascade would reopen its parent under a cancelled grandparent",
			[]task.Task{
				tasktest.New("tick-bbb222", tasktest.Titled("Grandparent"), tasktest.Cancelled()),
				tasktest.New("tick-ccc333", tasktest.Titled("Parent"), tasktest.Done(), tasktest.ChildOf("tick-bbb222")),
				tasktest.New("tick-ddd444", tasktest.Titled("Child"), tasktest.Done(), tasktest.ChildOf("tick-ccc333")),
			},
			[]string{"reopen", "tick-ddd444"},
			"Error: cannot reopen task under cancelled ancestor\nReopen tick-bbb222 first.\n",
		},
		{
			"reopen refuses one whose cascade would climb to a cancelled task further up",
			[]task.Task{
				tasktest.New("tick-aaa111", tasktest.Titled("Top"), tasktest.Cancelled()),
				tasktest.New("tick-bbb222", tasktest.Titled("Grandparent"), tasktest.Done(), tasktest.ChildOf("tick-aaa111")),
				tasktest.New("tick-ccc333", tasktest.Titled("Parent"), tasktest.Done(), tasktest.ChildOf("tick-bbb222")),
				tasktest.New("tick-ddd444", tasktest.Titled("Child"), tasktest.Done(), tasktest.ChildOf("tick-ccc333")),
			},
			[]string{"reopen", "tick-ddd444"},
			"Error: cannot reopen task under cancelled ancestor\nReopen tick-aaa111 first.\n",
		},
		{
			"create refuses a done parent whose reopen would reopen its parent under a cancelled task",
			[]task.Task{
				tasktest.New("tick-aaa111", tasktest.Titled("Top"), tasktest.Cancelled()),
				tasktest.New("tick-bbb222", tasktest.Titled("Grandparent"), tasktest.Done(), tasktest.ChildOf("tick-aaa111")),
				tasktest.New("tick-ccc333", tasktest.Titled("Parent"), tasktest.Done(), tasktest.ChildOf("tick-bbb222")),
			},
			[]string{"create", "New child", "--parent", "tick-ccc333"},
			"Error: cannot reopen task under cancelled ancestor\nReopen tick-aaa111 first.\n",
		},
		{
			"update refuses a done parent whose reopen would reopen its parent under a cancelled task",
			[]task.Task{
				tasktest.New("tick-aaa111", tasktest.Titled("Top"), tasktest.Cancelled()),
				tasktest.New("tick-bbb222", tasktest.Titled("Grandparent"), tasktest.Done(), tasktest.ChildOf("tick-aaa111")),
				tasktest.New("tick-ccc333", tasktest.Titled("Parent"), tasktest.Done(), tasktest.ChildOf("tick-bbb222")),
				tasktest.New("tick-eee555", tasktest.Titled("Loose")),
			},
			[]string{"update", "tick-eee555", "--parent", "tick-ccc333"},
			"Error: cannot reopen task under cancelled ancestor\nReopen tick-aaa111 first.\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, tickDir := setupTickProjectWithTasks(t, tt.tasks)
			before := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl"))

			stdout, stderr, code := runTick(t, dir, tt.args...)

			line := strings.Join(tt.args, " ")
			if code != 1 {
				t.Errorf("tick %s exit code = %d, want 1", line, code)
			}
			if stdout != "" {
				t.Errorf("tick %s stdout = %q, want none", line, stdout)
			}
			if stderr != tt.want {
				t.Errorf("tick %s stderr = %q, want %q", line, stderr, tt.want)
			}
			if after := readFileBytes(t, filepath.Join(tickDir, "tasks.jsonl")); !bytes.Equal(after, before) {
				t.Errorf("tick %s left tasks.jsonl\n%s\nwant it as it was\n%s", line, after, before)
			}
		})
	}
}

func TestACancelledTaskOffTheChainBlocksNoReopen(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"reopen", []string{"reopen", "tick-ddd444"}},
		{"create onto a done parent", []string{"create", "New child", "--parent", "tick-ddd444"}},
		{"update onto a done parent", []string{"update", "tick-eee555", "--parent", "tick-ddd444"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// tick-ddd444 under tick-ccc333 under tick-bbb222, all done, beside
			// a cancelled sibling, uncle, cousin and task in another tree.
			tasks := []task.Task{
				tasktest.New("tick-bbb222", tasktest.Titled("Grandparent"), tasktest.Done()),
				tasktest.New("tick-ccc333", tasktest.Titled("Parent"), tasktest.Done(), tasktest.ChildOf("tick-bbb222")),
				tasktest.New("tick-ddd444", tasktest.Titled("Child"), tasktest.Done(), tasktest.ChildOf("tick-ccc333")),
				tasktest.New("tick-a00001", tasktest.Titled("Sibling"), tasktest.Cancelled(), tasktest.ChildOf("tick-ccc333")),
				tasktest.New("tick-a00002", tasktest.Titled("Uncle"), tasktest.Cancelled(), tasktest.ChildOf("tick-bbb222")),
				tasktest.New("tick-a00003", tasktest.Titled("Cousin"), tasktest.Cancelled(), tasktest.ChildOf("tick-a00002")),
				tasktest.New("tick-a00004", tasktest.Titled("Other tree"), tasktest.Cancelled()),
				tasktest.New("tick-eee555", tasktest.Titled("Loose")),
			}
			dir, tickDir := setupTickProjectWithTasks(t, tasks)

			_, stderr, code := runTick(t, dir, tt.args...)

			line := strings.Join(tt.args, " ")
			if code != 0 {
				t.Fatalf("tick %s exit code = %d, want 0; stderr = %q", line, code, stderr)
			}
			persisted := readPersistedTasks(t, tickDir)
			for _, id := range []task.ID{"tick-ddd444", "tick-ccc333", "tick-bbb222"} {
				if got := findTask(t, persisted, id).Status; got != task.StatusOpen {
					t.Errorf("tick %s left %s %s, want open", line, id, got)
				}
			}
		})
	}
}

func TestDoctorReportsEachTaskOpenUnderACancelledAncestor(t *testing.T) {
	tasks := []task.Task{
		tasktest.New("tick-bbb222", tasktest.Titled("Grandparent"), tasktest.Cancelled()),
		tasktest.New("tick-ccc333", tasktest.Titled("Parent"), tasktest.ChildOf("tick-bbb222")),
		tasktest.New("tick-ddd444", tasktest.Titled("Child"), tasktest.InProgress(), tasktest.ChildOf("tick-ccc333")),
	}
	content, err := storage.MarshalJSONL(tasks)
	if err != nil {
		t.Fatalf("MarshalJSONL(%v) error = %v", tasks, err)
	}
	dir, _ := setupDoctorProjectWithContent(t, string(content))

	stdout, _, code := runTick(t, dir, "doctor")

	if code != 1 {
		t.Errorf("tick doctor exit code = %d, want 1", code)
	}
	want := doctorReport("2 issues found.", map[string]string{
		"Open under cancelled ancestor": "✗ Open under cancelled ancestor: tick-ccc333 is open but its ancestor tick-bbb222 is cancelled\n" +
			"  → Manual fix required\n" +
			"✗ Open under cancelled ancestor: tick-ddd444 is in_progress but its ancestor tick-bbb222 is cancelled\n" +
			"  → Manual fix required\n",
	})
	if stdout != want {
		t.Errorf("tick doctor stdout = %q, want %q", stdout, want)
	}
}
