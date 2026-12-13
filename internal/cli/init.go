// Package cli implements the tick CLI framework including command routing, flags, and handlers.
package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// claudeSectionHeading heads the pointer section tick init writes into the project's CLAUDE.md.
const claudeSectionHeading = "## Tasks in Tick"

// claudeSection is the whole pointer section, the only Tick text a repo keeps.
const claudeSection = claudeSectionHeading + "\n\n" +
	"This repo keeps a task list with Tick, in `.tick/`. Before reading or changing it, run `tick agent`.\n"

// tickGitignore keeps the cache, its SQLite side files, the lock and in-flight
// rewrites of tasks.jsonl out of git; tasks.jsonl itself is committed.
const tickGitignore = "cache.db\ncache.db-*\nlock\n.tasks-*.jsonl.tmp\n"

// RunInit initializes a tick project in the given directory: .tick/ with an empty
// tasks.jsonl, .tick/.gitignore, and Tick's section in the project's CLAUDE.md.
// Where .tick/ already exists it adds whichever of .tick/.gitignore and the
// CLAUDE.md section is missing and never touches tasks.jsonl.
// If quiet, no output is produced on success. Otherwise, a message reporting each
// file is formatted via the Formatter.
func RunInit(dir string, fc FormatConfig, fmtr Formatter, stdout io.Writer) error {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return fmt.Errorf("could not resolve absolute path: %w", err)
	}

	tickDir := filepath.Join(absDir, ".tick")

	tickLine, err := ensureTickDir(absDir, tickDir)
	if err != nil {
		return err
	}

	gitignoreLine, err := ensureTickGitignore(tickDir)
	if err != nil {
		return err
	}

	claudeLine, err := ensureClaudeSection(filepath.Join(absDir, "CLAUDE.md"))
	if err != nil {
		return err
	}

	if !fc.Quiet {
		msg := strings.Join([]string{tickLine, gitignoreLine, claudeLine}, "\n")
		fmt.Fprintln(stdout, fmtr.FormatMessage(msg))
	}

	return nil
}

// ensureTickDir creates .tick/ and an empty tasks.jsonl unless .tick/ already
// exists, in which case tasks.jsonl is left unread and unwritten, even if missing.
func ensureTickDir(absDir, tickDir string) (string, error) {
	if _, err := os.Stat(tickDir); err == nil {
		return fmt.Sprintf("Tick already initialized in %s/.tick/", absDir), nil
	}

	if err := os.Mkdir(tickDir, 0755); err != nil {
		return "", fmt.Errorf("could not create .tick/ directory: %w", err)
	}

	jsonlPath := filepath.Join(tickDir, "tasks.jsonl")
	if err := os.WriteFile(jsonlPath, []byte{}, 0644); err != nil {
		return "", fmt.Errorf("could not create tasks.jsonl: %w", err)
	}

	return fmt.Sprintf("Initialized tick in %s/.tick/", absDir), nil
}

// ensureTickGitignore writes .tick/.gitignore where there is none, leaving an
// existing one alone whatever it holds.
func ensureTickGitignore(tickDir string) (string, error) {
	created, err := createIfAbsent(filepath.Join(tickDir, ".gitignore"), tickGitignore)
	if err != nil {
		return "", fmt.Errorf("could not write .tick/.gitignore: %w", err)
	}
	if !created {
		return ".tick/.gitignore: already there, left as it is", nil
	}
	return ".tick/.gitignore: created", nil
}

// ensureClaudeSection creates CLAUDE.md holding Tick's section alone, appends the
// section to a CLAUDE.md that lacks its heading, and leaves one that has it alone.
func ensureClaudeSection(path string) (string, error) {
	existing, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := createIfAbsent(path, claudeSection); err != nil {
			return "", fmt.Errorf("could not write CLAUDE.md: %w", err)
		}
		return "CLAUDE.md: created with Tick's section", nil
	}
	if err != nil {
		return "", fmt.Errorf("could not read CLAUDE.md: %w", err)
	}

	if hasLine(string(existing), claudeSectionHeading) {
		return "CLAUDE.md: Tick's section already there", nil
	}

	if err := appendToFile(path, sectionSeparator(existing)+claudeSection); err != nil {
		return "", fmt.Errorf("could not write CLAUDE.md: %w", err)
	}
	return "CLAUDE.md: Tick's section added", nil
}

// sectionSeparator returns what goes between existing text and an appended
// section: a newline ending the text where it lacks one, then one blank line.
func sectionSeparator(existing []byte) string {
	switch {
	case len(existing) == 0:
		return ""
	case existing[len(existing)-1] == '\n':
		return "\n"
	default:
		return "\n\n"
	}
}

// hasLine reports whether text holds a line exactly equal to want, tolerating CRLF endings.
func hasLine(text, want string) bool {
	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSuffix(line, "\r") == want {
			return true
		}
	}
	return false
}

// createIfAbsent writes content to a new file at path, reporting false without
// touching the file where one already exists.
func createIfAbsent(path, content string) (bool, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, writeAndClose(f, content)
}

// appendToFile appends content to the existing file at path.
func appendToFile(path, content string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	return writeAndClose(f, content)
}

// writeAndClose writes content to f and closes it, returning the first error.
func writeAndClose(f *os.File, content string) error {
	_, writeErr := f.WriteString(content)
	closeErr := f.Close()
	return errors.Join(writeErr, closeErr)
}
