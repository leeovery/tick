package cli

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

// outputMutationResult handles post-mutation output for the commands that render a task
// detail. In quiet mode it prints only the task ID; otherwise it queries the full task
// detail from the store and formats it via the Formatter. A nil changes leaves the
// document without a changed section.
func outputMutationResult(store *storage.Store, id string, fc FormatConfig, fmtr Formatter, stdout io.Writer, changes *StatusChanges) error {
	if fc.Quiet {
		return printLine(stdout, id)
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
// Does not normalize to full IDs — callers resolve via store.ResolveID.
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

// validateTypeFlag normalizes the type value, checks it is non-empty, and validates
// it against the allowed type set. Returns the normalized value or an error.
func validateTypeFlag(value string) (string, error) {
	normalized := task.NormalizeType(value)
	if err := task.ValidateTypeNotEmpty(normalized); err != nil {
		return "", err
	}
	if err := task.ValidateType(normalized); err != nil {
		return "", err
	}
	return normalized, nil
}

// validateTagsFlag deduplicates tags, checks the result is non-empty (using emptyErr
// as the error message), and validates all tag values. Returns the deduplicated slice
// or an error.
func validateTagsFlag(tags []string, emptyErr string) ([]string, error) {
	deduped := task.DeduplicateTags(tags)
	if len(deduped) == 0 {
		return nil, fmt.Errorf("%s", emptyErr)
	}
	if err := task.ValidateTags(deduped); err != nil {
		return nil, err
	}
	return deduped, nil
}

// validateRefsFlag deduplicates refs, checks the result is non-empty (using emptyErr
// as the error message), and validates all ref values. Returns the deduplicated slice
// or an error.
func validateRefsFlag(refs []string, emptyErr string) ([]string, error) {
	deduped := task.DeduplicateRefs(refs)
	if len(deduped) == 0 {
		return nil, fmt.Errorf("%s", emptyErr)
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
// triggers a reopen cascade (Rule 6). Returns the transition result, cascade changes,
// whether a reopen occurred, and any error.
func validateAndReopenParent(tasks []task.Task, parentID string, sm *task.StateMachine) (task.TransitionResult, []task.CascadeChange, bool, error) {
	normalizedParent := task.NormalizeID(parentID)
	for i := range tasks {
		if task.NormalizeID(tasks[i].ID) != normalizedParent {
			continue
		}
		if err := sm.ValidateAddChild(&tasks[i]); err != nil {
			return task.TransitionResult{}, nil, false, err
		}
		if tasks[i].Status == task.StatusDone {
			r, c, err := sm.ApplySystemTransition(tasks, &tasks[i], "reopen")
			if err != nil {
				return task.TransitionResult{}, nil, false, err
			}
			return r, c, true, nil
		}
		return task.TransitionResult{}, nil, false, nil
	}
	return task.TransitionResult{}, nil, false, nil
}

// applyBlocks iterates tasks and for each task whose ID appears in blockIDs,
// appends sourceID to its BlockedBy slice and sets its Updated timestamp.
// Skips the append if sourceID is already present in BlockedBy.
func applyBlocks(tasks []task.Task, sourceID string, blockIDs []string, now time.Time) {
	for i := range tasks {
		for _, blockID := range blockIDs {
			if task.NormalizeID(tasks[i].ID) == task.NormalizeID(blockID) {
				alreadyPresent := false
				for _, dep := range tasks[i].BlockedBy {
					if task.NormalizeID(dep) == task.NormalizeID(sourceID) {
						alreadyPresent = true
						break
					}
				}
				if !alreadyPresent {
					tasks[i].BlockedBy = append(tasks[i].BlockedBy, sourceID)
					tasks[i].Updated = now
				}
			}
		}
	}
}
