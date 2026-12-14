package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/testutil"
)

func TestProjectUnderAnAwkwardPath(t *testing.T) {
	t.Run("it works under a path holding a hash, a question mark, a percent and a space, keeping the cache in .tick", func(t *testing.T) {
		outside := t.TempDir()
		dir := filepath.Join(outside, "a#b?c%20d e")
		tickDir := filepath.Join(dir, ".tick")
		if err := os.MkdirAll(tickDir, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(tickDir, "tasks.jsonl"), nil, 0o644); err != nil {
			t.Fatalf("write tasks.jsonl: %v", err)
		}

		id := strings.TrimSpace(runTickOK(t, dir, "create", "Awkward", "--quiet"))
		runTickOK(t, dir, "--pretty", "update", id, "--title", "Still awkward")
		if out := runTickOK(t, dir, "--pretty", "show", id, "--field", "title"); out != "Still awkward\n" {
			t.Errorf("show title = %q, want %q", out, "Still awkward\n")
		}
		if out := runTickOK(t, dir, "list", "--quiet"); out != id+"\n" {
			t.Errorf("list = %q, want %q", out, id+"\n")
		}
		runTickOK(t, dir, "--pretty", "stats")
		if out := runTickOK(t, dir, "--pretty", "doctor"); !strings.Contains(out, "✓ Cache: OK") {
			t.Errorf("doctor on a fresh cache = %q, want Cache OK", out)
		}

		testutil.AssertDirHolds(t, outside, "a#b?c%20d e")
		testutil.AssertDirHolds(t, dir, ".tick")
		testutil.AssertDirHolds(t, tickDir, "cache.db", "lock", "tasks.jsonl")
	})
}
