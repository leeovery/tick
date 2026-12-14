package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// repeatingContent is a three-task store whose third task repeats a value in
// each of its tags, refs and blocked_by lists.
func repeatingContent() string {
	repeating := strings.Replace(plainTaskLine("tick-ccc333"), `"priority":2`,
		`"priority":2,"tags":["x","y","x"],"refs":["gh-1","gh-1"],"blocked_by":["tick-aaa111","tick-aaa111"]`, 1)
	return twoTaskContent() + repeating + "\n"
}

// storedLists decodes the tags, refs and blocked_by tasks.jsonl holds for id.
func storedLists(t *testing.T, dir, id string) (tags, refs, blockedBy []string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".tick", "tasks.jsonl"))
	if err != nil {
		t.Fatalf("read tasks.jsonl: %v", err)
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		var record struct {
			ID        string   `json:"id"`
			Tags      []string `json:"tags"`
			Refs      []string `json:"refs"`
			BlockedBy []string `json:"blocked_by"`
		}
		if line == "" {
			continue
		}
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("decode tasks.jsonl line %q: %v", line, err)
		}
		if record.ID == id {
			return record.Tags, record.Refs, record.BlockedBy
		}
	}
	t.Fatalf("tasks.jsonl holds no record for %s", id)
	return nil, nil, nil
}

func TestRepeatedListValues(t *testing.T) {
	t.Run("it opens a store whose task repeats a value in its tags, refs and blocked_by", func(t *testing.T) {
		dir := setupVerbatimProject(t, repeatingContent())

		assertListedIDs(t, dir, "tick-aaa111", "tick-bbb222", "tick-ccc333")
		if stdout, stderr, code := runTick(t, dir, "--pretty", "show", "tick-ccc333"); code != 0 {
			t.Fatalf("show exit code = %d; stdout = %q, stderr = %q", code, stdout, stderr)
		}
	})

	t.Run("it saves the line without the repeats on the next write", func(t *testing.T) {
		dir := setupVerbatimProject(t, repeatingContent())

		if stdout, stderr, code := runTick(t, dir, "--pretty", "create", "D"); code != 0 {
			t.Fatalf("create exit code = %d; stdout = %q, stderr = %q", code, stdout, stderr)
		}

		tags, refs, blockedBy := storedLists(t, dir, "tick-ccc333")
		if want := []string{"x", "y"}; !slices.Equal(tags, want) {
			t.Errorf("stored tags = %v, want %v", tags, want)
		}
		if want := []string{"gh-1"}; !slices.Equal(refs, want) {
			t.Errorf("stored refs = %v, want %v", refs, want)
		}
		if want := []string{"tick-aaa111"}; !slices.Equal(blockedBy, want) {
			t.Errorf("stored blocked_by = %v, want %v", blockedBy, want)
		}
	})

	t.Run("it has doctor warn of each repeat and exit 0", func(t *testing.T) {
		dir := setupListedProject(t, repeatingContent())

		stdout, _, code := runTick(t, dir, "doctor")

		if code != 0 {
			t.Fatalf("doctor exit code = %d, want 0; stdout = %q", code, stdout)
		}
		const suggestion = "  → Tick reads the first and drops the repeat; the next command that writes removes it from tasks.jsonl\n"
		want := `✗ Repeated list values: tick-ccc333 (line 3) repeats "x" in tags` + "\n" + suggestion +
			`✗ Repeated list values: tick-ccc333 (line 3) repeats "gh-1" in refs` + "\n" + suggestion +
			`✗ Repeated list values: tick-ccc333 (line 3) repeats "tick-aaa111" in blocked_by` + "\n" + suggestion
		if !strings.Contains(stdout, want) {
			t.Errorf("doctor stdout = %q, want it to contain %q", stdout, want)
		}
		if !strings.Contains(stdout, "✓ JSONL syntax: OK\n") || !strings.Contains(stdout, "✓ Cache: OK\n") {
			t.Errorf("doctor stdout = %q, want passing JSONL syntax and Cache checks", stdout)
		}
	})

	t.Run("it has doctor pass the check once a write has saved the line clean", func(t *testing.T) {
		dir := setupListedProject(t, repeatingContent())
		if _, stderr, code := runTick(t, dir, "create", "D"); code != 0 {
			t.Fatalf("create exit code = %d; stderr = %q", code, stderr)
		}

		stdout, _, code := runTick(t, dir, "doctor")

		if code != 0 {
			t.Fatalf("doctor exit code = %d, want 0; stdout = %q", code, stdout)
		}
		if !strings.Contains(stdout, "✓ Repeated list values: OK\n") {
			t.Errorf("doctor stdout = %q, want a passing repeated list values check", stdout)
		}
	})
}
