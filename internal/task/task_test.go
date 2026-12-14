package task

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/testutil"
)

func TestGenerateID(t *testing.T) {
	t.Run("it generates IDs matching tick-{6 hex} pattern", func(t *testing.T) {
		pattern := regexp.MustCompile(`^tick-[0-9a-f]{6}$`)

		id, err := GenerateID(func(ID) bool { return false })
		if err != nil {
			t.Fatalf("GenerateID returned error: %v", err)
		}
		if !pattern.MatchString(string(id)) {
			t.Errorf("ID %q does not match pattern tick-{6 hex}", id)
		}
	})

	t.Run("it retries on collision up to 5 times", func(t *testing.T) {
		attempts := 0
		exists := func(ID) bool {
			attempts++
			// Collide on first 4 attempts, succeed on 5th
			return attempts < 5
		}

		id, err := GenerateID(exists)
		if err != nil {
			t.Fatalf("GenerateID returned error: %v", err)
		}
		if id == "" {
			t.Error(`GenerateID(exists) = "", want an ID`)
		}
		if attempts != 5 {
			t.Errorf("attempts = %d, want 5 attempts", attempts)
		}
	})

	t.Run("it errors after 5 collision retries", func(t *testing.T) {
		exists := func(ID) bool { return true }

		_, err := GenerateID(exists)
		if err == nil {
			t.Fatal("GenerateID(exists) error = nil, want an error")
		}

		expectedMsg := "could not generate a unique ID after 5 attempts: the task list may be too large"
		if err.Error() != expectedMsg {
			t.Errorf("GenerateID(exists) error = %q, want %q", err.Error(), expectedMsg)
		}
	})

}

func TestValidateTitle(t *testing.T) {
	t.Run("it rejects empty title", func(t *testing.T) {
		err := ValidateTitle("")
		if err == nil {
			t.Fatal(`ValidateTitle("") error = nil, want an error for empty title`)
		}
	})

	t.Run("it rejects title exceeding 500 characters", func(t *testing.T) {
		longTitle := strings.Repeat("a", 501)
		err := ValidateTitle(longTitle)
		if err == nil {
			t.Fatal("ValidateTitle(longTitle) error = nil, want an error for title exceeding 500 chars")
		}
	})

	t.Run("it rejects title with newlines", func(t *testing.T) {
		err := ValidateTitle("line one\nline two")
		if err == nil {
			t.Fatal(`ValidateTitle("line one\nline two") error = nil, want an error for title with newlines`)
		}
		if want := "title must be a single line (no newlines)"; err.Error() != want {
			t.Errorf(`ValidateTitle("line one\nline two") error = %q, want %q`, err, want)
		}
	})

	t.Run("it trims whitespace from title", func(t *testing.T) {
		result := TrimTitle("  hello world  ")
		expected := "hello world"
		if result != expected {
			t.Errorf("TrimTitle(%q) = %q, want %q", "  hello world  ", result, expected)
		}
	})

	t.Run("it rejects whitespace-only title", func(t *testing.T) {
		err := ValidateTitle("   ")
		if err == nil {
			t.Fatal(`ValidateTitle("   ") error = nil, want an error for whitespace-only title`)
		}
		if want := "title is required"; err.Error() != want {
			t.Errorf(`ValidateTitle("   ") error = %q, want %q`, err, want)
		}
	})

	t.Run("it accepts valid title at 500 characters", func(t *testing.T) {
		title := strings.Repeat("a", 500)
		err := ValidateTitle(title)
		if err != nil {
			t.Errorf("ValidateTitle(title) error = %v", err)
		}
	})

	t.Run("it counts multi-byte Unicode characters as single characters", func(t *testing.T) {
		// 500 Chinese characters (3 bytes each = 1500 bytes, but 500 runes)
		title500 := strings.Repeat("\u4e16", 500)
		err := ValidateTitle(title500)
		if err != nil {
			t.Errorf("ValidateTitle(title500) error = %v", err)
		}

		// 501 Chinese characters should be rejected
		title501 := strings.Repeat("\u4e16", 501)
		err = ValidateTitle(title501)
		if err == nil {
			t.Fatal("ValidateTitle(title501) error = nil, want an error for 501 multi-byte chars")
		}
		if want := "title is 501 characters, over the 500-character limit; nothing was saved"; err.Error() != want {
			t.Errorf("ValidateTitle(title501) error = %q, want %q", err, want)
		}
	})
}

func TestTrimDescription(t *testing.T) {
	t.Run("it trims whitespace from description", func(t *testing.T) {
		result := TrimDescription("  hello world  ")
		expected := "hello world"
		if result != expected {
			t.Errorf("TrimDescription(%q) = %q, want %q", "  hello world  ", result, expected)
		}
	})

	t.Run("it returns empty string for whitespace-only input", func(t *testing.T) {
		result := TrimDescription("   ")
		if result != "" {
			t.Errorf("TrimDescription(%q) = %q, want empty", "   ", result)
		}
	})

	t.Run("it returns empty string for empty input", func(t *testing.T) {
		result := TrimDescription("")
		if result != "" {
			t.Errorf("TrimDescription(%q) = %q, want empty", "", result)
		}
	})
}

func TestValidateDescriptionUpdate(t *testing.T) {
	t.Run("it rejects empty description", func(t *testing.T) {
		err := ValidateDescriptionUpdate("")
		if err == nil {
			t.Fatal(`ValidateDescriptionUpdate("") error = nil, want an error for empty description`)
		}
		if want := "--description cannot be empty"; err.Error() != want {
			t.Errorf(`ValidateDescriptionUpdate("") error = %q, want %q`, err.Error(), want)
		}
	})

	t.Run("it rejects whitespace-only description", func(t *testing.T) {
		err := ValidateDescriptionUpdate("   ")
		if err == nil {
			t.Fatal(`ValidateDescriptionUpdate("   ") error = nil, want an error for whitespace-only description`)
		}
		if want := "--description cannot be empty"; err.Error() != want {
			t.Errorf(`ValidateDescriptionUpdate("   ") error = %q, want %q`, err.Error(), want)
		}
	})

	t.Run("it accepts valid description", func(t *testing.T) {
		err := ValidateDescriptionUpdate("A valid description")
		if err != nil {
			t.Errorf(`ValidateDescriptionUpdate("A valid description") error = %v`, err)
		}
	})
}

func TestPriority(t *testing.T) {
	t.Run("it bounds priority at 0 and 4 and defaults it to 2", func(t *testing.T) {
		if PriorityMin != 0 || PriorityMax != 4 || PriorityDefault != 2 {
			t.Errorf("PriorityMin, PriorityMax, PriorityDefault = %d, %d, %d, want 0, 4, 2", PriorityMin, PriorityMax, PriorityDefault)
		}
	})

	t.Run("it reports each priority from 0 to 4 as valid", func(t *testing.T) {
		for p := PriorityMin; p <= PriorityMax; p++ {
			t.Run(fmt.Sprint(p), func(t *testing.T) {
				if !p.Valid() {
					t.Errorf("Priority(%d).Valid() = false, want true", p)
				}
			})
		}
	})

	t.Run("it reports a priority outside 0-4 as invalid", func(t *testing.T) {
		for _, p := range []Priority{-1, 5, 100} {
			t.Run(fmt.Sprint(p), func(t *testing.T) {
				if p.Valid() {
					t.Errorf("Priority(%d).Valid() = true, want false", p)
				}
			})
		}
	})
}

func TestParsePriority(t *testing.T) {
	t.Run("it reads each priority from 0 to 4", func(t *testing.T) {
		for p := PriorityMin; p <= PriorityMax; p++ {
			t.Run(fmt.Sprint(p), func(t *testing.T) {
				got, err := ParsePriority(fmt.Sprint(int(p)))
				if err != nil || got != p {
					t.Errorf("ParsePriority(%q) = %d, %v, want %d, nil", fmt.Sprint(int(p)), got, err, p)
				}
			})
		}
	})

	t.Run("it refuses a value outside 0-4 or not an integer, in one wording", func(t *testing.T) {
		for _, s := range []string{"-1", "5", "100", "abc", "", "2.5"} {
			t.Run(fmt.Sprintf("%q", s), func(t *testing.T) {
				got, err := ParsePriority(s)
				want := fmt.Sprintf("invalid priority %q: must be an integer from 0 to 4", s)
				if err == nil || err.Error() != want || got != 0 {
					t.Errorf("ParsePriority(%q) = %d, %v, want 0, %q", s, got, err, want)
				}
			})
		}
	})
}

func TestStatus(t *testing.T) {
	t.Run("it defines all four status constants", func(t *testing.T) {
		if StatusOpen != "open" {
			t.Errorf("StatusOpen = %q, want %q", StatusOpen, "open")
		}
		if StatusInProgress != "in_progress" {
			t.Errorf("StatusInProgress = %q, want %q", StatusInProgress, "in_progress")
		}
		if StatusDone != "done" {
			t.Errorf("StatusDone = %q, want %q", StatusDone, "done")
		}
		if StatusCancelled != "cancelled" {
			t.Errorf("StatusCancelled = %q, want %q", StatusCancelled, "cancelled")
		}
	})

	t.Run("it lists the four statuses in lifecycle order", func(t *testing.T) {
		want := []Status{StatusOpen, StatusInProgress, StatusDone, StatusCancelled}
		if got := Statuses(); !slices.Equal(got, want) {
			t.Errorf("Statuses() = %v, want %v", got, want)
		}
	})

	t.Run("it hands each caller its own copy of the set", func(t *testing.T) {
		Statuses()[0] = "closed"
		if got := Statuses()[0]; got != StatusOpen {
			t.Errorf("Statuses()[0] = %q after a caller changed its copy, want %q", got, StatusOpen)
		}
	})

	t.Run("it reports each of the four as valid", func(t *testing.T) {
		for _, s := range Statuses() {
			t.Run(fmt.Sprintf("%q", s), func(t *testing.T) {
				if !s.Valid() {
					t.Errorf("Status(%q).Valid() = false, want true", s)
				}
			})
		}
	})

	t.Run("it reports any other value as invalid", func(t *testing.T) {
		for _, s := range []Status{"", "Done", "OPEN", "closed", "in-progress", " open"} {
			t.Run(fmt.Sprintf("%q", s), func(t *testing.T) {
				if s.Valid() {
					t.Errorf("Status(%q).Valid() = true, want false", s)
				}
			})
		}
	})

	t.Run("it parses each status from its stored form", func(t *testing.T) {
		for _, s := range Statuses() {
			t.Run(fmt.Sprintf("%q", s), func(t *testing.T) {
				got, err := ParseStatus(string(s))
				if err != nil || got != s {
					t.Errorf("ParseStatus(%q) = %q, %v, want %q, nil", s, got, err, s)
				}
			})
		}
	})

	t.Run("it refuses any other string, naming the four", func(t *testing.T) {
		for _, s := range []string{"", "Done", "closed", "in-progress"} {
			t.Run(fmt.Sprintf("%q", s), func(t *testing.T) {
				got, err := ParseStatus(s)
				want := fmt.Sprintf("invalid status %q: must be one of open, in_progress, done, cancelled", s)
				if err == nil || err.Error() != want || got != "" {
					t.Errorf("ParseStatus(%q) = %q, %v, want \"\", %q", s, got, err, want)
				}
			})
		}
	})

	t.Run("it reads done and cancelled as terminal and nothing else", func(t *testing.T) {
		terminal := map[Status]bool{StatusDone: true, StatusCancelled: true}
		for _, s := range []Status{StatusOpen, StatusInProgress, StatusDone, StatusCancelled, "", "closed"} {
			t.Run(fmt.Sprintf("%q", s), func(t *testing.T) {
				if got := s.IsTerminal(); got != terminal[s] {
					t.Errorf("Status(%q).IsTerminal() = %v, want %v", s, got, terminal[s])
				}
			})
		}
	})

	t.Run("it reads open and in_progress as live and nothing else", func(t *testing.T) {
		live := map[Status]bool{StatusOpen: true, StatusInProgress: true}
		for _, s := range []Status{StatusOpen, StatusInProgress, StatusDone, StatusCancelled, "", "closed"} {
			t.Run(fmt.Sprintf("%q", s), func(t *testing.T) {
				if got := s.IsLive(); got != live[s] {
					t.Errorf("Status(%q).IsLive() = %v, want %v", s, got, live[s])
				}
			})
		}
	})
}

func TestJoinValues(t *testing.T) {
	tests := []struct {
		name         string
		values       []Status
		sep, lastSep string
		want         string
	}{
		{"none", nil, ", ", " or ", ""},
		{"one", []Status{StatusOpen}, ", ", " or ", "open"},
		{"two", []Status{StatusOpen, StatusDone}, ", ", " or ", "open or done"},
		{"the four, last after or", Statuses(), ", ", " or ", "open, in_progress, done or cancelled"},
		{"the four, one separator", Statuses(), "|", "|", "open|in_progress|done|cancelled"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := JoinValues(tt.values, tt.sep, tt.lastSep); got != tt.want {
				t.Errorf("JoinValues(%v, %q, %q) = %q, want %q", tt.values, tt.sep, tt.lastSep, got, tt.want)
			}
		})
	}
}

func TestCountOf(t *testing.T) {
	for n, want := range map[int]string{0: "0 children", 1: "1 child", 2: "2 children"} {
		if got := CountOf(n, "child", "children"); got != want {
			t.Errorf("CountOf(%d, %q, %q) = %q, want %q", n, "child", "children", got, want)
		}
	}
}

func TestAction(t *testing.T) {
	actions := []Action{"start", "done", "cancel", "reopen"}

	t.Run("it parses each action from its command name", func(t *testing.T) {
		for _, a := range actions {
			t.Run(fmt.Sprintf("%q", a), func(t *testing.T) {
				got, err := ParseAction(string(a))
				if err != nil || got != a {
					t.Errorf("ParseAction(%q) = %q, %v, want %q, nil", a, got, err, a)
				}
			})
		}
	})

	t.Run("it refuses any other string", func(t *testing.T) {
		for _, s := range []string{"", "Start", "close", "list"} {
			t.Run(fmt.Sprintf("%q", s), func(t *testing.T) {
				if got, err := ParseAction(s); err == nil || got != "" {
					t.Errorf("ParseAction(%q) = %q, %v, want an error", s, got, err)
				}
			})
		}
	})

	t.Run("it gives every action a transition rule", func(t *testing.T) {
		for _, a := range actions {
			if _, ok := transitions[a]; !ok {
				t.Errorf("transitions has no rule for %q", a)
			}
		}
	})
}

func TestTimestampFormat(t *testing.T) {
	t.Run("it formats timestamps as ISO 8601 UTC", func(t *testing.T) {
		ts := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		formatted := FormatTimestamp(ts)
		expected := "2026-01-19T10:00:00Z"
		if formatted != expected {
			t.Errorf("FormatTimestamp = %q, want %q", formatted, expected)
		}
	})
}

func TestParseTimestampTruncatesToTheSecond(t *testing.T) {
	want := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		in   string
	}{
		{"parses a timestamp with no fraction", "2026-01-19T10:00:00Z"},
		{"drops a fraction after a full stop", "2026-01-19T10:00:00.5Z"},
		{"drops a fraction after a comma", "2026-01-19T10:00:00,5Z"},
		{"drops a nanosecond fraction", "2026-01-19T10:00:00.999999999Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseTimestamp(tt.in)
			if err != nil {
				t.Fatalf("ParseTimestamp(%q) error = %v", tt.in, err)
			}
			if !got.Equal(want) || got.Location() != time.UTC {
				t.Errorf("ParseTimestamp(%q) = %v, want %v", tt.in, got, want)
			}
		})
	}
}

func TestParseTimestampRefusesATimestampOutsideTheFormat(t *testing.T) {
	tests := []struct {
		name string
		in   string
	}{
		{"refuses an empty string", ""},
		{"refuses words", "yesterday"},
		{"refuses a space for the T", "2026-01-19 10:00:00Z"},
		{"refuses an offset for the Z", "2026-01-19T10:00:00+01:00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := ParseTimestamp(tt.in); err == nil {
				t.Errorf("ParseTimestamp(%q) = %v, want an error", tt.in, got)
			}
		})
	}
}

func TestUnmarshalJSONLoadsEveryTimestampTruncatedToTheSecond(t *testing.T) {
	want := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
	const stamp = `"2026-01-19T10:00:00.5Z"`
	loadTask := func(t *testing.T) Task {
		t.Helper()
		line := `{"id":"tick-a1b2c3","title":"T","status":"done","priority":2,"created":` + stamp + `,"updated":` + stamp + `,"closed":` + stamp + `}`
		var tk Task
		if err := json.Unmarshal([]byte(line), &tk); err != nil {
			t.Fatalf("json.Unmarshal(%s) error = %v", line, err)
		}
		return tk
	}
	tests := []struct {
		name string
		run  func(t *testing.T) time.Time
	}{
		{name: "a task's created", run: func(t *testing.T) time.Time { return loadTask(t).Created }},
		{name: "a task's updated", run: func(t *testing.T) time.Time { return loadTask(t).Updated }},
		{name: "a task's closed", run: func(t *testing.T) time.Time { return *loadTask(t).Closed }},
		{name: "a note's created", run: func(t *testing.T) time.Time {
			var n Note
			if err := json.Unmarshal([]byte(`{"text":"N","created":`+stamp+`}`), &n); err != nil {
				t.Fatalf("json.Unmarshal(note) error = %v", err)
			}
			return n.Created
		}},
		{name: "a transition's at", run: func(t *testing.T) time.Time {
			var tr TransitionRecord
			if err := json.Unmarshal([]byte(`{"from":"open","to":"done","at":`+stamp+`,"auto":false}`), &tr); err != nil {
				t.Fatalf("json.Unmarshal(transition) error = %v", err)
			}
			return tr.At
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.run(t); !got.Equal(want) {
				t.Errorf("%s loaded from %s = %v, want %v", tt.name, stamp, got, want)
			}
		})
	}
}

func TestUnmarshalJSONLowerCasesEveryID(t *testing.T) {
	got := decodeTasks(t, `{"id":"TICK-A1B2C3","parent":"Tick-D4e5F6","blocked_by":["TICK-AAA111","tick-Bbb222"],"title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`)[0]

	if got.ID != "tick-a1b2c3" {
		t.Errorf("ID = %q, want %q", got.ID, "tick-a1b2c3")
	}
	if got.Parent != "tick-d4e5f6" {
		t.Errorf("Parent = %q, want %q", got.Parent, "tick-d4e5f6")
	}
	if want := []ID{"tick-aaa111", "tick-bbb222"}; !slices.Equal(got.BlockedBy, want) {
		t.Errorf("BlockedBy = %q, want %q", got.BlockedBy, want)
	}
}

// decodeTasks loads each JSON line as a task, the way tasks.jsonl is read.
func decodeTasks(t *testing.T, lines ...string) []Task {
	t.Helper()
	tasks := make([]Task, len(lines))
	for i, line := range lines {
		if err := json.Unmarshal([]byte(line), &tasks[i]); err != nil {
			t.Fatalf("json.Unmarshal(%s) error = %v", line, err)
		}
	}
	return tasks
}

func TestTaskMarshalJSON(t *testing.T) {
	t.Run("it round-trips minimal task through JSON", func(t *testing.T) {
		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		original := Task{
			ID:       "tick-a1b2c3",
			Title:    "Test task",
			Status:   StatusOpen,
			Priority: 2,
			Created:  created,
			Updated:  created,
		}

		data, err := json.Marshal(original)
		if err != nil {
			t.Fatalf("Marshal error: %v", err)
		}

		var got Task
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatalf("Unmarshal error: %v", err)
		}

		if got.ID != original.ID {
			t.Errorf("ID = %q, want %q", got.ID, original.ID)
		}
		if got.Status != original.Status {
			t.Errorf("Status = %q, want %q", got.Status, original.Status)
		}
		if !got.Created.Equal(original.Created) {
			t.Errorf("Created = %v, want %v", got.Created, original.Created)
		}
		if got.Closed != nil {
			t.Errorf("Closed = %v, want nil", got.Closed)
		}
	})

	t.Run("it round-trips a task with every field set", func(t *testing.T) {
		original := everyFieldTask()
		if zero := testutil.ZeroFields(original); len(zero) > 0 {
			t.Fatalf("everyFieldTask leaves %v unset; set them so the round trip covers them", zero)
		}

		data, err := json.Marshal(original)
		if err != nil {
			t.Fatalf("Marshal error: %v", err)
		}
		var got Task
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatalf("Unmarshal(%s) error: %v", data, err)
		}

		if !reflect.DeepEqual(got, original) {
			t.Errorf("Unmarshal(Marshal(task)) via %s\n got %+v\nwant %+v", data, got, original)
		}
	})

	t.Run("it produces correct timestamp format in JSON output", func(t *testing.T) {
		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		t1 := Task{
			ID:       "tick-a1b2c3",
			Title:    "Test",
			Status:   StatusOpen,
			Priority: 2,
			Created:  created,
			Updated:  created,
		}

		data, err := json.Marshal(t1)
		if err != nil {
			t.Fatalf("Marshal error: %v", err)
		}

		s := string(data)
		if !strings.Contains(s, `"created":"2026-01-19T10:00:00Z"`) {
			t.Errorf(`json.Marshal(task) = %s, want "created":"2026-01-19T10:00:00Z"`, s)
		}
		if !strings.Contains(s, `"updated":"2026-01-19T10:00:00Z"`) {
			t.Errorf(`json.Marshal(task) = %s, want "updated":"2026-01-19T10:00:00Z"`, s)
		}
	})

	t.Run("it omits optional fields when empty", func(t *testing.T) {
		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		t1 := Task{
			ID:       "tick-a1b2c3",
			Title:    "Minimal",
			Status:   StatusOpen,
			Priority: 2,
			Created:  created,
			Updated:  created,
		}

		data, err := json.Marshal(t1)
		if err != nil {
			t.Fatalf("Marshal error: %v", err)
		}

		s := string(data)
		for _, field := range []string{"description", "blocked_by", "parent", "closed", "type"} {
			if strings.Contains(s, `"`+field+`"`) {
				t.Errorf("json.Marshal(task) = %s, want no %q key", s, field)
			}
		}
	})

	t.Run("it marshals type field when set", func(t *testing.T) {
		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		tk := Task{
			ID:       "tick-a1b2c3",
			Title:    "Typed task",
			Status:   StatusOpen,
			Priority: 2,
			Type:     "bug",
			Created:  created,
			Updated:  created,
		}

		data, err := json.Marshal(tk)
		if err != nil {
			t.Fatalf("Marshal error: %v", err)
		}

		var raw map[string]any
		if err := json.Unmarshal(data, &raw); err != nil {
			t.Fatalf("Unmarshal raw error: %v", err)
		}
		typ, ok := raw["type"]
		if !ok {
			t.Fatalf("json.Marshal(task) = %s, want a type key", data)
		}
		if typ != "bug" {
			t.Errorf("type = %q, want %q", typ, "bug")
		}
	})

	t.Run("it omits type field when empty", func(t *testing.T) {
		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		tk := Task{
			ID:       "tick-a1b2c3",
			Title:    "No type",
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
		if strings.Contains(s, `"type"`) {
			t.Errorf("json.Marshal(task) = %s, want no type key", s)
		}
	})

	t.Run("it unmarshals type field from JSON", func(t *testing.T) {
		jsonStr := `{"id":"tick-a1b2c3","title":"Typed","status":"open","priority":2,"type":"feature","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
		var tk Task
		if err := json.Unmarshal([]byte(jsonStr), &tk); err != nil {
			t.Fatalf("Unmarshal error: %v", err)
		}
		if tk.Type != "feature" {
			t.Errorf("Type = %q, want %q", tk.Type, "feature")
		}
	})

	t.Run("it unmarshals task without type field (backward compat)", func(t *testing.T) {
		jsonStr := `{"id":"tick-a1b2c3","title":"Legacy","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
		var tk Task
		if err := json.Unmarshal([]byte(jsonStr), &tk); err != nil {
			t.Fatalf("Unmarshal error: %v", err)
		}
		if tk.Type != "" {
			t.Errorf("Type = %q, want empty string for backward compat", tk.Type)
		}
	})
}

func TestParseType(t *testing.T) {
	t.Run("it lists the four types", func(t *testing.T) {
		want := []Type{"bug", "feature", "task", "chore"}
		if got := Types(); !slices.Equal(got, want) {
			t.Errorf("Types() = %v, want %v", got, want)
		}
	})

	t.Run("it parses each type from its stored form", func(t *testing.T) {
		for _, typ := range Types() {
			t.Run(fmt.Sprintf("%q", typ), func(t *testing.T) {
				got, err := ParseType(string(typ))
				if err != nil || got != typ {
					t.Errorf("ParseType(%q) = %q, %v, want %q, nil", typ, got, err, typ)
				}
			})
		}
	})

	t.Run("it refuses any other string, naming the four", func(t *testing.T) {
		for _, s := range []string{"enhancement", "", "Bug", " bug"} {
			t.Run(fmt.Sprintf("%q", s), func(t *testing.T) {
				got, err := ParseType(s)
				want := fmt.Sprintf("invalid type %q: must be one of bug, feature, task, chore", s)
				if err == nil || err.Error() != want || got != "" {
					t.Errorf("ParseType(%q) = %q, %v, want \"\", %q", s, got, err, want)
				}
			})
		}
	})

	t.Run("it refuses a mixed-case invalid type after normalization", func(t *testing.T) {
		_, err := ParseType(NormalizeType("Enhancement"))
		if err == nil {
			t.Fatal(`ParseType(NormalizeType("Enhancement")) error = nil, want an error for invalid type 'enhancement' (normalized from 'Enhancement')`)
		}
		if want := "invalid type \"enhancement\": must be one of bug, feature, task, chore"; err.Error() != want {
			t.Errorf(`ParseType(NormalizeType("Enhancement")) error = %q, want %q`, err, want)
		}
	})
}

func TestNormalizeType(t *testing.T) {
	t.Run("it normalizes type input to trimmed lowercase", func(t *testing.T) {
		tests := []struct {
			input string
			want  string
		}{
			{"  BUG  ", "bug"},
			{"Feature", "feature"},
			{" TASK ", "task"},
			{"  chore  ", "chore"},
			{"", ""},
			{"  ", ""},
		}
		for _, tt := range tests {
			t.Run(fmt.Sprintf("input=%q", tt.input), func(t *testing.T) {
				got := NormalizeType(tt.input)
				if got != tt.want {
					t.Errorf("NormalizeType(%q) = %q, want %q", tt.input, got, tt.want)
				}
			})
		}
	})
}

func TestValidateTypeNotEmpty(t *testing.T) {
	t.Run("it rejects empty string on --type flag context", func(t *testing.T) {
		err := ValidateTypeNotEmpty("")
		if err == nil {
			t.Fatal(`ValidateTypeNotEmpty("") error = nil, want an error for empty type on --type flag`)
		}
		if want := "--type cannot be empty"; err.Error() != want {
			t.Errorf(`ValidateTypeNotEmpty("") error = %q, want %q`, err.Error(), want)
		}
	})

	t.Run("it rejects whitespace-only input on --type flag context", func(t *testing.T) {
		normalized := NormalizeType("   ")
		err := ValidateTypeNotEmpty(normalized)
		if err == nil {
			t.Fatal("ValidateTypeNotEmpty(normalized) error = nil, want an error for whitespace-only type on --type flag")
		}
		if want := "--type cannot be empty"; err.Error() != want {
			t.Errorf("ValidateTypeNotEmpty(normalized) error = %q, want %q", err.Error(), want)
		}
	})
}

func TestNextSeq(t *testing.T) {
	cases := []struct {
		name string
		seqs []int
		want int
	}{
		{"it starts at 1 for no tasks", nil, 1},
		{"it starts at 1 when no task carries a sequence", []int{0, 0}, 1},
		{"it numbers one above the highest, not the last or the count", []int{3, 7, 5}, 8},
		{"it hands out one below the largest int", []int{4, math.MaxInt - 2}, math.MaxInt - 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NextSeq(tasksWithSeqs(tc.seqs...))
			if err != nil || got != tc.want {
				t.Errorf("NextSeq = %d, %v, want %d, nil", got, err, tc.want)
			}
		})
	}

	t.Run("it refuses to hand out the largest int, naming the task with the highest sequence", func(t *testing.T) {
		got, err := NextSeq(tasksWithSeqs(4, math.MaxInt-1, 2))

		want := fmt.Sprintf("seq %d on task tick-000001 leaves no sequence for a new task", math.MaxInt-1)
		if err == nil || err.Error() != want {
			t.Errorf("NextSeq = %d, %v, want error %q", got, err, want)
		}
	})
}

func TestBackfillSeqs(t *testing.T) {
	t.Run("it numbers tasks without a sequence above the highest any task carries", func(t *testing.T) {
		tasks := tasksWithSeqs(0, 2, 0, 5)

		if err := BackfillSeqs(tasks); err != nil {
			t.Fatalf("BackfillSeqs returned error: %v", err)
		}
		if got, want := seqsOf(tasks), []int{6, 2, 7, 5}; !slices.Equal(got, want) {
			t.Errorf("seqs = %v, want %v", got, want)
		}
	})

	t.Run("it numbers up to one below the largest int", func(t *testing.T) {
		tasks := tasksWithSeqs(math.MaxInt-2, 0)

		if err := BackfillSeqs(tasks); err != nil {
			t.Fatalf("BackfillSeqs returned error: %v", err)
		}
		if got, want := seqsOf(tasks), []int{math.MaxInt - 2, math.MaxInt - 1}; !slices.Equal(got, want) {
			t.Errorf("seqs = %v, want %v", got, want)
		}
	})

	t.Run("it refuses, numbering none, when the last sequence would reach the largest int", func(t *testing.T) {
		tasks := tasksWithSeqs(0, math.MaxInt-2, 0)

		err := BackfillSeqs(tasks)

		want := fmt.Sprintf("seq %d on task tick-000001 leaves no sequence for the tasks stored without one", math.MaxInt-2)
		if err == nil || err.Error() != want {
			t.Errorf("BackfillSeqs = %v, want %q", err, want)
		}
		if got, want := seqsOf(tasks), []int{0, math.MaxInt - 2, 0}; !slices.Equal(got, want) {
			t.Errorf("seqs after a refusal = %v, want %v", got, want)
		}
	})
}

func TestValidateSeqRoom(t *testing.T) {
	t.Run("it passes when backfill can number every task without a sequence", func(t *testing.T) {
		if err := ValidateSeqRoom(tasksWithSeqs(math.MaxInt-2, 0)); err != nil {
			t.Errorf("ValidateSeqRoom = %v, want nil", err)
		}
	})

	t.Run("it refuses as BackfillSeqs does, numbering nothing", func(t *testing.T) {
		tasks := tasksWithSeqs(math.MaxInt-1, 0)

		err := ValidateSeqRoom(tasks)

		want := fmt.Sprintf("seq %d on task tick-000000 leaves no sequence for the tasks stored without one", math.MaxInt-1)
		if err == nil || err.Error() != want {
			t.Errorf("ValidateSeqRoom = %v, want %q", err, want)
		}
		if tasks[1].Seq != 0 {
			t.Errorf("seq of the unnumbered task = %d, want 0", tasks[1].Seq)
		}
	})
}

func TestValidateNewSeqRoom(t *testing.T) {
	cases := []struct {
		name string
		seqs []int
	}{
		{"it passes when every task is numbered and a new task takes one below the largest int", []int{4, math.MaxInt - 2}},
		{"it passes when backfill and a new task together reach one below the largest int", []int{0, math.MaxInt - 3}},
		{"it passes when no task carries a sequence", []int{0, 0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateNewSeqRoom(tasksWithSeqs(tc.seqs...)); err != nil {
				t.Errorf("ValidateNewSeqRoom(%v) = %v, want nil", tc.seqs, err)
			}
		})
	}

	tests := []struct {
		name string
		seqs []int
	}{
		{"it refuses as NextSeq does when every task is numbered", []int{4, math.MaxInt - 1}},
		{"it refuses when backfill takes the last sequence a new task could have", []int{0, math.MaxInt - 2}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateNewSeqRoom(tasksWithSeqs(tc.seqs...))

			want := fmt.Sprintf("seq %d on task tick-000001 leaves no sequence for a new task", tc.seqs[1])
			if err == nil || err.Error() != want {
				t.Errorf("ValidateNewSeqRoom(%v) = %v, want %q", tc.seqs, err, want)
			}
		})
	}
}

// tasksWithSeqs returns a task per sequence, the i-th with ID tick-00000i.
func tasksWithSeqs(seqs ...int) []Task {
	tasks := make([]Task, len(seqs))
	for i, s := range seqs {
		tasks[i] = newTask(ID(fmt.Sprintf("tick-%06d", i)), sequenced(s))
	}
	return tasks
}

func seqsOf(tasks []Task) []int {
	seqs := make([]int, len(tasks))
	for i, t := range tasks {
		seqs[i] = t.Seq
	}
	return seqs
}

func TestValidateDescription(t *testing.T) {
	t.Run("it accepts description at 50000 characters", func(t *testing.T) {
		if err := ValidateDescription(strings.Repeat("a", 50000)); err != nil {
			t.Errorf(`ValidateDescription(strings.Repeat("a", 50000)) error = %v`, err)
		}
	})

	t.Run("it rejects description of 50001 characters naming field, limit, length and that nothing was saved", func(t *testing.T) {
		err := ValidateDescription(strings.Repeat("a", 50001))
		if err == nil {
			t.Fatal(`ValidateDescription(strings.Repeat("a", 50001)) error = nil, want an error for 50001-char description`)
		}
		want := "description is 50001 characters, over the 50000-character limit; nothing was saved"
		if err.Error() != want {
			t.Errorf(`ValidateDescription(strings.Repeat("a", 50001)) error = %q, want %q`, err.Error(), want)
		}
	})

	t.Run("it counts multi-byte Unicode characters as single characters", func(t *testing.T) {
		if err := ValidateDescription(strings.Repeat("\U0001F600", 50000)); err != nil {
			t.Errorf(`ValidateDescription(strings.Repeat("\U0001F600", 50000)) error = %v`, err)
		}
		err := ValidateDescription(strings.Repeat("\U0001F600", 50001))
		if err == nil {
			t.Fatal(`ValidateDescription(strings.Repeat("\U0001F600", 50001)) error = nil, want an error for 50001 multi-byte chars`)
		}
		if want := "description is 50001 characters, over the 50000-character limit; nothing was saved"; err.Error() != want {
			t.Errorf(`ValidateDescription(strings.Repeat("\U0001F600", 50001)) error = %q, want %q`, err, want)
		}
	})

	t.Run("it does not count surrounding whitespace toward the cap", func(t *testing.T) {
		if err := ValidateDescription(" \t\n" + strings.Repeat("a", 50000) + "\n\t "); err != nil {
			t.Errorf(`ValidateDescription(" \t\n" + strings.Repeat("a", 50000) + "\n\t ") error = %v`, err)
		}
	})

	t.Run("it reports the trimmed length of a padded over-cap description", func(t *testing.T) {
		err := ValidateDescription("  \n" + strings.Repeat("世", 50001) + "\t\n ")
		if err == nil {
			t.Fatal(`ValidateDescription("  \n" + strings.Repeat("世", 50001) + "\t\n ") error = nil, want an error for 50001 padded multi-byte chars`)
		}
		if !strings.HasPrefix(err.Error(), "description is 50001 characters,") {
			t.Errorf(`ValidateDescription("  \n" + strings.Repeat("世", 50001) + "\t\n ") error = %q, want the trimmed character count 50001`, err.Error())
		}
	})

	t.Run("it accepts an empty description", func(t *testing.T) {
		if err := ValidateDescription(""); err != nil {
			t.Errorf(`ValidateDescription("") error = %v`, err)
		}
	})
}

// everyFieldTask returns a task with every field, and every field of its notes
// and transitions, set to a value other than its zero.
func everyFieldTask() Task {
	at := func(hour int) time.Time { return time.Date(2026, 1, 19, hour, 0, 0, 0, time.UTC) }
	closed := at(16)
	return Task{
		ID:          "tick-c3d4e5",
		Title:       "Every field",
		Status:      StatusDone,
		Priority:    1,
		Type:        "bug",
		Tags:        []string{"backend", "ui"},
		Refs:        []string{"gh-42"},
		Description: "Details here",
		Notes:       []Note{{Text: "First note", Created: at(11)}},
		Transitions: []TransitionRecord{
			{From: StatusOpen, To: StatusInProgress, At: at(12), Auto: true},
			{From: StatusInProgress, To: StatusDone, At: closed, Auto: true},
		},
		BlockedBy: []ID{"tick-a1b2c3"},
		Parent:    "tick-e5f6a7",
		Seq:       7,
		Created:   at(10),
		Updated:   at(14),
		Closed:    &closed,
	}
}

func TestFind(t *testing.T) {
	tasks := []Task{newTask("tick-aaa111"), newTask("tick-bbb222"), newTask("tick-ccc333")}
	tests := []struct {
		name      string
		tasks     []Task
		id        ID
		wantIndex int
		wantFound bool
	}{
		{"finds a task by its ID", tasks, "tick-ccc333", 2, true},
		{"finds a task by an ID read from mixed-case text", tasks, ParseID("TICK-bbb222"), 1, true},
		{"reports an absent ID as not found", tasks, "tick-ddd444", -1, false},
		{"reports nothing found in an empty slice", nil, "tick-aaa111", -1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotIndex, gotFound := Find(tt.tasks, tt.id)
			if gotIndex != tt.wantIndex || gotFound != tt.wantFound {
				t.Errorf("Find(%v, %q) = (%d, %v), want (%d, %v)", tt.tasks, tt.id, gotIndex, gotFound, tt.wantIndex, tt.wantFound)
			}
		})
	}
}

func TestFindReturnsTheFirstOfTwoTasksSharingAnID(t *testing.T) {
	tasks := []Task{newTask("tick-aaa111", titled("first")), newTask("tick-aaa111", titled("second"))}

	got, _ := Find(tasks, "tick-aaa111")

	if got != 0 {
		t.Errorf("Find(%v, %q) index = %d, want 0", tasks, "tick-aaa111", got)
	}
}

func TestParseID(t *testing.T) {
	tests := []struct {
		name string
		text string
		want ID
	}{
		{"keeps a lower-case ID as it is", "tick-a3f2b7", "tick-a3f2b7"},
		{"lower-cases an upper-case ID", "TICK-A3F2B7", "tick-a3f2b7"},
		{"lower-cases a mixed-case ID", "Tick-A3f2B7", "tick-a3f2b7"},
		{"refuses nothing, lower-casing a malformed ID", "TASK-XYZ", "task-xyz"},
		{"reads empty text as the empty ID", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseID(tt.text); got != tt.want {
				t.Errorf("ParseID(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}
