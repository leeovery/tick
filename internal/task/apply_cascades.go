package task

import (
	"slices"
	"time"
)

// ApplyUserTransition applies a user-initiated transition to target and processes all
// resulting cascades. The primary target's TransitionRecord is recorded with Auto: false
// since the user explicitly requested this transition. Cascade transitions are always
// recorded with Auto: true.
func ApplyUserTransition(tasks []Task, target *Task, action Action, now time.Time) (TransitionResult, []CascadeChange, error) {
	return applyWithCascades(tasks, target, action, false, now)
}

// ApplySystemTransition applies a system-initiated transition to target and processes all
// resulting cascades. The primary target's TransitionRecord is recorded with Auto: true
// since this transition was triggered automatically (e.g., Rule 6 parent reopen, Rule 3
// auto-completion). Cascade transitions are always recorded with Auto: true.
func ApplySystemTransition(tasks []Task, target *Task, action Action, now time.Time) (TransitionResult, []CascadeChange, error) {
	return applyWithCascades(tasks, target, action, true, now)
}

// applyWithCascades applies a primary transition to target, then processes all resulting
// cascades via a queue until no further cascades are produced. Every change is stamped
// with now. Each cascaded task is mutated in-place and receives a TransitionRecord with
// Auto: true. The primary task receives a TransitionRecord with Auto set to the provided
// auto parameter.
//
// target must be a pointer to an element within the tasks slice (not a separate copy),
// so that mutations are visible both through the pointer and through the slice.
//
// A seen-map keyed by normalized task ID prevents duplicate processing. The target task
// is pre-seeded in the seen-map so it cannot be re-processed by cascades.
//
// Returns the primary TransitionResult, the full list of applied CascadeChanges, and any error.
// On error (invalid primary transition), no tasks are mutated.
func applyWithCascades(tasks []Task, target *Task, action Action, auto bool, now time.Time) (TransitionResult, []CascadeChange, error) {
	// Rule 9: block reopen if direct parent is cancelled.
	if action == ActionReopen && target.Parent != "" {
		if i, found := Find(tasks, target.Parent); found && tasks[i].Status == StatusCancelled {
			return TransitionResult{}, nil, reopenFirst("cannot reopen task under cancelled parent", tasks[i].ID)
		}
	}

	result, err := transition(target, action, now)
	if err != nil {
		return TransitionResult{}, nil, err
	}

	result.Auto = auto
	target.Transitions = append(target.Transitions, TransitionRecord{
		From: result.OldStatus,
		To:   result.NewStatus,
		At:   target.Updated,
		Auto: result.Auto,
	})

	// Build a taskMap so we can look up the slice-backed pointer for Cascades calls.
	taskMap := buildTaskMap(tasks)
	targetInSlice := taskMap[NormalizeID(target.ID)]

	initialCascades := Cascades(tasks, targetInSlice, action)

	queue := slices.Clone(initialCascades)

	seen := make(map[string]bool)
	seen[NormalizeID(target.ID)] = true

	var results []CascadeChange

	for len(queue) > 0 {
		change := queue[0]
		queue = queue[1:]

		nid := NormalizeID(change.Task.ID)
		if seen[nid] {
			continue
		}
		seen[nid] = true

		cResult, cErr := transition(change.Task, change.Action, now)
		if cErr != nil {
			// Cascade transitions should always be valid given the rules, but skip if not.
			continue
		}

		change.Task.Transitions = append(change.Task.Transitions, TransitionRecord{
			From: cResult.OldStatus,
			To:   cResult.NewStatus,
			At:   change.Task.Updated,
			Auto: true,
		})

		results = append(results, change)

		// Use the pointer from the tasks slice (via taskMap) for correct ancestry walking.
		changedInSlice := taskMap[nid]
		further := Cascades(tasks, changedInSlice, change.Action)
		queue = append(queue, further...)
	}

	return result, results, nil
}
