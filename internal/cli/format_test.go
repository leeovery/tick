package cli

import (
	"os"
	"reflect"
	"testing"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

func TestFormatEnum(t *testing.T) {
	t.Run("it defines three distinct format constants", func(t *testing.T) {
		formats := []Format{FormatToon, FormatPretty, FormatJSON}
		seen := make(map[Format]bool)
		for _, f := range formats {
			if seen[f] {
				t.Errorf("duplicate format constant value: %d (%v)", int(f), f)
			}
			seen[f] = true
		}
		if len(seen) != 3 {
			t.Errorf("expected 3 distinct format constants, got %d", len(seen))
		}
	})

	t.Run("it names each format as its flag does", func(t *testing.T) {
		tests := []struct {
			format Format
			want   string
		}{
			{FormatToon, "toon"},
			{FormatPretty, "pretty"},
			{FormatJSON, "json"},
			{Format(7), "Format(7)"},
		}
		for _, tt := range tests {
			if got := tt.format.String(); got != tt.want {
				t.Errorf("Format(%d).String() = %q, want %q", int(tt.format), got, tt.want)
			}
		}
	})
}

func TestNewFormatter(t *testing.T) {
	tests := []struct {
		format Format
		want   Formatter
	}{
		{FormatToon, &ToonFormatter{}},
		{FormatPretty, &PrettyFormatter{}},
		{FormatJSON, &JSONFormatter{}},
		{Format(7), &ToonFormatter{}},
	}
	for _, tt := range tests {
		t.Run(tt.format.String(), func(t *testing.T) {
			if got := NewFormatter(tt.format); reflect.TypeOf(got) != reflect.TypeOf(tt.want) {
				t.Errorf("NewFormatter(%v) = %T, want %T", tt.format, got, tt.want)
			}
		})
	}
}

func TestDetectTTY(t *testing.T) {
	t.Run("it detects non-TTY for a pipe", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("failed to create pipe: %v", err)
		}
		defer func() { _ = r.Close() }()
		defer func() { _ = w.Close() }()

		if DetectTTY(w) {
			t.Error("pipe should not be detected as TTY")
		}
	})

	t.Run("it defaults to non-TTY on stat failure", func(t *testing.T) {
		// Create a pipe, close it, then call DetectTTY on the closed file.
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("failed to create pipe: %v", err)
		}
		if err := r.Close(); err != nil {
			t.Fatalf("r.Close: %v", err)
		}
		if err := w.Close(); err != nil {
			t.Fatalf("w.Close: %v", err)
		}

		// Stat on a closed file should fail; DetectTTY should return false (non-TTY).
		if DetectTTY(w) {
			t.Error("closed file should default to non-TTY")
		}
	})
}

func TestResolveFormat(t *testing.T) {
	t.Run("it takes the auto format when no flag names one", func(t *testing.T) {
		for _, auto := range []Format{FormatToon, FormatPretty, FormatJSON} {
			format, err := ResolveFormat(globalFlags{}, auto)
			if err != nil {
				t.Fatalf("ResolveFormat(no flags, %v): unexpected error: %v", auto, err)
			}
			if format != auto {
				t.Errorf("ResolveFormat(no flags, %v) = %v, want %v", auto, format, auto)
			}
		}
	})

	t.Run("it returns correct format for each flag override", func(t *testing.T) {
		tests := []struct {
			name   string
			flags  globalFlags
			auto   Format
			expect Format
		}{
			{"--toon overrides pretty", globalFlags{toon: true}, FormatPretty, FormatToon},
			{"--toon with toon", globalFlags{toon: true}, FormatToon, FormatToon},
			{"--pretty overrides toon", globalFlags{pretty: true}, FormatToon, FormatPretty},
			{"--pretty with pretty", globalFlags{pretty: true}, FormatPretty, FormatPretty},
			{"--json overrides pretty", globalFlags{json: true}, FormatPretty, FormatJSON},
			{"--json overrides toon", globalFlags{json: true}, FormatToon, FormatJSON},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				format, err := ResolveFormat(tt.flags, tt.auto)
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if format != tt.expect {
					t.Errorf("format = %v, want %v", format, tt.expect)
				}
			})
		}
	})

	t.Run("it errors when multiple format flags set", func(t *testing.T) {
		tests := []struct {
			name  string
			flags globalFlags
		}{
			{"--toon and --pretty", globalFlags{toon: true, pretty: true}},
			{"--toon and --json", globalFlags{toon: true, json: true}},
			{"--pretty and --json", globalFlags{pretty: true, json: true}},
			{"all three flags", globalFlags{toon: true, pretty: true, json: true}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, err := ResolveFormat(tt.flags, FormatToon)
				if err == nil {
					t.Fatal("expected error when multiple format flags set, got nil")
				}
				expected := "only one format flag (--toon, --pretty, --json) may be specified"
				if err.Error() != expected {
					t.Errorf("error = %q, want %q", err.Error(), expected)
				}
			})
		}
	})
}

func TestFormatConfig(t *testing.T) {
	t.Run("it propagates quiet and verbose in FormatConfig", func(t *testing.T) {
		cfg := FormatConfig{
			Format:  FormatPretty,
			Quiet:   true,
			Verbose: true,
		}
		if cfg.Format != FormatPretty {
			t.Errorf("Format = %v, want %v", cfg.Format, FormatPretty)
		}
		if !cfg.Quiet {
			t.Error("Quiet should be true")
		}
		if !cfg.Verbose {
			t.Error("Verbose should be true")
		}
	})

	t.Run("it defaults quiet and verbose to false", func(t *testing.T) {
		cfg := FormatConfig{Format: FormatToon}
		if cfg.Quiet {
			t.Error("Quiet should default to false")
		}
		if cfg.Verbose {
			t.Error("Verbose should default to false")
		}
	})
}

func TestNewFormatConfig(t *testing.T) {
	t.Run("it builds FormatConfig from flags and the auto format", func(t *testing.T) {
		flags := globalFlags{quiet: true, verbose: true}
		cfg, err := NewFormatConfig(flags, FormatPretty)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.Format != FormatPretty {
			t.Errorf("Format = %v, want %v", cfg.Format, FormatPretty)
		}
		if !cfg.Quiet {
			t.Error("Quiet should be true")
		}
		if !cfg.Verbose {
			t.Error("Verbose should be true")
		}
	})

	t.Run("it returns error from conflicting flags", func(t *testing.T) {
		flags := globalFlags{toon: true, json: true}
		_, err := NewFormatConfig(flags, FormatPretty)
		if err == nil {
			t.Fatal("expected error for conflicting flags, got nil")
		}
	})
}

func TestTaskDetailStruct(t *testing.T) {
	t.Run("it holds task with related context for show output", func(t *testing.T) {
		detail := TaskDetail{
			Detail: task.Detail{
				Task:        task.Task{ID: "tick-abc123", Title: "Test task"},
				Blockers:    []task.Summary{{ID: "tick-111111", Title: "blocker", Status: "open"}},
				Children:    []task.Summary{{ID: "tick-222222", Title: "subtask", Status: "done"}},
				ParentTitle: "parent",
			},
		}
		if detail.Task.ID != "tick-abc123" {
			t.Errorf("Task.ID = %q, want %q", detail.Task.ID, "tick-abc123")
		}
		if len(detail.Blockers) != 1 {
			t.Errorf("Blockers length = %d, want 1", len(detail.Blockers))
		}
		if detail.Blockers[0].ID != "tick-111111" {
			t.Errorf("Blockers[0].ID = %q, want %q", detail.Blockers[0].ID, "tick-111111")
		}
		if len(detail.Children) != 1 {
			t.Errorf("Children length = %d, want 1", len(detail.Children))
		}
		if detail.Children[0].ID != "tick-222222" {
			t.Errorf("Children[0].ID = %q, want %q", detail.Children[0].ID, "tick-222222")
		}
		if detail.ParentTitle != "parent" {
			t.Errorf("ParentTitle = %q, want %q", detail.ParentTitle, "parent")
		}
	})

	t.Run("it works with empty related slices", func(t *testing.T) {
		detail := TaskDetail{
			Detail: task.Detail{
				Task: task.Task{ID: "tick-abc123"},
			},
		}
		if len(detail.Blockers) != 0 {
			t.Errorf("Blockers should be empty, got %d", len(detail.Blockers))
		}
		if len(detail.Children) != 0 {
			t.Errorf("Children should be empty, got %d", len(detail.Children))
		}
		if detail.ParentTitle != "" {
			t.Errorf("ParentTitle should be empty, got %q", detail.ParentTitle)
		}
	})
}

func TestStatsStruct(t *testing.T) {
	t.Run("it holds all stat fields with correct types", func(t *testing.T) {
		stats := storage.Stats{
			Total:      47,
			Open:       12,
			InProgress: 3,
			Done:       28,
			Cancelled:  4,
			Ready:      8,
			Blocked:    4,
			ByPriority: [5]int{2, 8, 25, 7, 5},
		}
		if stats.Total != 47 {
			t.Errorf("Total = %d, want 47", stats.Total)
		}
		if stats.Open != 12 {
			t.Errorf("Open = %d, want 12", stats.Open)
		}
		if stats.InProgress != 3 {
			t.Errorf("InProgress = %d, want 3", stats.InProgress)
		}
		if stats.Done != 28 {
			t.Errorf("Done = %d, want 28", stats.Done)
		}
		if stats.Cancelled != 4 {
			t.Errorf("Cancelled = %d, want 4", stats.Cancelled)
		}
		if stats.Ready != 8 {
			t.Errorf("Ready = %d, want 8", stats.Ready)
		}
		if stats.Blocked != 4 {
			t.Errorf("Blocked = %d, want 4", stats.Blocked)
		}
		if stats.ByPriority != [5]int{2, 8, 25, 7, 5} {
			t.Errorf("ByPriority = %v, want [2 8 25 7 5]", stats.ByPriority)
		}
	})

	t.Run("it defaults to zero values", func(t *testing.T) {
		var stats storage.Stats
		if stats.Total != 0 {
			t.Errorf("Total should default to 0, got %d", stats.Total)
		}
		if stats.ByPriority != [5]int{} {
			t.Errorf("ByPriority should default to zeroes, got %v", stats.ByPriority)
		}
	})
}

func TestCascadeTypes(t *testing.T) {
	t.Run("it compiles with FormatCascadeTransition on all formatter types", func(t *testing.T) {
		// Compile-time verification that all formatters implement FormatCascadeTransition
		var _ Formatter = (*ToonFormatter)(nil)
		var _ Formatter = (*PrettyFormatter)(nil)
		var _ Formatter = (*JSONFormatter)(nil)

		// Call FormatCascadeTransition on each to verify method exists
		formatters := []Formatter{
			&ToonFormatter{},
			&PrettyFormatter{},
			&JSONFormatter{},
		}
		result := CascadeResult{
			TaskID:    "tick-abc123",
			TaskTitle: "Parent task",
			OldStatus: "open",
			NewStatus: "in_progress",
			Cascaded: []CascadeEntry{
				{ID: "tick-def456", Title: "Child", OldStatus: "open", NewStatus: "in_progress"},
			},
		}
		for _, f := range formatters {
			_ = formatted(t).of(f.FormatCascadeTransition(result))
		}
	})

	t.Run("it handles empty CascadeResult", func(t *testing.T) {
		empty := CascadeResult{}
		if got := formatted(t).of((&PrettyFormatter{}).FormatCascadeTransition(empty)); got != "" {
			t.Errorf("PrettyFormatter.FormatCascadeTransition on empty result = %q, want empty string", got)
		}
		assertCountZeroSection(t, formatted(t).of((&ToonFormatter{}).FormatCascadeTransition(empty)), "changed[0]{id,title,from,to,auto}:")
		if got := formatted(t).of((&JSONFormatter{}).FormatCascadeTransition(empty)); len(changedRows(t, got)) != 0 {
			t.Errorf("JSONFormatter.FormatCascadeTransition on empty result = %q, want an empty changed list", got)
		}
	})
}

func TestCascadeResultStruct(t *testing.T) {
	t.Run("it holds all cascade data fields", func(t *testing.T) {
		result := CascadeResult{
			TaskID:    "tick-abc123",
			TaskTitle: "Parent",
			OldStatus: "open",
			NewStatus: "in_progress",
			Cascaded: []CascadeEntry{
				{ID: "tick-111111", Title: "Child 1", OldStatus: "open", NewStatus: "in_progress"},
				{ID: "tick-222222", Title: "Child 2", OldStatus: "open", NewStatus: "in_progress"},
			},
		}
		if result.TaskID != "tick-abc123" {
			t.Errorf("TaskID = %q, want %q", result.TaskID, "tick-abc123")
		}
		if result.TaskTitle != "Parent" {
			t.Errorf("TaskTitle = %q, want %q", result.TaskTitle, "Parent")
		}
		if result.OldStatus != "open" {
			t.Errorf("OldStatus = %q, want %q", result.OldStatus, "open")
		}
		if result.NewStatus != "in_progress" {
			t.Errorf("NewStatus = %q, want %q", result.NewStatus, "in_progress")
		}
		if len(result.Cascaded) != 2 {
			t.Errorf("Cascaded length = %d, want 2", len(result.Cascaded))
		}
		if result.Cascaded[0].ID != "tick-111111" {
			t.Errorf("Cascaded[0].ID = %q, want %q", result.Cascaded[0].ID, "tick-111111")
		}
	})
}

func TestCLIDispatchRejectsConflictingFlags(t *testing.T) {
	t.Run("it errors before dispatch when multiple format flags set", func(t *testing.T) {
		dir := t.TempDir()
		var stdout, stderr byteBuffer
		app := &App{
			Stdout: &stdout,
			Stderr: &stderr,
			Getwd:  func() (string, error) { return dir, nil },
			Clock:  testClock,
		}
		exitCode := app.Run(t.Context(), []string{"tick", "--toon", "--json", "init"})
		if exitCode != 2 {
			t.Errorf("exit code = %d, want 2", exitCode)
		}
		expectedErr := "Error: only one format flag (--toon, --pretty, --json) may be specified\n"
		if stderr.String() != expectedErr {
			t.Errorf("stderr = %q, want %q", stderr.String(), expectedErr)
		}
		if stdout.String() != "" {
			t.Errorf("stdout should be empty on error, got %q", stdout.String())
		}
	})
}

// byteBuffer wraps bytes.Buffer to implement io.Writer for test use.
type byteBuffer struct {
	data []byte
}

func (b *byteBuffer) Write(p []byte) (int, error) {
	b.data = append(b.data, p...)
	return len(p), nil
}

func (b *byteBuffer) String() string {
	return string(b.data)
}

type documentCheck struct{ t *testing.T }

// formatted reads a formatter's document and error together, failing the test
// when the format refused a value it was handed.
func formatted(t *testing.T) documentCheck {
	t.Helper()
	return documentCheck{t: t}
}

func (c documentCheck) of(document string, err error) string {
	c.t.Helper()
	if err != nil {
		c.t.Fatalf("formatting failed: %v", err)
	}
	return document
}
