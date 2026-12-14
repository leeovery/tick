package task

// Detail is a task as show presents it: the whole task, its parent's title,
// and the tasks blocking it and its children as a list shows them. The store's
// detail query returns it.
type Detail struct {
	Task Task
	// ParentTitle is empty when the task has no parent, or its parent is
	// missing from the store.
	ParentTitle string
	// Blockers holds those of Task.BlockedBy the store holds, as list rows,
	// in the order the task names them.
	Blockers []Summary
	// Children holds the task's children in creation order.
	Children []Summary
}
