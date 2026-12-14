package task_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestNewTaskBuildsWhatTasktestBuilds(t *testing.T) {
	if task.TwinBuilt != tasktest.Built {
		t.Fatalf("newTask builds at %v, tasktest.New at %v", task.TwinBuilt, tasktest.Built)
	}
	created := tasktest.Built.Add(-time.Hour)
	updated := tasktest.Built.Add(time.Hour)
	closed := tasktest.Built.Add(30 * time.Minute)
	tests := []struct {
		name     string
		twin     []task.TwinOption
		tasktest []tasktest.Option
	}{
		{"builds the default task alike", nil, nil},
		{"builds an in-progress task alike", []task.TwinOption{task.TwinInProgress()}, []tasktest.Option{tasktest.InProgress()}},
		{"builds a done task alike", []task.TwinOption{task.TwinDone()}, []tasktest.Option{tasktest.Done()}},
		{"builds a cancelled task alike", []task.TwinOption{task.TwinCancelled()}, []tasktest.Option{tasktest.Cancelled()}},
		{"builds a task in a status outside the four alike", []task.TwinOption{task.TwinInStatus("bogus")}, []tasktest.Option{tasktest.InStatus("bogus")}},
		{
			"builds a titled child with blockers and a sequence alike",
			[]task.TwinOption{task.TwinTitled("T"), task.TwinChildOf("tick-par001"), task.TwinBlockedBy("tick-aaa111"), task.TwinSequenced(3)},
			[]tasktest.Option{tasktest.Titled("T"), tasktest.ChildOf("tick-par001"), tasktest.BlockedBy("tick-aaa111"), tasktest.Sequenced(3)},
		},
		{
			"builds stamps given created first alike",
			[]task.TwinOption{task.TwinCreatedAt(created), task.TwinUpdatedAt(updated), task.TwinDone(), task.TwinClosedAt(closed)},
			[]tasktest.Option{tasktest.CreatedAt(created), tasktest.UpdatedAt(updated), tasktest.Done(), tasktest.ClosedAt(closed)},
		},
		{
			"closes a done task at its last update alike",
			[]task.TwinOption{task.TwinDone(), task.TwinCreatedAt(created), task.TwinUpdatedAt(updated)},
			[]tasktest.Option{tasktest.Done(), tasktest.CreatedAt(created), tasktest.UpdatedAt(updated)},
		},
		{
			"closes a cancelled task at its last update alike",
			[]task.TwinOption{task.TwinCancelled(), task.TwinCreatedAt(created), task.TwinUpdatedAt(updated)},
			[]tasktest.Option{tasktest.Cancelled(), tasktest.CreatedAt(created), tasktest.UpdatedAt(updated)},
		},
		{
			"builds stamps given updated first alike",
			[]task.TwinOption{task.TwinUpdatedAt(updated), task.TwinCreatedAt(created)},
			[]tasktest.Option{tasktest.UpdatedAt(updated), tasktest.CreatedAt(created)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := task.TwinNew("tick-a1b2c3", tt.twin...)

			if want := tasktest.New("tick-a1b2c3", tt.tasktest...); !reflect.DeepEqual(got, want) {
				t.Errorf("newTask = %+v\ntasktest.New = %+v", got, want)
			}
		})
	}
}

func TestNewTaskRefusesWhatTasktestRefuses(t *testing.T) {
	before := tasktest.Built.Add(-time.Hour)
	after := tasktest.Built.Add(time.Hour)
	early := task.TransitionRecord{From: task.StatusOpen, To: task.StatusInProgress, At: before}
	late := task.TransitionRecord{From: task.StatusOpen, To: task.StatusInProgress, At: after}
	transitioned := func(r task.TransitionRecord) task.TwinOption {
		return func(tk *task.Task) { tk.Transitions = []task.TransitionRecord{r} }
	}
	noted := func(n task.Note) task.TwinOption {
		return func(tk *task.Task) { tk.Notes = []task.Note{n} }
	}
	tests := []struct {
		name     string
		twin     []task.TwinOption
		tasktest []tasktest.Option
	}{
		{"refuses a close on a live task alike", []task.TwinOption{task.TwinClosedAt(tasktest.Built)}, []tasktest.Option{tasktest.ClosedAt(tasktest.Built)}},
		{"refuses an update before creation alike", []task.TwinOption{task.TwinUpdatedAt(before)}, []tasktest.Option{tasktest.UpdatedAt(before)}},
		{"refuses a close before creation alike", []task.TwinOption{task.TwinDone(), task.TwinClosedAt(before)}, []tasktest.Option{tasktest.Done(), tasktest.ClosedAt(before)}},
		{"refuses a close after the last update alike", []task.TwinOption{task.TwinDone(), task.TwinClosedAt(after)}, []tasktest.Option{tasktest.Done(), tasktest.ClosedAt(after)}},
		{"refuses a transition before creation alike", []task.TwinOption{transitioned(early)}, []tasktest.Option{tasktest.Transitioned(early)}},
		{"refuses a transition after the last update alike", []task.TwinOption{transitioned(late)}, []tasktest.Option{tasktest.Transitioned(late)}},
		{"refuses a note before creation alike", []task.TwinOption{noted(task.Note{Text: "early", Created: before})}, []tasktest.Option{tasktest.Noted(task.Note{Text: "early", Created: before})}},
		{"refuses a note after the last update alike", []task.TwinOption{noted(task.Note{Text: "late", Created: after})}, []tasktest.Option{tasktest.Noted(task.Note{Text: "late", Created: after})}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := refusal(func() { task.TwinNew("tick-a1b2c3", tt.twin...) })
			want := refusal(func() { tasktest.New("tick-a1b2c3", tt.tasktest...) })

			if got == "" || got != want {
				t.Errorf("newTask refuses with %q, tasktest.New with %q", got, want)
			}
		})
	}
}

// refusal runs build and returns what it panicked with past the builder's own
// name, or "" when it didn't panic.
func refusal(build func()) (got string) {
	defer func() {
		if r := recover(); r != nil {
			_, got, _ = strings.Cut(fmt.Sprint(r), ": ")
		}
	}()
	build()
	return ""
}
