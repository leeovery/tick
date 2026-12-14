package doctor

import (
	"reflect"
	"testing"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

// runCancelledAncestorCheck runs the check over a store holding tasks, written
// as tick writes them.
func runCancelledAncestorCheck(t *testing.T, tasks ...task.Task) []CheckResult {
	t.Helper()
	data, err := storage.MarshalJSONL(tasks)
	if err != nil {
		t.Fatalf("MarshalJSONL(%v) error = %v", tasks, err)
	}
	tickDir := setupTickDir(t)
	writeJSONL(t, tickDir, data)
	return (&CancelledAncestorCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))
}

func TestCancelledAncestorCheckPassesAHealthyStore(t *testing.T) {
	tests := []struct {
		name  string
		tasks []task.Task
	}{
		{"it passes an empty store", nil},
		{"it passes open tasks under open and in-progress ones", []task.Task{
			tasktest.New("tick-aaa111", tasktest.InProgress()),
			tasktest.New("tick-bbb222", tasktest.ChildOf("tick-aaa111")),
			tasktest.New("tick-ccc333", tasktest.InProgress(), tasktest.ChildOf("tick-bbb222")),
		}},
		{"it passes closed tasks at any depth under a cancelled one", []task.Task{
			tasktest.New("tick-aaa111", tasktest.Cancelled()),
			tasktest.New("tick-bbb222", tasktest.Done(), tasktest.ChildOf("tick-aaa111")),
			tasktest.New("tick-ccc333", tasktest.Cancelled(), tasktest.ChildOf("tick-bbb222")),
		}},
		{"it passes an open task whose parent no task holds", []task.Task{
			tasktest.New("tick-aaa111", tasktest.ChildOf("tick-fff999")),
		}},
		{"it passes an open parent cycle with no cancelled task in it", []task.Task{
			tasktest.New("tick-aaa111", tasktest.ChildOf("tick-bbb222")),
			tasktest.New("tick-bbb222", tasktest.ChildOf("tick-aaa111")),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := runCancelledAncestorCheck(t, tt.tasks...)

			want := []CheckResult{{Name: "Open under cancelled ancestor", Passed: true}}
			if !reflect.DeepEqual(results, want) {
				t.Errorf("CancelledAncestorCheck over %v = %+v, want %+v", tt.tasks, results, want)
			}
		})
	}
}

func TestCancelledAncestorCheckReportsEachOpenTaskUnderACancelledOne(t *testing.T) {
	tests := []struct {
		name  string
		tasks []task.Task
		want  []string
	}{
		{
			"it reports an open task under a cancelled parent",
			[]task.Task{
				tasktest.New("tick-aaa111", tasktest.Cancelled()),
				tasktest.New("tick-bbb222", tasktest.ChildOf("tick-aaa111")),
			},
			[]string{"tick-bbb222 is open but its ancestor tick-aaa111 is cancelled"},
		},
		{
			"it reports a parent and child a reopen left under a cancelled grandparent, each once, in order of their IDs",
			[]task.Task{
				tasktest.New("tick-ccc333", tasktest.ChildOf("tick-bbb222")),
				tasktest.New("tick-aaa111", tasktest.Cancelled()),
				tasktest.New("tick-bbb222", tasktest.ChildOf("tick-aaa111")),
			},
			[]string{
				"tick-bbb222 is open but its ancestor tick-aaa111 is cancelled",
				"tick-ccc333 is open but its ancestor tick-aaa111 is cancelled",
			},
		},
		{
			"it reports an in-progress task deep down, naming its nearest cancelled ancestor",
			[]task.Task{
				tasktest.New("tick-aaa111", tasktest.Cancelled()),
				tasktest.New("tick-bbb222", tasktest.Cancelled(), tasktest.ChildOf("tick-aaa111")),
				tasktest.New("tick-ccc333", tasktest.Done(), tasktest.ChildOf("tick-bbb222")),
				tasktest.New("tick-ddd444", tasktest.InProgress(), tasktest.ChildOf("tick-ccc333")),
			},
			[]string{"tick-ddd444 is in_progress but its ancestor tick-bbb222 is cancelled"},
		},
		{
			"it ends its walk in a stored parent cycle that holds a cancelled task",
			[]task.Task{
				tasktest.New("tick-aaa111", tasktest.ChildOf("tick-bbb222")),
				tasktest.New("tick-bbb222", tasktest.Cancelled(), tasktest.ChildOf("tick-aaa111")),
				tasktest.New("tick-ccc333", tasktest.ChildOf("tick-aaa111")),
			},
			[]string{
				"tick-aaa111 is open but its ancestor tick-bbb222 is cancelled",
				"tick-ccc333 is open but its ancestor tick-bbb222 is cancelled",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := runCancelledAncestorCheck(t, tt.tasks...)

			var want []CheckResult
			for _, details := range tt.want {
				want = append(want, CheckResult{
					Name:       "Open under cancelled ancestor",
					Severity:   SeverityError,
					Details:    details,
					Suggestion: "Manual fix required",
				})
			}
			if !reflect.DeepEqual(results, want) {
				t.Errorf("CancelledAncestorCheck over %v = %+v, want %+v", tt.tasks, results, want)
			}
		})
	}
}

func TestCancelledAncestorCheckReportsAMissingStore(t *testing.T) {
	tickDir := setupTickDir(t)

	results := (&CancelledAncestorCheck{}).Run(t.Context(), tickDir, scanOf(tickDir))

	want := []CheckResult{{
		Name:       "Open under cancelled ancestor",
		Severity:   SeverityError,
		Details:    "tasks.jsonl not found",
		Suggestion: "Run tick init or verify .tick directory",
	}}
	if !reflect.DeepEqual(results, want) {
		t.Errorf("CancelledAncestorCheck over no tasks.jsonl = %+v, want %+v", results, want)
	}
}
