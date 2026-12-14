package task

// The in-package task builder and its options, exported to twin_test.go so it
// can hold newTask to tasktest.New: package task's tests can't import tasktest.
type TwinOption = taskOption

var (
	TwinBuilt      = built
	TwinNew        = newTask
	TwinInProgress = inProgress
	TwinDone       = done
	TwinCancelled  = cancelled
	TwinInStatus   = inStatus
	TwinTitled     = titled
	TwinChildOf    = childOf
	TwinBlockedBy  = blockedBy
	TwinSequenced  = sequenced
	TwinCreatedAt  = createdAt
	TwinUpdatedAt  = updatedAt
	TwinClosedAt   = closedAt
)
