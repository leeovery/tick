package task

import "iter"

// CascadeChange describes a single cascaded status change computed by Cascades.
// It is pure data — Cascades does not mutate any tasks.
type CascadeChange struct {
	Task      *Task
	Action    Action
	OldStatus Status
	NewStatus Status
}

// Cascades computes the cascade changes triggered by a status transition on the changed task.
// It is pure — it does not mutate any tasks. The caller is responsible for applying the changes.
//
// For ActionStart (Rule 2): walks up the parent chain and emits a CascadeChange for each
// open ancestor, setting it to in_progress. Ancestors already in_progress are skipped but the
// chain continues. Terminal ancestors (done/cancelled) stop the chain.
//
// For ActionDone or ActionCancel: first applies Rule 4 (downward cascade to non-terminal
// descendants via BFS), then applies Rule 3 (upward completion cascade — if the changed task
// has a parent and all siblings are terminal, the parent auto-completes: done if any child is
// done, cancelled if all children are cancelled). Only cascades to non-terminal parents.
//
// For ActionReopen (Rule 5): walks up the parent chain and emits a CascadeChange for each
// done ancestor, reopening it to open. Non-done ancestors (open, in_progress, cancelled) stop
// the chain.
func Cascades(tasks []Task, changed *Task, action Action) []CascadeChange {
	switch action {
	case ActionStart:
		return cascadeUpwardStart(tasks, changed)
	case ActionDone, ActionCancel:
		changes := cascadeDownwardTerminal(tasks, changed, action)
		changes = append(changes, cascadeUpwardCompletion(tasks, changed)...)
		return changes
	case ActionReopen:
		return cascadeUpwardReopen(tasks, changed)
	}
	return nil
}

// cascadeUpwardStart walks up the parent chain from changed, emitting CascadeChange entries
// for open ancestors (Rule 2). In-progress ancestors are passed over; any ancestor that
// isn't live stops the walk.
func cascadeUpwardStart(tasks []Task, changed *Task) []CascadeChange {
	var changes []CascadeChange
	for parent := range ancestors(tasks, changed) {
		if !parent.Status.IsLive() {
			break
		}
		if parent.Status == StatusOpen {
			changes = append(changes, CascadeChange{
				Task:      parent,
				Action:    ActionStart,
				OldStatus: StatusOpen,
				NewStatus: StatusInProgress,
			})
		}
	}
	return changes
}

// cascadeDownwardTerminal walks downward from changed via BFS, emitting CascadeChange entries
// for all non-terminal descendants (Rule 4). Terminal children are skipped.
func cascadeDownwardTerminal(tasks []Task, changed *Task, action Action) []CascadeChange {
	childrenMap := buildChildrenMap(tasks)
	targetStatus := transitions[action].to

	var changes []CascadeChange
	queue := []ID{changed.ID}
	seen := map[ID]bool{changed.ID: true}

	for len(queue) > 0 {
		parentID := queue[0]
		queue = queue[1:]

		for _, child := range childrenMap[parentID] {
			if child.Status.IsTerminal() || seen[child.ID] {
				continue
			}
			seen[child.ID] = true
			changes = append(changes, CascadeChange{
				Task:      child,
				Action:    action,
				OldStatus: child.Status,
				NewStatus: targetStatus,
			})
			queue = append(queue, child.ID)
		}
	}

	return changes
}

// cascadeUpwardCompletion checks if the changed task's parent should auto-complete (Rule 3).
// If the changed task has a parent and all children of that parent are terminal,
// the parent transitions to done (if any child is done) or cancelled (if all cancelled).
// Only cascades if the parent is non-terminal.
func cascadeUpwardCompletion(tasks []Task, changed *Task) []CascadeChange {
	if changed.Parent == "" {
		return nil
	}

	action, shouldComplete := EvaluateParentCompletion(tasks, changed.Parent)
	if !shouldComplete {
		return nil
	}

	taskMap := buildTaskMap(tasks)
	parent := taskMap[changed.Parent]

	return []CascadeChange{{
		Task:      parent,
		Action:    action,
		OldStatus: parent.Status,
		NewStatus: transitions[action].to,
	}}
}

// cascadeUpwardReopen walks up the parent chain from changed, emitting CascadeChange entries
// for done ancestors (Rule 5). Non-done ancestors (open, in_progress, cancelled) stop the walk.
func cascadeUpwardReopen(tasks []Task, changed *Task) []CascadeChange {
	var changes []CascadeChange
	for parent := range ancestors(tasks, changed) {
		if parent.Status != StatusDone {
			break
		}
		changes = append(changes, CascadeChange{
			Task:      parent,
			Action:    ActionReopen,
			OldStatus: StatusDone,
			NewStatus: StatusOpen,
		})
	}
	return changes
}

// EvaluateParentCompletion checks whether a parent task should auto-complete based on its
// children's statuses (Rule 3). It returns the action (ActionDone or ActionCancel) and
// whether completion should occur. Completion triggers when: the parent exists, is
// non-terminal, has children, and all children are terminal. Action is ActionDone if any
// child is done, ActionCancel if all children are cancelled.
func EvaluateParentCompletion(tasks []Task, parentID ID) (action Action, shouldComplete bool) {
	parentIdx, found := Find(tasks, parentID)
	if !found {
		return "", false
	}
	parent := &tasks[parentIdx]

	// Parent must be non-terminal.
	if parent.Status.IsTerminal() {
		return "", false
	}

	allTerminal := true
	anyDone := false
	hasChildren := false
	for i := range tasks {
		if tasks[i].Parent != parentID {
			continue
		}
		hasChildren = true
		if !tasks[i].Status.IsTerminal() {
			allTerminal = false
			break
		}
		if tasks[i].Status == StatusDone {
			anyDone = true
		}
	}

	if !hasChildren || !allTerminal {
		return "", false
	}

	if anyDone {
		return ActionDone, true
	}
	return ActionCancel, true
}

// buildTaskMap creates a map from task ID to pointer into the slice.
func buildTaskMap(tasks []Task) map[ID]*Task {
	m := make(map[ID]*Task, len(tasks))
	for i := range tasks {
		m[tasks[i].ID] = &tasks[i]
	}
	return m
}

// ancestors yields each task up t's parent chain, nearest first. It ends at a
// parent no task holds, or at one it has already passed or t itself, so a
// stored parent cycle ends it.
func ancestors(tasks []Task, t *Task) iter.Seq[*Task] {
	return func(yield func(*Task) bool) {
		byID := buildTaskMap(tasks)
		seen := map[ID]bool{t.ID: true}
		for id := t.Parent; id != "" && !seen[id]; {
			parent, ok := byID[id]
			if !ok || !yield(parent) {
				return
			}
			seen[id] = true
			id = parent.Parent
		}
	}
}

// buildChildrenMap creates a map from parent ID to child task pointers.
func buildChildrenMap(tasks []Task) map[ID][]*Task {
	m := make(map[ID][]*Task)
	for i := range tasks {
		if parent := tasks[i].Parent; parent != "" {
			m[parent] = append(m[parent], &tasks[i])
		}
	}
	return m
}
