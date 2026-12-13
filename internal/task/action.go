package task

import "fmt"

// Action is a status change a person can ask for, named as its command is.
// It's held in memory only, but its values are the command names, so a
// command parses straight into one.
type Action string

const (
	// ActionStart takes an open task to in_progress.
	ActionStart Action = "start"
	// ActionDone takes an open or in_progress task to done.
	ActionDone Action = "done"
	// ActionCancel takes an open or in_progress task to cancelled.
	ActionCancel Action = "cancel"
	// ActionReopen takes a done or cancelled task back to open.
	ActionReopen Action = "reopen"
)

// Actions returns the four actions, in lifecycle order.
func Actions() []Action {
	return []Action{ActionStart, ActionDone, ActionCancel, ActionReopen}
}

// ParseAction reads an action from its command name, and refuses any other string.
func ParseAction(s string) (Action, error) {
	switch a := Action(s); a {
	case ActionStart, ActionDone, ActionCancel, ActionReopen:
		return a, nil
	}
	return "", fmt.Errorf("unknown action %q", s)
}
