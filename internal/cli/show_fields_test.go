package cli

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
	"github.com/leeovery/tick/internal/task/tasktest"
)

// parseSelection parses args and fails the test if parsing returns an error.
func parseSelection(t *testing.T, args ...string) (string, *FieldSelection) {
	t.Helper()
	id, sel, err := parseShowArgs(args, nil)
	if err != nil {
		t.Fatalf("parseShowArgs(%v) returned error: %v", args, err)
	}
	return id, sel
}

// selectedNames returns the selected names in first-seen order.
func selectedNames(sel *FieldSelection) []string {
	if sel == nil {
		return nil
	}
	return sel.names
}

func TestParseShowArgs(t *testing.T) {
	t.Run("it returns a nil selection when no flag is present", func(t *testing.T) {
		id, sel := parseSelection(t, "tick-a1b2")
		if id != "tick-a1b2" {
			t.Errorf("id = %q, want %q", id, "tick-a1b2")
		}
		if sel != nil {
			t.Errorf("selection = %v, want nil", sel)
		}
	})

	t.Run("it accepts a comma-separated list of field names", func(t *testing.T) {
		_, sel := parseSelection(t, "tick-a1b2", "--field", "title,status")
		want := []string{"title", "status"}
		if got := selectedNames(sel); !slices.Equal(got, want) {
			t.Errorf("names = %v, want %v", got, want)
		}
	})

	t.Run("it accepts the plural spelling", func(t *testing.T) {
		_, sel := parseSelection(t, "tick-a1b2", "--fields", "title")
		if got := selectedNames(sel); !slices.Equal(got, []string{"title"}) {
			t.Errorf("names = %v, want [title]", got)
		}
	})

	t.Run("it composes repeated flags", func(t *testing.T) {
		_, sel := parseSelection(t, "tick-a1b2", "--field", "title", "--fields", "status")
		want := []string{"title", "status"}
		if got := selectedNames(sel); !slices.Equal(got, want) {
			t.Errorf("names = %v, want %v", got, want)
		}
	})

	t.Run("it trims whitespace around names", func(t *testing.T) {
		_, sel := parseSelection(t, "tick-a1b2", "--field", "title, status")
		want := []string{"title", "status"}
		if got := selectedNames(sel); !slices.Equal(got, want) {
			t.Errorf("names = %v, want %v", got, want)
		}
	})

	t.Run("it collapses a repeated name", func(t *testing.T) {
		_, sel := parseSelection(t, "tick-a1b2", "--field", "title,title")
		if sel.Len() != 1 {
			t.Errorf("Len() = %d, want 1", sel.Len())
		}
		only, ok := sel.Only()
		if !ok || only != "title" {
			t.Errorf("Only() = %q, %v; want \"title\", true", only, ok)
		}
	})

	t.Run("it collapses a repeated position", func(t *testing.T) {
		_, sel := parseSelection(t, "tick-a1b2", "--field", "notes.2,notes.3,notes.2")
		if got := sel.Positions("notes"); !slices.Equal(got, []int{2, 3}) {
			t.Errorf("Positions(notes) = %v, want [2 3]", got)
		}
	})

	t.Run("it collapses a repeated position across flags", func(t *testing.T) {
		_, sel := parseSelection(t, "tick-a1b2", "--field", "notes.3", "--field", "notes.3")
		if got := sel.Positions("notes"); !slices.Equal(got, []int{3}) {
			t.Errorf("Positions(notes) = %v, want [3]", got)
		}
	})

	t.Run("it reports several names as not a single selection", func(t *testing.T) {
		_, sel := parseSelection(t, "tick-a1b2", "--field", "title,status")
		if sel.Len() != 2 {
			t.Errorf("Len() = %d, want 2", sel.Len())
		}
		if _, ok := sel.Only(); ok {
			t.Error("Only() reported a single name for a two-name selection")
		}
	})

	t.Run("it reads the task ID past the flag value", func(t *testing.T) {
		id, sel := parseSelection(t, "--field", "title", "tick-a1b2")
		if id != "tick-a1b2" {
			t.Errorf("id = %q, want %q", id, "tick-a1b2")
		}
		if !sel.includes("title") {
			t.Error("title should be selected")
		}
	})

	t.Run("it recognises every registered name", func(t *testing.T) {
		for _, name := range slices.Sorted(maps.Keys(showFields)) {
			t.Run(name, func(t *testing.T) {
				_, sel, err := parseShowArgs([]string{"tick-a1b2", "--field", name}, nil)
				if err != nil {
					t.Errorf("parseShowArgs(--field %s) error = %v", name, err)
					return
				}
				if !sel.includes(name) {
					t.Errorf("parseShowArgs(--field %s) leaves %q unselected, want it selected", name, name)
				}
			})
		}
	})

	t.Run("it narrows a list section to a position", func(t *testing.T) {
		_, sel := parseSelection(t, "tick-a1b2", "--field", "notes.2")
		if !sel.includes("notes") {
			t.Fatal("notes should be selected")
		}
		if got := sel.Positions("notes"); !slices.Equal(got, []int{2}) {
			t.Errorf("Positions(notes) = %v, want [2]", got)
		}
	})

	t.Run("it takes a section whole when named both whole and by position", func(t *testing.T) {
		_, sel := parseSelection(t, "tick-a1b2", "--field", "notes,notes.2")
		if got := sel.Positions("notes"); got != nil {
			t.Errorf("Positions(notes) = %v, want nil", got)
		}
		if sel.Len() != 1 {
			t.Errorf("Len() = %d, want 1", sel.Len())
		}
	})

	t.Run("it discards positions recorded before the section is named whole", func(t *testing.T) {
		_, sel := parseSelection(t, "tick-a1b2", "--field", "notes.2,notes")
		if got := sel.Positions("notes"); got != nil {
			t.Errorf("Positions(notes) = %v, want nil", got)
		}
	})

	t.Run("it reports nil positions for a name taken whole", func(t *testing.T) {
		_, sel := parseSelection(t, "tick-a1b2", "--field", "title")
		if got := sel.Positions("title"); got != nil {
			t.Errorf("Positions(title) = %v, want nil", got)
		}
		if sel.includes("status") {
			t.Error("status should not be selected")
		}
	})

	t.Run("it accepts positions past the end, for the task to judge", func(t *testing.T) {
		_, sel := parseSelection(t, "tick-a1b2", "--field", "notes.9,notes.10")
		if got := sel.Positions("notes"); !slices.Equal(got, []int{9, 10}) {
			t.Errorf("Positions(notes) = %v, want [9 10]", got)
		}
	})

	t.Run("it refuses a position below 1 in the voice every count and index takes", func(t *testing.T) {
		for _, pos := range []string{"0", "-1"} {
			t.Run(pos, func(t *testing.T) {
				_, _, err := parseShowArgs([]string{"tick-a1b2", "--field", "notes." + pos}, nil)
				assertFix(t, err, fmt.Sprintf("invalid notes position %q: must be an integer of 1 or more", pos), "Run tick help show for usage.")
			})
		}
	})

	t.Run("it rejects unrecognised names", func(t *testing.T) {
		cases := []struct {
			args []string
			name string
		}{
			{[]string{"tick-a1b2", "--field", "titel"}, "titel"},
			{[]string{"tick-a1b2", "--field", "title,,status"}, ""},
			{[]string{"tick-a1b2", "--field", "title,"}, ""},
			{[]string{"tick-a1b2", "--field", "notes.x"}, "notes.x"},
			{[]string{"tick-a1b2", "--field", "notes.1.2"}, "notes.1.2"},
			{[]string{"tick-a1b2", "--field", "title.1"}, "title.1"},
			{[]string{"tick-a1b2", "--field", "titel.1"}, "titel.1"},
		}
		for _, tc := range cases {
			t.Run(fmt.Sprintf("%q", tc.args[2]), func(t *testing.T) {
				_, _, err := parseShowArgs(tc.args, nil)
				if err == nil {
					t.Errorf("parseShowArgs(%v) returned nil error", tc.args)
					return
				}
				assertFix(t, err, `unknown field "`+tc.name+`" for "show"`, "Run tick help show for usage.")
			})
		}
	})

	t.Run("it reads a value naming nothing as a missing value", func(t *testing.T) {
		for _, value := range []string{"", " ", ",", " , "} {
			t.Run(fmt.Sprintf("%q", value), func(t *testing.T) {
				_, _, err := parseShowArgs([]string{"tick-a1b2", "--fields", value}, nil)
				assertFix(t, err, "--fields requires a value", "Run tick help show for usage.")
			})
		}
	})

	t.Run("it rejects a flag with no value, naming the flag given", func(t *testing.T) {
		for _, flag := range []string{"--field", "--fields"} {
			t.Run(flag, func(t *testing.T) {
				_, _, err := parseShowArgs([]string{"tick-a1b2", flag}, nil)
				if err == nil {
					t.Fatalf("parseShowArgs with bare %s returned nil error", flag)
				}
				if want := flag + " requires a value"; err.Error() != want {
					t.Errorf("parseShowArgs with bare %s error = %q, want %q", flag, err.Error(), want)
				}
			})
		}
	})

	t.Run("it returns an empty ID when none is given", func(t *testing.T) {
		id, sel := parseSelection(t, "--field", "title")
		if id != "" {
			t.Errorf("id = %q, want empty", id)
		}
		if sel == nil {
			t.Fatalf("sel = %+v, want selection to not be nil", sel)
		}
	})
}

func TestShowFieldFlag(t *testing.T) {
	newProject := func(t *testing.T) string {
		t.Helper()
		dir, _ := setupTickProjectWithTasks(t, []task.Task{
			tasktest.New("tick-a1b2c3", tasktest.Titled("Add login")),
		})
		return dir
	}

	t.Run("it renders the named fields for a recognised selection", func(t *testing.T) {
		dir := newProject(t)

		selected, stderr, code := runTick(t, dir, "--pretty", "show", "tick-a1b2c3", "--field", "title,status")
		if code != 0 {
			t.Fatalf("exit code with --field = %d, want 0; stderr = %q", code, stderr)
		}
		want := "Title:    Add login\nStatus:   open\n"
		if selected != want {
			t.Errorf("output with --field = %q, want %q", selected, want)
		}
	})

	t.Run("it resolves the task with the flag before the ID", func(t *testing.T) {
		dir := newProject(t)

		stdout, stderr, code := runTick(t, dir, "--pretty", "show", "--field", "title", "tick-a1b2c3")
		if code != 0 {
			t.Fatalf("tick --pretty show --field title tick-a1b2c3 exit code = %d, want 0; stderr = %q", code, stderr)
		}
		if stdout != "Add login\n" {
			t.Errorf("stdout = %q, want the resolved task's title", stdout)
		}
	})

	t.Run("it recognises a name the task does not carry", func(t *testing.T) {
		dir := newProject(t)

		_, stderr, code := runTick(t, dir, "show", "tick-a1b2c3", "--field", "closed")
		if code != 0 {
			t.Fatalf("tick show tick-a1b2c3 --field closed exit code = %d, want 0; stderr = %q", code, stderr)
		}
	})

	t.Run("it rejects an unrecognised field name", func(t *testing.T) {
		dir := newProject(t)

		stdout, stderr, code := runTick(t, dir, "--pretty", "show", "tick-a1b2c3", "--field", "titel")
		if code == 0 {
			t.Fatal("exit code = 0, want non-zero")
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if want := "Error: unknown field \"titel\" for \"show\"\nRun tick help show for usage.\n"; stderr != want {
			t.Errorf("tick --pretty show tick-a1b2c3 --field titel stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it reads an empty value as a missing one", func(t *testing.T) {
		dir := newProject(t)

		stdout, stderr, code := runTick(t, dir, "--pretty", "show", "tick-a1b2c3", "--field", "")
		if code == 0 {
			t.Fatal("exit code = 0, want non-zero")
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if want := "Error: --field requires a value\nRun tick help show for usage.\n"; stderr != want {
			t.Errorf(`tick --pretty show tick-a1b2c3 --field "" stderr = %q, want %q`, stderr, want)
		}
	})

	t.Run("it rejects a blank name from a doubled comma", func(t *testing.T) {
		dir := newProject(t)

		stdout, _, code := runTick(t, dir, "--pretty", "show", "tick-a1b2c3", "--field", "title,,status")
		if code == 0 {
			t.Fatal("exit code = 0, want non-zero")
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
	})

	t.Run("it rejects a trailing comma", func(t *testing.T) {
		dir := newProject(t)

		stdout, _, code := runTick(t, dir, "--pretty", "show", "tick-a1b2c3", "--field", "title,")
		if code == 0 {
			t.Fatal("exit code = 0, want non-zero")
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
	})

	t.Run("it rejects a flag with no value", func(t *testing.T) {
		dir := newProject(t)

		stdout, stderr, code := runTick(t, dir, "--pretty", "show", "tick-a1b2c3", "--field")
		if code == 0 {
			t.Fatal("exit code = 0, want non-zero")
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if want := "Error: --field requires a value\nRun tick help show for usage.\n"; stderr != want {
			t.Errorf("tick --pretty show tick-a1b2c3 --field stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it reports a missing value when a global flag follows the flag", func(t *testing.T) {
		dir := newProject(t)

		_, stderr, code := runTick(t, dir, "show", "tick-a1b2c3", "--field", "--json")
		if code == 0 {
			t.Fatal("exit code = 0, want non-zero")
		}
		if want := "Error: --field requires a value\nRun tick help show for usage.\n"; stderr != want {
			t.Errorf("tick show tick-a1b2c3 --field --json stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it refuses quiet alongside a selection", func(t *testing.T) {
		dir := newProject(t)

		stdout, stderr, code := runTick(t, dir, "show", "tick-a1b2c3", "--quiet", "--field", "title")
		if code == 0 {
			t.Fatal("exit code = 0, want non-zero")
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want empty", stdout)
		}
		if want := "Error: --quiet cannot be combined with --field\n"; stderr != want {
			t.Errorf("tick show tick-a1b2c3 --quiet --field title stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it still prints the ID under quiet with no selection", func(t *testing.T) {
		dir := newProject(t)

		stdout, stderr, code := runTick(t, dir, "show", "tick-a1b2c3", "--quiet")
		if code != 0 {
			t.Fatalf("tick show tick-a1b2c3 --quiet exit code = %d, want 0; stderr = %q", code, stderr)
		}
		if stdout != "tick-a1b2c3\n" {
			t.Errorf("stdout = %q, want %q", stdout, "tick-a1b2c3\n")
		}
	})

	t.Run("it requires a task ID", func(t *testing.T) {
		dir := newProject(t)

		_, stderr, code := runTick(t, dir, "show", "--field", "title")
		if code == 0 {
			t.Fatal("exit code = 0, want non-zero")
		}
		if want := "Error: task ID is required\nUsage: tick show <id> [flags]\n"; stderr != want {
			t.Errorf("tick show --field title stderr = %q, want %q", stderr, want)
		}
	})

	t.Run("it keeps the flag off other commands", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		_, stderr, code := runTick(t, dir, "create", "New task", "--field", "title")
		if code == 0 {
			t.Fatal("exit code = 0, want non-zero")
		}
		if want := "Error: unknown flag \"--field\" for \"create\"\nRun tick help create for usage.\n"; stderr != want {
			t.Errorf(`tick create "New task" --field title stderr = %q, want %q`, stderr, want)
		}
	})
}

func TestBareFieldValue(t *testing.T) {
	created := time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)
	updated := time.Date(2026, 2, 12, 9, 30, 0, 0, time.UTC)
	closed := time.Date(2026, 2, 12, 8, 0, 0, 0, time.UTC)
	detail := TaskDetail{
		Detail: task.Detail{
			Task: tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Add login"),
				tasktest.Done(),
				tasktest.Prioritised(1),
				tasktest.OfType("feature"),
				tasktest.Described("Fix the parser.\n\nSteps:\n  - read the header"),
				tasktest.ChildOf("tick-ffee00"),
				tasktest.Tagged("api", "ui"),
				tasktest.Referencing("https://example.com", "https://example.org"),
				tasktest.Noted(task.Note{Text: "looked at it", Created: created}, task.Note{Text: "and again", Created: created}),
				tasktest.CreatedAt(created),
				tasktest.UpdatedAt(updated),
				tasktest.ClosedAt(closed),
			),
		},
	}

	bare := func(t *testing.T, field string) (string, bool) {
		t.Helper()
		_, sel := parseSelection(t, "tick-a1b2c3", "--field", field)
		return bareFieldValue(detail, sel)
	}

	tests := []struct {
		field string
		want  string
	}{
		{"id", "tick-a1b2c3"},
		{"title", "Add login"},
		{"status", "done"},
		{"priority", "1"},
		{"type", "feature"},
		{"parent", "tick-ffee00"},
		{"created", task.FormatTimestamp(created)},
		{"updated", task.FormatTimestamp(updated)},
		{"closed", task.FormatTimestamp(closed)},
		{"description", "Fix the parser.\n\nSteps:\n  - read the header"},
	}
	for _, tc := range tests {
		t.Run("it returns the bare value for "+tc.field, func(t *testing.T) {
			got, ok := bare(t, tc.field)
			if !ok {
				t.Fatalf("bareFieldValue(%q) reported not bare", tc.field)
			}
			if got != tc.want {
				t.Errorf("bareFieldValue(%q) = %q, want %q", tc.field, got, tc.want)
			}
		})
	}

	t.Run("it returns an empty value for an absent optional", func(t *testing.T) {
		open := detail
		open.Task.Closed = nil
		_, sel := parseSelection(t, "tick-a1b2c3", "--field", "closed")
		got, ok := bareFieldValue(open, sel)
		if !ok {
			t.Fatal("bareFieldValue(closed) reported not bare")
		}
		if got != "" {
			t.Errorf("bareFieldValue(closed) = %q, want empty", got)
		}
	})

	t.Run("it treats a repeated name as one field", func(t *testing.T) {
		got, ok := bare(t, "title,title")
		if !ok || got != "Add login" {
			t.Errorf("bareFieldValue = %q, %v; want \"Add login\", true", got, ok)
		}
	})

	for _, field := range []string{"notes", "tags", "refs", "children", "blocked_by"} {
		t.Run("it is not bare for the list section "+field, func(t *testing.T) {
			if _, ok := bare(t, field); ok {
				t.Errorf("bareFieldValue(%q) reported bare, want not bare", field)
			}
		})
	}

	cases := []struct {
		field string
		want  string
	}{
		{"notes.2", "and again"},
		{"tags.2", "ui"},
		{"refs.1", "https://example.com"},
	}
	for _, tc := range cases {
		t.Run("it returns the bare value for "+tc.field, func(t *testing.T) {
			got, ok := bare(t, tc.field)
			if !ok {
				t.Fatalf("bareFieldValue(%q) reported not bare", tc.field)
			}
			if got != tc.want {
				t.Errorf("bareFieldValue(%q) = %q, want %q", tc.field, got, tc.want)
			}
		})
	}

	t.Run("it is bare for a repeated position", func(t *testing.T) {
		got, ok := bare(t, "notes.2,notes.2")
		if !ok || got != "and again" {
			t.Errorf("bareFieldValue = %q, %v; want \"and again\", true", got, ok)
		}
	})

	t.Run("it is not bare for two positions in one section", func(t *testing.T) {
		if _, ok := bare(t, "notes.1,notes.2"); ok {
			t.Error("bareFieldValue(notes.1,notes.2) reported bare, want not bare")
		}
	})

	for _, field := range []string{"children.1", "blocked_by.1"} {
		t.Run("it is not bare for the row position "+field, func(t *testing.T) {
			if _, ok := bare(t, field); ok {
				t.Errorf("bareFieldValue(%q) reported bare, want not bare", field)
			}
		})
	}

	t.Run("it is not bare for a position outside the section", func(t *testing.T) {
		if _, ok := bare(t, "notes.9"); ok {
			t.Error("bareFieldValue(notes.9) reported bare, want not bare")
		}
	})

	t.Run("it is not bare for two names", func(t *testing.T) {
		if _, ok := bare(t, "title,status"); ok {
			t.Error("bareFieldValue(title,status) reported bare, want not bare")
		}
	})

	t.Run("it is not bare without a selection", func(t *testing.T) {
		if _, ok := bareFieldValue(detail, nil); ok {
			t.Error("bareFieldValue(nil) reported bare, want not bare")
		}
	})
}

func TestSelectedItems(t *testing.T) {
	items := []string{"a", "b", "c"}

	t.Run("it returns every item with its position for no positions", func(t *testing.T) {
		got, positions := selectedItems(items, nil)
		if !slices.Equal(got, items) {
			t.Errorf("items = %#v, want %#v", got, items)
		}
		if !slices.Equal(positions, []int{1, 2, 3}) {
			t.Errorf("positions = %#v, want [1 2 3]", positions)
		}
	})

	t.Run("it returns the named item with its position", func(t *testing.T) {
		got, positions := selectedItems(items, []int{2})
		if !slices.Equal(got, []string{"b"}) {
			t.Errorf("items = %#v, want [b]", got)
		}
		if !slices.Equal(positions, []int{2}) {
			t.Errorf("positions = %#v, want [2]", positions)
		}
	})

	t.Run("it orders several positions ascending", func(t *testing.T) {
		got, positions := selectedItems(items, []int{3, 1})
		if !slices.Equal(got, []string{"a", "c"}) {
			t.Errorf("items = %#v, want [a c]", got)
		}
		if !slices.Equal(positions, []int{1, 3}) {
			t.Errorf("positions = %#v, want [1 3]", positions)
		}
	})

	t.Run("it collapses a repeated position", func(t *testing.T) {
		got, positions := selectedItems(items, []int{2, 2})
		if !slices.Equal(got, []string{"b"}) {
			t.Errorf("items = %#v, want [b]", got)
		}
		if !slices.Equal(positions, []int{2}) {
			t.Errorf("positions = %#v, want [2]", positions)
		}
	})

	t.Run("it skips a position outside the range", func(t *testing.T) {
		got, positions := selectedItems(items, []int{0, 2, 4, -1})
		if !slices.Equal(got, []string{"b"}) {
			t.Errorf("items = %#v, want [b]", got)
		}
		if !slices.Equal(positions, []int{2}) {
			t.Errorf("positions = %#v, want [2]", positions)
		}
	})

	t.Run("it returns nothing for an empty section", func(t *testing.T) {
		got, positions := selectedItems([]string{}, []int{1})
		if len(got) != 0 || len(positions) != 0 {
			t.Errorf("selectedItems = %#v, %#v; want empty", got, positions)
		}
	})
}

func TestShowListSectionsMatchRegistry(t *testing.T) {
	var registered []string
	for name, field := range showFields {
		if field.isList() {
			registered = append(registered, name)
		}
	}
	slices.Sort(registered)

	ordered := slices.Sorted(slices.Values(showListSections))
	if !slices.Equal(registered, ordered) {
		t.Errorf("list sections in showFields = %v, in showListSections = %v; every list entry must appear in both", registered, ordered)
	}
}

func TestValidatePositions(t *testing.T) {
	created := time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)
	detail := TaskDetail{
		Detail: task.Detail{
			Task: tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Add login"),
				tasktest.Tagged("api", "ui"),
				tasktest.Referencing("https://example.com"),
				tasktest.Noted(task.Note{Text: "looked at it", Created: created}, task.Note{Text: "and again", Created: created}),
				tasktest.CreatedAt(created),
			),
			Children: []task.Summary{{ID: "tick-c1c1c1", Title: "Child one", Status: "open"}},
			Blockers: []task.Summary{{ID: "tick-b1b1b1", Title: "Blocker", Status: "open"}},
		},
	}

	validate := func(t *testing.T, field string) error {
		t.Helper()
		_, sel := parseSelection(t, "tick-a1b2c3", "--field", field)
		return sel.ValidatePositions(detail)
	}

	t.Run("it accepts a position within the section", func(t *testing.T) {
		for _, field := range []string{"notes.2", "tags.1", "refs.1", "children.1", "blocked_by.1"} {
			t.Run(field, func(t *testing.T) {
				if err := validate(t, field); err != nil {
					t.Errorf("ValidatePositions(%s) = %v, want nil", field, err)
				}
			})
		}
	})

	t.Run("it accepts a whole section the task does not carry", func(t *testing.T) {
		empty := TaskDetail{
			Detail: task.Detail{
				Task: tasktest.New("tick-a1b2c3"),
			},
		}
		_, sel := parseSelection(t, "tick-a1b2c3", "--field", "tags,notes,refs")
		if err := sel.ValidatePositions(empty); err != nil {
			t.Errorf("ValidatePositions = %v, want nil", err)
		}
	})

	t.Run("it accepts a nil selection", func(t *testing.T) {
		var sel *FieldSelection
		if err := sel.ValidatePositions(detail); err != nil {
			t.Errorf("ValidatePositions = %v, want nil", err)
		}
	})

	tests := []struct {
		field string
		want  string
	}{
		{"notes.3", "notes.3 out of range: task has 2 notes"},
		{"tags.3", "tags.3 out of range: task has 2 tags"},
		{"refs.2", "refs.2 out of range: task has 1 ref"},
		{"children.2", "children.2 out of range: task has 1 child"},
		{"blocked_by.2", "blocked_by.2 out of range: task has 1 blocker"},
	}
	for _, tc := range tests {
		t.Run("it rejects "+tc.field, func(t *testing.T) {
			err := validate(t, tc.field)
			if err == nil {
				t.Fatalf("ValidatePositions(%s) = nil, want an error", tc.field)
			}
			if err.Error() != tc.want {
				t.Errorf("validate(t, tc.field) error = %q, want %q", err.Error(), tc.want)
			}
		})
	}

	t.Run("it rejects a position on a section the task does not carry", func(t *testing.T) {
		empty := TaskDetail{
			Detail: task.Detail{
				Task: tasktest.New("tick-a1b2c3"),
			},
		}
		_, sel := parseSelection(t, "tick-a1b2c3", "--field", "tags.1")
		err := sel.ValidatePositions(empty)
		if err == nil || err.Error() != "tags.1 out of range: task has 0 tags" {
			t.Errorf("sel.ValidatePositions(empty) error = %v, want %q", err, "tags.1 out of range: task has 0 tags")
		}
	})

	t.Run("it reports the first failure in document order whatever the argument order", func(t *testing.T) {
		for _, field := range []string{"refs.9,notes.9", "notes.9,refs.9"} {
			t.Run(field, func(t *testing.T) {
				err := validate(t, field)
				if err == nil || err.Error() != "refs.9 out of range: task has 1 ref" {
					t.Errorf("ValidatePositions(%s) = %v, want the refs.9 error", field, err)
				}
			})
		}
	})

	t.Run("it reports the lowest out-of-range position within a section", func(t *testing.T) {
		err := validate(t, "notes.9,notes.3")
		if err == nil || err.Error() != "notes.3 out of range: task has 2 notes" {
			t.Errorf(`validate(t, "notes.9,notes.3") error = %v, want the notes.3 error`, err)
		}
	})

	t.Run("it ignores positions on a section also named whole", func(t *testing.T) {
		if err := validate(t, "notes,notes.9"); err != nil {
			t.Errorf("ValidatePositions = %v, want nil", err)
		}
	})
}

func TestFieldSelectionNilReceiver(t *testing.T) {
	created := time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)
	detail := TaskDetail{
		Detail: task.Detail{
			Task: tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Add login"),
				tasktest.Tagged("api", "ui"),
				tasktest.Referencing("https://example.com"),
				tasktest.Noted(task.Note{Text: "looked at it", Created: created}),
				tasktest.CreatedAt(created),
			),
			Children: []task.Summary{{ID: "tick-c1c1c1", Title: "Child one", Status: "open"}},
			Blockers: []task.Summary{{ID: "tick-b1b1b1", Title: "Blocker", Status: "open"}},
		},
	}

	var sel *FieldSelection

	t.Run("it reports zero names for a nil selection", func(t *testing.T) {
		if got := sel.Len(); got != 0 {
			t.Errorf("Len() = %d, want 0", got)
		}
	})

	t.Run("it reports no sole name for a nil selection", func(t *testing.T) {
		name, ok := sel.Only()
		if name != "" || ok {
			t.Errorf("Only() = %q, %t; want \"\", false", name, ok)
		}
	})

	t.Run("it answers the other three methods for a nil selection", func(t *testing.T) {
		if !sel.includes("title") {
			t.Error("includes(title) = false, want true")
		}
		if got := sel.Positions("notes"); got != nil {
			t.Errorf("Positions(notes) = %#v, want nil", got)
		}
		if err := sel.ValidatePositions(detail); err != nil {
			t.Errorf("ValidatePositions = %v, want nil", err)
		}
	})
}

func TestTaskDetailWithoutFieldSelection(t *testing.T) {
	created := time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)
	detail := TaskDetail{
		Detail: task.Detail{
			Task: tasktest.New(
				"tick-a1b2c3",
				tasktest.Titled("Add login"),
				tasktest.OfType("feature"),
				tasktest.Described("a login form"),
				tasktest.Tagged("api"),
				tasktest.Referencing("https://example.com"),
				tasktest.Noted(task.Note{Text: "looked at it", Created: created}),
				tasktest.CreatedAt(created),
			),
			Children: []task.Summary{{ID: "tick-c1c1c1", Title: "Child one", Status: "open"}},
			Blockers: []task.Summary{{ID: "tick-b1b1b1", Title: "Blocker", Status: "open"}},
		},
	}
	want := []string{
		"tick-a1b2c3", "Add login", "a login form", "api",
		"https://example.com", "looked at it", "tick-c1c1c1", "tick-b1b1b1",
	}

	formatters := map[string]Formatter{
		"toon":   &ToonFormatter{},
		"pretty": &PrettyFormatter{},
		"json":   &JSONFormatter{},
	}
	for name, formatter := range formatters {
		t.Run("it renders a document with no field selection in "+name, func(t *testing.T) {
			if detail.Fields != nil {
				t.Fatalf("detail.Fields = %+v, want detail.Fields to be nil", detail.Fields)
			}
			got := formatted(t).of(formatter.FormatTaskDetail(detail))
			for _, substring := range want {
				if !strings.Contains(got, substring) {
					t.Errorf("output is missing %q:\n%s", substring, got)
				}
			}
		})
	}
}

func TestRegisteredFieldRendering(t *testing.T) {
	t.Run("it renders every registered name in every format", func(t *testing.T) {
		formatters := []struct {
			format string
			fmtr   Formatter
		}{
			{"toon", &ToonFormatter{}},
			{"pretty", &PrettyFormatter{}},
			{"json", &JSONFormatter{}},
		}

		for _, name := range slices.Sorted(maps.Keys(showFields)) {
			t.Run(name, func(t *testing.T) {
				for _, f := range formatters {
					t.Run(f.format, func(t *testing.T) {
						detail := richDetail()
						detail.Fields = fieldSelection(t, name)
						if formatted(t).of(f.fmtr.FormatTaskDetail(detail)) == "" {
							t.Errorf("%s renders nothing for field %q", f.format, name)
						}
					})
				}
			})
		}
	})
}
