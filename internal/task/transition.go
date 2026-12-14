package task

import "time"

// TransitionResult holds the old and new status after a successful transition.
// Auto carries the same flag as the transition's TransitionRecord: false when the
// caller asked for the change, true when the system produced it.
type TransitionResult struct {
	OldStatus Status
	NewStatus Status
	Auto      bool
}

// TransitionInput is what Transition moves: the task, as typed, the action
// asked for, and the time of the move.
type TransitionInput struct {
	ID     PartialID
	Action Action
	Now    time.Time
}

// Transition applies in.Action to the task in.ID names, resolved through
// ResolveID, as ApplyUserTransition applies it, cascades and all, and returns
// the new tasks and the transition, leaving tasks as they were. A status the
// action doesn't move from, and a reopen under a cancelled ancestor, are
// refused.
func Transition(tasks []Task, in TransitionInput) ([]Task, Cascade, error) {
	id, err := ResolveID(tasks, in.ID)
	if err != nil {
		return nil, Cascade{}, err
	}

	planned := cloneTasks(tasks)
	i, _ := Find(planned, id)
	result, cascades, err := ApplyUserTransition(planned, &planned[i], in.Action, in.Now)
	if err != nil {
		return nil, Cascade{}, err
	}
	return planned, NewCascade(&planned[i], result, cascades), nil
}
