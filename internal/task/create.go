package task

import (
	"slices"
	"time"
)

// CreateInput is what Create makes a task from: its fields, checked and
// trimmed, the tasks it relates to, as typed, and the time it is made. An empty
// Type or Parent, and nil Tags, Refs, BlockedBy or Blocks, leave the field unset.
type CreateInput struct {
	Title       string
	Description string
	Priority    Priority
	Type        Type
	Tags        []string
	Refs        []string
	Parent      PartialID
	BlockedBy   []PartialID
	Blocks      []PartialID
	Now         time.Time
}

// createRelations are the tasks a CreateInput names, resolved.
type createRelations struct {
	parent    ID
	blockedBy []ID
	blocks    []ID
}

// Create adds an open task made from in, with a new ID and the next creation
// sequence, and returns the new tasks and what it did, leaving tasks as they
// were. The tasks the new one relates to are resolved through ResolveID, each
// named once however often it is given. A cancelled parent is refused and a
// done one reopened, and each dependency is checked as ValidateAddDep checks
// it. Every check runs before any task changes.
func Create(tasks []Task, in CreateInput) ([]Task, Outcome, error) {
	rel, err := in.resolve(tasks)
	if err != nil {
		return nil, Outcome{}, err
	}
	id, err := GenerateID(func(id ID) bool {
		_, found := Find(tasks, id)
		return found
	})
	if err != nil {
		return nil, Outcome{}, err
	}
	seq, err := NextSeq(tasks)
	if err != nil {
		return nil, Outcome{}, err
	}
	if rel.parent != "" {
		if err := ensureCanAdopt(tasks, id, rel.parent); err != nil {
			return nil, Outcome{}, err
		}
	}
	created := in.task(id, seq, rel)
	planned := cloneTasks(tasks)
	addBlocks(planned, id, rel.blocks, in.Now)
	planned = append(planned, created)
	if err := ensureDeps(planned, id, rel.blockedBy); err != nil {
		return nil, Outcome{}, err
	}
	if err := ensureBlocks(planned, id, rel.blocks); err != nil {
		return nil, Outcome{}, err
	}

	out := Outcome{Task: created}
	if rel.parent != "" {
		if out.Cascades, err = reopenParent(planned, rel.parent, in.Now); err != nil {
			return nil, Outcome{}, err
		}
	}
	return planned, out, nil
}

// resolve resolves the tasks in names against tasks: the parent, then the
// blockers, then the tasks to block.
func (in CreateInput) resolve(tasks []Task) (createRelations, error) {
	var rel createRelations
	var err error
	if in.Parent != "" {
		if rel.parent, err = ResolveID(tasks, in.Parent); err != nil {
			return rel, err
		}
	}
	if rel.blockedBy, err = ResolveIDs(tasks, in.BlockedBy); err != nil {
		return rel, err
	}
	rel.blocks, err = ResolveIDs(tasks, in.Blocks)
	return rel, err
}

// task is the open task in describes, as id with creation sequence seq and the
// relations rel.
func (in CreateInput) task(id ID, seq int, rel createRelations) Task {
	return Task{
		ID:          id,
		Title:       in.Title,
		Status:      StatusOpen,
		Priority:    in.Priority,
		Type:        in.Type,
		Tags:        slices.Clone(in.Tags),
		Refs:        slices.Clone(in.Refs),
		Description: in.Description,
		BlockedBy:   rel.blockedBy,
		Parent:      rel.parent,
		Seq:         seq,
		Created:     in.Now,
		Updated:     in.Now,
	}
}
