package task

// CancelledTaskError is a change refused because the task ID is cancelled: a
// cancelled task takes no child and blocks no task, and a task under one
// can't reopen. Reopening ID lifts it.
type CancelledTaskError struct {
	ID      ID
	message string
}

func (e *CancelledTaskError) Error() string { return e.message }

// cancelledTask is the refusal, reading message, that the cancelled task id
// stands in the way of.
func cancelledTask(message string, id ID) error {
	return &CancelledTaskError{ID: id, message: message}
}
