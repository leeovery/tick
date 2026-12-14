package tasktest_test

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
	"github.com/leeovery/tick/internal/testutil"
)

func TestNewBuildsAnOpenTaskCreatedAtBuilt(t *testing.T) {
	got := tasktest.New("tick-a1b2c3")

	want := task.Task{
		ID:       "tick-a1b2c3",
		Title:    "Task tick-a1b2c3",
		Status:   task.StatusOpen,
		Priority: task.PriorityDefault,
		Created:  tasktest.Built,
		Updated:  tasktest.Built,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("New(%q) = %+v, want %+v", want.ID, got, want)
	}
}

func TestBuiltIsBeforeTheTestsStamp(t *testing.T) {
	if !tasktest.Built.Before(testutil.Stamp) {
		t.Errorf("Built = %v, want before testutil.Stamp = %v", tasktest.Built, testutil.Stamp)
	}
}

func TestNewClosesATerminalTaskAsLastUpdated(t *testing.T) {
	updated := tasktest.Built.Add(time.Hour)
	tests := []struct {
		name   string
		status tasktest.Option
		want   task.Status
	}{
		{"closes a done task", tasktest.Done(), task.StatusDone},
		{"closes a cancelled task", tasktest.Cancelled(), task.StatusCancelled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tasktest.New("tick-a1b2c3", tt.status, tasktest.UpdatedAt(updated))

			if got.Status != tt.want {
				t.Errorf("New status = %q, want %q", got.Status, tt.want)
			}
			if got.Closed == nil || !got.Closed.Equal(updated) {
				t.Errorf("New(%q) closed = %v, want %v", tt.want, got.Closed, updated)
			}
		})
	}
}

func TestNewLeavesALiveTaskUnclosed(t *testing.T) {
	tests := []struct {
		name   string
		status tasktest.Option
	}{
		{"leaves an in-progress task unclosed", tasktest.InProgress()},
		{"leaves a task in a status outside the four unclosed", tasktest.InStatus("bogus")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tasktest.New("tick-a1b2c3", tt.status); got.Closed != nil {
				t.Errorf("New(%q) closed = %v, want nil", got.Status, *got.Closed)
			}
		})
	}
}

func TestNewKeepsAGivenClosingTime(t *testing.T) {
	closed := tasktest.Built.Add(time.Hour)
	updated := tasktest.Built.Add(2 * time.Hour)

	got := tasktest.New("tick-a1b2c3", tasktest.ClosedAt(closed), tasktest.Done(), tasktest.UpdatedAt(updated))

	if got.Closed == nil || !got.Closed.Equal(closed) {
		t.Errorf("New(ClosedAt(%v), Done, UpdatedAt(%v)) closed = %v, want %v", closed, updated, got.Closed, closed)
	}
}

func TestNewReadsTheStampOptionsTheSameInEitherOrder(t *testing.T) {
	created := tasktest.Built.Add(-time.Hour)
	updated := tasktest.Built.Add(time.Hour)
	tests := []struct {
		name        string
		opts        []tasktest.Option
		wantUpdated time.Time
	}{
		{"keeps UpdatedAt given before CreatedAt", []tasktest.Option{tasktest.UpdatedAt(updated), tasktest.CreatedAt(created)}, updated},
		{"keeps UpdatedAt given after CreatedAt", []tasktest.Option{tasktest.CreatedAt(created), tasktest.UpdatedAt(updated)}, updated},
		{"updates at CreatedAt with no UpdatedAt", []tasktest.Option{tasktest.CreatedAt(created)}, created},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tasktest.New("tick-a1b2c3", tt.opts...)

			if !got.Created.Equal(created) || !got.Updated.Equal(tt.wantUpdated) {
				t.Errorf("New = created %v, updated %v, want created %v, updated %v", got.Created, got.Updated, created, tt.wantUpdated)
			}
		})
	}
}

func TestNewRefusesAnImpossibleTimeline(t *testing.T) {
	before := tasktest.Built.Add(-time.Hour)
	after := tasktest.Built.Add(time.Hour)
	tests := []struct {
		name string
		opts []tasktest.Option
		want string
	}{
		{
			"refuses a close on a task neither done nor cancelled",
			[]tasktest.Option{tasktest.InProgress(), tasktest.ClosedAt(tasktest.Built)},
			"tasktest.New(tick-a1b2c3): closed 2030-06-14T09:30:45Z while in_progress",
		},
		{
			"refuses an update before creation",
			[]tasktest.Option{tasktest.UpdatedAt(before)},
			"tasktest.New(tick-a1b2c3): updated 2030-06-14T08:30:45Z before created 2030-06-14T09:30:45Z",
		},
		{
			"refuses a close before creation",
			[]tasktest.Option{tasktest.Done(), tasktest.ClosedAt(before)},
			"tasktest.New(tick-a1b2c3): closed at 2030-06-14T08:30:45Z outside created 2030-06-14T09:30:45Z to updated 2030-06-14T09:30:45Z",
		},
		{
			"refuses a close after the last update",
			[]tasktest.Option{tasktest.Done(), tasktest.ClosedAt(after)},
			"tasktest.New(tick-a1b2c3): closed at 2030-06-14T10:30:45Z outside created 2030-06-14T09:30:45Z to updated 2030-06-14T09:30:45Z",
		},
		{
			"refuses a transition before creation",
			[]tasktest.Option{tasktest.Transitioned(task.TransitionRecord{From: task.StatusOpen, To: task.StatusInProgress, At: before})},
			"tasktest.New(tick-a1b2c3): transition 1 at 2030-06-14T08:30:45Z outside created 2030-06-14T09:30:45Z to updated 2030-06-14T09:30:45Z",
		},
		{
			"refuses a transition after the last update",
			[]tasktest.Option{tasktest.Transitioned(task.TransitionRecord{From: task.StatusOpen, To: task.StatusInProgress, At: after})},
			"tasktest.New(tick-a1b2c3): transition 1 at 2030-06-14T10:30:45Z outside created 2030-06-14T09:30:45Z to updated 2030-06-14T09:30:45Z",
		},
		{
			"refuses a note before creation",
			[]tasktest.Option{tasktest.Noted(task.Note{Text: "early", Created: before})},
			"tasktest.New(tick-a1b2c3): note 1 at 2030-06-14T08:30:45Z outside created 2030-06-14T09:30:45Z to updated 2030-06-14T09:30:45Z",
		},
		{
			"refuses a note after the last update",
			[]tasktest.Option{tasktest.Noted(task.Note{Text: "late", Created: after})},
			"tasktest.New(tick-a1b2c3): note 1 at 2030-06-14T10:30:45Z outside created 2030-06-14T09:30:45Z to updated 2030-06-14T09:30:45Z",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := panicOf(func() { tasktest.New("tick-a1b2c3", tt.opts...) }); got != tt.want {
				t.Errorf("New panicked with %q, want %q", got, tt.want)
			}
		})
	}
}

// panicOf runs build and returns what it panicked with, or "" when it didn't.
func panicOf(build func()) (got string) {
	defer func() {
		if r := recover(); r != nil {
			got = fmt.Sprint(r)
		}
	}()
	build()
	return ""
}

func TestNewAppliesEachOptionToItsField(t *testing.T) {
	note := task.Note{Text: "a note", Created: tasktest.Built}
	record := task.TransitionRecord{From: task.StatusOpen, To: task.StatusInProgress, At: tasktest.Built}

	got := tasktest.New("tick-a1b2c3",
		tasktest.Titled("Title"),
		tasktest.Described("Description"),
		tasktest.Prioritised(0),
		tasktest.OfType(task.TypeBug),
		tasktest.Tagged("api", "ui"),
		tasktest.Referencing("gh-1"),
		tasktest.Noted(note),
		tasktest.Transitioned(record),
		tasktest.ChildOf("tick-d4e5f6"),
		tasktest.BlockedBy("tick-a00001", "tick-a00002"),
		tasktest.Sequenced(7),
	)

	want := task.Task{
		ID:          "tick-a1b2c3",
		Title:       "Title",
		Status:      task.StatusOpen,
		Priority:    0,
		Type:        task.TypeBug,
		Tags:        []string{"api", "ui"},
		Refs:        []string{"gh-1"},
		Description: "Description",
		Notes:       []task.Note{note},
		Transitions: []task.TransitionRecord{record},
		BlockedBy:   []task.ID{"tick-a00001", "tick-a00002"},
		Parent:      "tick-d4e5f6",
		Seq:         7,
		Created:     tasktest.Built,
		Updated:     tasktest.Built,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("New with every option\n got %+v\nwant %+v", got, want)
	}
}
