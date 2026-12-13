package task

import (
	"fmt"
	"slices"
	"time"
)

// ensureExists refuses, with NotFound, the first of ids that names no task.
func ensureExists(tasks []Task, ids []ID) error {
	for _, id := range ids {
		if _, found := Find(tasks, id); !found {
			return NotFound(id)
		}
	}
	return nil
}

// attachParent checks that child may become a child of parent: parent is
// another task, one that exists and is not cancelled (Rule 7). A done parent is
// reopened (Rule 6), and its reopen is returned; a parent left as it was
// returns none.
func attachParent(tasks []Task, child, parent ID, now time.Time) ([]Cascade, error) {
	if parent == child {
		return nil, fmt.Errorf("task %s cannot be its own parent", child)
	}
	i, found := Find(tasks, parent)
	if !found {
		return nil, NotFound(parent)
	}
	if err := ValidateAddChild(&tasks[i]); err != nil {
		return nil, err
	}
	if tasks[i].Status != StatusDone {
		return nil, nil
	}
	return applySystem(tasks, i, ActionReopen, now)
}

// completeParent auto-completes parent once its last live child has left it
// (Rule 3), returning the completion; a parent left as it was returns none.
func completeParent(tasks []Task, parent ID, now time.Time) ([]Cascade, error) {
	action, complete := EvaluateParentCompletion(tasks, parent)
	if !complete {
		return nil, nil
	}
	i, _ := Find(tasks, parent)
	return applySystem(tasks, i, action, now)
}

// applySystem applies action to tasks[i] as a system transition, returning it
// and its cascades as one Cascade.
func applySystem(tasks []Task, i int, action Action, now time.Time) ([]Cascade, error) {
	result, cascades, err := ApplySystemTransition(tasks, &tasks[i], action, now)
	if err != nil {
		return nil, err
	}
	return []Cascade{NewCascade(&tasks[i], result, cascades)}, nil
}

// applyBlocks makes blocker a blocker of each task blocked names, stamping each
// it changes with now, and passing over a task blocker already blocks.
func applyBlocks(tasks []Task, blocker ID, blocked []ID, now time.Time) {
	for _, id := range blocked {
		i, found := Find(tasks, id)
		if !found || slices.Contains(tasks[i].BlockedBy, blocker) {
			continue
		}
		tasks[i].BlockedBy = append(tasks[i].BlockedBy, blocker)
		tasks[i].Updated = now
	}
}

// ensureDeps checks, through ValidateAddDep, each dependency of id on one of
// blockers.
func ensureDeps(tasks []Task, id ID, blockers []ID) error {
	for _, blocker := range blockers {
		if err := ValidateAddDep(tasks, id, blocker); err != nil {
			return err
		}
	}
	return nil
}

// ensureBlocks checks, through ValidateAddDep, blocker's dependency of each of
// blocked on it.
func ensureBlocks(tasks []Task, blocker ID, blocked []ID) error {
	for _, id := range blocked {
		if err := ValidateAddDep(tasks, id, blocker); err != nil {
			return err
		}
	}
	return nil
}
