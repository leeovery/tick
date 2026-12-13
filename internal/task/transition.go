package task

import "slices"

// TransitionResult holds the old and new status after a successful transition.
// Auto carries the same flag as the transition's TransitionRecord: false when the
// caller asked for the change, true when the system produced it.
type TransitionResult struct {
	OldStatus Status
	NewStatus Status
	Auto      bool
}

// statusIn checks whether s is contained in the given slice of statuses.
func statusIn(s Status, statuses []Status) bool {
	return slices.Contains(statuses, s)
}
