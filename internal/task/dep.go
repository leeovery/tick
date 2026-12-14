package task

import (
	"fmt"
	"slices"
	"time"
)

// DepInput is what AddDep and RemoveDep change a dependency by: the task and
// the task it is blocked by, as typed, and the time of the change.
type DepInput struct {
	ID        PartialID
	BlockedBy PartialID
	Now       time.Time
}

// Dep is a dependency, resolved: the task, and the task it is blocked by.
type Dep struct {
	ID        ID
	BlockedBy ID
}

// AddDep makes the task in.ID names blocked by the one in.BlockedBy names, both
// resolved through ResolveID, and returns the new tasks and the dependency,
// leaving tasks as they were. A dependency the task already has is refused, and
// the new one is checked as ValidateAddDep checks it, before any task changes.
func AddDep(tasks []Task, in DepInput) ([]Task, Dep, error) {
	dep, err := in.resolve(tasks)
	if err != nil {
		return nil, Dep{}, err
	}
	i, _ := Find(tasks, dep.ID)
	if err := ensureNewDep(&tasks[i], dep.BlockedBy); err != nil {
		return nil, Dep{}, err
	}
	if err := ValidateAddDep(tasks, dep.ID, dep.BlockedBy); err != nil {
		return nil, Dep{}, err
	}

	planned := cloneTasks(tasks)
	planned[i].BlockedBy = append(planned[i].BlockedBy, dep.BlockedBy)
	planned[i].Updated = in.Now
	return planned, dep, nil
}

// RemoveDep frees the task in.ID names from the one in.BlockedBy names, both
// resolved through ResolveID, keeping its other blockers in order, and returns
// the new tasks and the dependency, leaving tasks as they were. A dependency
// the task doesn't have is refused.
func RemoveDep(tasks []Task, in DepInput) ([]Task, Dep, error) {
	dep, err := in.resolve(tasks)
	if err != nil {
		return nil, Dep{}, err
	}
	i, _ := Find(tasks, dep.ID)
	if err := ensureHasDep(&tasks[i], dep.BlockedBy); err != nil {
		return nil, Dep{}, err
	}

	planned := cloneTasks(tasks)
	at := slices.Index(planned[i].BlockedBy, dep.BlockedBy)
	planned[i].BlockedBy = slices.Delete(planned[i].BlockedBy, at, at+1)
	planned[i].Updated = in.Now
	return planned, dep, nil
}

// resolve resolves the tasks in names against tasks: the task, then its
// blocker.
func (in DepInput) resolve(tasks []Task) (Dep, error) {
	var dep Dep
	var err error
	if dep.ID, err = ResolveID(tasks, in.ID); err != nil {
		return dep, err
	}
	dep.BlockedBy, err = ResolveID(tasks, in.BlockedBy)
	return dep, err
}

// ensureNewDep checks that t is not already blocked by blocker.
func ensureNewDep(t *Task, blocker ID) error {
	if slices.Contains(t.BlockedBy, blocker) {
		return fmt.Errorf("dependency already exists: %s is already blocked by %s", t.ID, blocker)
	}
	return nil
}

// ensureHasDep checks that t is blocked by blocker.
func ensureHasDep(t *Task, blocker ID) error {
	if !slices.Contains(t.BlockedBy, blocker) {
		return fmt.Errorf("%s is not a dependency of %s", blocker, t.ID)
	}
	return nil
}
