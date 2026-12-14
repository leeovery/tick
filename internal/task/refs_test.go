package task

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestValidateRef(t *testing.T) {
	t.Run("it validates ref with comma is rejected", func(t *testing.T) {
		err := ValidateRef("gh-123,456")
		if err == nil {
			t.Fatal(`ValidateRef("gh-123,456") error = nil, want an error for ref with comma`)
		}
	})

	t.Run("it validates ref with whitespace is rejected", func(t *testing.T) {
		err := ValidateRef("gh 123")
		if err == nil {
			t.Fatal(`ValidateRef("gh 123") error = nil, want an error for ref with whitespace`)
		}
		if want := "ref \"gh 123\" must not contain whitespace"; err.Error() != want {
			t.Errorf(`ValidateRef("gh 123") error = %q, want %q`, err, want)
		}
	})

	t.Run("it accepts ref at 200 chars", func(t *testing.T) {
		ref := strings.Repeat("a", 200)
		err := ValidateRef(ref)
		if err != nil {
			t.Errorf("ValidateRef(%d chars) returned error: %v", len(ref), err)
		}
	})

	t.Run("it rejects ref at 201 chars", func(t *testing.T) {
		ref := strings.Repeat("a", 201)
		err := ValidateRef(ref)
		if err == nil {
			t.Fatal("ValidateRef(ref) error = nil, want an error for 201-char ref")
		}
		if want := "ref is 201 characters, over the 200-character limit; nothing was saved"; err.Error() != want {
			t.Errorf("ValidateRef(ref) error = %q, want %q", err, want)
		}
	})

	t.Run("it counts a ref in characters, not bytes", func(t *testing.T) {
		if err := ValidateRef(strings.Repeat("é", 200)); err != nil {
			t.Errorf("ValidateRef(<200 two-byte characters>) error = %v, want nil", err)
		}
		err := ValidateRef(strings.Repeat("é", 201))
		if want := "ref is 201 characters, over the 200-character limit; nothing was saved"; err == nil || err.Error() != want {
			t.Errorf("ValidateRef(<201 two-byte characters>) error = %v, want %q", err, want)
		}
	})

	t.Run("it rejects empty ref", func(t *testing.T) {
		err := ValidateRef("")
		if err == nil {
			t.Fatal(`ValidateRef("") error = nil, want an error for empty ref`)
		}
	})

	t.Run("it rejects whitespace-only ref", func(t *testing.T) {
		err := ValidateRef("   ")
		if err == nil {
			t.Fatal(`ValidateRef("   ") error = nil, want an error for whitespace-only ref`)
		}
		if want := "ref cannot be empty"; err.Error() != want {
			t.Errorf(`ValidateRef("   ") error = %q, want %q`, err, want)
		}
	})

	t.Run("it trims ref before validation", func(t *testing.T) {
		err := ValidateRef("  gh-123  ")
		if err != nil {
			t.Errorf("ValidateRef with surrounding whitespace returned error: %v", err)
		}
	})

	t.Run("it accepts valid ref formats", func(t *testing.T) {
		for _, ref := range []string{"gh-123", "JIRA-456", "https://example.com/issue/1"} {
			t.Run(ref, func(t *testing.T) {
				err := ValidateRef(ref)
				if err != nil {
					t.Errorf("ValidateRef(%q) returned error: %v", ref, err)
				}
			})
		}
	})
}

func TestValidateRefs(t *testing.T) {
	t.Run("it deduplicates refs silently", func(t *testing.T) {
		refs := []string{"gh-123", "gh-456", "gh-123"}
		err := ValidateRefs(refs)
		if err != nil {
			t.Errorf("ValidateRefs returned error for duplicated refs: %v", err)
		}
	})

	t.Run("it rejects 11 unique refs", func(t *testing.T) {
		refs := make([]string, 11)
		for i := range refs {
			refs[i] = fmt.Sprintf("ref-%d", i)
		}
		err := ValidateRefs(refs)
		if err == nil {
			t.Fatal("ValidateRefs(refs) error = nil, want an error for 11 unique refs")
		}
		if want := "too many refs: 11 exceeds maximum of 10 per task"; err.Error() != want {
			t.Errorf("ValidateRefs(refs) error = %q, want %q", err, want)
		}
	})

	t.Run("it accepts 11 refs deduped to 10", func(t *testing.T) {
		refs := []string{"r0", "r1", "r2", "r3", "r4", "r5", "r6", "r7", "r8", "r9", "r0"}
		err := ValidateRefs(refs)
		if err != nil {
			t.Errorf("ValidateRefs returned error for 11 refs deduped to 10: %v", err)
		}
	})

	t.Run("it validates each ref individually", func(t *testing.T) {
		refs := []string{"valid-ref", "has space"}
		err := ValidateRefs(refs)
		if err == nil {
			t.Fatal("ValidateRefs(refs) error = nil, want an error for invalid ref in list")
		}
		if want := "ref \"has space\" must not contain whitespace"; err.Error() != want {
			t.Errorf("ValidateRefs(refs) error = %q, want %q", err, want)
		}
	})

	t.Run("it accepts empty ref list", func(t *testing.T) {
		err := ValidateRefs(nil)
		if err != nil {
			t.Errorf("ValidateRefs(nil) returned error: %v", err)
		}
		err = ValidateRefs([]string{})
		if err != nil {
			t.Errorf("ValidateRefs([]string{}) returned error: %v", err)
		}
	})
}

func TestDeduplicateRefs(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{"it trims each ref", []string{"  gh-123 ", " JIRA-456  "}, []string{"gh-123", "JIRA-456"}},
		{"it keeps the first of a repeated ref", []string{"gh-123", "gh-456", "gh-123"}, []string{"gh-123", "gh-456"}},
		{"it treats refs equal after trimming as repeats", []string{"gh-123", " gh-123 "}, []string{"gh-123"}},
		{"it drops refs empty after trimming", []string{"gh-123", "  ", ""}, []string{"gh-123"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := DeduplicateRefs(tt.in); !slices.Equal(got, tt.want) {
				t.Errorf("DeduplicateRefs(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRefMarshalJSON(t *testing.T) {
	t.Run("it round-trips refs through Task JSON", func(t *testing.T) {
		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		original := Task{
			ID:       "tick-a1b2c3",
			Title:    "Task with refs",
			Status:   StatusOpen,
			Priority: 2,
			Refs:     []string{"gh-123", "JIRA-456"},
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

		if len(got.Refs) != 2 {
			t.Fatalf("len(got.Refs) = %d, want 2 refs", len(got.Refs))
		}
		if got.Refs[0] != "gh-123" {
			t.Errorf("Refs[0] = %q, want %q", got.Refs[0], "gh-123")
		}
		if got.Refs[1] != "JIRA-456" {
			t.Errorf("Refs[1] = %q, want %q", got.Refs[1], "JIRA-456")
		}
	})

	t.Run("it omits empty refs from JSON", func(t *testing.T) {
		created := time.Date(2026, 1, 19, 10, 0, 0, 0, time.UTC)
		tk := Task{
			ID:       "tick-a1b2c3",
			Title:    "No refs",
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
		if strings.Contains(s, `"refs"`) {
			t.Errorf("json.Marshal(task) = %s, want no refs key", s)
		}
	})

	t.Run("it unmarshals refs from JSON", func(t *testing.T) {
		jsonStr := `{"id":"tick-a1b2c3","title":"With refs","status":"open","priority":2,"refs":["gh-123","JIRA-456"],"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
		var tk Task
		if err := json.Unmarshal([]byte(jsonStr), &tk); err != nil {
			t.Fatalf("Unmarshal error: %v", err)
		}
		if len(tk.Refs) != 2 {
			t.Fatalf("len(tk.Refs) = %d, want 2 refs", len(tk.Refs))
		}
		if tk.Refs[0] != "gh-123" {
			t.Errorf("Refs[0] = %q, want %q", tk.Refs[0], "gh-123")
		}
		if tk.Refs[1] != "JIRA-456" {
			t.Errorf("Refs[1] = %q, want %q", tk.Refs[1], "JIRA-456")
		}
	})

	t.Run("it unmarshals task without refs field (backward compat)", func(t *testing.T) {
		jsonStr := `{"id":"tick-a1b2c3","title":"Legacy","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`
		var tk Task
		if err := json.Unmarshal([]byte(jsonStr), &tk); err != nil {
			t.Fatalf("Unmarshal error: %v", err)
		}
		if tk.Refs != nil {
			t.Errorf("Refs = %v, want nil for backward compat", tk.Refs)
		}
	})
}
