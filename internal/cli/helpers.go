package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

// outputMutationResult handles post-mutation output for the commands that render a task
// detail. In quiet mode it prints only the task ID; otherwise it queries the full task
// detail from the store and formats it via the Formatter. A nil changes leaves the
// document without a changed section.
func outputMutationResult(store *storage.Store, id task.ID, fc FormatConfig, fmtr Formatter, stdout io.Writer, changes *StatusChanges) error {
	if fc.Quiet {
		return printLine(stdout, string(id))
	}

	data, err := queryShowData(store, id)
	if err != nil {
		return err
	}

	detail := showDataToTaskDetail(data)
	detail.Changes = changes
	document, err := fmtr.FormatTaskDetail(detail)
	return printDocument(stdout, document, err)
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

// referencedNotFound is task.NotFound for an ID the flag named.
func referencedNotFound(id task.ID, flag string) error {
	return fmt.Errorf("%w (referenced in %s)", task.NotFound(id), flag)
}

// idsOf returns the set of the IDs tasks hold.
func idsOf(tasks []task.Task) map[task.ID]bool {
	ids := make(map[task.ID]bool, len(tasks))
	for i := range tasks {
		ids[tasks[i].ID] = true
	}
	return ids
}

// resolveIDs resolves each of inputs, as typed, to the ID of the task it names,
// in order. No inputs resolve to nil.
func resolveIDs(store *storage.Store, inputs []string) ([]task.ID, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	ids := make([]task.ID, len(inputs))
	for i, input := range inputs {
		id, err := store.ResolveID(input)
		if err != nil {
			return nil, err
		}
		ids[i] = id
	}
	return ids, nil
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
// trims whitespace, lowercases, and filters empty values.
// Does not resolve them to full IDs: callers resolve them through resolveIDs.
func parseCommaSeparatedIDs(s string) []string {
	var ids []string
	for part := range strings.SplitSeq(s, ",") {
		trimmed := strings.ToLower(strings.TrimSpace(part))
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

func outputStatusChanges(stdout io.Writer, fmtr Formatter, cr CascadeResult) error {
	document, err := fmtr.FormatCascadeTransition(cr)
	return printDocument(stdout, document, err)
}

// validateAndReopenParent finds the parent task in tasks by parentID, validates that
// a child can be added (Rule 7: blocks cancelled parent), and if the parent is done,
// triggers a reopen cascade (Rule 6). It returns the reopen's cascade result, built
// while the tasks slice is valid, or nil when the parent was not reopened.
func validateAndReopenParent(tasks []task.Task, parentID task.ID, now time.Time) (*CascadeResult, error) {
	i, found := task.Find(tasks, parentID)
	if !found {
		return nil, nil
	}
	if err := task.ValidateAddChild(&tasks[i]); err != nil {
		return nil, err
	}
	if tasks[i].Status != task.StatusDone {
		return nil, nil
	}
	r, c, err := task.ApplySystemTransition(tasks, &tasks[i], task.ActionReopen, now)
	if err != nil {
		return nil, err
	}
	cr := buildCascadeResult(tasks[i].ID, tasks[i].Title, r, c, tasks)
	return &cr, nil
}

// applyBlocks appends sourceID to the BlockedBy of each task named in blockIDs and
// sets its Updated timestamp, skipping a task already blocked by sourceID.
func applyBlocks(tasks []task.Task, sourceID task.ID, blockIDs []task.ID, now time.Time) {
	for _, blockID := range blockIDs {
		i, found := task.Find(tasks, blockID)
		if !found || slices.Contains(tasks[i].BlockedBy, sourceID) {
			continue
		}
		tasks[i].BlockedBy = append(tasks[i].BlockedBy, sourceID)
		tasks[i].Updated = now
	}
}
