package task

// Summary is a task as a list shows it: what names it, where it stands, and
// what kind of work it is. The store's list queries return it in place of a
// Task they fill only in part.
type Summary struct {
	ID       ID
	Title    string
	Status   Status
	Priority Priority
	Type     Type
}
