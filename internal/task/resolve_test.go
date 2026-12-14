package task

import (
	"errors"
	"slices"
	"testing"
)

// mustParsePartialID reads s through ParsePartialID, failing the test on an error.
func mustParsePartialID(t *testing.T, s string) PartialID {
	t.Helper()
	p, err := ParsePartialID(s)
	if err != nil {
		t.Fatalf("ParsePartialID(%q) error = %v", s, err)
	}
	return p
}

func TestParsePartialID(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  PartialID
	}{
		{"it reads 3 hex characters", "abc", "abc"},
		{"it keeps the tick- prefix", "tick-abc", "tick-abc"},
		{"it lower-cases the input", "TICK-ABC", "tick-abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mustParsePartialID(t, tt.input); got != tt.want {
				t.Errorf("ParsePartialID(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestParsePartialIDRefusesTooFewHexCharacters(t *testing.T) {
	for _, input := range []string{"", "a", "ab", "tick-", "tick-ab", "TICK-AB"} {
		t.Run(input, func(t *testing.T) {
			got, err := ParsePartialID(input)
			if !errors.Is(err, ErrIDTooShort) {
				t.Errorf("ParsePartialID(%q) = %q, %v, want %v", input, got, err, ErrIDTooShort)
			}
		})
	}
}

func TestParseParentID(t *testing.T) {
	t.Run("it reads the empty word as no parent", func(t *testing.T) {
		got, err := ParseParentID("")
		if got != "" || err != nil {
			t.Errorf("ParseParentID(%q) = %q, %v, want no parent", "", got, err)
		}
	})

	t.Run("it reads any other word as a partial ID", func(t *testing.T) {
		got, err := ParseParentID("ABC")
		if got != "abc" || err != nil {
			t.Errorf("ParseParentID(%q) = %q, %v, want %q", "ABC", got, err, "abc")
		}
	})

	t.Run("it refuses a word too short to look up", func(t *testing.T) {
		if _, err := ParseParentID("ab"); !errors.Is(err, ErrIDTooShort) {
			t.Errorf("ParseParentID(%q) error = %v, want %v", "ab", err, ErrIDTooShort)
		}
	})
}

func TestResolveID(t *testing.T) {
	tasks := []Task{
		seeded("tick-a3f1b2", StatusOpen),
		seeded("tick-a3f1b3", StatusOpen),
		seeded("tick-b12345", StatusOpen),
		seeded("tick-c0ffee", StatusOpen),
		seeded("tick-c0ffee1", StatusOpen),
	}
	tests := []struct {
		name  string
		input string
		want  ID
	}{
		{"it resolves a unique 3-character prefix", "b12", "tick-b12345"},
		{"it resolves a unique 5-character prefix", "b1234", "tick-b12345"},
		{"it resolves a full ID", "tick-b12345", "tick-b12345"},
		{"it strips the tick- prefix before matching", "tick-b12", "tick-b12345"},
		{"it reads the input in any case", "TICK-B12", "tick-b12345"},
		{"it takes a full ID that names a task over the longer IDs it prefixes", "c0ffee", "tick-c0ffee"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveID(tasks, mustParsePartialID(t, tt.input))
			if err != nil {
				t.Fatalf("ResolveID(%q) error = %v", tt.input, err)
			}
			if got != tt.want {
				t.Errorf("ResolveID(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestResolveIDRefuses(t *testing.T) {
	tasks := []Task{
		seeded("tick-a3f1b3", StatusOpen),
		seeded("tick-a3f1b2", StatusOpen),
		seeded("tick-abc111", StatusOpen),
	}
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"it refuses an ID with no task, quoting it lower-cased", "FFF", `task "fff" not found`},
		{"it falls back to a prefix for a 6-character ID with no exact task", "a3f1b4", `task "a3f1b4" not found`},
		{"it refuses a prefix of several tasks, naming them in order", "TICK-A3F", `ambiguous ID "tick-a3f" matches: tick-a3f1b2, tick-a3f1b3`},
		{"it matches an underscore literally", "a_c", `task "a_c" not found`},
		{"it matches a percent sign literally", "ab%", `task "ab%" not found`},
		{"it matches percent signs alone literally", "%%%", `task "%%%" not found`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveID(tasks, mustParsePartialID(t, tt.input))
			if err == nil {
				t.Fatalf("ResolveID(%q) = %q, want error %q", tt.input, got, tt.want)
			}
			if err.Error() != tt.want {
				t.Errorf("ResolveID(%q) error = %q, want %q", tt.input, err, tt.want)
			}
		})
	}
}

func TestIDPartial(t *testing.T) {
	t.Run("it resolves a whole ID back to it over the longer IDs it starts", func(t *testing.T) {
		tasks := []Task{seeded("tick-c0ffee", StatusOpen), seeded("tick-c0ffee1", StatusOpen)}
		var id ID = "tick-c0ffee"

		got, err := ResolveID(tasks, id.Partial())

		if err != nil || got != id {
			t.Errorf("ResolveID(%q.Partial()) = %q, %v, want %q", id, got, err, id)
		}
	})
}

func TestResolveIDs(t *testing.T) {
	tasks := []Task{seeded("tick-a3f1b2", StatusOpen), seeded("tick-b12345", StatusOpen)}
	parse := func(t *testing.T, inputs ...string) []PartialID {
		t.Helper()
		ps, err := ParsePartialIDs(inputs)
		if err != nil {
			t.Fatalf("ParsePartialIDs(%q) error = %v", inputs, err)
		}
		return ps
	}

	t.Run("it resolves each input in order", func(t *testing.T) {
		got, err := ResolveIDs(tasks, parse(t, "b12", "A3F"))
		if want := []ID{"tick-b12345", "tick-a3f1b2"}; err != nil || !slices.Equal(got, want) {
			t.Errorf("ResolveIDs = %v, %v, want %v", got, err, want)
		}
	})

	t.Run("it names a task given twice once, at its first mention", func(t *testing.T) {
		got, err := ResolveIDs(tasks, parse(t, "b12", "a3f", "TICK-B12345"))
		if want := []ID{"tick-b12345", "tick-a3f1b2"}; err != nil || !slices.Equal(got, want) {
			t.Errorf("ResolveIDs = %v, %v, want %v", got, err, want)
		}
	})

	t.Run("it resolves no inputs to nil", func(t *testing.T) {
		got, err := ResolveIDs(tasks, nil)
		if err != nil || got != nil {
			t.Errorf("ResolveIDs(nil) = %v, %v, want nil, nil", got, err)
		}
	})

	t.Run("it refuses with the first input that resolves to no task", func(t *testing.T) {
		_, err := ResolveIDs(tasks, parse(t, "b12", "fff", "eee"))
		if want := `task "fff" not found`; err == nil || err.Error() != want {
			t.Errorf("ResolveIDs error = %v, want %q", err, want)
		}
	})
}

func TestParsePartialIDsRefusesWithTheFirstTooShort(t *testing.T) {
	if _, err := ParsePartialIDs([]string{"abc", "ab", "fff"}); !errors.Is(err, ErrIDTooShort) {
		t.Errorf("ParsePartialIDs error = %v, want %v", err, ErrIDTooShort)
	}
}
