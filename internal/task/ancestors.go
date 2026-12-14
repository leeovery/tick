package task

import "iter"

// AncestorIDs yields the ID of each task up id's parent chain, nearest first.
// parentOf gives the parent of the task an ID names, and whether any task has
// that ID. The walk ends at a parent no task has, or at one it has already
// passed or id itself, so a stored parent cycle ends it.
func AncestorIDs(id ID, parentOf func(ID) (ID, bool)) iter.Seq[ID] {
	return func(yield func(ID) bool) {
		seen := map[ID]bool{id: true}
		next, _ := parentOf(id)
		for next != "" && !seen[next] {
			parent, held := parentOf(next)
			if !held || !yield(next) {
				return
			}
			seen[next] = true
			next = parent
		}
	}
}

// ancestors yields each task up t's parent chain, nearest first, as
// AncestorIDs walks it.
func ancestors(tasks []Task, t *Task) iter.Seq[*Task] {
	return func(yield func(*Task) bool) {
		byID := buildTaskMap(tasks)
		// Cascades takes any pointer, a copy outside tasks included, so t
		// answers for its own parent.
		byID[t.ID] = t
		parentOf := func(id ID) (ID, bool) {
			if found, held := byID[id]; held {
				return found.Parent, true
			}
			return "", false
		}
		for id := range AncestorIDs(t.ID, parentOf) {
			if !yield(byID[id]) {
				return
			}
		}
	}
}
