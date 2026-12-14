package cli

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

func TestNoteAdd(t *testing.T) {
	now := tasktest.Built

	t.Run("it adds a note to a task", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := runTick(t, dir, "note", "add", "tick-aaa111", "Started investigating")
		if exitCode != 0 {
			t.Fatalf(`tick note add tick-aaa111 "Started investigating" exit code = %d, want 0`, exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-aaa111")
		if len(found.Notes) != 1 {
			t.Fatalf("notes count = %d, want 1", len(found.Notes))
		}
		if found.Notes[0].Text != "Started investigating" {
			t.Errorf("note text = %q, want %q", found.Notes[0].Text, "Started investigating")
		}
	})

	t.Run("it collects text from multiple remaining args", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := runTick(t, dir, "note", "add", "tick-aaa111", "Started", "investigating", "the", "issue")
		if exitCode != 0 {
			t.Fatalf("tick note add tick-aaa111 Started investigating the issue exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-aaa111")
		if len(found.Notes) != 1 {
			t.Fatalf("notes count = %d, want 1", len(found.Notes))
		}
		if found.Notes[0].Text != "Started investigating the issue" {
			t.Errorf("note text = %q, want %q", found.Notes[0].Text, "Started investigating the issue")
		}
	})

	t.Run("it errors when id is missing", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "note", "add")
		if exitCode != 2 {
			t.Errorf("tick note add exit code = %d, want 2", exitCode)
		}
		if want := "Error: task ID is required\nUsage: tick note add <id> <text>\n"; stderr != want {
			t.Errorf("tick note add stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when text is missing", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runTick(t, dir, "note", "add", "tick-aaa111")
		if exitCode != 2 {
			t.Errorf("tick note add tick-aaa111 exit code = %d, want 2", exitCode)
		}
		if want := "Error: note text is required and cannot be empty\n"; stderr != want {
			t.Errorf("tick note add tick-aaa111 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when text exceeds 2000 chars", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		longText := strings.Repeat("a", 2001)
		_, stderr, exitCode := runTick(t, dir, "note", "add", "tick-aaa111", longText)
		if exitCode != 2 {
			t.Errorf("tick note add tick-aaa111 %s exit code = %d, want 2", longText, exitCode)
		}
		if want := "Error: note text is 2001 characters, over the 2000-character limit; nothing was saved\n"; stderr != want {
			t.Errorf("tick note add tick-aaa111 <2001 characters> stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when task not found", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "note", "add", "tick-nonexist", "some note")
		if exitCode != 1 {
			t.Errorf(`tick note add tick-nonexist "some note" exit code = %d, want 1`, exitCode)
		}
		if want := "Error: task \"tick-nonexist\" not found\n"; stderr != want {
			t.Errorf(`tick note add tick-nonexist "some note" stderr = %q, want %q`, stderr, want)
		}
	})

	t.Run("it resolves partial ID for note add", func(t *testing.T) {
		taskA := tasktest.New("tick-a3f1b2", tasktest.Titled("Task A"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := runTick(t, dir, "note", "add", "a3f", "A partial ID note")
		if exitCode != 0 {
			t.Fatalf(`tick note add a3f "A partial ID note" exit code = %d, want 0`, exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-a3f1b2")
		if len(found.Notes) != 1 {
			t.Fatalf("notes count = %d, want 1", len(found.Notes))
		}
		if found.Notes[0].Text != "A partial ID note" {
			t.Errorf("note text = %q, want %q", found.Notes[0].Text, "A partial ID note")
		}
	})

	t.Run("it updates task Updated timestamp", func(t *testing.T) {
		pastTime := now.Add(-1 * time.Hour)
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"), tasktest.CreatedAt(pastTime))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := runTick(t, dir, "note", "add", "tick-aaa111", "Updating timestamp")
		if exitCode != 0 {
			t.Fatalf(`tick note add tick-aaa111 "Updating timestamp" exit code = %d, want 0`, exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-aaa111")
		if !found.Updated.Equal(testStamp) {
			t.Errorf("updated = %v, want %v", found.Updated, testStamp)
		}
	})

	t.Run("it stamps the note with the clock's time", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := runTick(t, dir, "note", "add", "tick-aaa111", "Timestamped note")
		if exitCode != 0 {
			t.Fatalf(`tick note add tick-aaa111 "Timestamped note" exit code = %d, want 0`, exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-aaa111")
		if len(found.Notes) != 1 {
			t.Fatalf("notes count = %d, want 1", len(found.Notes))
		}
		if got := found.Notes[0].Created; !got.Equal(testStamp) {
			t.Errorf("note created = %v, want %v", got, testStamp)
		}
	})
}

func TestNoteRemove(t *testing.T) {
	now := tasktest.Built

	t.Run("it removes note at index 1", func(t *testing.T) {
		taskA := tasktest.New(
			"tick-aaa111",
			tasktest.Titled("Task A"),
			tasktest.Noted(
				task.Note{Text: "First note", Created: now},
				task.Note{Text: "Second note", Created: now},
			),
		)
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := runTick(t, dir, "note", "remove", "tick-aaa111", "1")
		if exitCode != 0 {
			t.Fatalf("tick note remove tick-aaa111 1 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-aaa111")
		if len(found.Notes) != 1 {
			t.Fatalf("notes count = %d, want 1", len(found.Notes))
		}
		if found.Notes[0].Text != "Second note" {
			t.Errorf("remaining note text = %q, want %q", found.Notes[0].Text, "Second note")
		}
	})

	t.Run("it removes note at last index", func(t *testing.T) {
		taskA := tasktest.New(
			"tick-aaa111",
			tasktest.Titled("Task A"),
			tasktest.Noted(
				task.Note{Text: "First note", Created: now},
				task.Note{Text: "Second note", Created: now},
				task.Note{Text: "Third note", Created: now},
			),
		)
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := runTick(t, dir, "note", "remove", "tick-aaa111", "3")
		if exitCode != 0 {
			t.Fatalf("tick note remove tick-aaa111 3 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-aaa111")
		if len(found.Notes) != 2 {
			t.Fatalf("notes count = %d, want 2", len(found.Notes))
		}
		if found.Notes[0].Text != "First note" {
			t.Errorf("notes[0] text = %q, want %q", found.Notes[0].Text, "First note")
		}
		if found.Notes[1].Text != "Second note" {
			t.Errorf("notes[1] text = %q, want %q", found.Notes[1].Text, "Second note")
		}
	})

	t.Run("it removes middle note preserving order", func(t *testing.T) {
		taskA := tasktest.New(
			"tick-aaa111",
			tasktest.Titled("Task A"),
			tasktest.Noted(
				task.Note{Text: "First note", Created: now},
				task.Note{Text: "Second note", Created: now},
				task.Note{Text: "Third note", Created: now},
			),
		)
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := runTick(t, dir, "note", "remove", "tick-aaa111", "2")
		if exitCode != 0 {
			t.Fatalf("tick note remove tick-aaa111 2 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-aaa111")
		if len(found.Notes) != 2 {
			t.Fatalf("notes count = %d, want 2", len(found.Notes))
		}
		if found.Notes[0].Text != "First note" {
			t.Errorf("notes[0] text = %q, want %q", found.Notes[0].Text, "First note")
		}
		if found.Notes[1].Text != "Third note" {
			t.Errorf("notes[1] text = %q, want %q", found.Notes[1].Text, "Third note")
		}
	})

	t.Run("it errors on index 0", func(t *testing.T) {
		taskA := tasktest.New(
			"tick-aaa111",
			tasktest.Titled("Task A"),
			tasktest.Noted(
				task.Note{Text: "First note", Created: now},
			),
		)
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runTick(t, dir, "note", "remove", "tick-aaa111", "0")
		if exitCode != 2 {
			t.Errorf("tick note remove tick-aaa111 0 exit code = %d, want 2", exitCode)
		}
		if want := "Error: invalid index \"0\": must be an integer of 1 or more\n"; stderr != want {
			t.Errorf("tick note remove tick-aaa111 0 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors on negative index", func(t *testing.T) {
		taskA := tasktest.New(
			"tick-aaa111",
			tasktest.Titled("Task A"),
			tasktest.Noted(
				task.Note{Text: "First note", Created: now},
			),
		)
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runTick(t, dir, "note", "remove", "tick-aaa111", "-1")
		if exitCode != 2 {
			t.Errorf("tick note remove tick-aaa111 -1 exit code = %d, want 2", exitCode)
		}
		if want := "Error: invalid index \"-1\": must be an integer of 1 or more\n"; stderr != want {
			t.Errorf("tick note remove tick-aaa111 -1 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when index exceeds note count", func(t *testing.T) {
		taskA := tasktest.New(
			"tick-aaa111",
			tasktest.Titled("Task A"),
			tasktest.Noted(
				task.Note{Text: "First note", Created: now},
				task.Note{Text: "Second note", Created: now},
			),
		)
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runTick(t, dir, "note", "remove", "tick-aaa111", "3")
		if exitCode != 1 {
			t.Errorf("tick note remove tick-aaa111 3 exit code = %d, want 1", exitCode)
		}
		if want := "Error: index 3 out of range: task has 2 notes\n"; stderr != want {
			t.Errorf("tick note remove tick-aaa111 3 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors on non-integer index", func(t *testing.T) {
		taskA := tasktest.New(
			"tick-aaa111",
			tasktest.Titled("Task A"),
			tasktest.Noted(
				task.Note{Text: "First note", Created: now},
			),
		)
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runTick(t, dir, "note", "remove", "tick-aaa111", "abc")
		if exitCode != 2 {
			t.Errorf("tick note remove tick-aaa111 abc exit code = %d, want 2", exitCode)
		}
		if want := "Error: invalid index \"abc\": must be an integer of 1 or more\n"; stderr != want {
			t.Errorf("tick note remove tick-aaa111 abc stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when task has no notes", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, stderr, exitCode := runTick(t, dir, "note", "remove", "tick-aaa111", "1")
		if exitCode != 1 {
			t.Errorf("tick note remove tick-aaa111 1 exit code = %d, want 1", exitCode)
		}
		if want := "Error: task has no notes to remove\n"; stderr != want {
			t.Errorf("tick note remove tick-aaa111 1 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it errors when task not found", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "note", "remove", "tick-nonexist", "1")
		if exitCode != 1 {
			t.Errorf("tick note remove tick-nonexist 1 exit code = %d, want 1", exitCode)
		}
		if want := "Error: task \"tick-nonexist\" not found\n"; stderr != want {
			t.Errorf("tick note remove tick-nonexist 1 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it resolves partial ID for note remove", func(t *testing.T) {
		taskA := tasktest.New(
			"tick-a3f1b2",
			tasktest.Titled("Task A"),
			tasktest.Noted(
				task.Note{Text: "First note", Created: now},
				task.Note{Text: "Second note", Created: now},
			),
		)
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := runTick(t, dir, "note", "remove", "a3f", "1")
		if exitCode != 0 {
			t.Fatalf("tick note remove a3f 1 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-a3f1b2")
		if len(found.Notes) != 1 {
			t.Fatalf("notes count = %d, want 1", len(found.Notes))
		}
		if found.Notes[0].Text != "Second note" {
			t.Errorf("remaining note text = %q, want %q", found.Notes[0].Text, "Second note")
		}
	})

	t.Run("it updates task Updated timestamp on remove", func(t *testing.T) {
		pastTime := now.Add(-1 * time.Hour)
		taskA := tasktest.New(
			"tick-aaa111",
			tasktest.Titled("Task A"),
			tasktest.Noted(
				task.Note{Text: "First note", Created: pastTime},
			),
			tasktest.CreatedAt(pastTime),
		)
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		_, _, exitCode := runTick(t, dir, "note", "remove", "tick-aaa111", "1")
		if exitCode != 0 {
			t.Fatalf("tick note remove tick-aaa111 1 exit code = %d, want 0", exitCode)
		}

		tasks := readPersistedTasks(t, tickDir)
		found := findTask(t, tasks, "tick-aaa111")
		if !found.Updated.Equal(testStamp) {
			t.Errorf("updated = %v, want %v", found.Updated, testStamp)
		}
	})
}

func TestNoteNoSubcommand(t *testing.T) {
	t.Run("it errors when no sub-subcommand given", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "note")
		if exitCode != 2 {
			t.Errorf("tick note exit code = %d, want 2", exitCode)
		}
		if want := "Error: sub-command is required\nUsage: tick note add <id> <text>\n       tick note remove <id> <index>\n"; stderr != want {
			t.Errorf("tick note stderr = %q, want %q", stderr, want)
		}
	})
}

func TestNoteTreeRejection(t *testing.T) {
	t.Run("it rejects tree as unknown note sub-command", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "note", "tree")
		if exitCode == 0 {
			t.Fatal("expected non-zero exit code for tick note tree")
		}
		if want := "Error: unknown note sub-command \"tree\"\nUsage: tick note add <id> <text>\n       tick note remove <id> <index>\n"; stderr != want {
			t.Errorf("tick note tree stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it does not reference note tree in flag error", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, exitCode := runTick(t, dir, "note", "tree", "--foo")
		if exitCode == 0 {
			t.Fatal("expected non-zero exit code for tick note tree --foo")
		}
		if want := "Error: unknown flag \"--foo\" for \"note\"\nRun tick help note for usage.\n"; stderr != want {
			t.Errorf("tick note tree --foo stderr = %q, want %q", stderr, want)
		}
	})
}

func TestNoteIndex(t *testing.T) {
	now := tasktest.Built

	t.Run("it matches the index note remove accepts", func(t *testing.T) {
		taskA := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{taskA})

		for _, text := range []string{"First note", "Second note", "Third note"} {
			if _, _, code := runTick(t, dir, "note", "add", "tick-aaa111", text); code != 0 {
				t.Fatalf("note add %q exit code = %d, want 0", text, code)
			}
		}

		stdout, _, code := runTick(t, dir, "show", "tick-aaa111", "--toon")
		if code != 0 {
			t.Fatalf("show exit code = %d, want 0", code)
		}
		notes := decodeToonNotes(t, stdout)
		if len(notes) != 3 {
			t.Fatalf("notes length = %d, want 3", len(notes))
		}
		var secondIndex float64
		for _, note := range notes {
			if note["text"] == "Second note" {
				secondIndex, _ = note["index"].(float64)
			}
		}
		if secondIndex == 0 {
			t.Fatalf("second note not found in %#v", notes)
		}

		if _, _, code := runTick(t, dir, "note", "remove", "tick-aaa111", strconv.Itoa(int(secondIndex))); code != 0 {
			t.Fatalf("note remove exit code = %d, want 0", code)
		}

		remaining := notesTextsOf(t, readPersistedTasks(t, tickDir), "tick-aaa111")
		want := []string{"First note", "Third note"}
		if !slices.Equal(remaining, want) {
			t.Errorf("remaining notes = %#v, want %#v", remaining, want)
		}
	})

	t.Run("it renders notes in stored order when created stamps run backwards", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{descendingStampTask(now)})

		stdout, _, code := runTick(t, dir, "show", "tick-aaa111", "--toon")
		if code != 0 {
			t.Fatalf("show exit code = %d, want 0", code)
		}
		notes := decodeToonNotes(t, stdout)
		if len(notes) != 2 {
			t.Fatalf("notes length = %d, want 2", len(notes))
		}
		wantRows := []struct {
			index float64
			text  string
		}{{1, "FIRST in file, later stamp"}, {2, "SECOND in file, earlier stamp"}}
		for i, want := range wantRows {
			if notes[i]["index"] != want.index || notes[i]["text"] != want.text {
				t.Errorf("notes[%d] = %#v, want index %v text %q", i, notes[i], want.index, want.text)
			}
		}
	})

	t.Run("it removes the note the published index names when stamps run backwards", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{descendingStampTask(now)})

		if _, _, code := runTick(t, dir, "note", "remove", "tick-aaa111", "1"); code != 0 {
			t.Fatalf("note remove exit code = %d, want 0", code)
		}

		remaining := notesTextsOf(t, readPersistedTasks(t, tickDir), "tick-aaa111")
		want := []string{"SECOND in file, earlier stamp"}
		if !slices.Equal(remaining, want) {
			t.Errorf("remaining notes = %#v, want %#v", remaining, want)
		}
	})

	t.Run("it narrows to the first stored note when stamps run backwards", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{descendingStampTask(now)})

		stdout, _, code := runTick(t, dir, "show", "tick-aaa111", "--toon", "--field", "notes.1")
		if code != 0 {
			t.Fatalf("show exit code = %d, want 0", code)
		}
		if stdout != "FIRST in file, later stamp\n" {
			t.Errorf("stdout = %q, want %q", stdout, "FIRST in file, later stamp\n")
		}

		_, stderr, code := runTick(t, dir, "show", "tick-aaa111", "--toon", "--field", "notes.3")
		if code == 0 {
			t.Fatal("show --field notes.3 exit code = 0, want non-zero")
		}
		if want := "Error: notes.3 out of range: task has 2 notes\n"; stderr != want {
			t.Errorf("tick show tick-aaa111 --toon --field notes.3 stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it keeps insertion order for notes sharing a created timestamp", func(t *testing.T) {
		taskA := tasktest.New(
			"tick-aaa111",
			tasktest.Titled("Task A"),
			tasktest.Noted(
				task.Note{Text: "Zulu first", Created: now},
				task.Note{Text: "Alpha second", Created: now},
			),
		)
		dir, _ := setupTickProjectWithTasks(t, []task.Task{taskA})

		stdout, _, code := runTick(t, dir, "show", "tick-aaa111", "--toon")
		if code != 0 {
			t.Fatalf("show exit code = %d, want 0", code)
		}
		notes := decodeToonNotes(t, stdout)
		if len(notes) != 2 {
			t.Fatalf("notes length = %d, want 2", len(notes))
		}
		wantRows := []struct {
			index float64
			text  string
		}{{1, "Zulu first"}, {2, "Alpha second"}}
		for i, want := range wantRows {
			if notes[i]["index"] != want.index || notes[i]["text"] != want.text {
				t.Errorf("notes[%d] = %#v, want index %v text %q", i, notes[i], want.index, want.text)
			}
		}
	})
}

// descendingStampTask returns a task whose stored notes carry stamps running
// backwards against their stored order.
func descendingStampTask(now time.Time) task.Task {
	return tasktest.New(
		"tick-aaa111",
		tasktest.Titled("Task A"),
		tasktest.Noted(
			task.Note{Text: "FIRST in file, later stamp", Created: now},
			task.Note{Text: "SECOND in file, earlier stamp", Created: now.Add(-time.Hour)},
		),
		tasktest.CreatedAt(now.Add(-time.Hour)),
		tasktest.UpdatedAt(now),
	)
}

// notesTextsOf returns the note texts of the named task, in stored order.
func notesTextsOf(t *testing.T, tasks []task.Task, id task.ID) []string {
	t.Helper()
	for _, tk := range tasks {
		if tk.ID != id {
			continue
		}
		texts := make([]string, 0, len(tk.Notes))
		for _, n := range tk.Notes {
			texts = append(texts, n.Text)
		}
		return texts
	}
	t.Fatalf("task %q not found", id)
	return nil
}

func TestNoteAddFreeText(t *testing.T) {
	existingTask := tasktest.New("tick-aaa111", tasktest.Titled("Task A"))

	addedNoteText := func(t *testing.T, tickDir string) string {
		t.Helper()
		tk := persistedTask(t, tickDir, existingTask.ID)
		if len(tk.Notes) != 1 {
			t.Fatalf("notes count = %d, want 1", len(tk.Notes))
		}
		return tk.Notes[0].Text
	}

	t.Run("it accepts dash-leading note text without the marker", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "note", "add", string(existingTask.ID), "- read the header")
		if exitCode != 0 {
			t.Fatalf(`tick note add %s "- read the header" exit code = %d, want 0; stderr = %q`, string(existingTask.ID), exitCode, stderr)
		}
		if got := addedNoteText(t, tickDir); got != "- read the header" {
			t.Errorf("note text = %q, want %q", got, "- read the header")
		}
	})

	t.Run("it accepts note text beginning with two dashes", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "note", "add", string(existingTask.ID), "--not-a-flag")
		if exitCode != 0 {
			t.Fatalf("tick note add %s --not-a-flag exit code = %d, want 0; stderr = %q", string(existingTask.ID), exitCode, stderr)
		}
		if got := addedNoteText(t, tickDir); got != "--not-a-flag" {
			t.Errorf("note text = %q, want %q", got, "--not-a-flag")
		}
	})

	t.Run("it still rejects a flag before the task id", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "note", "add", "--bogus", string(existingTask.ID), "text")
		if exitCode != 2 {
			t.Fatalf("tick note add --bogus %s text exit code = %d, want 2", string(existingTask.ID), exitCode)
		}
		want := "Error: unknown flag \"--bogus\" for \"note add\"\nRun tick help note for usage.\n"
		if stderr != want {
			t.Errorf("tick note add --bogus %s text stderr = %q, want %q", existingTask.ID, stderr, want)
		}
	})

	t.Run("it still resolves a global flag after the text", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{existingTask})

		stdout, stderr, exitCode := runTick(t, dir, "note", "add", string(existingTask.ID), "text", "--json")
		if exitCode != 0 {
			t.Fatalf("tick note add %s text --json exit code = %d, want 0; stderr = %q", string(existingTask.ID), exitCode, stderr)
		}
		var doc map[string]any
		if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
			t.Fatalf("stdout is not JSON: %v (stdout = %q)", err, stdout)
		}
	})

	t.Run("it needs the marker for text that spells a global flag", func(t *testing.T) {
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "note", "add", string(existingTask.ID), "--", "--json")
		if exitCode != 0 {
			t.Fatalf("tick note add %s -- --json exit code = %d, want 0; stderr = %q", string(existingTask.ID), exitCode, stderr)
		}
		if got := addedNoteText(t, tickDir); got != "--json" {
			t.Errorf("note text = %q, want %q", got, "--json")
		}
	})

	t.Run("it keeps full validation on note remove", func(t *testing.T) {
		dir, _ := setupTickProjectWithTasks(t, []task.Task{existingTask})

		_, stderr, exitCode := runTick(t, dir, "note", "remove", string(existingTask.ID), "--bogus", "1")
		if exitCode != 2 {
			t.Fatalf("tick note remove %s --bogus 1 exit code = %d, want 2", string(existingTask.ID), exitCode)
		}
		want := "Error: unknown flag \"--bogus\" for \"note remove\"\nRun tick help note for usage.\n"
		if stderr != want {
			t.Errorf("tick note remove %s --bogus 1 stderr = %q, want %q", existingTask.ID, stderr, want)
		}
	})
}
