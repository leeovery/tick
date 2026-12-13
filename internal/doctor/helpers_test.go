package doctor

import (
	"io/fs"
	"testing"
)

func TestUnreadableTasksResult(t *testing.T) {
	t.Run("it reports not found with the advice to initialise when tasks.jsonl does not exist", func(t *testing.T) {
		tests := []struct {
			name      string
			checkName string
		}{
			{"for the JSONL syntax check", "JSONL syntax"},
			{"for the ID uniqueness check", "ID uniqueness"},
			{"for an arbitrary check name", "Custom check"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				err := &fs.PathError{Op: "open", Path: "/p/.tick/tasks.jsonl", Err: fs.ErrNotExist}

				results := unreadableTasksResult(tt.checkName, err)

				want := CheckResult{
					Name:       tt.checkName,
					Passed:     false,
					Severity:   SeverityError,
					Details:    "tasks.jsonl not found",
					Suggestion: "Run tick init or verify .tick directory",
				}
				if len(results) != 1 || results[0] != want {
					t.Errorf("unreadableTasksResult(%q, %v) = %+v, want [%+v]", tt.checkName, err, results, want)
				}
			})
		}
	})

	t.Run("it reports any other read error itself without the advice to initialise", func(t *testing.T) {
		err := &fs.PathError{Op: "open", Path: "/p/.tick/tasks.jsonl", Err: fs.ErrPermission}

		results := unreadableTasksResult("ID format", err)

		want := CheckResult{
			Name:       "ID format",
			Passed:     false,
			Severity:   SeverityError,
			Details:    "open /p/.tick/tasks.jsonl: permission denied",
			Suggestion: "Verify tasks.jsonl is readable",
		}
		if len(results) != 1 || results[0] != want {
			t.Errorf("unreadableTasksResult(%q, %v) = %+v, want [%+v]", "ID format", err, results, want)
		}
	})
}
