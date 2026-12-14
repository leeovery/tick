package task

import (
	"fmt"
	"slices"
	"time"
)

// ensureCanAdopt checks that child may become a child of parent: parent is
// another task, not one of child's descendants, and not cancelled (Rule 7). A
// done parent must be one its reopen (Rule 6) may reopen.
func ensureCanAdopt(tasks []Task, child, parent ID) error {
	if parent == child {
		return fmt.Errorf("task %s cannot be its own parent", child)
	}
	if isAncestor(tasks, child, parent) {
		return fmt.Errorf("task %s cannot be a child of its own descendant %s", child, parent)
	}
	i, _ := Find(tasks, parent)
	if err := ValidateAddChild(&tasks[i]); err != nil {
		return err
	}
	if tasks[i].Status == StatusDone {
		return ensureReopenable(tasks, &tasks[i])
	}
	return nil
}

// isAncestor reports whether ancestor lies up id's parent chain.
func isAncestor(tasks []Task, ancestor, id ID) bool {
	i, found := Find(tasks, id)
	if !found {
		return false
	}
	for t := range ancestors(tasks, &tasks[i]) {
		if t.ID == ancestor {
			return true
		}
	}
	return false
}

// reopenParent reopens parent when it is done (Rule 6), returning the reopen;
// a parent left as it was returns none. ensureCanAdopt has checked the reopen
// may run.
func reopenParent(tasks []Task, parent ID, now time.Time) ([]Cascade, error) {
	i, _ := Find(tasks, parent)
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

// withBlocks returns a copy of tasks in which blocker blocks each task blocked
// names, each it changes stamped with now; a task blocker already blocks is
// passed over. tasks itself is left as it was.
func withBlocks(tasks []Task, blocker ID, blocked []ID, now time.Time) []Task {
	planned := slices.Clone(tasks)
	for _, id := range blocked {
		i, found := Find(planned, id)
		if !found || slices.Contains(planned[i].BlockedBy, blocker) {
			continue
		}
		planned[i].BlockedBy = append(slices.Clone(planned[i].BlockedBy), blocker)
		planned[i].Updated = now
	}
	return planned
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

// ensureBlocks checks, through ValidateAddDep, the dependency of each of
// blocked on blocker.
func ensureBlocks(tasks []Task, blocker ID, blocked []ID) error {
	for _, id := range blocked {
		if err := ValidateAddDep(tasks, id, blocker); err != nil {
			return err
		}
	}
	return nil
}
