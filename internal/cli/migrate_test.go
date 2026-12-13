package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/leeovery/tick/internal/migrate"
	"github.com/leeovery/tick/internal/migrate/beads"
	"github.com/leeovery/tick/internal/task"
)

func TestNewMigrateProvider(t *testing.T) {
	t.Run("registry returns BeadsProvider for name beads", func(t *testing.T) {
		provider, err := newMigrateProvider("beads", "/tmp/claude/fake")
		if err != nil {
			t.Fatalf("newMigrateProvider(beads) returned error: %v", err)
		}
		if provider == nil {
			t.Fatal("expected non-nil provider")
		}
		if provider.Name() != "beads" {
			t.Errorf("provider.Name() = %q, want %q", provider.Name(), "beads")
		}
		if _, ok := provider.(*beads.BeadsProvider); !ok {
			t.Errorf("expected *beads.BeadsProvider, got %T", provider)
		}
	})

	t.Run("NewProvider returns UnknownProviderError for unrecognized name", func(t *testing.T) {
		_, err := newMigrateProvider("jira", "/tmp/claude/fake")
		if err == nil {
			t.Fatal("expected error for unknown provider, got nil")
		}
		var upe *migrate.UnknownProviderError
		if !errors.As(err, &upe) {
			t.Fatalf("expected *migrate.UnknownProviderError, got %T: %v", err, err)
		}
		if upe.Name != "jira" {
			t.Errorf("UnknownProviderError.Name = %q, want %q", upe.Name, "jira")
		}
		if len(upe.Available) == 0 {
			t.Fatal("UnknownProviderError.Available should not be empty")
		}
	})

	t.Run("NewProvider still returns BeadsProvider for name beads (regression)", func(t *testing.T) {
		provider, err := newMigrateProvider("beads", "/tmp/claude/fake")
		if err != nil {
			t.Fatalf("newMigrateProvider(beads) returned error: %v", err)
		}
		if provider == nil {
			t.Fatal("expected non-nil provider")
		}
		if provider.Name() != "beads" {
			t.Errorf("provider.Name() = %q, want %q", provider.Name(), "beads")
		}
	})

	t.Run("AvailableProviders returns sorted list of registered provider names", func(t *testing.T) {
		providers := availableProviders()
		if len(providers) == 0 {
			t.Fatal("availableProviders() returned empty list")
		}
		// Must contain "beads"
		found := false
		for _, p := range providers {
			if p == "beads" {
				found = true
			}
		}
		if !found {
			t.Errorf("availableProviders() = %v, want to contain %q", providers, "beads")
		}
		// Must be sorted
		for i := 1; i < len(providers); i++ {
			if providers[i] < providers[i-1] {
				t.Errorf("availableProviders() not sorted: %v", providers)
				break
			}
		}
	})
}

// runMigrate runs tick migrate with the given args and returns stdout, stderr, exit code.
func runMigrate(t *testing.T, dir string, args ...string) (string, string, int) {
	t.Helper()
	var stdoutBuf, stderrBuf bytes.Buffer
	app := &App{
		Stdout: &stdoutBuf,
		Stderr: &stderrBuf,
		Getwd:  func() (string, error) { return dir, nil },
		IsTTY:  true,
	}
	fullArgs := append([]string{"tick", "migrate"}, args...)
	code := app.Run(fullArgs)
	return stdoutBuf.String(), stderrBuf.String(), code
}

func TestMigrateCommand(t *testing.T) {
	t.Run("migrate command requires --from flag", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runMigrate(t, dir)

		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "--from") {
			t.Errorf("stderr = %q, want to contain --from", stderr)
		}
	})

	t.Run("migrate command with empty --from value returns error", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runMigrate(t, dir, "--from", "")

		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, "--from") {
			t.Errorf("stderr = %q, want to contain --from", stderr)
		}
	})

	t.Run("CLI prints Error Unknown provider followed by available providers to stderr", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		_, stderr, exitCode := runMigrate(t, dir, "--from", "xyz")

		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		wantFirst := "Error: Unknown provider \"xyz\""
		if !strings.Contains(stderr, wantFirst) {
			t.Errorf("stderr missing first line, got:\n%s", stderr)
		}
		wantHeader := "Available providers:"
		if !strings.Contains(stderr, wantHeader) {
			t.Errorf("stderr missing Available providers header, got:\n%s", stderr)
		}
		wantProvider := "  - beads"
		if !strings.Contains(stderr, wantProvider) {
			t.Errorf("stderr missing provider listing, got:\n%s", stderr)
		}
	})

	t.Run("migrate command with --from beads resolves beads provider", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		// Create .beads/issues.jsonl with valid data
		setupBeadsFixture(t, dir, `{"id":"b-001","title":"Test task","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}`)

		stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		if !strings.Contains(stdout, "Importing from beads...") {
			t.Errorf("stdout missing header, got %q", stdout)
		}
		if !strings.Contains(stdout, "Test task") {
			t.Errorf("stdout missing task title, got %q", stdout)
		}
	})

	t.Run("migrate command exits 0 when some tasks fail validation but others succeed", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		// One valid task, one with invalid status (will fail engine validation)
		content := `{"id":"b-001","title":"Good task","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}
{"id":"b-002","title":"","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}`
		setupBeadsFixture(t, dir, content)

		_, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

		if exitCode != 0 {
			t.Errorf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
	})

	t.Run("migrate output omits Failures section when all tasks succeed", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		content := `{"id":"b-001","title":"Task A","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}
{"id":"b-002","title":"Task B","status":"pending","priority":1,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}`
		setupBeadsFixture(t, dir, content)

		stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		// Should NOT contain Failures: section
		if strings.Contains(stdout, "Failures:") {
			t.Errorf("stdout should not contain Failures: section when all tasks succeed, got:\n%s", stdout)
		}
	})

	t.Run("migrate command exits 1 when provider cannot be read", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		// No .beads directory → provider.Tasks() will fail

		_, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if !strings.Contains(stderr, ".beads") {
			t.Errorf("stderr = %q, want to contain .beads error", stderr)
		}
	})

	t.Run("end-to-end: migrate --from beads reads tasks, inserts, and prints output", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		content := `{"id":"b-001","title":"Implement login flow","description":"Login desc","status":"pending","priority":2,"issue_type":"task","created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-12T14:00:00Z","closed_at":"","close_reason":"","created_by":"alice","dependencies":[]}
{"id":"b-002","title":"Fix database connection","description":"DB fix","status":"closed","priority":1,"issue_type":"epic","created_at":"2026-01-05T08:00:00Z","updated_at":"2026-01-06T12:00:00Z","closed_at":"2026-01-07T10:00:00Z","close_reason":"completed","created_by":"bob","dependencies":["b-001"]}`
		setupBeadsFixture(t, dir, content)

		stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		// Verify output format
		if !strings.Contains(stdout, "Importing from beads...") {
			t.Errorf("stdout missing header, got:\n%s", stdout)
		}
		if !strings.Contains(stdout, "Implement login flow") {
			t.Errorf("stdout missing first task, got:\n%s", stdout)
		}
		if !strings.Contains(stdout, "Fix database connection") {
			t.Errorf("stdout missing second task, got:\n%s", stdout)
		}
		if !strings.Contains(stdout, "Done: 2 imported, 0 failed") {
			t.Errorf("stdout missing summary, got:\n%s", stdout)
		}

		// Verify tasks were persisted to tick store
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("expected 2 persisted tasks, got %d", len(tasks))
		}

		// Find the task by title to verify fields
		var loginTask, dbTask task.Task
		for _, tk := range tasks {
			switch tk.Title {
			case "Implement login flow":
				loginTask = tk
			case "Fix database connection":
				dbTask = tk
			}
		}

		if loginTask.Title == "" {
			t.Fatal("login task not found in persisted tasks")
		}
		if loginTask.Status != task.StatusOpen {
			t.Errorf("login task status = %q, want %q", loginTask.Status, task.StatusOpen)
		}
		if loginTask.Priority != 2 {
			t.Errorf("login task priority = %d, want 2", loginTask.Priority)
		}
		if loginTask.Description != "Login desc" {
			t.Errorf("login task description = %q, want %q", loginTask.Description, "Login desc")
		}

		if dbTask.Title == "" {
			t.Fatal("db task not found in persisted tasks")
		}
		if dbTask.Status != task.StatusDone {
			t.Errorf("db task status = %q, want %q", dbTask.Status, task.StatusDone)
		}
		if dbTask.Priority != 1 {
			t.Errorf("db task priority = %d, want 1", dbTask.Priority)
		}
		if dbTask.Closed == nil {
			t.Error("db task should have closed timestamp")
		}
	})

	t.Run("migrate command prints header and summary for zero tasks", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		// Empty issues.jsonl
		setupBeadsFixture(t, dir, "")

		stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

		if exitCode != 0 {
			t.Errorf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		if !strings.Contains(stdout, "Importing from beads...") {
			t.Errorf("stdout missing header, got:\n%s", stdout)
		}
		if !strings.Contains(stdout, "Done: 0 imported, 0 failed") {
			t.Errorf("stdout missing summary, got:\n%s", stdout)
		}
	})

	t.Run("migrate command exits 1 when tick not initialized", func(t *testing.T) {
		// Directory without .tick/
		dir := t.TempDir()
		setupBeadsFixture(t, dir, `{"id":"b-001","title":"Test","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}`)

		_, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

		if exitCode != 1 {
			t.Errorf("exit code = %d, want 1", exitCode)
		}
		if stderr == "" {
			t.Error("expected error message on stderr")
		}
	})

	t.Run("migrate shows failures for invalid entries from beads provider", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		content := `{"id":"b-001","title":"Good task","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}
{"id":"b-002","title":"","status":"pending","priority":0}
not valid json at all
{"id":"b-003","title":"Bad priority task","status":"pending","priority":99}`
		setupBeadsFixture(t, dir, content)

		stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		// Should show 1 imported, 3 failed
		if !strings.Contains(stdout, "Done: 1 imported, 3 failed") {
			t.Errorf("expected 1 imported, 3 failed in summary, got:\n%s", stdout)
		}
		// Should contain Failures: section
		if !strings.Contains(stdout, "Failures:") {
			t.Errorf("expected Failures: section in output, got:\n%s", stdout)
		}
		// Should contain title validation error for empty title
		if !strings.Contains(stdout, "title is required") {
			t.Errorf("expected title validation error in output, got:\n%s", stdout)
		}
		// Should contain priority validation error
		if !strings.Contains(stdout, "priority must be") {
			t.Errorf("expected priority validation error in output, got:\n%s", stdout)
		}
		// Should contain the malformed entry sentinel
		if !strings.Contains(stdout, "(malformed entry)") {
			t.Errorf("expected (malformed entry) in output, got:\n%s", stdout)
		}
	})
}

func TestMigrateFromFlagSyntax(t *testing.T) {
	t.Run("it accepts --from value (space-separated) on migrate", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		setupBeadsFixture(t, dir, `{"id":"b-001","title":"Test task","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}`)

		_, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
	})

	t.Run("it accepts --from=value (equals-sign) on migrate", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		setupBeadsFixture(t, dir, `{"id":"b-001","title":"Test task","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}`)

		_, stderr, exitCode := runMigrate(t, dir, "--from=beads")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("expected 1 imported task, got %d", len(tasks))
		}
		if tasks[0].Title != "Test task" {
			t.Errorf("title = %q, want %q", tasks[0].Title, "Test task")
		}
	})
}

func TestMigrateDryRun(t *testing.T) {
	t.Run("--dry-run flag defaults to false", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		setupBeadsFixture(t, dir, `{"id":"b-001","title":"Persisted task","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}`)

		stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		// Without --dry-run, header should NOT contain [dry-run]
		if strings.Contains(stdout, "[dry-run]") {
			t.Errorf("stdout should not contain [dry-run] by default, got:\n%s", stdout)
		}
		// Tasks should be persisted
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("expected 1 persisted task, got %d", len(tasks))
		}
	})

	t.Run("non-dry-run execution still uses StoreTaskCreator", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		setupBeadsFixture(t, dir, `{"id":"b-001","title":"Stored task","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}`)

		_, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("expected 1 persisted task, got %d", len(tasks))
		}
		if tasks[0].Title != "Stored task" {
			t.Errorf("task title = %q, want %q", tasks[0].Title, "Stored task")
		}
	})

	t.Run("dry-run with zero tasks prints header with [dry-run] and summary with zero counts", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		setupBeadsFixture(t, dir, "")

		stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads", "--dry-run")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		if !strings.Contains(stdout, "Importing from beads... [dry-run]") {
			t.Errorf("stdout missing dry-run header, got:\n%s", stdout)
		}
		if !strings.Contains(stdout, "Done: 0 imported, 0 failed") {
			t.Errorf("stdout missing zero-count summary, got:\n%s", stdout)
		}
	})

	t.Run("dry-run with multiple tasks shows all as successful", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		content := `{"id":"b-001","title":"Task Alpha","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}
{"id":"b-002","title":"Task Beta","status":"pending","priority":1,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}
{"id":"b-003","title":"Task Gamma","status":"closed","priority":3,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z","closed_at":"2026-01-11T10:00:00Z","close_reason":"completed"}`
		setupBeadsFixture(t, dir, content)

		stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads", "--dry-run")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		if !strings.Contains(stdout, "Importing from beads... [dry-run]") {
			t.Errorf("stdout missing dry-run header, got:\n%s", stdout)
		}
		if !strings.Contains(stdout, "\u2713 Task: Task Alpha") {
			t.Errorf("stdout missing Task Alpha checkmark, got:\n%s", stdout)
		}
		if !strings.Contains(stdout, "\u2713 Task: Task Beta") {
			t.Errorf("stdout missing Task Beta checkmark, got:\n%s", stdout)
		}
		if !strings.Contains(stdout, "\u2713 Task: Task Gamma") {
			t.Errorf("stdout missing Task Gamma checkmark, got:\n%s", stdout)
		}
		if !strings.Contains(stdout, "Done: 3 imported, 0 failed") {
			t.Errorf("stdout missing summary, got:\n%s", stdout)
		}

		// Verify NO tasks were persisted
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("expected 0 persisted tasks in dry-run, got %d", len(tasks))
		}
	})

	t.Run("dry-run summary shows correct imported count matching number of valid tasks", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		content := `{"id":"b-001","title":"Valid task A","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}
{"id":"b-002","title":"Valid task B","status":"pending","priority":1,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}
{"id":"b-003","title":"Valid task C","status":"closed","priority":3,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z","closed_at":"2026-01-11T10:00:00Z"}`
		setupBeadsFixture(t, dir, content)

		stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads", "--dry-run")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		if !strings.Contains(stdout, "Done: 3 imported, 0 failed") {
			t.Errorf("expected 3 imported, 0 failed in dry-run summary, got:\n%s", stdout)
		}
	})
}

func TestMigratePendingOnly(t *testing.T) {
	t.Run("--pending-only flag defaults to false", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		// Include a closed task (beads "closed" maps to tick "done")
		content := `{"id":"b-001","title":"Open task","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}
{"id":"b-002","title":"Done task","status":"closed","priority":1,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z","closed_at":"2026-01-11T10:00:00Z","close_reason":"completed"}`
		setupBeadsFixture(t, dir, content)

		stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		// Without --pending-only, both tasks should be imported
		if !strings.Contains(stdout, "Done: 2 imported, 0 failed") {
			t.Errorf("expected 2 imported without --pending-only, got:\n%s", stdout)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("expected 2 persisted tasks, got %d", len(tasks))
		}
	})

	t.Run("--pending-only flag is accepted by the migrate command", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		content := `{"id":"b-001","title":"Open task","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}
{"id":"b-002","title":"Done task","status":"closed","priority":1,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z","closed_at":"2026-01-11T10:00:00Z","close_reason":"completed"}`
		setupBeadsFixture(t, dir, content)

		stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads", "--pending-only")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		// Only the open task should be imported (done task filtered out)
		if !strings.Contains(stdout, "Done: 1 imported, 0 failed") {
			t.Errorf("expected 1 imported with --pending-only, got:\n%s", stdout)
		}
		if !strings.Contains(stdout, "Open task") {
			t.Errorf("expected Open task in output, got:\n%s", stdout)
		}
	})

	t.Run("--pending-only combined with --dry-run filters then previews without writing", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		content := `{"id":"b-001","title":"Active task","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}
{"id":"b-002","title":"Closed task","status":"closed","priority":1,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z","closed_at":"2026-01-11T10:00:00Z","close_reason":"completed"}
{"id":"b-003","title":"WIP task","status":"in_progress","priority":3,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}`
		setupBeadsFixture(t, dir, content)

		stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads", "--pending-only", "--dry-run")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		// Should show dry-run header
		if !strings.Contains(stdout, "[dry-run]") {
			t.Errorf("expected [dry-run] in output, got:\n%s", stdout)
		}
		// Should only show 2 tasks (pending ones), not the closed one
		if !strings.Contains(stdout, "Done: 2 imported, 0 failed") {
			t.Errorf("expected 2 imported with --pending-only --dry-run, got:\n%s", stdout)
		}
		if !strings.Contains(stdout, "Active task") {
			t.Errorf("expected Active task in output, got:\n%s", stdout)
		}
		if !strings.Contains(stdout, "WIP task") {
			t.Errorf("expected WIP task in output, got:\n%s", stdout)
		}
		// Verify NO tasks persisted (dry-run)
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 0 {
			t.Errorf("expected 0 persisted tasks in dry-run, got %d", len(tasks))
		}
	})
}

// stubProvider is a test Provider that returns preconfigured tasks.
type stubProvider struct {
	name  string
	tasks []migrate.MigratedTask
	err   error
}

func (s *stubProvider) Name() string                           { return s.name }
func (s *stubProvider) Tasks() ([]migrate.MigratedTask, error) { return s.tasks, s.err }

func TestRunMigrateFailureDetail(t *testing.T) {
	t.Run("output includes Failures detail section when tasks fail validation", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		provider := &stubProvider{
			name: "test",
			tasks: []migrate.MigratedTask{
				{Title: "Good task", Status: task.StatusOpen},
				{Title: "", Status: task.StatusOpen},                                // empty title — will fail validation
				{Title: "Bad priority", Status: task.StatusOpen, Priority: new(99)}, // invalid priority
			},
		}

		var buf bytes.Buffer
		err := RunMigrate(dir, provider, true, false, &buf, nil)

		if err != nil {
			t.Fatalf("RunMigrate returned error: %v", err)
		}

		stdout := buf.String()

		// Should contain cross-mark lines for failed tasks
		if !strings.Contains(stdout, "\u2717") {
			t.Errorf("stdout missing cross-mark for failed task, got:\n%s", stdout)
		}
		// Should contain Failures: detail section
		if !strings.Contains(stdout, "Failures:\n") {
			t.Errorf("stdout missing Failures: detail section, got:\n%s", stdout)
		}
		// Should contain per-task error messages in the failures section
		if !strings.Contains(stdout, "title is required") {
			t.Errorf("stdout missing title validation error in failures section, got:\n%s", stdout)
		}
		if !strings.Contains(stdout, "priority must be") {
			t.Errorf("stdout missing priority validation error in failures section, got:\n%s", stdout)
		}
		// Should show correct summary counts
		if !strings.Contains(stdout, "Done: 1 imported, 2 failed") {
			t.Errorf("stdout missing correct summary, got:\n%s", stdout)
		}
	})

	t.Run("output omits Failures section when all tasks succeed", func(t *testing.T) {
		dir, _ := setupTickProject(t)
		provider := &stubProvider{
			name: "test",
			tasks: []migrate.MigratedTask{
				{Title: "Task A", Status: task.StatusOpen},
				{Title: "Task B", Status: task.StatusOpen},
			},
		}

		var buf bytes.Buffer
		err := RunMigrate(dir, provider, true, false, &buf, nil)

		if err != nil {
			t.Fatalf("RunMigrate returned error: %v", err)
		}

		stdout := buf.String()

		// Should NOT contain Failures: section
		if strings.Contains(stdout, "Failures:") {
			t.Errorf("stdout should not contain Failures: section when all tasks succeed, got:\n%s", stdout)
		}
		// Should show correct summary
		if !strings.Contains(stdout, "Done: 2 imported, 0 failed") {
			t.Errorf("stdout missing correct summary, got:\n%s", stdout)
		}
	})
}

// setupBeadsFixture creates a .beads/issues.jsonl file in the given directory.
func setupBeadsFixture(t *testing.T, dir string, content string) {
	t.Helper()
	beadsDir := filepath.Join(dir, ".beads")
	if err := os.MkdirAll(beadsDir, 0o755); err != nil {
		t.Fatalf("failed to create .beads dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(beadsDir, "issues.jsonl"), []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write issues.jsonl: %v", err)
	}
}

// readJSONLLine returns the raw tasks.jsonl line containing the given task ID.
func readJSONLLine(t *testing.T, tickDir, id string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(tickDir, "tasks.jsonl"))
	if err != nil {
		t.Fatalf("failed to read tasks.jsonl: %v", err)
	}
	for line := range strings.SplitSeq(strings.TrimRight(string(data), "\n"), "\n") {
		if strings.Contains(line, id) {
			return line
		}
	}
	t.Fatalf("no tasks.jsonl line for %s in:\n%s", id, data)
	return ""
}

func decodeJSONLRecord(t *testing.T, line string) map[string]any {
	t.Helper()
	var record map[string]any
	if err := json.Unmarshal([]byte(line), &record); err != nil {
		t.Fatalf("failed to decode tasks.jsonl line %q: %v", line, err)
	}
	return record
}

func TestMigrateFreeTextNormalization(t *testing.T) {
	t.Run("it stores the trimmed values end to end", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		setupBeadsFixture(t, dir, `{"id":"b-001","title":"  Fix parser  ","description":"\nFirst line\n\n    indented line  \n","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}`)

		_, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 1 {
			t.Fatalf("expected 1 persisted task, got %d", len(tasks))
		}
		if tasks[0].Title != "Fix parser" {
			t.Errorf("persisted Title = %q, want %q", tasks[0].Title, "Fix parser")
		}
		wantDesc := "First line\n\n    indented line"
		if tasks[0].Description != wantDesc {
			t.Errorf("persisted Description = %q, want %q", tasks[0].Description, wantDesc)
		}
	})

	t.Run("it leaves values already in storage untouched apart from a gained sequence", func(t *testing.T) {
		now := time.Now().UTC().Truncate(time.Second)
		seeded := task.Task{
			ID:          "tick-aaa111",
			Title:       "  Seeded task  ",
			Status:      task.StatusOpen,
			Priority:    2,
			Description: "\n  seeded description  \n",
			Created:     now,
			Updated:     now,
		}
		dir, tickDir := setupTickProjectWithTasks(t, []task.Task{seeded})
		setupBeadsFixture(t, dir, `{"id":"b-001","title":"Imported","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}`)

		before := readJSONLLine(t, tickDir, seeded.ID)

		_, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		beforeRecord := decodeJSONLRecord(t, before)
		afterRecord := decodeJSONLRecord(t, readJSONLLine(t, tickDir, seeded.ID))
		if _, ok := beforeRecord["seq"]; ok {
			t.Fatalf("seeded record already carries seq: %v", beforeRecord)
		}
		if afterRecord["seq"] != float64(1) {
			t.Errorf("seeded record seq = %v, want 1", afterRecord["seq"])
		}
		delete(afterRecord, "seq")
		if !reflect.DeepEqual(afterRecord, beforeRecord) {
			t.Errorf("seeded record changed:\n before = %v\n  after = %v", beforeRecord, afterRecord)
		}
	})

	t.Run("it emits stored bytes unmodified from show", func(t *testing.T) {
		now := time.Now().UTC().Truncate(time.Second)
		seeded := task.Task{
			ID:          "tick-aaa111",
			Title:       "Seeded task",
			Status:      task.StatusOpen,
			Priority:    2,
			Description: "\n  seeded description  \n",
			Created:     now,
			Updated:     now,
		}
		dir, _ := setupTickProjectWithTasks(t, []task.Task{seeded})
		setupBeadsFixture(t, dir, `{"id":"b-001","title":"Imported","status":"pending","priority":2,"created_at":"2026-01-10T09:00:00Z","updated_at":"2026-01-10T09:00:00Z"}`)

		if _, stderr, exitCode := runMigrate(t, dir, "--from", "beads"); exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		stdout, stderr, exitCode := runShow(t, dir, seeded.ID, "--field", "description")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		if stdout != seeded.Description+"\n" {
			t.Errorf("show --field description = %q, want %q", stdout, seeded.Description+"\n")
		}
	})
}

func TestMigrateBeadsLongIssueLine(t *testing.T) {
	t.Run("it imports every issue when one issue line passes the old ceiling", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		long, err := json.Marshal(map[string]any{
			"id":          "b-002",
			"title":       "Long issue",
			"description": escapeInflated(12000),
			"status":      "pending",
		})
		if err != nil {
			t.Fatalf("marshal long issue: %v", err)
		}
		if len(long) < oldLineCeiling {
			t.Fatalf("long issue line is %d bytes, want at least %d", len(long), oldLineCeiling)
		}
		setupBeadsFixture(t, dir, `{"id":"b-001","title":"Before","status":"pending"}`+"\n"+
			string(long)+"\n"+
			`{"id":"b-003","title":"After","status":"closed"}`+"\n")

		stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		if !strings.Contains(stdout, "Done: 3 imported, 0 failed") {
			t.Errorf("stdout missing summary, got:\n%s", stdout)
		}
		byTitle := map[string]task.Task{}
		for _, tk := range readPersistedTasks(t, tickDir) {
			byTitle[tk.Title] = tk
		}
		if len(byTitle) != 3 {
			t.Fatalf("persisted titles = %v, want Before, Long issue, After", byTitle)
		}
		longTask, ok := byTitle["Long issue"]
		if !ok {
			t.Fatalf("long issue not persisted; got %v", byTitle)
		}
		if longTask.Description != escapeInflated(12000) {
			t.Errorf("long issue description is %d bytes, want the 12000-character source text", len(longTask.Description))
		}
		for _, title := range []string{"Before", "After"} {
			if _, ok := byTitle[title]; !ok {
				t.Errorf("issue %q not persisted", title)
			}
		}
		assertListedIDs(t, dir, byTitle["Before"].ID, longTask.ID, byTitle["After"].ID)
	})
}

func TestMigrateDescriptionCap(t *testing.T) {
	beadsIssue := func(t *testing.T, id, title, description string) string {
		t.Helper()
		line, err := json.Marshal(map[string]any{
			"id":          id,
			"title":       title,
			"description": description,
			"status":      "pending",
		})
		if err != nil {
			t.Fatalf("marshal issue %s: %v", id, err)
		}
		return string(line)
	}
	const refusal = "description is 50001 characters, over the 50000-character limit; nothing was saved"
	assertSkipped := func(t *testing.T, stdout, title string) {
		t.Helper()
		if !strings.Contains(stdout, "\u2717 Task: "+title+" (skipped: "+refusal+")") {
			t.Errorf("stdout missing skip line for %q with the cap reason, got:\n%s", title, stdout)
		}
		if !strings.Contains(stdout, "\nFailures:\n- Task "+strconv.Quote(title)+": "+refusal+"\n") {
			t.Errorf("stdout missing Failures entry for %q with the cap reason, got:\n%s", title, stdout)
		}
		if !strings.Contains(stdout, "Done: 2 imported, 1 failed") {
			t.Errorf("stdout missing summary, got:\n%s", stdout)
		}
	}
	source := func(t *testing.T, pad string) string {
		t.Helper()
		return beadsIssue(t, "b-001", "At cap", pad+strings.Repeat("a", 50000)+pad) + "\n" +
			beadsIssue(t, "b-002", "Over cap", pad+strings.Repeat("b", 50001)+pad) + "\n" +
			beadsIssue(t, "b-003", "Ordinary", "short") + "\n"
	}

	for _, tc := range []struct {
		name string
		pad  string
	}{
		{name: "it imports the at-cap issue in full and skips the over-cap issue", pad: ""},
		{name: "it trims surrounding whitespace before counting", pad: " \t\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, tickDir := setupTickProject(t)
			setupBeadsFixture(t, dir, source(t, tc.pad))

			stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

			if exitCode != 0 {
				t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
			}
			assertSkipped(t, stdout, "Over cap")
			tasks := readPersistedTasks(t, tickDir)
			if len(tasks) != 2 {
				t.Fatalf("expected 2 persisted tasks, got %d", len(tasks))
			}
			if tasks[0].Title != "At cap" || tasks[1].Title != "Ordinary" {
				t.Errorf("persisted titles = %q, %q; want At cap, Ordinary", tasks[0].Title, tasks[1].Title)
			}
			if tasks[0].Description != strings.Repeat("a", 50000) {
				t.Errorf("at-cap description is %d characters, want the full 50000", len([]rune(tasks[0].Description)))
			}
			for _, tk := range tasks {
				if strings.Contains(tk.Description, "b") {
					t.Errorf("task %q carries text from the over-cap issue", tk.Title)
				}
			}
		})
	}

	t.Run("it reports the same skip under --dry-run and writes nothing", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		setupBeadsFixture(t, dir, source(t, ""))
		jsonlPath := filepath.Join(tickDir, "tasks.jsonl")
		before := readFileBytes(t, jsonlPath)

		stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads", "--dry-run")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		assertSkipped(t, stdout, "Over cap")
		if !bytes.Equal(readFileBytes(t, jsonlPath), before) {
			t.Error("tasks.jsonl changed during a dry run")
		}
	})
}

func TestMigrateTitleRules(t *testing.T) {
	beadsIssue := func(t *testing.T, id, title string) string {
		t.Helper()
		line, err := json.Marshal(map[string]any{"id": id, "title": title, "status": "pending"})
		if err != nil {
			t.Fatalf("marshal issue %s: %v", id, err)
		}
		return string(line)
	}
	longTitle := strings.Repeat("x", 501)
	twoLineTitle := "First line\nSecond line"
	atCapTitle := strings.Repeat("a", 500)
	const (
		longReason      = "title exceeds maximum length of 500 characters"
		multiLineReason = "title must be a single line (no newlines)"
	)
	source := beadsIssue(t, "b-001", longTitle) + "\n" +
		beadsIssue(t, "b-002", twoLineTitle) + "\n" +
		beadsIssue(t, "b-003", atCapTitle) + "\n" +
		beadsIssue(t, "b-004", "Ordinary") + "\n"

	assertSkips := func(t *testing.T, stdout string) {
		t.Helper()
		for _, skip := range []struct{ title, reason string }{
			{longTitle, longReason},
			{twoLineTitle, multiLineReason},
		} {
			if !strings.Contains(stdout, "✗ Task: "+skip.title+" (skipped: "+skip.reason+")") {
				t.Errorf("stdout missing skip line for %q with reason %q, got:\n%s", skip.title, skip.reason, stdout)
			}
			if !strings.Contains(stdout, "\n- Task "+strconv.Quote(skip.title)+": "+skip.reason+"\n") {
				t.Errorf("stdout missing Failures entry for %q with reason %q, got:\n%s", skip.title, skip.reason, stdout)
			}
		}
		if !strings.Contains(stdout, "Done: 2 imported, 2 failed") {
			t.Errorf("stdout missing summary, got:\n%s", stdout)
		}
	}

	t.Run("it skips the over-long and multi-line titles and imports the rest", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		setupBeadsFixture(t, dir, source)

		stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		assertSkips(t, stdout)
		tasks := readPersistedTasks(t, tickDir)
		if len(tasks) != 2 {
			t.Fatalf("expected 2 persisted tasks, got %d", len(tasks))
		}
		if tasks[0].Title != atCapTitle || tasks[1].Title != "Ordinary" {
			t.Errorf("persisted titles = %q, %q; want the 500-character title, Ordinary", tasks[0].Title, tasks[1].Title)
		}
	})

	t.Run("it reports the same skips under --dry-run and writes nothing", func(t *testing.T) {
		dir, tickDir := setupTickProject(t)
		setupBeadsFixture(t, dir, source)
		jsonlPath := filepath.Join(tickDir, "tasks.jsonl")
		before := readFileBytes(t, jsonlPath)

		stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads", "--dry-run")

		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		assertSkips(t, stdout)
		if !bytes.Equal(readFileBytes(t, jsonlPath), before) {
			t.Error("tasks.jsonl changed during a dry run")
		}
	})

	for _, tc := range []struct {
		name  string
		title string
		want  string
	}{
		{name: "it imports a title of exactly 500 multibyte characters", title: strings.Repeat("é", 500), want: strings.Repeat("é", 500)},
		{name: "it imports a title with line breaks only at its edges, trimmed", title: "Ship it\n", want: "Ship it"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, tickDir := setupTickProject(t)
			setupBeadsFixture(t, dir, beadsIssue(t, "b-001", tc.title)+"\n")

			stdout, stderr, exitCode := runMigrate(t, dir, "--from", "beads")

			if exitCode != 0 {
				t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
			}
			if !strings.Contains(stdout, "Done: 1 imported, 0 failed") {
				t.Errorf("stdout missing summary, got:\n%s", stdout)
			}
			tasks := readPersistedTasks(t, tickDir)
			if len(tasks) != 1 {
				t.Fatalf("expected 1 persisted task, got %d", len(tasks))
			}
			if tasks[0].Title != tc.want {
				t.Errorf("persisted title = %q, want %q", tasks[0].Title, tc.want)
			}
		})
	}
}
