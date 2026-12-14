package task

import (
	"errors"
	"maps"
	"slices"
	"time"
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

// RemovalScope is what a removal touches, by ID: its targets, the tasks it
// deletes and the surviving tasks whose blocked_by it edits. Two scopes are
// equal when they have the same targets in the same order and touch the same
// tasks, in whatever order those are stored.
type RemovalScope struct {
	targets     []ID
	removed     map[ID]bool
	depsUpdated map[ID]bool
}

// RemoveInput is what Remove removes: the targets, as typed, the scope that was
// confirmed for them, nil when none was, and the time of the removal.
type RemoveInput struct {
	IDs       []PartialID
	Confirmed *RemovalScope
	Now       time.Time
}

// PlanRemoval works out what removing the tasks ids name would do, each
// resolved through ResolveID and named once however often it is given,
// without changing tasks.
func PlanRemoval(tasks []Task, ids []PartialID) (Removal, error) {
	targets, err := ResolveIDs(tasks, ids)
	if err != nil {
		return Removal{}, err
	}
	return planOf(tasks, targets), nil
}

// Remove deletes the targets and their descendants, and strips them from the
// blocked_by of every task left, stamping each it strips with in.Now. It
// returns the tasks left and what it removed, leaving tasks as they were. With
// no confirmed scope, the targets are the tasks in.IDs name. Once a scope is
// confirmed, they are the confirmed targets, by their full IDs, and the
// removal must touch exactly the tasks the scope holds, or ErrRemovalChanged
// is returned and nothing is removed.
func Remove(tasks []Task, in RemoveInput) ([]Task, Removal, error) {
	r, err := in.plan(tasks)
	if err != nil {
		return nil, Removal{}, err
	}

	scope := r.Scope()
	left := slices.DeleteFunc(cloneTasks(tasks), func(t Task) bool { return scope.removed[t.ID] })
	for i := range left {
		if scope.depsUpdated[left[i].ID] {
			left[i].BlockedBy = slices.DeleteFunc(left[i].BlockedBy, isIn(scope.removed))
			left[i].Updated = in.Now
		}
	}
	return left, r, nil
}

// plan works out the removal in asks for: from the confirmed targets when a
// scope was confirmed, refused unless it still touches the same tasks, and
// from in.IDs as typed when none was.
func (in RemoveInput) plan(tasks []Task) (Removal, error) {
	if in.Confirmed == nil {
		return PlanRemoval(tasks, in.IDs)
	}
	if err := ensureAllFound(tasks, in.Confirmed.targets); err != nil {
		return Removal{}, err
	}
	r := planOf(tasks, in.Confirmed.targets)
	if !in.Confirmed.Equal(r.Scope()) {
		return Removal{}, ErrRemovalChanged
	}
	return r, nil
}

// planOf is the removal of targets, each a task in tasks.
func planOf(tasks []Task, targets []ID) Removal {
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
	return r
}

// Removed is every task r deletes: the targets, then their descendants.
func (r Removal) Removed() []Task {
	return slices.Concat(r.Targets, r.Descendants)
}

// Scope is the tasks r touches, by ID.
func (r Removal) Scope() RemovalScope {
	return RemovalScope{
		targets:     idsOf(r.Targets),
		removed:     idSet(r.Removed()),
		depsUpdated: idSet(r.DepsUpdated),
	}
}

// Equal reports whether s and other have the same targets and touch the same
// tasks.
func (s RemovalScope) Equal(other RemovalScope) bool {
	return slices.Equal(s.targets, other.targets) &&
		maps.Equal(s.removed, other.removed) &&
		maps.Equal(s.depsUpdated, other.depsUpdated)
}

// ensureAllFound checks that every confirmed target is still a task in tasks;
// one gone means the removal changed after confirmation.
func ensureAllFound(tasks []Task, targets []ID) error {
	for _, id := range targets {
		if _, found := Find(tasks, id); !found {
			return ErrRemovalChanged
		}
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

// idsOf is the IDs of tasks, in order.
func idsOf(tasks []Task) []ID {
	ids := make([]ID, 0, len(tasks))
	for _, t := range tasks {
		ids = append(ids, t.ID)
	}
	return ids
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
