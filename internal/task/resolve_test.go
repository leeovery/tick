package task

import (
	"errors"
	"slices"
	"testing"
)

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
			got, err := ResolveID(tasks, tt.input)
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
		seeded("tick-b12345", StatusOpen),
	}
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"it refuses an ID with no task, quoting it lower-cased", "FFF", `task "fff" not found`},
		{"it falls back to a prefix for a 6-character ID with no exact task", "a3f1b4", `task "a3f1b4" not found`},
		{"it refuses a prefix of several tasks, naming them in order", "TICK-A3F", `ambiguous ID "tick-a3f" matches: tick-a3f1b2, tick-a3f1b3`},
		{"it refuses fewer than 3 hex characters", "ab", ErrIDTooShort.Error()},
		{"it refuses the tick- prefix alone", "tick-", ErrIDTooShort.Error()},
		{"it refuses the empty input", "", ErrIDTooShort.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveID(tasks, tt.input)
			if err == nil {
				t.Fatalf("ResolveID(%q) = %q, want error %q", tt.input, got, tt.want)
			}
			if err.Error() != tt.want {
				t.Errorf("ResolveID(%q) error = %q, want %q", tt.input, err, tt.want)
			}
		})
	}

	t.Run("it marks a too-short ID with ErrIDTooShort", func(t *testing.T) {
		if _, err := ResolveID(tasks, "a"); !errors.Is(err, ErrIDTooShort) {
			t.Errorf("ResolveID(%q) error = %v, want %v", "a", err, ErrIDTooShort)
		}
	})
}

func TestResolveIDs(t *testing.T) {
	tasks := []Task{seeded("tick-a3f1b2", StatusOpen), seeded("tick-b12345", StatusOpen)}

	t.Run("it resolves each input in order", func(t *testing.T) {
		got, err := ResolveIDs(tasks, []string{"b12", "A3F"})
		if err != nil {
			t.Fatalf("ResolveIDs error = %v", err)
		}
		if want := []ID{"tick-b12345", "tick-a3f1b2"}; !slices.Equal(got, want) {
			t.Errorf("ResolveIDs = %v, want %v", got, want)
		}
	})

	t.Run("it resolves no inputs to nil", func(t *testing.T) {
		got, err := ResolveIDs(tasks, nil)
		if err != nil || got != nil {
			t.Errorf("ResolveIDs(nil) = %v, %v, want nil, nil", got, err)
		}
	})

	t.Run("it refuses with the first input that resolves to no task", func(t *testing.T) {
		_, err := ResolveIDs(tasks, []string{"b12", "fff", "eee"})
		if want := `task "fff" not found`; err == nil || err.Error() != want {
			t.Errorf("ResolveIDs error = %v, want %q", err, want)
		}
	})
}
