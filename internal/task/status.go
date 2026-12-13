package task

import (
	"fmt"
	"slices"
)

// Status represents the lifecycle state of a task. It's stored, so each value
// is its stored form. The store loads a status outside the four as it is, for
// doctor to report, so a method's line after its switch answers for one.
type Status string

const (
	// StatusOpen indicates a task that has not been started.
	StatusOpen Status = "open"
	// StatusInProgress indicates a task currently being worked on.
	StatusInProgress Status = "in_progress"
	// StatusDone indicates a task completed successfully.
	StatusDone Status = "done"
	// StatusCancelled indicates a task closed without completion.
	StatusCancelled Status = "cancelled"
)

// Statuses returns the four statuses a task can hold, in lifecycle order.
func Statuses() []Status {
	return []Status{StatusOpen, StatusInProgress, StatusDone, StatusCancelled}
}

// ParseStatus reads a status from its stored form, and refuses any other string.
func ParseStatus(s string) (Status, error) {
	if st := Status(s); st.Valid() {
		return st, nil
	}
	return "", fmt.Errorf("invalid status '%s': must be one of %s", s, JoinValues(Statuses(), ", ", ", "))
}

// Valid reports whether s is one of the four statuses Statuses returns.
func (s Status) Valid() bool {
	return slices.Contains(Statuses(), s)
}

// IsTerminal reports whether s closes a task: done or cancelled. A status
// outside the four is not terminal.
func (s Status) IsTerminal() bool {
	switch s {
	case StatusDone, StatusCancelled:
		return true
	case StatusOpen, StatusInProgress:
		return false
	}
	return false
}

// IsLive reports whether s leaves a task live: open or in progress. A status
// outside the four is not live, so it is neither live nor terminal.
func (s Status) IsLive() bool {
	switch s {
	case StatusOpen, StatusInProgress:
		return true
	case StatusDone, StatusCancelled:
		return false
	}
	return false
}
