package task

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const maxNoteTextLen = 2000

// Note represents a timestamped text annotation on a task.
type Note struct {
	Text    string    `json:"-"`
	Created time.Time `json:"-"`
}

// noteJSON is the JSON serialization form for Note.
type noteJSON struct {
	Text    string `json:"text"`
	Created string `json:"created"`
}

// MarshalJSON serializes a Note with Created formatted as ISO 8601 UTC string.
func (n Note) MarshalJSON() ([]byte, error) {
	return json.Marshal(noteJSON{
		Text:    n.Text,
		Created: FormatTimestamp(n.Created),
	})
}

// UnmarshalJSON deserializes a Note, parsing the Created timestamp from ISO 8601.
func (n *Note) UnmarshalJSON(data []byte) error {
	var nj noteJSON
	if err := json.Unmarshal(data, &nj); err != nil {
		return err
	}

	created, err := ParseTimestamp(nj.Created)
	if err != nil {
		return fmt.Errorf("invalid note created timestamp %q: %w", nj.Created, err)
	}

	n.Text = nj.Text
	n.Created = created
	return nil
}

// ValidateNoteText checks that note text is non-empty after trimming and at most 2000 characters.
func ValidateNoteText(text string) error {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return errors.New("note text is required and cannot be empty")
	}
	if utf8.RuneCountInString(trimmed) > maxNoteTextLen {
		return fmt.Errorf("note text exceeds maximum length of %d characters", maxNoteTextLen)
	}
	return nil
}

// TrimNoteText removes leading and trailing whitespace from note text.
func TrimNoteText(text string) string {
	return strings.TrimSpace(text)
}

// AddNoteInput is what AddNote adds: the task, as typed, the note's text,
// checked and trimmed, and the time it is added.
type AddNoteInput struct {
	ID   PartialID
	Text string
	Now  time.Time
}

// AddNote adds a note of in.Text, made at in.Now, to the end of the notes of
// the task in.ID names, resolved through ResolveID, and returns the new tasks
// and the task as it left it, leaving tasks as they were.
func AddNote(tasks []Task, in AddNoteInput) ([]Task, Task, error) {
	id, err := ResolveID(tasks, in.ID)
	if err != nil {
		return nil, Task{}, err
	}

	planned := cloneTasks(tasks)
	i, _ := Find(planned, id)
	planned[i].Notes = append(planned[i].Notes, Note{Text: in.Text, Created: in.Now})
	planned[i].Updated = in.Now
	return planned, planned[i], nil
}

// RemoveNoteInput is what RemoveNote removes: the task, as typed, the note's
// position among its notes, counting from 1, and the time it is removed.
type RemoveNoteInput struct {
	ID    PartialID
	Index int
	Now   time.Time
}

// RemoveNote removes the note at in.Index from the task in.ID names, resolved
// through ResolveID, keeping its other notes in order, and returns the new
// tasks and the task as it left it, leaving tasks as they were. A task with no
// notes, and an index past its last, are refused.
func RemoveNote(tasks []Task, in RemoveNoteInput) ([]Task, Task, error) {
	id, err := ResolveID(tasks, in.ID)
	if err != nil {
		return nil, Task{}, err
	}
	i, _ := Find(tasks, id)
	if err := ensureNoteAt(&tasks[i], in.Index); err != nil {
		return nil, Task{}, err
	}

	planned := cloneTasks(tasks)
	at := in.Index - 1
	planned[i].Notes = slices.Delete(planned[i].Notes, at, at+1)
	planned[i].Updated = in.Now
	return planned, planned[i], nil
}

// ensureNoteAt checks that t has a note at index, counting from 1.
func ensureNoteAt(t *Task, index int) error {
	if len(t.Notes) == 0 {
		return errors.New("task has no notes to remove")
	}
	if index < 1 || index > len(t.Notes) {
		return fmt.Errorf("index %d out of range: task has %d note(s)", index, len(t.Notes))
	}
	return nil
}
