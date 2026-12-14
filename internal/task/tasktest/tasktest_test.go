package tasktest_test

import (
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
	closed := tasktest.Built.Add(2 * time.Hour)

	got := tasktest.New("tick-a1b2c3", tasktest.ClosedAt(closed), tasktest.Done())

	if got.Closed == nil || !got.Closed.Equal(closed) {
		t.Errorf("New(Done, ClosedAt(%v)) closed = %v, want %v", closed, got.Closed, closed)
	}
}

func TestCreatedAtStampsCreatedAndUpdated(t *testing.T) {
	at := tasktest.Built.Add(-time.Hour)
	later := at.Add(time.Minute)

	got := tasktest.New("tick-a1b2c3", tasktest.CreatedAt(at), tasktest.UpdatedAt(later))

	if !got.Created.Equal(at) || !got.Updated.Equal(later) {
		t.Errorf("New(CreatedAt(%v), UpdatedAt(%v)) = created %v, updated %v", at, later, got.Created, got.Updated)
	}
	if only := tasktest.New("tick-a1b2c3", tasktest.CreatedAt(at)); !only.Updated.Equal(at) {
		t.Errorf("New(CreatedAt(%v)) updated = %v, want %v", at, only.Updated, at)
	}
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
