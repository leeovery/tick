package task

import "fmt"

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

// ValidatePriority checks that p lies between PriorityMin and PriorityMax.
func ValidatePriority(p Priority) error {
	if !p.Valid() {
		return fmt.Errorf("priority must be between %d and %d, got %d", PriorityMin, PriorityMax, p)
	}
	return nil
}
