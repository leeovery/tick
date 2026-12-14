package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInit(t *testing.T) {
	t.Run("it creates .tick/ directory in current working directory", func(t *testing.T) {
		dir := t.TempDir()
		var stdout bytes.Buffer

		err := RunInit(t.Context(), Input{Dir: dir, Formatter: &PrettyFormatter{}, Stdout: &stdout})
		if err != nil {
			t.Fatalf("RunInit returned error: %v", err)
		}

		tickDir := filepath.Join(dir, ".tick")
		info, err := os.Stat(tickDir)
		if err != nil {
			t.Fatalf(".tick/ directory not created: %v", err)
		}
		if !info.IsDir() {
			t.Error(".tick/ is not a directory")
		}
	})

	t.Run("it creates empty tasks.jsonl inside .tick/", func(t *testing.T) {
		dir := t.TempDir()
		var stdout bytes.Buffer

		err := RunInit(t.Context(), Input{Dir: dir, Formatter: &PrettyFormatter{}, Stdout: &stdout})
		if err != nil {
			t.Fatalf("RunInit returned error: %v", err)
		}

		jsonlPath := filepath.Join(dir, ".tick", "tasks.jsonl")
		info, err := os.Stat(jsonlPath)
		if err != nil {
			t.Fatalf("tasks.jsonl not created: %v", err)
		}
		if info.IsDir() {
			t.Error("tasks.jsonl should be a file, not a directory")
		}
		if info.Size() != 0 {
			t.Errorf("tasks.jsonl should be empty (0 bytes), got %d bytes", info.Size())
		}
	})

	t.Run("it does not create cache.db at init time", func(t *testing.T) {
		dir := t.TempDir()
		var stdout bytes.Buffer

		err := RunInit(t.Context(), Input{Dir: dir, Formatter: &PrettyFormatter{}, Stdout: &stdout})
		if err != nil {
			t.Fatalf("RunInit returned error: %v", err)
		}

		cachePath := filepath.Join(dir, ".tick", "cache.db")
		_, err = os.Stat(cachePath)
		if err == nil {
			t.Error("cache.db should not exist after init")
		}
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("unexpected error checking cache.db: %v", err)
		}
	})

	t.Run("it writes .tick/.gitignore and CLAUDE.md with exact bytes on a fresh init", func(t *testing.T) {
		dir := t.TempDir()
		var stdout bytes.Buffer

		if err := RunInit(t.Context(), Input{Dir: dir, Formatter: &PrettyFormatter{}, Stdout: &stdout}); err != nil {
			t.Fatalf("RunInit returned error: %v", err)
		}

		assertFileBytes(t, filepath.Join(dir, ".tick", "tasks.jsonl"), "")
		assertFileBytes(t, filepath.Join(dir, ".tick", ".gitignore"), wantTickGitignore)
		assertFileBytes(t, filepath.Join(dir, "CLAUDE.md"), wantClaudeSection)
	})

	t.Run("it reports each file it created on a fresh init", func(t *testing.T) {
		dir := t.TempDir()
		var stdout bytes.Buffer

		if err := RunInit(t.Context(), Input{Dir: dir, Formatter: &PrettyFormatter{}, Stdout: &stdout}); err != nil {
			t.Fatalf("RunInit returned error: %v", err)
		}

		absDir, _ := filepath.Abs(dir)
		expected := "Initialized tick in " + absDir + "/.tick/\n" +
			".tick/.gitignore: created\n" +
			"CLAUDE.md: created with Tick's section\n"
		if stdout.String() != expected {
			t.Errorf("stdout = %q, want %q", stdout.String(), expected)
		}
	})

	t.Run("it prints nothing with --quiet flag on success", func(t *testing.T) {
		dir := t.TempDir()
		var stdout bytes.Buffer

		err := RunInit(t.Context(), Input{Dir: dir, Format: FormatConfig{Quiet: true}, Formatter: &PrettyFormatter{}, Stdout: &stdout})
		if err != nil {
			t.Fatalf("RunInit returned error: %v", err)
		}

		if stdout.String() != "" {
			t.Errorf("stdout should be empty with quiet=true, got %q", stdout.String())
		}
		assertFileBytes(t, filepath.Join(dir, ".tick", ".gitignore"), wantTickGitignore)
		assertFileBytes(t, filepath.Join(dir, "CLAUDE.md"), wantClaudeSection)
	})

	t.Run("it adds a missing .gitignore and CLAUDE.md section to an existing .tick/, reporting each", func(t *testing.T) {
		dir := t.TempDir()
		mkdirTick(t, dir)

		var stdout bytes.Buffer
		if err := RunInit(t.Context(), Input{Dir: dir, Formatter: &PrettyFormatter{}, Stdout: &stdout}); err != nil {
			t.Fatalf("RunInit returned error: %v", err)
		}

		assertFileBytes(t, filepath.Join(dir, ".tick", ".gitignore"), wantTickGitignore)
		assertFileBytes(t, filepath.Join(dir, "CLAUDE.md"), wantClaudeSection)

		absDir, _ := filepath.Abs(dir)
		expected := "Tick already initialized in " + absDir + "/.tick/\n" +
			".tick/.gitignore: created\n" +
			"CLAUDE.md: created with Tick's section\n"
		if stdout.String() != expected {
			t.Errorf("stdout = %q, want %q", stdout.String(), expected)
		}
	})

	t.Run("it leaves an existing .gitignore with other content alone", func(t *testing.T) {
		dir := t.TempDir()
		mkdirTick(t, dir)
		gitignore := filepath.Join(dir, ".tick", ".gitignore")
		writeFile(t, gitignore, "something-else\n")

		var stdout bytes.Buffer
		if err := RunInit(t.Context(), Input{Dir: dir, Formatter: &PrettyFormatter{}, Stdout: &stdout}); err != nil {
			t.Fatalf("RunInit returned error: %v", err)
		}

		assertFileBytes(t, gitignore, "something-else\n")
		if !strings.Contains(stdout.String(), "\n.tick/.gitignore: already there, left as it is\n") {
			t.Errorf("stdout should report .gitignore left alone, got %q", stdout.String())
		}
	})

	t.Run("it leaves a CLAUDE.md that has the heading byte-identical", func(t *testing.T) {
		tests := []struct {
			name    string
			content string
		}{
			{"LF endings", "# Project\n\n## Tasks in Tick\n\nOur own words.\n"},
			{"CRLF endings", "# Project\r\n\r\n## Tasks in Tick\r\n\r\nOur own words.\r\n"},
			{"heading on the last line without newline", "# Project\n\n## Tasks in Tick"},
			{"a leading byte order mark", "\xEF\xBB\xBF## Tasks in Tick\n\nOur own words.\n"},
			{"trailing spaces and tabs on the heading", "# Project\n\n## Tasks in Tick \t\n"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				dir := t.TempDir()
				claude := filepath.Join(dir, "CLAUDE.md")
				writeFile(t, claude, tt.content)

				var stdout bytes.Buffer
				if err := RunInit(t.Context(), Input{Dir: dir, Formatter: &PrettyFormatter{}, Stdout: &stdout}); err != nil {
					t.Fatalf("RunInit returned error: %v", err)
				}

				assertFileBytes(t, claude, tt.content)
				if !strings.HasSuffix(stdout.String(), "\nCLAUDE.md: Tick's section already there\n") {
					t.Errorf("stdout should report the section already there, got %q", stdout.String())
				}
			})
		}
	})

	t.Run("it appends the section after exactly one blank line to a CLAUDE.md without the heading", func(t *testing.T) {
		tests := []struct {
			name     string
			content  string
			expected string
		}{
			{"with a trailing newline", "# Project\n", "# Project\n\n" + wantClaudeSection},
			{"without a trailing newline", "# Project", "# Project\n\n" + wantClaudeSection},
			{"with the heading text only inside a line", "See ## Tasks in Tick later\n", "See ## Tasks in Tick later\n\n" + wantClaudeSection},
			{"to an empty file, with no blank line before it", "", wantClaudeSection},
			{"after a trailing blank line, adding no further newline", "# Project\n\n", "# Project\n\n" + wantClaudeSection},
			{"in CRLF endings to a CRLF file", "# Project\r\n", "# Project\r\n\r\n" + wantClaudeSectionCRLF},
			{"in CRLF endings after a CRLF trailing blank line", "# Project\r\n\r\n", "# Project\r\n\r\n" + wantClaudeSectionCRLF},
			{"in CRLF endings to a CRLF file without a trailing newline", "# Project\r\nMore", "# Project\r\nMore\r\n\r\n" + wantClaudeSectionCRLF},
			{"after more than two trailing newlines, adding nothing", "# P\n\n\n", "# P\n\n\n" + wantClaudeSection},
			{"straight after a file holding only a byte order mark", "\xEF\xBB\xBF", "\xEF\xBB\xBF" + wantClaudeSection},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				dir := t.TempDir()
				claude := filepath.Join(dir, "CLAUDE.md")
				writeFile(t, claude, tt.content)

				var stdout bytes.Buffer
				if err := RunInit(t.Context(), Input{Dir: dir, Formatter: &PrettyFormatter{}, Stdout: &stdout}); err != nil {
					t.Fatalf("RunInit returned error: %v", err)
				}

				assertFileBytes(t, claude, tt.expected)
				if !strings.HasSuffix(stdout.String(), "\nCLAUDE.md: Tick's section added\n") {
					t.Errorf("stdout should report the section added, got %q", stdout.String())
				}
			})
		}
	})

	t.Run("it writes nothing through a dangling CLAUDE.md link and fails naming CLAUDE.md", func(t *testing.T) {
		dir := t.TempDir()
		claude := filepath.Join(dir, "CLAUDE.md")
		if err := os.Symlink("missing.md", claude); err != nil {
			t.Fatalf("failed to create symlink for test setup: %v", err)
		}

		var stdout bytes.Buffer
		err := RunInit(t.Context(), Input{Dir: dir, Formatter: &PrettyFormatter{}, Stdout: &stdout})
		if err == nil {
			t.Fatal("expected an error for a dangling CLAUDE.md link, got nil")
		}
		want := "could not write CLAUDE.md: it is a link to a file that does not exist"
		if err.Error() != want {
			t.Errorf("error = %q, want %q", err.Error(), want)
		}
		if stdout.String() != "" {
			t.Errorf("stdout should be empty on error, got %q", stdout.String())
		}
		if _, err := os.Stat(filepath.Join(dir, "missing.md")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the link's target should not be written, stat error = %v", err)
		}
	})

	t.Run("it fails with the os error alone, naming the file it could not write once", func(t *testing.T) {
		tests := []struct {
			name  string
			setup func(t *testing.T, dir string)
			want  func(dir string) string
		}{
			{
				name: "CLAUDE.md is a directory",
				setup: func(t *testing.T, dir string) {
					t.Helper()
					if err := os.Mkdir(filepath.Join(dir, "CLAUDE.md"), 0755); err != nil {
						t.Fatalf("failed to create CLAUDE.md directory: %v", err)
					}
				},
				want: func(dir string) string { return "read " + filepath.Join(dir, "CLAUDE.md") + ": is a directory" },
			},
			{
				name: ".tick is a plain file",
				setup: func(t *testing.T, dir string) {
					t.Helper()
					writeFile(t, filepath.Join(dir, ".tick"), "")
				},
				want: func(dir string) string {
					return "open " + filepath.Join(dir, ".tick", ".gitignore") + ": not a directory"
				},
			},
			{
				name: "CLAUDE.md lacking the heading is unwritable",
				setup: func(t *testing.T, dir string) {
					t.Helper()
					if os.Geteuid() == 0 {
						t.Skip("file permissions do not bind root")
					}
					claude := filepath.Join(dir, "CLAUDE.md")
					writeFile(t, claude, "# Project\n")
					if err := os.Chmod(claude, 0444); err != nil {
						t.Fatalf("failed to make CLAUDE.md read-only: %v", err)
					}
				},
				want: func(dir string) string { return "open " + filepath.Join(dir, "CLAUDE.md") + ": permission denied" },
			},
			{
				name: "the project directory is read-only",
				setup: func(t *testing.T, dir string) {
					t.Helper()
					if os.Geteuid() == 0 {
						t.Skip("file permissions do not bind root")
					}
					if err := os.Chmod(dir, 0o555); err != nil {
						t.Fatalf("failed to make the directory read-only: %v", err)
					}
					t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
				},
				want: func(dir string) string { return "mkdir " + filepath.Join(dir, ".tick") + ": permission denied" },
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				dir := t.TempDir()
				tt.setup(t, dir)

				var stdout bytes.Buffer
				err := RunInit(t.Context(), Input{Dir: dir, Formatter: &PrettyFormatter{}, Stdout: &stdout})
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				if want := tt.want(dir); err.Error() != want {
					t.Errorf("error = %q, want %q", err.Error(), want)
				}
				if stdout.String() != "" {
					t.Errorf("stdout should be empty on error, got %q", stdout.String())
				}
			})
		}
	})

	t.Run("it never touches tasks.jsonl on an existing .tick/", func(t *testing.T) {
		dir := t.TempDir()
		mkdirTick(t, dir)
		jsonl := filepath.Join(dir, ".tick", "tasks.jsonl")
		content := `{"id":"tick-aaa111","title":"Keep me"}` + "\n"
		writeFile(t, jsonl, content)

		var stdout bytes.Buffer
		if err := RunInit(t.Context(), Input{Dir: dir, Formatter: &PrettyFormatter{}, Stdout: &stdout}); err != nil {
			t.Fatalf("RunInit returned error: %v", err)
		}

		assertFileBytes(t, jsonl, content)
	})

	t.Run("it does not create tasks.jsonl when an existing .tick/ lacks it", func(t *testing.T) {
		dir := t.TempDir()
		mkdirTick(t, dir)

		var stdout bytes.Buffer
		if err := RunInit(t.Context(), Input{Dir: dir, Formatter: &PrettyFormatter{}, Stdout: &stdout}); err != nil {
			t.Fatalf("RunInit returned error: %v", err)
		}

		if _, err := os.Stat(filepath.Join(dir, ".tick", "tasks.jsonl")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("tasks.jsonl should not be created on an existing .tick/, stat error = %v", err)
		}
	})

	t.Run("it reports everything already there on a re-run after a fresh init", func(t *testing.T) {
		dir := t.TempDir()
		if err := RunInit(t.Context(), Input{Dir: dir, Formatter: &PrettyFormatter{}, Stdout: &bytes.Buffer{}}); err != nil {
			t.Fatalf("first RunInit returned error: %v", err)
		}

		var stdout bytes.Buffer
		if err := RunInit(t.Context(), Input{Dir: dir, Formatter: &PrettyFormatter{}, Stdout: &stdout}); err != nil {
			t.Fatalf("second RunInit returned error: %v", err)
		}

		absDir, _ := filepath.Abs(dir)
		expected := "Tick already initialized in " + absDir + "/.tick/\n" +
			".tick/.gitignore: already there, left as it is\n" +
			"CLAUDE.md: Tick's section already there\n"
		if stdout.String() != expected {
			t.Errorf("stdout = %q, want %q", stdout.String(), expected)
		}
		assertFileBytes(t, filepath.Join(dir, ".tick", "tasks.jsonl"), "")
		assertFileBytes(t, filepath.Join(dir, ".tick", ".gitignore"), wantTickGitignore)
		assertFileBytes(t, filepath.Join(dir, "CLAUDE.md"), wantClaudeSection)
	})

	t.Run("it exits 0 with nothing on stderr when .tick/ already exists", func(t *testing.T) {
		dir := t.TempDir()
		mkdirTick(t, dir)

		var stdout, stderr bytes.Buffer
		app := &App{
			Stdout: &stdout,
			Stderr: &stderr,
			Getwd:  func() (string, error) { return dir, nil },
			Clock:  testClock,
		}
		exitCode := app.Run(t.Context(), []string{"tick", "init"})
		if exitCode != 0 {
			t.Errorf("exit code = %d, want 0; stderr = %q", exitCode, stderr.String())
		}
		if stderr.String() != "" {
			t.Errorf("stderr should be empty, got %q", stderr.String())
		}
	})

	t.Run("it renders the whole report as one JSON document", func(t *testing.T) {
		dir := t.TempDir()
		var stdout, stderr bytes.Buffer
		app := &App{
			Stdout: &stdout,
			Stderr: &stderr,
			Getwd:  func() (string, error) { return dir, nil },
			Clock:  testClock,
		}
		if exitCode := app.Run(t.Context(), []string{"tick", "--json", "init"}); exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr.String())
		}

		dec := json.NewDecoder(&stdout)
		var doc struct {
			Message string `json:"message"`
		}
		if err := dec.Decode(&doc); err != nil {
			t.Fatalf("output is not valid JSON: %v", err)
		}
		if _, err := dec.Token(); err != io.EOF {
			t.Errorf("output should hold one JSON document, found more after it (err = %v)", err)
		}

		absDir, _ := filepath.Abs(dir)
		expected := "Initialized tick in " + absDir + "/.tick/\n" +
			".tick/.gitignore: created\n" +
			"CLAUDE.md: created with Tick's section"
		if doc.Message != expected {
			t.Errorf("message = %q, want %q", doc.Message, expected)
		}
	})
}

// wantTickGitignore, wantClaudeSection and wantClaudeSectionCRLF are the exact bytes tick init writes,
// spelled out here so a change to either constant fails the tests.
const (
	wantTickGitignore = "cache.db\ncache.db-*\nlock\n.tasks-*.jsonl.tmp\n"
	wantClaudeSection = "## Tasks in Tick\n\n" +
		"This repo keeps a task list with Tick, in `.tick/`. Before reading or changing it, run `tick agent`.\n"
	wantClaudeSectionCRLF = "## Tasks in Tick\r\n\r\n" +
		"This repo keeps a task list with Tick, in `.tick/`. Before reading or changing it, run `tick agent`.\r\n"
)

// mkdirTick creates an empty .tick/ directory in dir.
func mkdirTick(t *testing.T, dir string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(dir, ".tick"), 0755); err != nil {
		t.Fatalf("failed to create .tick/ for test setup: %v", err)
	}
}

// writeFile writes content to path for test setup.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write %s for test setup: %v", path, err)
	}
}

// assertFileBytes fails unless the file at path holds exactly want.
func assertFileBytes(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("could not read %s: %v", path, err)
	}
	if string(got) != want {
		t.Errorf("%s = %q, want %q", filepath.Base(path), got, want)
	}
}

func TestDispatch(t *testing.T) {
	t.Run("it routes unknown subcommands to error", func(t *testing.T) {
		dir := t.TempDir()
		var stdout, stderr bytes.Buffer
		app := &App{
			Stdout: &stdout,
			Stderr: &stderr,
			Getwd:  func() (string, error) { return dir, nil },
			Clock:  testClock,
		}
		exitCode := app.Run(t.Context(), []string{"tick", "foobar"})
		if exitCode != 2 {
			t.Errorf("exit code = %d, want 2", exitCode)
		}
		expected := "Error: unknown command \"foobar\"\nRun tick help for usage.\n"
		if stderr.String() != expected {
			t.Errorf("stderr = %q, want %q", stderr.String(), expected)
		}
		if stdout.String() != "" {
			t.Errorf("stdout should be empty on error, got %q", stdout.String())
		}
	})

	t.Run("it refuses an unknown command as unknown whatever follows it", func(t *testing.T) {
		for _, args := range [][]string{
			{"migrate"},
			{"migrate", "beads"},
			{"migrate", "--from", "beads"},
			{"bogus", "--x"},
		} {
			dir, _ := setupTickProject(t)
			stdout, stderr, exitCode := runTick(t, dir, args...)
			want := "Error: unknown command \"" + args[0] + "\"\nRun tick help for usage.\n"
			if exitCode != 2 || stdout != "" || stderr != want {
				t.Errorf("tick %v = %d, stdout %q, stderr %q; want 2, nothing and %q", args, exitCode, stdout, stderr, want)
			}
		}
	})

	t.Run("it reports an unknown flag on a command whose sub-command is unknown", func(t *testing.T) {
		for _, parent := range []string{"dep", "note"} {
			dir, _ := setupTickProject(t)
			stdout, stderr, exitCode := runTick(t, dir, parent, "bogus", "--x")
			want := `Error: unknown flag "--x" for "` + parent + `"` + "\n" + `Run tick help ` + parent + ` for usage.` + "\n"
			if exitCode != 2 || stdout != "" || stderr != want {
				t.Errorf("tick %s bogus --x = %d, stdout %q, stderr %q; want 2, nothing and %q", parent, exitCode, stdout, stderr, want)
			}
		}
	})

	t.Run("it prints usage with exit code 0 when no subcommand given", func(t *testing.T) {
		dir := t.TempDir()
		var stdout, stderr bytes.Buffer
		app := &App{
			Stdout: &stdout,
			Stderr: &stderr,
			Getwd:  func() (string, error) { return dir, nil },
			Clock:  testClock,
		}
		exitCode := app.Run(t.Context(), []string{"tick"})
		if exitCode != 0 {
			t.Errorf("exit code = %d, want 0", exitCode)
		}
		if stdout.String() == "" {
			t.Error("stdout should contain usage information")
		}
		if stderr.String() != "" {
			t.Errorf("stderr should be empty, got %q", stderr.String())
		}
	})

	t.Run("it passes --quiet flag to init command via dispatch", func(t *testing.T) {
		dir := t.TempDir()
		var stdout, stderr bytes.Buffer
		app := &App{
			Stdout: &stdout,
			Stderr: &stderr,
			Getwd:  func() (string, error) { return dir, nil },
			Clock:  testClock,
		}
		exitCode := app.Run(t.Context(), []string{"tick", "--quiet", "init"})
		if exitCode != 0 {
			t.Errorf("exit code = %d, want 0", exitCode)
		}
		if stdout.String() != "" {
			t.Errorf("stdout should be empty with --quiet, got %q", stdout.String())
		}
	})

	t.Run("it passes -q short flag to init command via dispatch", func(t *testing.T) {
		dir := t.TempDir()
		var stdout, stderr bytes.Buffer
		app := &App{
			Stdout: &stdout,
			Stderr: &stderr,
			Getwd:  func() (string, error) { return dir, nil },
			Clock:  testClock,
		}
		exitCode := app.Run(t.Context(), []string{"tick", "-q", "init"})
		if exitCode != 0 {
			t.Errorf("exit code = %d, want 0", exitCode)
		}
		if stdout.String() != "" {
			t.Errorf("stdout should be empty with -q, got %q", stdout.String())
		}
	})

	t.Run("it accepts global flags after subcommand", func(t *testing.T) {
		dir := t.TempDir()
		var stdout, stderr bytes.Buffer
		app := &App{
			Stdout: &stdout,
			Stderr: &stderr,
			Getwd:  func() (string, error) { return dir, nil },
			Clock:  testClock,
		}
		exitCode := app.Run(t.Context(), []string{"tick", "init", "--quiet"})
		if exitCode != 0 {
			t.Errorf("exit code = %d, want 0", exitCode)
		}
		if stdout.String() != "" {
			t.Errorf("stdout should be empty with --quiet after subcommand, got %q", stdout.String())
		}
		if stderr.String() != "" {
			t.Errorf("stderr should be empty, got %q", stderr.String())
		}
	})
}

func TestParseArgs(t *testing.T) {
	t.Run("it parses all global flags", func(t *testing.T) {
		tests := []struct {
			name  string
			args  []string
			check func(t *testing.T, f globalFlags)
		}{
			{
				"--quiet",
				[]string{"--quiet", "init"},
				func(t *testing.T, f globalFlags) {
					t.Helper()
					if !f.quiet {
						t.Error("quiet should be true")
					}
				},
			},
			{
				"-q short form",
				[]string{"-q", "init"},
				func(t *testing.T, f globalFlags) {
					t.Helper()
					if !f.quiet {
						t.Error("quiet should be true")
					}
				},
			},
			{
				"--verbose",
				[]string{"--verbose", "init"},
				func(t *testing.T, f globalFlags) {
					t.Helper()
					if !f.verbose {
						t.Error("verbose should be true")
					}
				},
			},
			{
				"-v short form",
				[]string{"-v", "init"},
				func(t *testing.T, f globalFlags) {
					t.Helper()
					if !f.verbose {
						t.Error("verbose should be true")
					}
				},
			},
			{
				"--toon",
				[]string{"--toon", "init"},
				func(t *testing.T, f globalFlags) {
					t.Helper()
					if !f.toon {
						t.Error("toon should be true")
					}
				},
			},
			{
				"--pretty",
				[]string{"--pretty", "init"},
				func(t *testing.T, f globalFlags) {
					t.Helper()
					if !f.pretty {
						t.Error("pretty should be true")
					}
				},
			},
			{
				"--json",
				[]string{"--json", "init"},
				func(t *testing.T, f globalFlags) {
					t.Helper()
					if !f.json {
						t.Error("json should be true")
					}
				},
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				flags, subcmd, _, err := parseArgs(tt.args)
				if err != nil {
					t.Fatalf("parseArgs returned unexpected error: %v", err)
				}
				tt.check(t, flags)
				if subcmd != "init" {
					t.Errorf("subcmd = %q, want %q", subcmd, "init")
				}
			})
		}
	})
}

func TestParseArgsGlobalFlagsAfterSubcommand(t *testing.T) {
	t.Run("it extracts global flags after the subcommand", func(t *testing.T) {
		flags, subcmd, subArgs, err := parseArgs([]string{"init", "--quiet"})
		if err != nil {
			t.Fatalf("parseArgs returned unexpected error: %v", err)
		}
		if subcmd != "init" {
			t.Errorf("subcmd = %q, want %q", subcmd, "init")
		}
		if !flags.quiet {
			t.Error("quiet should be true when --quiet appears after subcommand")
		}
		if len(subArgs) != 0 {
			t.Errorf("subArgs = %v, want empty slice", subArgs)
		}
	})

	t.Run("it extracts global flags from both before and after the subcommand", func(t *testing.T) {
		flags, subcmd, subArgs, err := parseArgs([]string{"--verbose", "init", "--quiet"})
		if err != nil {
			t.Fatalf("parseArgs returned unexpected error: %v", err)
		}
		if subcmd != "init" {
			t.Errorf("subcmd = %q, want %q", subcmd, "init")
		}
		if !flags.quiet {
			t.Error("quiet should be true")
		}
		if !flags.verbose {
			t.Error("verbose should be true")
		}
		if len(subArgs) != 0 {
			t.Errorf("subArgs = %v, want empty slice", subArgs)
		}
	})

	t.Run("it keeps non-global args in subArgs", func(t *testing.T) {
		flags, subcmd, subArgs, err := parseArgs([]string{"init", "--quiet", "somefile"})
		if err != nil {
			t.Fatalf("parseArgs returned unexpected error: %v", err)
		}
		if subcmd != "init" {
			t.Errorf("subcmd = %q, want %q", subcmd, "init")
		}
		if !flags.quiet {
			t.Error("quiet should be true")
		}
		if len(subArgs) != 1 || subArgs[0] != "somefile" {
			t.Errorf("subArgs = %v, want [somefile]", subArgs)
		}
		_ = flags
	})
}

func TestDiscoverTickDir(t *testing.T) {
	t.Run("it discovers .tick/ directory by walking up from cwd", func(t *testing.T) {
		root := t.TempDir()
		tickDir := filepath.Join(root, ".tick")
		if err := os.Mkdir(tickDir, 0755); err != nil {
			t.Fatalf("failed to create .tick/: %v", err)
		}

		// Create a nested subdirectory
		nested := filepath.Join(root, "sub", "deep")
		if err := os.MkdirAll(nested, 0755); err != nil {
			t.Fatalf("failed to create nested dir: %v", err)
		}

		found, err := DiscoverTickDir(nested)
		if err != nil {
			t.Fatalf("DiscoverTickDir returned error: %v", err)
		}

		absTickDir, _ := filepath.Abs(tickDir)
		if found != absTickDir {
			t.Errorf("found = %q, want %q", found, absTickDir)
		}
	})

	t.Run("it errors when no .tick/ directory found (not a tick project)", func(t *testing.T) {
		dir := t.TempDir()
		_, err := DiscoverTickDir(dir)
		if err == nil {
			t.Fatal("expected error when no .tick/ found, got nil")
		}
		expected := "not a tick project (no .tick directory found)"
		if err.Error() != expected {
			t.Errorf("error = %q, want %q", err.Error(), expected)
		}
	})
}

func TestTTYDetection(t *testing.T) {
	t.Run("it detects TTY vs non-TTY on stdout", func(t *testing.T) {
		// A pipe (created by os.Pipe) is definitely not a TTY.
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

	t.Run("it defaults to Toon when not TTY", func(t *testing.T) {
		if got := (&App{}).autoFormat(); got != FormatToon {
			t.Errorf("autoFormat() off a TTY = %v, want %v", got, FormatToon)
		}
	})

	t.Run("it defaults to Pretty when TTY", func(t *testing.T) {
		if got := (&App{IsTTY: true}).autoFormat(); got != FormatPretty {
			t.Errorf("autoFormat() on a TTY = %v, want %v", got, FormatPretty)
		}
	})

	t.Run("it overrides with --toon flag", func(t *testing.T) {
		format, err := ResolveFormat(globalFlags{toon: true}, FormatPretty)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if format != FormatToon {
			t.Errorf("format = %v, want %v", format, FormatToon)
		}
	})

	t.Run("it overrides with --pretty flag", func(t *testing.T) {
		format, err := ResolveFormat(globalFlags{pretty: true}, FormatToon)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if format != FormatPretty {
			t.Errorf("format = %v, want %v", format, FormatPretty)
		}
	})

	t.Run("it overrides with --json flag", func(t *testing.T) {
		format, err := ResolveFormat(globalFlags{json: true}, FormatPretty)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if format != FormatJSON {
			t.Errorf("format = %v, want %v", format, FormatJSON)
		}
	})
}

func TestVersionFlag(t *testing.T) {
	t.Run("it produces identical output to the version subcommand for every version flag", func(t *testing.T) {
		tests := []struct {
			name string
			args []string
		}{
			{name: "--version long flag", args: []string{"tick", "--version"}},
			{name: "-V short alias", args: []string{"tick", "-V"}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				dir := t.TempDir()

				var flagStdout, flagStderr bytes.Buffer
				flagApp := &App{
					Stdout: &flagStdout,
					Stderr: &flagStderr,
					Getwd:  func() (string, error) { return dir, nil },
					Clock:  testClock,
				}
				flagExit := flagApp.Run(t.Context(), tt.args)

				var subStdout, subStderr bytes.Buffer
				subApp := &App{
					Stdout: &subStdout,
					Stderr: &subStderr,
					Getwd:  func() (string, error) { return dir, nil },
					Clock:  testClock,
				}
				subExit := subApp.Run(t.Context(), []string{"tick", "version"})

				if flagExit != 0 {
					t.Errorf("%s exit code = %d, want 0", tt.name, flagExit)
				}
				if subExit != 0 {
					t.Errorf("version subcommand exit code = %d, want 0", subExit)
				}
				if !bytes.Equal(flagStdout.Bytes(), subStdout.Bytes()) {
					t.Errorf("%s stdout = %q, want %q (matching version subcommand)", tt.name, flagStdout.String(), subStdout.String())
				}
				if flagStderr.Len() != 0 {
					t.Errorf("%s stderr should be empty, got %q", tt.name, flagStderr.String())
				}
				expected := "tick version " + Version + "\n"
				if flagStdout.String() != expected {
					t.Errorf("%s stdout = %q, want %q", tt.name, flagStdout.String(), expected)
				}
			})
		}
	})

	t.Run("it short-circuits before subcommand dispatch when combined with other flags", func(t *testing.T) {
		dir := t.TempDir()
		var stdout, stderr bytes.Buffer
		app := &App{
			Stdout: &stdout,
			Stderr: &stderr,
			Getwd:  func() (string, error) { return dir, nil },
			Clock:  testClock,
		}
		exit := app.Run(t.Context(), []string{"tick", "--version", "--json"})
		if exit != 0 {
			t.Errorf("exit code = %d, want 0", exit)
		}
		expected := "tick version " + Version + "\n"
		if stdout.String() != expected {
			t.Errorf("stdout = %q, want %q", stdout.String(), expected)
		}
		if stderr.Len() != 0 {
			t.Errorf("stderr should be empty, got %q", stderr.String())
		}
	})

	t.Run("it prints version when no subcommand is given", func(t *testing.T) {
		dir := t.TempDir()
		var stdout, stderr bytes.Buffer
		app := &App{
			Stdout: &stdout,
			Stderr: &stderr,
			Getwd:  func() (string, error) { return dir, nil },
			Clock:  testClock,
		}
		exit := app.Run(t.Context(), []string{"tick", "--version"})
		if exit != 0 {
			t.Errorf("exit code = %d, want 0", exit)
		}
		expected := "tick version " + Version + "\n"
		if stdout.String() != expected {
			t.Errorf("stdout = %q, want %q (should not fall through to help)", stdout.String(), expected)
		}
	})
}
