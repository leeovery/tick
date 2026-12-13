package task

// TransitionResult holds the old and new status after a successful transition.
// Auto carries the same flag as the transition's TransitionRecord: false when the
// caller asked for the change, true when the system produced it.
type TransitionResult struct {
	OldStatus Status
	NewStatus Status
	Auto      bool
}
