package task

import (
	"encoding/json"
	"fmt"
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

		id, err := GenerateID(func(id string) bool { return false })
		if err != nil {
			t.Fatalf("GenerateID returned error: %v", err)
		}
		if !pattern.MatchString(id) {
			t.Errorf("ID %q does not match pattern tick-{6 hex}", id)
		}
	})

	t.Run("it retries on collision up to 5 times", func(t *testing.T) {
		attempts := 0
		exists := func(id string) bool {
			attempts++
			// Collide on first 4 attempts, succeed on 5th
			return attempts < 5
		}

		id, err := GenerateID(exists)
		if err != nil {
			t.Fatalf("GenerateID returned error: %v", err)
		}
		if id == "" {
			t.Error("expected non-empty ID")
		}
		if attempts != 5 {
			t.Errorf("expected 5 attempts, got %d", attempts)
		}
	})

	t.Run("it errors after 5 collision retries", func(t *testing.T) {
		exists := func(id string) bool { return true }

		_, err := GenerateID(exists)
		if err == nil {
			t.Fatal("expected error, got nil")
		}

		expectedMsg := "failed to generate unique ID after 5 attempts - task list may be too large"
		if err.Error() != expectedMsg {
			t.Errorf("expected error %q, got %q", expectedMsg, err.Error())
		}
	})

	t.Run("it normalizes IDs to lowercase", func(t *testing.T) {
		result := NormalizeID("TICK-A3F2B7")
		expected := "tick-a3f2b7"
		if result != expected {
			t.Errorf("NormalizeID(%q) = %q, want %q", "TICK-A3F2B7", result, expected)
		}
	})
}

func TestValidateTitle(t *testing.T) {
	t.Run("it rejects empty title", func(t *testing.T) {
		err := ValidateTitle("")
		if err == nil {
			t.Fatal("expected error for empty title, got nil")
		}
	})

	t.Run("it rejects title exceeding 500 characters", func(t *testing.T) {
		longTitle := strings.Repeat("a", 501)
		err := ValidateTitle(longTitle)
		if err == nil {
			t.Fatal("expected error for title exceeding 500 chars, got nil")
		}
	})

	t.Run("it rejects title with newlines", func(t *testing.T) {
		err := ValidateTitle("line one\nline two")
		if err == nil {
			t.Fatal("expected error for title with newlines, got nil")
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
			t.Fatal("expected error for whitespace-only title, got nil")
		}
	})

	t.Run("it accepts valid title at 500 characters", func(t *testing.T) {
		title := strings.Repeat("a", 500)
		err := ValidateTitle(title)
		if err != nil {
			t.Errorf("expected no error for 500-char title, got: %v", err)
		}
	})

	t.Run("it counts multi-byte Unicode characters as single characters", func(t *testing.T) {
		// 500 Chinese characters (3 bytes each = 1500 bytes, but 500 runes)
		title500 := strings.Repeat("\u4e16", 500)
		err := ValidateTitle(title500)
		if err != nil {
			t.Errorf("expected no error for 500 multi-byte chars (1500 bytes), got: %v", err)
		}

		// 501 Chinese characters should be rejected
		title501 := strings.Repeat("\u4e16", 501)
		err = ValidateTitle(title501)
		if err == nil {
			t.Fatal("expected error for 501 multi-byte chars, got nil")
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
			t.Fatal("expected error for empty description, got nil")
		}
		if !strings.Contains(err.Error(), "--clear-description") {
			t.Errorf("error should mention --clear-description, got %q", err.Error())
		}
	})

	t.Run("it rejects whitespace-only description", func(t *testing.T) {
		err := ValidateDescriptionUpdate("   ")
		if err == nil {
			t.Fatal("expected error for whitespace-only description, got nil")
		}
		if !strings.Contains(err.Error(), "--clear-description") {
			t.Errorf("error should mention --clear-description, got %q", err.Error())
		}
	})

	t.Run("it accepts valid description", func(t *testing.T) {
		err := ValidateDescriptionUpdate("A valid description")
		if err != nil {
			t.Errorf("expected no error, got: %v", err)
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
			if !p.Valid() {
				t.Errorf("Priority(%d).Valid() = false, want true", p)
			}
		}
	})

	t.Run("it reports a priority outside 0-4 as invalid", func(t *testing.T) {
		for _, p := range []Priority{-1, 5, 100} {
			if p.Valid() {
				t.Errorf("Priority(%d).Valid() = true, want false", p)
			}
		}
	})
}

func TestValidatePriority(t *testing.T) {
	t.Run("it rejects priority outside 0-4", func(t *testing.T) {
		tests := []struct {
			name     string
			priority Priority
			want     string
		}{
			{"negative priority", -1, "priority must be between 0 and 4, got -1"},
			{"priority too high", 5, "priority must be between 0 and 4, got 5"},
			{"large priority", 100, "priority must be between 0 and 4, got 100"},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				err := ValidatePriority(tt.priority)
				if err == nil || err.Error() != tt.want {
					t.Errorf("ValidatePriority(%d) = %v, want %q", tt.priority, err, tt.want)
				}
			})
		}
	})

	t.Run("it accepts valid priorities", func(t *testing.T) {
		for p := PriorityMin; p <= PriorityMax; p++ {
			t.Run(fmt.Sprintf("priority %d", p), func(t *testing.T) {
				err := ValidatePriority(p)
				if err != nil {
					t.Errorf("expected no error for priority %d, got: %v", p, err)
				}
			})
		}
	})
}

func TestValidateBlockedBy(t *testing.T) {
	t.Run("it rejects self-reference in blocked_by", func(t *testing.T) {
		err := ValidateBlockedBy("tick-a1b2c3", []string{"tick-a1b2c3"})
		if err == nil {
			t.Fatal("expected error for self-reference in blocked_by, got nil")
		}
	})

	t.Run("it accepts valid blocked_by references", func(t *testing.T) {
		err := ValidateBlockedBy("tick-a1b2c3", []string{"tick-d4e5f6"})
		if err != nil {
			t.Errorf("expected no error, got: %v", err)
		}
	})
}

func TestValidateParent(t *testing.T) {
	t.Run("it rejects self-reference in parent", func(t *testing.T) {
		err := ValidateParent("tick-a1b2c3", "tick-a1b2c3")
		if err == nil {
			t.Fatal("expected error for self-reference in parent, got nil")
		}
	})

	t.Run("it accepts valid parent reference", func(t *testing.T) {
		err := ValidateParent("tick-a1b2c3", "tick-d4e5f6")
		if err != nil {
			t.Errorf("expected no error, got: %v", err)
		}
	})

	t.Run("it accepts empty parent", func(t *testing.T) {
		err := ValidateParent("tick-a1b2c3", "")
		if err != nil {
			t.Errorf("expected no error for empty parent, got: %v", err)
		}
	})
}

func TestNewTask(t *testing.T) {
	t.Run("it sets default priority to 2 when not specified", func(t *testing.T) {
		before := time.Now().UTC().Truncate(time.Second)
		task, err := NewTask("Test task", nil)
		after := time.Now().UTC().Truncate(time.Second)
		if err != nil {
			t.Fatalf("NewTask returned error: %v", err)
		}
		if task.Priority != 2 {
			t.Errorf("expected default priority 2, got %d", task.Priority)
		}
		// Also verify timestamps are set (truncated to second precision per ISO 8601)
		if task.Created.Before(before) || task.Created.After(after) {
			t.Errorf("created timestamp %v not between %v and %v", task.Created, before, after)
		}
	})

	t.Run("it sets created and updated timestamps to current UTC time", func(t *testing.T) {
		before := time.Now().UTC().Truncate(time.Second)
		task, err := NewTask("Test task", nil)
		after := time.Now().UTC().Truncate(time.Second)
		if err != nil {
			t.Fatalf("NewTask returned error: %v", err)
		}

		// Timestamps are stored at second precision per ISO 8601 format
		if task.Created.Before(before) || task.Created.After(after) {
			t.Errorf("created timestamp %v not in expected range [%v, %v]", task.Created, before, after)
		}
		if task.Updated.Before(before) || task.Updated.After(after) {
			t.Errorf("updated timestamp %v not in expected range [%v, %v]", task.Updated, before, after)
		}
		if !task.Created.Equal(task.Updated) {
			t.Errorf("created %v and updated %v should be equal on new task", task.Created, task.Updated)
		}
		if task.Created.Location() != time.UTC {
			t.Error("created timestamp should be UTC")
		}
	})

	t.Run("it has all 10 fields with correct Go types", func(t *testing.T) {
		task, err := NewTask("Test task", nil)
		if err != nil {
			t.Fatalf("NewTask returned error: %v", err)
		}

		// Verify the struct has all required fields by accessing them
		_ = task.ID          // string
		_ = task.Title       // string
		_ = task.Status      // Status
		_ = task.Priority    // int
		_ = task.Description // string
		_ = task.BlockedBy   // []string
		_ = task.Parent      // string
		_ = task.Created     // time.Time
		_ = task.Updated     // time.Time
		_ = task.Closed      // *time.Time

		// Verify defaults
		if task.Status != StatusOpen {
			t.Errorf("expected status %q, got %q", StatusOpen, task.Status)
		}
		if task.Description != "" {
			t.Errorf("expected empty description, got %q", task.Description)
		}
		if task.BlockedBy != nil {
			t.Errorf("expected nil blocked_by, got %v", task.BlockedBy)
		}
		if task.Parent != "" {
			t.Errorf("expected empty parent, got %q", task.Parent)
		}
		if task.Closed != nil {
			t.Errorf("expected nil closed, got %v", task.Closed)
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
			if !s.Valid() {
				t.Errorf("Status(%q).Valid() = false, want true", s)
			}
		}
	})

	t.Run("it reports any other value as invalid", func(t *testing.T) {
		for _, s := range []Status{"", "Done", "OPEN", "closed", "in-progress", " open"} {
			if s.Valid() {
				t.Errorf("Status(%q).Valid() = true, want false", s)
			}
		}
	})

	t.Run("it parses each status from its stored form", func(t *testing.T) {
		for _, s := range Statuses() {
			got, err := ParseStatus(string(s))
			if err != nil || got != s {
				t.Errorf("ParseStatus(%q) = %q, %v, want %q, nil", s, got, err, s)
			}
		}
	})

	t.Run("it refuses any other string, naming the four", func(t *testing.T) {
		for _, s := range []string{"", "Done", "closed", "in-progress"} {
			got, err := ParseStatus(s)
			want := "invalid status '" + s + "': must be one of open, in_progress, done, cancelled"
			if err == nil || err.Error() != want || got != "" {
				t.Errorf("ParseStatus(%q) = %q, %v, want \"\", %q", s, got, err, want)
			}
		}
	})

	t.Run("it reads done and cancelled as terminal and nothing else", func(t *testing.T) {
		terminal := map[Status]bool{StatusDone: true, StatusCancelled: true}
		for _, s := range []Status{StatusOpen, StatusInProgress, StatusDone, StatusCancelled, "", "closed"} {
			if got := s.IsTerminal(); got != terminal[s] {
				t.Errorf("Status(%q).IsTerminal() = %v, want %v", s, got, terminal[s])
			}
		}
	})

	t.Run("it reads open and in_progress as live and nothing else", func(t *testing.T) {
		live := map[Status]bool{StatusOpen: true, StatusInProgress: true}
		for _, s := range []Status{StatusOpen, StatusInProgress, StatusDone, StatusCancelled, "", "closed"} {
			if got := s.IsLive(); got != live[s] {
				t.Errorf("Status(%q).IsLive() = %v, want %v", s, got, live[s])
			}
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

func TestAction(t *testing.T) {
	t.Run("it lists the four actions by their command names", func(t *testing.T) {
		want := []Action{"start", "done", "cancel", "reopen"}
		if got := Actions(); !slices.Equal(got, want) {
			t.Errorf("Actions() = %v, want %v", got, want)
		}
	})

	t.Run("it parses each action from its command name", func(t *testing.T) {
		for _, a := range Actions() {
			got, err := ParseAction(string(a))
			if err != nil || got != a {
				t.Errorf("ParseAction(%q) = %q, %v, want %q, nil", a, got, err, a)
			}
		}
	})

	t.Run("it refuses any other string", func(t *testing.T) {
		for _, s := range []string{"", "Start", "close", "list"} {
			if got, err := ParseAction(s); err == nil || got != "" {
				t.Errorf("ParseAction(%q) = %q, %v, want an error", s, got, err)
			}
		}
	})

	t.Run("it gives every action a transition rule", func(t *testing.T) {
		for _, a := range Actions() {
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
		line := `{"id":"tick-a1b2c3","title":"T","status":"done","priority":2,"created":` + stamp + `,"updated":` + stamp + `,"closed":` + stamp + `}`
		var tk Task
		if err := json.Unmarshal([]byte(line), &tk); err != nil {
			t.Fatalf("json.Unmarshal(%s) error = %v", line, err)
		}
		return tk
	}
	tests := []struct {
		name string
		load func(t *testing.T) time.Time
	}{
		{"a task's created", func(t *testing.T) time.Time { return loadTask(t).Created }},
		{"a task's updated", func(t *testing.T) time.Time { return loadTask(t).Updated }},
		{"a task's closed", func(t *testing.T) time.Time { return *loadTask(t).Closed }},
		{"a note's created", func(t *testing.T) time.Time {
			var n Note
			if err := json.Unmarshal([]byte(`{"text":"N","created":`+stamp+`}`), &n); err != nil {
				t.Fatalf("json.Unmarshal(note) error = %v", err)
			}
			return n.Created
		}},
		{"a transition's at", func(t *testing.T) time.Time {
			var tr TransitionRecord
			if err := json.Unmarshal([]byte(`{"from":"open","to":"done","at":`+stamp+`,"auto":false}`), &tr); err != nil {
				t.Fatalf("json.Unmarshal(transition) error = %v", err)
			}
			return tr.At
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.load(t); !got.Equal(want) {
				t.Errorf("%s loaded from %s = %v, want %v", tt.name, stamp, got, want)
			}
		})
	}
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
			t.Errorf("JSON should contain ISO 8601 created timestamp, got: %s", s)
		}
		if !strings.Contains(s, `"updated":"2026-01-19T10:00:00Z"`) {
			t.Errorf("JSON should contain ISO 8601 updated timestamp, got: %s", s)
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
				t.Errorf("optional field %q should be omitted, got: %s", field, s)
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
			t.Fatal("expected 'type' key in JSON output, not found")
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
			t.Errorf("type field should be omitted when empty, got: %s", s)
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
			got, err := ParseType(string(typ))
			if err != nil || got != typ {
				t.Errorf("ParseType(%q) = %q, %v, want %q, nil", typ, got, err, typ)
			}
		}
	})

	t.Run("it refuses any other string, naming the four", func(t *testing.T) {
		for _, s := range []string{"enhancement", "", "Bug", " bug"} {
			got, err := ParseType(s)
			want := fmt.Sprintf("invalid type %q: must be one of bug, feature, task, chore", s)
			if err == nil || err.Error() != want || got != "" {
				t.Errorf("ParseType(%q) = %q, %v, want \"\", %q", s, got, err, want)
			}
		}
	})

	t.Run("it refuses a mixed-case invalid type after normalization", func(t *testing.T) {
		if _, err := ParseType(NormalizeType("Enhancement")); err == nil {
			t.Fatal("expected error for invalid type 'enhancement' (normalized from 'Enhancement'), got nil")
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
			t.Fatal("expected error for empty type on --type flag, got nil")
		}
		if !strings.Contains(err.Error(), "--clear-type") {
			t.Errorf("error should mention --clear-type, got: %q", err.Error())
		}
	})

	t.Run("it rejects whitespace-only input on --type flag context", func(t *testing.T) {
		normalized := NormalizeType("   ")
		err := ValidateTypeNotEmpty(normalized)
		if err == nil {
			t.Fatal("expected error for whitespace-only type on --type flag, got nil")
		}
		if !strings.Contains(err.Error(), "--clear-type") {
			t.Errorf("error should mention --clear-type, got: %q", err.Error())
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
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tasks := make([]Task, len(tc.seqs))
			for i, s := range tc.seqs {
				tasks[i] = Task{Seq: s}
			}
			if got := NextSeq(tasks); got != tc.want {
				t.Errorf("NextSeq = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestValidateDescription(t *testing.T) {
	t.Run("it accepts description at 50000 characters", func(t *testing.T) {
		if err := ValidateDescription(strings.Repeat("a", 50000)); err != nil {
			t.Errorf("expected no error for 50000-char description, got: %v", err)
		}
	})

	t.Run("it rejects description of 50001 characters naming field, limit, length and that nothing was saved", func(t *testing.T) {
		err := ValidateDescription(strings.Repeat("a", 50001))
		if err == nil {
			t.Fatal("expected error for 50001-char description, got nil")
		}
		want := "description is 50001 characters, over the 50000-character limit; nothing was saved"
		if err.Error() != want {
			t.Errorf("error = %q, want %q", err.Error(), want)
		}
	})

	t.Run("it counts multi-byte Unicode characters as single characters", func(t *testing.T) {
		if err := ValidateDescription(strings.Repeat("\U0001F600", 50000)); err != nil {
			t.Errorf("expected no error for 50000 multi-byte chars, got: %v", err)
		}
		if err := ValidateDescription(strings.Repeat("\U0001F600", 50001)); err == nil {
			t.Fatal("expected error for 50001 multi-byte chars, got nil")
		}
	})

	t.Run("it does not count surrounding whitespace toward the cap", func(t *testing.T) {
		if err := ValidateDescription(" \t\n" + strings.Repeat("a", 50000) + "\n\t "); err != nil {
			t.Errorf("expected no error for 50000 chars wrapped in whitespace, got: %v", err)
		}
	})

	t.Run("it reports the trimmed length of a padded over-cap description", func(t *testing.T) {
		err := ValidateDescription("  \n" + strings.Repeat("世", 50001) + "\t\n ")
		if err == nil {
			t.Fatal("expected error for 50001 padded multi-byte chars, got nil")
		}
		if !strings.HasPrefix(err.Error(), "description is 50001 characters,") {
			t.Errorf("error = %q, want the trimmed character count 50001", err.Error())
		}
	})

	t.Run("it accepts an empty description", func(t *testing.T) {
		if err := ValidateDescription(""); err != nil {
			t.Errorf("expected no error for empty description, got: %v", err)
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
		BlockedBy: []string{"tick-a1b2c3"},
		Parent:    "tick-e5f6a7",
		Seq:       7,
		Created:   at(10),
		Updated:   at(14),
		Closed:    &closed,
	}
}

func TestFind(t *testing.T) {
	tasks := []Task{{ID: "tick-aaa111"}, {ID: "tick-BBB222"}, {ID: "tick-ccc333"}}
	tests := []struct {
		name      string
		tasks     []Task
		id        string
		wantIndex int
		wantFound bool
	}{
		{"finds a task by its exact ID", tasks, "tick-ccc333", 2, true},
		{"finds a task whose ID differs only in case", tasks, "TICK-bbb222", 1, true},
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
	tasks := []Task{{ID: "tick-aaa111", Title: "first"}, {ID: "tick-AAA111", Title: "second"}}

	got, _ := Find(tasks, "tick-AAA111")

	if got != 0 {
		t.Errorf("Find(%v, %q) index = %d, want 0", tasks, "tick-AAA111", got)
	}
}

func TestSameID(t *testing.T) {
	tests := []struct {
		name string
		a, b string
		want bool
	}{
		{"matches identical IDs", "tick-aaa111", "tick-aaa111", true},
		{"matches IDs that differ only in case", "TICK-AAA111", "tick-aaa111", true},
		{"tells different IDs apart", "tick-aaa111", "tick-aaa112", false},
		{"tells a prefix from the whole ID", "tick-aaa", "tick-aaa111", false},
		{"matches two empty IDs", "", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SameID(tt.a, tt.b); got != tt.want {
				t.Errorf("SameID(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
			}
		})
	}
}
