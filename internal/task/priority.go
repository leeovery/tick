package task

import (
	"fmt"
	"strconv"
)

// Priority is how urgent a task is, from PriorityMin, the most urgent, to
// PriorityMax.
type Priority int

const (
	// PriorityMin is the most urgent priority.
	PriorityMin Priority = 0
	// PriorityMax is the least urgent priority.
	PriorityMax Priority = 4
	// PriorityDefault is the priority a task is created with when none is given.
	PriorityDefault Priority = 2
)

// Valid reports whether p lies between PriorityMin and PriorityMax.
func (p Priority) Valid() bool {
	return p >= PriorityMin && p <= PriorityMax
}

// ParsePriority reads a priority from its decimal form, and refuses any value
// that isn't an integer from PriorityMin to PriorityMax.
func ParsePriority(s string) (Priority, error) {
	n, err := strconv.Atoi(s)
	if err != nil || !Priority(n).Valid() {
		return 0, fmt.Errorf("invalid priority %q: must be an integer from %d to %d", s, PriorityMin, PriorityMax)
	}
	return Priority(n), nil
}
