package task

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStoredTaskLoadErrors(t *testing.T) {
	const valid = `"id":"tick-a1b2c3","title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"`
	const stamp = `"2026-01-19T10:00:00Z"`

	tests := []struct {
		name string
		line string
		want string
	}{
		{"a line that is not an object", `[1,2]`, "not a JSON object"},
		{"a null line", `null`, "not a JSON object"},
		{"a key spelled in another case", `{` + valid + `,"Priority":"high"}`, "priority must be a whole number"},
		{"a string where a whole number goes", `{` + valid + `,"priority":"high"}`, "priority must be a whole number"},
		{"a fraction where a whole number goes", `{` + valid + `,"priority":1.5}`, "priority must be a whole number"},
		{"a number where a string goes", `{` + valid + `,"title":5}`, "title must be a string"},
		{"a string where a list of strings goes", `{` + valid + `,"tags":"x"}`, "tags must be a list of strings"},
		{"a number inside a list of strings", `{` + valid + `,"blocked_by":[5]}`, "blocked_by must be a list of strings"},
		{"a number where the notes go", `{` + valid + `,"notes":5}`, "notes must be a list of notes"},
		{"a timestamp that doesn't parse", `{` + valid + `,"closed":"yesterday"}`, `closed "yesterday" must be a timestamp such as 2026-01-15T10:30:00Z`},
		{"a long timestamp, quoted only so far", `{` + valid + `,"closed":"` + strings.Repeat("x", 41) + `"}`, `closed "` + strings.Repeat("x", 40) + `"… must be a timestamp such as 2026-01-15T10:30:00Z`},
		{"a timestamp just short enough to quote whole", `{` + valid + `,"closed":"` + strings.Repeat("x", 40) + `"}`, `closed "` + strings.Repeat("x", 40) + `" must be a timestamp such as 2026-01-15T10:30:00Z`},
		{"an absent timestamp", `{"id":"tick-a1b2c3","updated":"2026-01-19T10:00:00Z"}`, "created must be a timestamp such as 2026-01-15T10:30:00Z"},
		{"a note that is not an object", `{` + valid + `,"notes":[5]}`, "a note must be a JSON object"},
		{"a null note", `{` + valid + `,"notes":[null]}`, "a note must be a JSON object"},
		{"a note's text of the wrong type", `{` + valid + `,"notes":[{"text":5,"created":` + stamp + `}]}`, "a note's text must be a string"},
		{"a note's timestamp that doesn't parse", `{` + valid + `,"notes":[{"text":"n","created":"soon"}]}`, `a note's created "soon" must be a timestamp such as 2026-01-15T10:30:00Z`},
		{"a transition's flag of the wrong type", `{` + valid + `,"transitions":[{"from":"open","to":"done","at":` + stamp + `,"auto":"yes"}]}`, "a transition's auto must be true or false"},
		{"a transition's timestamp that doesn't parse", `{` + valid + `,"transitions":[{"from":"open","to":"done","at":"then"}]}`, `a transition's time "then" must be a timestamp such as 2026-01-15T10:30:00Z`},
	}
	for _, tc := range tests {
		t.Run("it says "+tc.name+" in Tick's words", func(t *testing.T) {
			var got Task
			err := json.Unmarshal([]byte(tc.line), &got)
			if err == nil || err.Error() != tc.want {
				t.Errorf("json.Unmarshal(%s) error = %v, want %q", tc.line, err, tc.want)
			}
		})
	}
}
