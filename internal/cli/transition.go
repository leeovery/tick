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
		cr := buildCascadeResult(task.NewCascade(&tasks[i], r, c))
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

// buildCascadeResult renders c as a CascadeResult. A cascade that went up from
// the primary task, reaching its parent, renders flat: every entry a root under
// the primary task.
func buildCascadeResult(c task.Cascade) CascadeResult {
	cr := CascadeResult{
		TaskID:      string(c.ID),
		TaskTitle:   c.Title,
		OldStatus:   string(c.From),
		NewStatus:   string(c.To),
		PrimaryAuto: c.Auto,
	}
	isUpward := slices.ContainsFunc(c.Cascaded, func(cc task.Change) bool {
		return cc.ID == c.Parent
	})
	for _, cc := range c.Cascaded {
		parentID := cc.Parent
		if isUpward {
			parentID = c.ID
		}
		cr.Cascaded = append(cr.Cascaded, CascadeEntry{
			ID:        string(cc.ID),
			Title:     cc.Title,
			ParentID:  string(parentID),
			OldStatus: string(cc.From),
			NewStatus: string(cc.To),
		})
	}
	return cr
}

// statusChangesOf is the status changes outcome renders, one block per cascade.
func statusChangesOf(outcome task.Outcome) *StatusChanges {
	changes := &StatusChanges{}
	for _, c := range outcome.Cascades {
		changes.Blocks = append(changes.Blocks, buildCascadeResult(c))
	}
	return changes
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
