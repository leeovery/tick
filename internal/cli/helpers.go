package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

// outputMutationResult handles post-mutation output for the commands that render a task
// detail, to in's stdout in in's format. In quiet mode it prints only the task ID; otherwise
// it asks the store for the task's detail and formats it via in's Formatter. A nil changes
// leaves the document without a changed section. It reports a write that stands, so an
// interrupt doesn't cut it short: a caller told nothing of a write that landed would make
// it again. Only its wait for the lock is bounded, by the store's lock timeout; a second
// interrupt still ends the process.
func outputMutationResult(ctx context.Context, in Input, store *storage.Store, id task.ID, changes *StatusChanges) error {
	if in.Format.Quiet {
		return printLine(in.Stdout, string(id))
	}

	d, err := store.Detail(context.WithoutCancel(ctx), id.Partial())
	if err != nil {
		return err
	}

	detail := TaskDetail{Detail: d, Changes: changes}
	document, err := in.Formatter.FormatTaskDetail(detail)
	err = refusalFix(refusalAfterSave(err, string(id)), "tick show "+string(id)+" --json")
	return printDocument(in.Stdout, document, err)
}

// parseOrdinal reads a count, index or position named what from s, refusing
// anything but an integer of 1 or more.
func parseOrdinal(what, s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return 0, ordinalError(what, s)
	}
	return n, nil
}

// ordinalError is parseOrdinal's refusal of s as the count, index or position
// named what.
func ordinalError(what, s string) error {
	return fmt.Errorf("invalid %s %q: must be an integer of 1 or more", what, s)
}

// printDocument writes a rendered document to stdout, or returns the error that
// refused it and leaves stdout untouched.
func printDocument(stdout io.Writer, document string, err error) error {
	if err != nil {
		return err
	}
	return printLine(stdout, document)
}

// printLine writes line and a newline to stdout, returning the error of a failed
// write so output cut short never passes for success.
func printLine(stdout io.Writer, line string) error {
	_, err := fmt.Fprintln(stdout, line)
	return err
}

// printText writes text, which carries its own line endings, to stdout,
// returning the error of a failed write.
func printText(stdout io.Writer, text string) error {
	_, err := io.WriteString(stdout, text)
	return err
}

// openStore discovers the .tick directory from the given dir and opens a Store.
// Callers must defer store.Close() themselves since Go defers are scope-bound.
func openStore(dir string, fc FormatConfig) (*storage.Store, error) {
	tickDir, err := locateTickDir(dir, fc.Logger)
	if err != nil {
		return nil, err
	}
	return storage.NewStore(tickDir, storeOpts(fc)...)
}

// locateTickDir discovers the .tick directory from the given dir and names it through
// logger, which may be nil.
func locateTickDir(dir string, logger *VerboseLogger) (string, error) {
	tickDir, err := DiscoverTickDir(dir)
	if err != nil {
		return "", err
	}
	logger.Log("using " + tickDir)
	return tickDir, nil
}

// parseCommaSeparatedIDs splits a comma-separated string of task IDs,
// trims whitespace, and filters empty values.
// Does not resolve them to full IDs: callers read them through task.ParsePartialIDs.
func parseCommaSeparatedIDs(s string) []string {
	var ids []string
	for part := range strings.SplitSeq(s, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			ids = append(ids, trimmed)
		}
	}
	return ids
}

// validateTypeFlag normalizes the type value, checks it is non-empty, and parses
// it as a task type. An empty value's error carries emptyFix.
func validateTypeFlag(value, emptyFix string) (task.Type, error) {
	normalized := task.NormalizeType(value)
	if err := task.ValidateTypeNotEmpty(normalized); err != nil {
		return "", withFix(err, emptyFix)
	}
	return task.ParseType(normalized)
}

// validateTagsFlag deduplicates tags, checks the result is non-empty, with
// emptyFix as the fix when it is, and validates all tag values. Returns the
// deduplicated slice or an error.
func validateTagsFlag(tags []string, emptyFix string) ([]string, error) {
	deduped := task.DeduplicateTags(tags)
	if len(deduped) == 0 {
		return nil, withFix(errors.New("--tags cannot be empty"), emptyFix)
	}
	if err := task.ValidateTags(deduped); err != nil {
		return nil, err
	}
	return deduped, nil
}

// validateRefsFlag deduplicates refs, checks the result is non-empty, with
// emptyFix as the fix when it is, and validates all ref values. Returns the
// deduplicated slice or an error.
func validateRefsFlag(refs []string, emptyFix string) ([]string, error) {
	deduped := task.DeduplicateRefs(refs)
	if len(deduped) == 0 {
		return nil, withFix(errors.New("--refs cannot be empty"), emptyFix)
	}
	if err := task.ValidateRefs(deduped); err != nil {
		return nil, err
	}
	return deduped, nil
}

// outputStatusChanges prints the status changes a transition saved, through
// fmtr.
func outputStatusChanges(stdout io.Writer, fmtr Formatter, cr CascadeResult) error {
	document, err := fmtr.FormatCascadeTransition(cr)
	return printDocument(stdout, document, refusedTaskFix(refusalAfterSave(err, cr.TaskID)))
}
