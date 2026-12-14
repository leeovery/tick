package task

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestValidateNoteText(t *testing.T) {
	t.Run("it validates non-empty note text", func(t *testing.T) {
		err := ValidateNoteText("This is a valid note")
		if err != nil {
			t.Errorf(`ValidateNoteText("This is a valid note") error = %v`, err)
		}
	})

	t.Run("it rejects empty note text", func(t *testing.T) {
		err := ValidateNoteText("")
		if err == nil {
			t.Fatal(`ValidateNoteText("") error = nil, want an error for empty note text`)
		}
	})

	t.Run("it rejects whitespace-only note text", func(t *testing.T) {
		err := ValidateNoteText("   ")
		if err == nil {
			t.Fatal(`ValidateNoteText("   ") error = nil, want an error for whitespace-only note text`)
		}
		if want := "note text is required and cannot be empty"; err.Error() != want {
			t.Errorf(`ValidateNoteText("   ") error = %q, want %q`, err, want)
		}
	})

	t.Run("it accepts note text exactly 2000 chars", func(t *testing.T) {
		text := strings.Repeat("a", 2000)
		err := ValidateNoteText(text)
		if err != nil {
			t.Errorf("ValidateNoteText(text) error = %v", err)
		}
	})

	t.Run("it rejects note text of 2001 chars", func(t *testing.T) {
		text := strings.Repeat("a", 2001)
		err := ValidateNoteText(text)
		if err == nil {
			t.Fatal("ValidateNoteText(text) error = nil, want an error for 2001-char note text")
		}
		if want := "note text is 2001 characters, over the 2000-character limit; nothing was saved"; err.Error() != want {
			t.Errorf("ValidateNoteText(text) error = %q, want %q", err, want)
		}
	})

	t.Run("it trims note text before validation", func(t *testing.T) {
		trimmed := TrimNoteText("  hello world  ")
		expected := "hello world"
		if trimmed != expected {
			t.Errorf("TrimNoteText(%q) = %q, want %q", "  hello world  ", trimmed, expected)
		}
	})
}

func TestNoteMarshalJSON(t *testing.T) {
	t.Run("it serializes Note to JSON with timestamp", func(t *testing.T) {
		created := time.Date(2026, 2, 27, 10, 0, 0, 0, time.UTC)
		note := Note{
			Text:    "Decided to use approach B",
			Created: created,
		}

		data, err := json.Marshal(note)
		if err != nil {
			t.Fatalf("Marshal error: %v", err)
		}

		var raw map[string]any
		if err := json.Unmarshal(data, &raw); err != nil {
			t.Fatalf("Unmarshal raw error: %v", err)
		}

		text, ok := raw["text"]
		if !ok {
			t.Fatalf("json.Marshal(note) = %s, want a text key", data)
		}
		if text != "Decided to use approach B" {
			t.Errorf("text = %q, want %q", text, "Decided to use approach B")
		}

		createdStr, ok := raw["created"]
		if !ok {
			t.Fatalf("json.Marshal(note) = %s, want a created key", data)
		}
		if createdStr != "2026-02-27T10:00:00Z" {
			t.Errorf("created = %q, want %q", createdStr, "2026-02-27T10:00:00Z")
		}
	})

	t.Run("it deserializes Note from JSON", func(t *testing.T) {
		jsonStr := `{"text":"Progress update","created":"2026-02-27T14:30:00Z"}`
		var note Note
		if err := json.Unmarshal([]byte(jsonStr), &note); err != nil {
			t.Fatalf("Unmarshal error: %v", err)
		}

		if note.Text != "Progress update" {
			t.Errorf("Text = %q, want %q", note.Text, "Progress update")
		}

		expectedTime := time.Date(2026, 2, 27, 14, 30, 0, 0, time.UTC)
		if !note.Created.Equal(expectedTime) {
			t.Errorf("Created = %v, want %v", note.Created, expectedTime)
		}
	})
}

func TestNoteTaskJSON(t *testing.T) {
	t.Run("it round-trips notes through Task JSON serialization", func(t *testing.T) {
		created := time.Date(2026, 2, 27, 10, 0, 0, 0, time.UTC)
		noteTime1 := time.Date(2026, 2, 27, 11, 0, 0, 0, time.UTC)
		noteTime2 := time.Date(2026, 2, 27, 12, 0, 0, 0, time.UTC)

		original := Task{
			ID:       "tick-a1b2c3",
			Title:    "Task with notes",
			Status:   StatusOpen,
			Priority: 2,
			Notes: []Note{
				{Text: "First note", Created: noteTime1},
				{Text: "Second note", Created: noteTime2},
			},
			Created: created,
			Updated: created,
		}

		data, err := json.Marshal(original)
		if err != nil {
			t.Fatalf("Marshal error: %v", err)
		}

		var got Task
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatalf("Unmarshal error: %v", err)
		}

		if len(got.Notes) != 2 {
			t.Fatalf("len(got.Notes) = %d, want 2 notes", len(got.Notes))
		}
		if got.Notes[0].Text != "First note" {
			t.Errorf("Notes[0].Text = %q, want %q", got.Notes[0].Text, "First note")
		}
		if !got.Notes[0].Created.Equal(noteTime1) {
			t.Errorf("Notes[0].Created = %v, want %v", got.Notes[0].Created, noteTime1)
		}
		if got.Notes[1].Text != "Second note" {
			t.Errorf("Notes[1].Text = %q, want %q", got.Notes[1].Text, "Second note")
		}
		if !got.Notes[1].Created.Equal(noteTime2) {
			t.Errorf("Notes[1].Created = %v, want %v", got.Notes[1].Created, noteTime2)
		}
	})

	t.Run("it omits empty notes slice from Task JSON", func(t *testing.T) {
		created := time.Date(2026, 2, 27, 10, 0, 0, 0, time.UTC)
		tk := Task{
			ID:       "tick-a1b2c3",
			Title:    "No notes",
			Status:   StatusOpen,
			Priority: 2,
			Created:  created,
			Updated:  created,
		}

		data, err := json.Marshal(tk)
		if err != nil {
			t.Fatalf("Marshal error: %v", err)
		}

		s := string(data)
		if strings.Contains(s, `"notes"`) {
			t.Errorf("json.Marshal(task) = %s, want no notes key", s)
		}
	})
}

// withNotes gives a seeded task notes of each text, made at built.
func withNotes(texts ...string) func(*Task) {
	return func(t *Task) {
		for _, text := range texts {
			t.Notes = append(t.Notes, Note{Text: text, Created: built})
		}
	}
}

func TestAddNoteAddsANoteAtTheEnd(t *testing.T) {
	tests := []struct {
		name     string
		in       AddNoteInput
		existing []string
	}{
		{"it adds the first note", AddNoteInput{ID: "tick-aaa111"}, nil},
		{"it adds the note after those the task has", AddNoteInput{ID: "tick-aaa111"}, []string{"First"}},
		{"it resolves the task as typed", AddNoteInput{ID: "aaa"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.in.Text, tt.in.Now = "Looked into it", writeAt
			tasks := []Task{newTask("tick-aaa111", withNotes(tt.existing...)), newTask("tick-bbb222")}

			got, noted, err := AddNote(deepCopyTasks(tasks), tt.in)
			if err != nil {
				t.Fatalf("AddNote(%+v) error = %v", tt.in, err)
			}

			want := newTask("tick-aaa111", withNotes(tt.existing...))
			want.Notes = append(want.Notes, Note{Text: "Looked into it", Created: writeAt})
			want.Updated = writeAt
			if !reflect.DeepEqual(noted, want) {
				t.Errorf("AddNote(%+v) task = %+v, want %+v", tt.in, noted, want)
			}
			if wantTasks := []Task{want, tasks[1]}; !reflect.DeepEqual(got, wantTasks) {
				t.Errorf("AddNote(%+v) tasks = %+v, want %+v", tt.in, got, wantTasks)
			}
		})
	}
}

func TestAddNoteRefusesATaskThatNamesNone(t *testing.T) {
	tasks := []Task{newTask("tick-aaa111")}
	given := deepCopyTasks(tasks)
	in := AddNoteInput{ID: "tick-fff999", Text: "Note", Now: writeAt}

	_, _, err := AddNote(given, in)

	if want := `task "tick-fff999" not found`; err == nil || err.Error() != want {
		t.Errorf("AddNote(%+v) error = %v, want %q", in, err, want)
	}
	if !reflect.DeepEqual(given, tasks) {
		t.Errorf("AddNote(%+v) left tasks %+v after refusing, want %+v", in, given, tasks)
	}
}

func TestRemoveNoteRemovesTheNoteAtTheIndex(t *testing.T) {
	tests := []struct {
		name string
		in   RemoveNoteInput
		left []string
	}{
		{"it removes the first note", RemoveNoteInput{ID: "tick-aaa111", Index: 1}, []string{"Second", "Third"}},
		{"it removes a middle note, keeping the order", RemoveNoteInput{ID: "tick-aaa111", Index: 2}, []string{"First", "Third"}},
		{"it removes the last note", RemoveNoteInput{ID: "tick-aaa111", Index: 3}, []string{"First", "Second"}},
		{"it resolves the task as typed", RemoveNoteInput{ID: "aaa1", Index: 2}, []string{"First", "Third"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.in.Now = writeAt
			tasks := []Task{newTask("tick-aaa111", withNotes("First", "Second", "Third")), newTask("tick-bbb222")}

			got, noted, err := RemoveNote(deepCopyTasks(tasks), tt.in)
			if err != nil {
				t.Fatalf("RemoveNote(%+v) error = %v", tt.in, err)
			}

			want := newTask("tick-aaa111", withNotes(tt.left...))
			want.Updated = writeAt
			if !reflect.DeepEqual(noted, want) {
				t.Errorf("RemoveNote(%+v) task = %+v, want %+v", tt.in, noted, want)
			}
			if wantTasks := []Task{want, tasks[1]}; !reflect.DeepEqual(got, wantTasks) {
				t.Errorf("RemoveNote(%+v) tasks = %+v, want %+v", tt.in, got, wantTasks)
			}
		})
	}
}

func TestRemoveNoteRefuses(t *testing.T) {
	tasks := []Task{
		newTask("tick-aaa111", withNotes("First", "Second")),
		newTask("tick-bbb222"),
		newTask("tick-ccc333", withNotes("Only")),
	}
	tests := []struct {
		name string
		in   RemoveNoteInput
		want string
	}{
		{"it refuses a task that names none", RemoveNoteInput{ID: "tick-fff999", Index: 1}, `task "tick-fff999" not found`},
		{"it refuses a task with no notes", RemoveNoteInput{ID: "tick-bbb222", Index: 1}, "task has no notes to remove"},
		{"it refuses an index past the last note", RemoveNoteInput{ID: "tick-aaa111", Index: 3}, "index 3 out of range: task has 2 notes"},
		{"it refuses an index below 1", RemoveNoteInput{ID: "tick-aaa111", Index: 0}, "index 0 out of range: task has 2 notes"},
		{"it counts a single note in the singular", RemoveNoteInput{ID: "tick-ccc333", Index: 2}, "index 2 out of range: task has 1 note"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.in.Now = writeAt
			given := deepCopyTasks(tasks)

			_, _, err := RemoveNote(given, tt.in)

			if err == nil || err.Error() != tt.want {
				t.Errorf("RemoveNote(%+v) error = %v, want %q", tt.in, err, tt.want)
			}
			if !reflect.DeepEqual(given, tasks) {
				t.Errorf("RemoveNote(%+v) left tasks %+v after refusing, want %+v", tt.in, given, tasks)
			}
		})
	}
}
