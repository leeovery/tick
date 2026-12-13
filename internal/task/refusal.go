package task

import "fmt"

// refusalError is a change a status rule refuses, with what the person does
// about it kept apart from the message.
type refusalError struct {
	message string
	fix     string
}

func (e *refusalError) Error() string { return e.message }

// Fix is what lifts the refusal, for the caller to show after the message.
func (e *refusalError) Fix() string { return e.fix }

// reopenFirst is the refusal that reopening the task id lifts.
func reopenFirst(message, id string) error {
	return &refusalError{message: message, fix: fmt.Sprintf("Reopen %s first.", NormalizeID(id))}
}
