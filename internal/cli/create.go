package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

// createOpts holds parsed options for the create command.
type createOpts struct {
	title       string
	priority    task.Priority
	description string
	blockedBy   []string
	blocks      []string
	parent      string
	taskType    string
	hasType     bool
	tags        []string
	hasTags     bool
	refs        []string
	hasRefs     bool
}

// addPositional records a positional argument: the title, first one winning.
func (o *createOpts) addPositional(arg string) {
	if o.title == "" {
		o.title = arg
	}
}

// parseCreateArgs parses the subcommand arguments for `tick create`.
// It extracts the title (first positional arg) and command-specific flags.
// Flags are recognised in flagArgs only; every literal is a positional.
func parseCreateArgs(flagArgs, literals []string) (createOpts, error) {
	opts := createOpts{priority: task.PriorityDefault}

	s := newFlagScanner(commandFlags["create"], flagArgs)
	for s.next() {
		switch s.name {
		case "--priority":
			p, err := task.ParsePriority(s.value)
			if err != nil {
				return opts, err
			}
			opts.priority = p
		case "--description":
			opts.description = s.value
		case "--blocked-by":
			opts.blockedBy = parseCommaSeparatedIDs(s.value)
		case "--blocks":
			opts.blocks = parseCommaSeparatedIDs(s.value)
		case "--parent":
			opts.parent = strings.ToLower(strings.TrimSpace(s.value))
		case "--type":
			opts.taskType = s.value
			opts.hasType = true
		case "--tags":
			opts.tags = strings.Split(s.value, ",")
			opts.hasTags = true
		case "--refs":
			opts.refs = strings.Split(s.value, ",")
			opts.hasRefs = true
		default:
			opts.addPositional(s.whole)
		}
	}
	if s.err != nil {
		return opts, s.err
	}
	for _, literal := range literals {
		opts.addPositional(literal)
	}
	return opts, nil
}

// RunCreate executes the create command: validates inputs, generates an ID,
// persists via the storage engine, and outputs the created task via the Formatter.
func RunCreate(in Input) error {
	opts, err := parseCreateArgs(in.FlagArgs, in.Literals)
	if err != nil {
		return usage(err)
	}

	trimmedTitle := task.TrimTitle(opts.title)
	if err := task.ValidateTitle(trimmedTitle); err != nil {
		if errors.Is(err, task.ErrTitleRequired) {
			return usageWithFix(err, `Usage: tick create "<title>" [options]`)
		}
		return usage(err)
	}

	if err := task.ValidateDescription(opts.description); err != nil {
		return usage(err)
	}

	var taskType task.Type
	if opts.hasType {
		taskType, err = validateTypeFlag(opts.taskType, "Omit the flag to leave the type unset.")
		if err != nil {
			return usage(err)
		}
	}

	if opts.hasTags {
		opts.tags, err = validateTagsFlag(opts.tags, "Omit the flag to leave tags unset.")
		if err != nil {
			return usage(err)
		}
	}

	if opts.hasRefs {
		opts.refs, err = validateRefsFlag(opts.refs, "Omit the flag to leave refs unset.")
		if err != nil {
			return usage(err)
		}
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	rel, err := resolveCreateRelations(store, opts)
	if err != nil {
		return err
	}

	var createdTask task.Task
	var blocks []CascadeResult

	err = store.Mutate(func(tasks []task.Task) ([]task.Task, error) {
		idSet := idsOf(tasks)
		exists := func(id task.ID) bool {
			return idSet[id]
		}

		id, err := task.GenerateID(exists)
		if err != nil {
			return nil, err
		}

		if err := validateRefs(id, rel, idSet); err != nil {
			return nil, err
		}

		seq, err := task.NextSeq(tasks)
		if err != nil {
			return nil, err
		}

		now := in.Now()

		newTask := task.Task{
			ID:          id,
			Title:       trimmedTitle,
			Status:      task.StatusOpen,
			Priority:    opts.priority,
			Type:        taskType,
			Tags:        opts.tags,
			Refs:        opts.refs,
			Description: task.TrimDescription(opts.description),
			BlockedBy:   rel.blockedBy,
			Parent:      rel.parent,
			Seq:         seq,
			Created:     now,
			Updated:     now,
		}

		// Validate parent allows adding children (Rule 7: blocks cancelled parent).
		// If parent is done, trigger reopen cascade (Rule 6).
		if rel.parent != "" {
			reopen, err := validateAndReopenParent(tasks, rel.parent, now)
			if err != nil {
				return nil, err
			}
			if reopen != nil {
				blocks = append(blocks, *reopen)
			}
		}

		if len(rel.blocks) > 0 {
			applyBlocks(tasks, id, rel.blocks, now)
		}

		tasks = append(tasks, newTask)

		for _, depID := range rel.blockedBy {
			if err := task.ValidateAddDep(tasks, id, depID); err != nil {
				return nil, err
			}
		}
		for _, blockID := range rel.blocks {
			if err := task.ValidateAddDep(tasks, blockID, id); err != nil {
				return nil, err
			}
		}

		createdTask = newTask
		return tasks, nil
	})

	if err != nil {
		return err
	}

	changes := &StatusChanges{Blocks: blocks}
	return outputMutationResult(store, createdTask.ID, in.Format, in.Formatter, in.Stdout, changes)
}

// createRelations are the tasks a new task's flags name, resolved.
type createRelations struct {
	parent    task.ID
	blockedBy []task.ID
	blocks    []task.ID
}

// resolveCreateRelations resolves the IDs create's flags name, as typed.
func resolveCreateRelations(store *storage.Store, opts createOpts) (createRelations, error) {
	var rel createRelations
	var err error
	if opts.parent != "" {
		if rel.parent, err = store.ResolveID(opts.parent); err != nil {
			return rel, err
		}
	}
	if rel.blockedBy, err = resolveIDs(store, opts.blockedBy); err != nil {
		return rel, err
	}
	rel.blocks, err = resolveIDs(store, opts.blocks)
	return rel, err
}

// validateRefs checks that all referenced IDs (blocked-by, blocks, parent) exist
// in the task set and that none reference the new task itself.
func validateRefs(newID task.ID, rel createRelations, idSet map[task.ID]bool) error {
	for _, depID := range rel.blockedBy {
		if depID == newID {
			return fmt.Errorf("task %s cannot be blocked by itself", newID)
		}
		if !idSet[depID] {
			return referencedNotFound(depID, "--blocked-by")
		}
	}
	for _, blockID := range rel.blocks {
		if blockID == newID {
			return fmt.Errorf("task %s cannot block itself", newID)
		}
		if !idSet[blockID] {
			return referencedNotFound(blockID, "--blocks")
		}
	}
	if rel.parent != "" {
		if rel.parent == newID {
			return fmt.Errorf("task %s cannot be its own parent", newID)
		}
		if !idSet[rel.parent] {
			return referencedNotFound(rel.parent, "--parent")
		}
	}
	return nil
}
