package task

import (
	"errors"
	"maps"
	"slices"
)

// ErrRemovalChanged is Remove's refusal when what it would remove or update
// differs from the scope that was confirmed.
var ErrRemovalChanged = errors.New("the tasks to remove or update changed after confirmation")

// Removal is what removing some tasks does: the targets, in the order named,
// then their descendants and the surviving tasks whose blocked_by it edits,
// each in the order stored, as they stood before the removal.
type Removal struct {
	Targets     []Task
	Descendants []Task
	DepsUpdated []Task
}

// RemovalScope is what a removal touches, by ID: the tasks it deletes and the
// surviving tasks whose blocked_by it edits. Two scopes are equal when they
// touch the same tasks, whatever the order.
type RemovalScope struct {
	removed     map[ID]bool
	depsUpdated map[ID]bool
}

// RemoveInput is what Remove removes: the targets, as typed, and the scope
// that was confirmed for them, nil when none was.
type RemoveInput struct {
	IDs       []PartialID
	Confirmed *RemovalScope
}

// PlanRemoval works out what removing the tasks ids name would do, each
// resolved through ResolveID and named once however often it is given,
// without changing tasks.
func PlanRemoval(tasks []Task, ids []PartialID) (Removal, error) {
	targets, err := ResolveIDs(tasks, ids)
	if err != nil {
		return Removal{}, err
	}
	removed := withDescendants(tasks, targets)

	var r Removal
	for _, id := range targets {
		i, _ := Find(tasks, id)
		r.Targets = append(r.Targets, tasks[i])
	}
	for _, t := range tasks {
		switch {
		case removed[t.ID] && !slices.Contains(targets, t.ID):
			r.Descendants = append(r.Descendants, t)
		case !removed[t.ID] && slices.ContainsFunc(t.BlockedBy, isIn(removed)):
			r.DepsUpdated = append(r.DepsUpdated, t)
		}
	}
	return r, nil
}

// Remove deletes the tasks in.IDs name and their descendants, and strips them
// from the blocked_by of every task left, returning the tasks left and what it
// removed. When in.Confirmed is given, the removal must touch exactly the tasks
// it holds, or ErrRemovalChanged is returned and nothing is removed.
func Remove(tasks []Task, in RemoveInput) ([]Task, Removal, error) {
	r, err := PlanRemoval(tasks, in.IDs)
	if err != nil {
		return nil, Removal{}, err
	}
	scope := r.Scope()
	if err := ensureConfirmed(in.Confirmed, scope); err != nil {
		return nil, Removal{}, err
	}

	left := make([]Task, 0, len(tasks)-len(scope.removed))
	for _, t := range tasks {
		if scope.removed[t.ID] {
			continue
		}
		if scope.depsUpdated[t.ID] {
			t.BlockedBy = slices.DeleteFunc(slices.Clone(t.BlockedBy), isIn(scope.removed))
		}
		left = append(left, t)
	}
	return left, r, nil
}

// Removed is every task r deletes: the targets, then their descendants.
func (r Removal) Removed() []Task {
	return slices.Concat(r.Targets, r.Descendants)
}

// Scope is the tasks r touches, by ID.
func (r Removal) Scope() RemovalScope {
	return RemovalScope{removed: idSet(r.Removed()), depsUpdated: idSet(r.DepsUpdated)}
}

// Equal reports whether s and other touch the same tasks.
func (s RemovalScope) Equal(other RemovalScope) bool {
	return maps.Equal(s.removed, other.removed) && maps.Equal(s.depsUpdated, other.depsUpdated)
}

// ensureConfirmed checks that scope is the confirmed one, when one was.
func ensureConfirmed(confirmed *RemovalScope, scope RemovalScope) error {
	if confirmed != nil && !confirmed.Equal(scope) {
		return ErrRemovalChanged
	}
	return nil
}

// withDescendants is the set of targets and every task below them. A stored
// parent cycle ends the walk, as each task is visited once.
func withDescendants(tasks []Task, targets []ID) map[ID]bool {
	childrenOf := buildChildrenMap(tasks)
	set := make(map[ID]bool, len(targets))
	queue := slices.Clone(targets)
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if set[id] {
			continue
		}
		set[id] = true
		for _, child := range childrenOf[id] {
			queue = append(queue, child.ID)
		}
	}
	return set
}

// idSet is the set of tasks' IDs.
func idSet(tasks []Task) map[ID]bool {
	set := make(map[ID]bool, len(tasks))
	for _, t := range tasks {
		set[t.ID] = true
	}
	return set
}

// isIn reports whether an ID is in set.
func isIn(set map[ID]bool) func(ID) bool {
	return func(id ID) bool { return set[id] }
}
