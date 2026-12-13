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

	if worktree, ok := findLinkedWorktree(absDir); ok {
		return fmt.Errorf("tick init runs in the repository's main checkout: %s", worktree.mainRoot)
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

	if fc.Quiet {
		return nil
	}
	msg := strings.Join([]string{tickLine, gitignoreLine, claudeLine}, "\n")
	return printLine(stdout, fmtr.FormatMessage(msg))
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
	existing, created, err := readOrCreateClaudeMD(path)
	if err != nil {
		return "", err
	}
	if created {
		return "CLAUDE.md: created with Tick's section", nil
	}

	if hasClaudeSectionHeading(string(existing)) {
		return "CLAUDE.md: Tick's section already there", nil
	}

	if err := appendToFile(path, claudeSectionAppendix(string(existing))); err != nil {
		return "", fmt.Errorf("could not write CLAUDE.md: %w", err)
	}
	return "CLAUDE.md: Tick's section added", nil
}

// readOrCreateClaudeMD reads CLAUDE.md, or creates it holding Tick's section
// where there is none. A create that finds the path taken reads it again, so a
// file written in between is read rather than reported as created.
func readOrCreateClaudeMD(path string) ([]byte, bool, error) {
	existing, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		created, createErr := createIfAbsent(path, claudeSection)
		if createErr != nil {
			return nil, false, fmt.Errorf("could not write CLAUDE.md: %w", createErr)
		}
		if created {
			return nil, true, nil
		}
		existing, err = os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, errors.New("could not write CLAUDE.md: it is a link to a file that does not exist")
		}
	}
	if err != nil {
		return nil, false, fmt.Errorf("could not read CLAUDE.md: %w", err)
	}
	return existing, false, nil
}

// claudeSectionAppendix returns what to append to existing text so Tick's section
// follows it after one blank line, in the file's own line endings. The existing
// text is never changed, so line breaks it already ends with count toward the gap.
func claudeSectionAppendix(existing string) string {
	eol := "\n"
	if strings.Contains(existing, "\r\n") {
		eol = "\r\n"
	}
	section := strings.ReplaceAll(claudeSection, "\n", eol)
	if strings.TrimPrefix(existing, "\uFEFF") == "" {
		return section
	}
	return strings.Repeat(eol, 2-trailingLineBreaks(existing, 2)) + section
}

// trailingLineBreaks counts the line breaks, LF or CRLF, text ends with, up to limit.
func trailingLineBreaks(text string, limit int) int {
	count := 0
	for count < limit && strings.HasSuffix(text, "\n") {
		text = strings.TrimSuffix(strings.TrimSuffix(text, "\n"), "\r")
		count++
	}
	return count
}

// hasClaudeSectionHeading reports whether text holds Tick's heading on a line of
// its own, ignoring a leading byte order mark and trailing whitespace or CR.
func hasClaudeSectionHeading(text string) bool {
	for line := range strings.SplitSeq(strings.TrimPrefix(text, "\uFEFF"), "\n") {
		if strings.TrimRight(line, " \t\r") == claudeSectionHeading {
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
