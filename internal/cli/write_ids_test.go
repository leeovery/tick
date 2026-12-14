package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/task"
)

func TestATooShortIDWinsOverAnUnreadableStore(t *testing.T) {
	tests := [][]string{
		{"show", "ab"},
		{"list", "--parent", "ab"},
		{"ready", "--parent", "ab"},
		{"blocked", "--parent=ab"},
		{"update", "ab", "--title", "x"},
		{"update", "tick-aaa111", "--parent", "ab"},
		{"update", "tick-aaa111", "--blocks", "ab"},
		{"create", "T", "--parent", "ab"},
		{"create", "T", "--blocked-by", "ab"},
		{"create", "T", "--blocks", "ab"},
	}
	for _, args := range tests {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			dir, tickDir := setupTickProject(t)
			if err := os.WriteFile(filepath.Join(tickDir, "tasks.jsonl"), []byte("not json\n"), 0644); err != nil {
				t.Fatalf("failed to write tasks.jsonl: %v", err)
			}

			_, stderr, code := runTick(t, dir, args...)

			want := "Error: partial ID must be at least 3 hex characters\nGive at least 3 hex characters of the ID, as in tick-a3f.\n"
			if code != 2 || stderr != want {
				t.Errorf("tick %s = exit %d, stderr %q, want exit 2, stderr %q", strings.Join(args, " "), code, stderr, want)
			}
		})
	}
}

func TestCreateStoresATaskGivenTwiceOnce(t *testing.T) {
	now := time.Date(2026, 3, 7, 12, 0, 0, 0, time.UTC)
	dir, tickDir := setupTickProjectWithTasks(t, []task.Task{
		{ID: "tick-eee001", Title: "Blocker", Status: task.StatusOpen, Priority: 2, Created: now, Updated: now},
	})

	_, stderr, code := runTick(t, dir, "create", "T", "--blocked-by", "eee001,EEE,tick-eee001", "--quiet")

	if code != 0 {
		t.Fatalf("tick create exit code = %d, want 0; stderr = %q", code, stderr)
	}
	created := readPersistedTasks(t, tickDir)[1]
	if want := []task.ID{"tick-eee001"}; !slices.Equal(created.BlockedBy, want) {
		t.Errorf("created blocked_by = %v, want %v", created.BlockedBy, want)
	}
}
