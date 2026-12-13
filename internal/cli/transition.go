package cli

import (
	"fmt"
	"slices"

	"github.com/leeovery/tick/internal/task"
)

// RunTransition executes a status transition command (start, done, cancel, reopen).
// It resolves the task ID (supporting partial prefixes), looks up the task, applies the
// transition and any cascading status changes, persists all changes atomically, and
// outputs the result via the Formatter. Every argument is positional, so the
// post-marker literals follow the flag half in order.
func RunTransition(in TransitionInput) error {
	args := in.positional()
	if len(args) == 0 {
		return missingArgument("task ID is required", fmt.Sprintf("tick %s <id>", in.Action))
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	id, err := store.ResolveID(args[0])
	if err != nil {
		return err
	}

	var cascadeResult *CascadeResult

	err = store.Mutate(func(tasks []task.Task) ([]task.Task, error) {
		i, found := task.Find(tasks, id)
		if !found {
			return nil, task.NotFound(id)
		}
		r, c, mutErr := task.ApplyUserTransition(tasks, &tasks[i], in.Action, in.Now())
		if mutErr != nil {
			return nil, mutErr
		}
		cr := buildCascadeResult(id, tasks[i].Title, r, c, tasks)
		cascadeResult = &cr
		return tasks, nil
	})
	if err != nil {
		return err
	}

	if in.Format.Quiet {
		return nil
	}

	return outputStatusChanges(in.Stdout, in.Formatter, *cascadeResult)
}

// buildCascadeResult constructs a CascadeResult from the primary transition, cascade
// changes, and the full task list. It populates ParentID on each cascade entry from the
// task's Parent field.
func buildCascadeResult(id task.ID, title string, result task.TransitionResult, cascades []task.CascadeChange, tasks []task.Task) CascadeResult {
	cr := CascadeResult{
		TaskID:      string(id),
		TaskTitle:   title,
		OldStatus:   string(result.OldStatus),
		NewStatus:   string(result.NewStatus),
		PrimaryAuto: result.Auto,
	}

	// Detect upward cascade: if any cascaded task is the primary task's parent,
	// the cascade went upward (child start triggers parent/grandparent start).
	var primaryParent task.ID
	if i, found := task.Find(tasks, id); found {
		primaryParent = tasks[i].Parent
	}
	isUpward := slices.ContainsFunc(cascades, func(c task.CascadeChange) bool {
		return c.Task.ID == primaryParent
	})

	for _, c := range cascades {
		parentID := c.Task.Parent
		if isUpward {
			// Upward cascades render flat: all entries are roots relative to the primary task.
			parentID = id
		}
		cr.Cascaded = append(cr.Cascaded, CascadeEntry{
			ID:        string(c.Task.ID),
			Title:     c.Task.Title,
			ParentID:  string(parentID),
			OldStatus: string(c.OldStatus),
			NewStatus: string(c.NewStatus),
		})
	}

	return cr
}

// statusChangeSet accumulates status changes keyed by task ID, collapsing repeat
// movements of one task into a single row reading from its first From to its last To.
// Each change's ID is a task's, as the store holds it, so equal IDs name one task.
type statusChangeSet struct {
	order []string
	byID  map[string]StatusChange
}

// add merges a change into any change already held for the same task, so a task moved
// twice reads from the status it held first to the status it holds last.
func (s *statusChangeSet) add(c StatusChange) {
	key := c.ID
	stored, seen := s.byID[key]
	if !seen {
		if s.byID == nil {
			s.byID = make(map[string]StatusChange)
		}
		s.order = append(s.order, key)
		s.byID[key] = c
		return
	}
	stored.To = c.To
	if stored.Title == "" {
		stored.Title = c.Title
	}
	stored.Auto = stored.Auto && c.Auto
	s.byID[key] = stored
}

// rows returns the accumulated changes in first-seen order, dropping any task that
// ends where it started. Never nil, so JSON renders [] rather than null.
func (s *statusChangeSet) rows() []StatusChange {
	rows := make([]StatusChange, 0, len(s.order))
	for _, key := range s.order {
		if c := s.byID[key]; c.From != c.To {
			rows = append(rows, c)
		}
	}
	return rows
}

// mergeStatusChanges collapses the rows of several blocks into one set in which each
// task appears at most once. Rows hold only copied values, so blocks built inside a
// Mutate closure can be merged after it returns.
func mergeStatusChanges(blocks ...CascadeResult) []StatusChange {
	var set statusChangeSet
	for _, b := range blocks {
		for _, c := range b.Changed() {
			set.add(c)
		}
	}
	return set.rows()
}
