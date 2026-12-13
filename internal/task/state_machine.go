package task

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// transitionRule defines a valid status transition: the set of valid source
// statuses, the target, and the verb a refusal of it reads with.
type transitionRule struct {
	from []Status
	to   Status
	verb string
}

// transitions maps each action to its transition rule.
var transitions = map[Action]transitionRule{
	ActionStart:  {from: []Status{StatusOpen}, to: StatusInProgress, verb: "start"},
	ActionDone:   {from: []Status{StatusOpen, StatusInProgress}, to: StatusDone, verb: "complete"},
	ActionCancel: {from: []Status{StatusOpen, StatusInProgress}, to: StatusCancelled, verb: "cancel"},
	ActionReopen: {from: []Status{StatusDone, StatusCancelled}, to: StatusOpen, verb: "reopen"},
}

// transition applies a status transition to the given task by action, stamped
// with now. It records no history: ApplyUserTransition and ApplySystemTransition
// are the only ways a status changes.
//
// On success, the task's Status, Updated, and Closed fields are mutated in place,
// and a TransitionResult is returned with the old and new status.
//
// On failure (the task's status doesn't allow the action), the task is not
// modified and an error is returned. action is one of the four Action
// constants: ParseAction is the one way in from text.
func transition(t *Task, action Action, now time.Time) (TransitionResult, error) {
	rule := transitions[action]
	if !slices.Contains(rule.from, t.Status) {
		return TransitionResult{}, fmt.Errorf(
			"cannot %s task %s — status is '%s'",
			rule.verb, t.ID, t.Status,
		)
	}

	oldStatus := t.Status

	t.Status = rule.to
	t.Updated = now

	if rule.to.IsTerminal() {
		t.Closed = &now
	} else if rule.to == StatusOpen {
		t.Closed = nil
	}

	return TransitionResult{
		OldStatus: oldStatus,
		NewStatus: rule.to,
	}, nil
}

// ValidateAddChild checks whether a child task can be added to the given parent.
// It returns an error if the parent is cancelled (Rule 7); nil otherwise.
// Note: the done-parent reopen (Rule 6) is the caller's responsibility.
func ValidateAddChild(parent *Task) error {
	if parent.Status == StatusCancelled {
		return reopenFirst("cannot add child to cancelled task", parent.ID)
	}
	return nil
}

// ValidateAddDep checks that adding blockerID as a blocker of taskID
// does not create a circular dependency or a child-blocked-by-parent relationship.
// It takes the full task list to build a dependency graph for cycle detection.
// All ID comparisons are case-insensitive via NormalizeID.
func ValidateAddDep(tasks []Task, taskID, blockerID string) error {
	taskID = NormalizeID(taskID)
	blockerID = NormalizeID(blockerID)

	// Rule 8: reject dependency on a cancelled blocker.
	if i, found := Find(tasks, blockerID); found && tasks[i].Status == StatusCancelled {
		return reopenFirst("cannot add dependency on cancelled task", blockerID)
	}

	if err := validateChildBlockedByParent(tasks, taskID, blockerID); err != nil {
		return err
	}

	return detectCycle(tasks, taskID, blockerID)
}

// validateChildBlockedByParent rejects a dependency where a child task would be
// blocked by its own parent, which creates a deadlock with the leaf-only ready rule.
func validateChildBlockedByParent(tasks []Task, taskID, blockerID string) error {
	i, found := Find(tasks, taskID)
	if !found || blockerID == "" || !SameID(tasks[i].Parent, blockerID) {
		return nil
	}
	return fmt.Errorf(
		"cannot add dependency - %s cannot be blocked by its parent %s (would create unworkable task due to leaf-only ready rule)",
		taskID, blockerID,
	)
}

// detectCycle performs DFS from blockerID following blocked_by edges to
// determine if taskID is reachable. If so, a cycle would be created, and the
// error names its full path. Both IDs arrive normalized and the graph is built
// from normalized IDs, so the path prints lower-cased whatever case the store
// holds, as every printed ID is.
func detectCycle(tasks []Task, taskID, blockerID string) error {
	if taskID == blockerID {
		return fmt.Errorf(
			"cannot add dependency - creates cycle: %s → %s",
			taskID, taskID,
		)
	}

	blockedByMap := make(map[string][]string, len(tasks))
	for i := range tasks {
		if len(tasks[i].BlockedBy) == 0 {
			continue
		}
		deps := make([]string, len(tasks[i].BlockedBy))
		for j, dep := range tasks[i].BlockedBy {
			deps[j] = NormalizeID(dep)
		}
		blockedByMap[NormalizeID(tasks[i].ID)] = deps
	}

	visited := make(map[string]bool)
	path := []string{taskID, blockerID}
	if !dfs(blockerID, taskID, blockedByMap, visited, &path) {
		return nil
	}
	return fmt.Errorf(
		"cannot add dependency - creates cycle: %s",
		strings.Join(path, " → "),
	)
}

// dfs performs depth-first search from current following blocked_by edges,
// looking for target. It tracks the path for error reporting.
func dfs(current, target string, blockedByMap map[string][]string, visited map[string]bool, path *[]string) bool {
	if current == target {
		return true
	}

	if visited[current] {
		return false
	}
	visited[current] = true

	for _, dep := range blockedByMap[current] {
		*path = append(*path, dep)
		if dfs(dep, target, blockedByMap, visited, path) {
			return true
		}
		*path = (*path)[:len(*path)-1]
	}

	return false
}
