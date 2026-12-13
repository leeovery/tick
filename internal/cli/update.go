package cli

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

// updateOpts holds parsed options for the update command.
// Pointer fields distinguish "not provided" from "provided with empty value".
type updateOpts struct {
	id               string
	title            *string
	description      *string
	priority         *task.Priority
	parent           *string
	blocks           []string
	clearDescription bool
	taskType         *string
	clearType        bool
	tags             *[]string
	clearTags        bool
	refs             *[]string
	clearRefs        bool
}

// hasChanges reports whether at least one update flag was provided.
func (o updateOpts) hasChanges() bool {
	return o.title != nil || o.description != nil || o.priority != nil || o.parent != nil || len(o.blocks) > 0 || o.clearDescription || o.taskType != nil || o.clearType || o.tags != nil || o.clearTags || o.refs != nil || o.clearRefs
}

// addPositional records a positional argument: the task ID, first one winning.
func (o *updateOpts) addPositional(arg string) {
	if o.id == "" {
		o.id = strings.ToLower(strings.TrimSpace(arg))
	}
}

// parseUpdateArgs parses the subcommand arguments for `tick update`.
// It extracts the task ID (first positional arg) and command-specific flags.
// Flags are recognised in flagArgs only; every literal is a positional.
func parseUpdateArgs(flagArgs, literals []string) (updateOpts, error) {
	var opts updateOpts

	s := newFlagScanner(commandFlags["update"], flagArgs)
	for s.next() {
		switch s.name {
		case "--title":
			opts.title = new(s.value)
		case "--description":
			opts.description = new(s.value)
		case "--priority":
			p, err := task.ParsePriority(s.value)
			if err != nil {
				return opts, err
			}
			opts.priority = &p
		case "--parent":
			opts.parent = new(strings.ToLower(strings.TrimSpace(s.value)))
		case "--clear-description":
			opts.clearDescription = true
		case "--type":
			opts.taskType = new(s.value)
		case "--clear-type":
			opts.clearType = true
		case "--tags":
			opts.tags = new(strings.Split(s.value, ","))
		case "--clear-tags":
			opts.clearTags = true
		case "--refs":
			opts.refs = new(strings.Split(s.value, ","))
		case "--clear-refs":
			opts.clearRefs = true
		case "--blocks":
			opts.blocks = parseCommaSeparatedIDs(s.value)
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

// rule3Result holds the output of a Rule 3 evaluation for cascade display.
type rule3Result struct {
	parentID    task.ID
	parentTitle string
	result      task.TransitionResult
	cascades    []task.CascadeChange
}

// autoCompleteParentIfTerminal checks if the original parent's remaining children are all
// terminal after a child was reparented away. If so, it triggers auto-completion via
// ApplySystemTransition: done if at least one child is done, cancelled if all children
// are cancelled. Returns nil if auto-completion does not apply.
func autoCompleteParentIfTerminal(tasks []task.Task, origParentID task.ID, now time.Time) *rule3Result {
	action, shouldComplete := task.EvaluateParentCompletion(tasks, origParentID)
	if !shouldComplete {
		return nil
	}

	parentIdx, found := task.Find(tasks, origParentID)
	if !found {
		return nil
	}

	result, cascades, err := task.ApplySystemTransition(tasks, &tasks[parentIdx], action, now)
	if err != nil {
		return nil
	}

	return &rule3Result{
		parentID:    tasks[parentIdx].ID,
		parentTitle: tasks[parentIdx].Title,
		result:      result,
		cascades:    cascades,
	}
}

// resolveParentFlag resolves --parent's value, as typed, to the ID of the task
// it names. It returns nil when the flag was not given, and the empty ID when it
// was given empty, which clears the parent.
func resolveParentFlag(store *storage.Store, input *string) (*task.ID, error) {
	if input == nil {
		return nil, nil
	}
	if *input == "" {
		return new(task.ID), nil
	}
	id, err := store.ResolveID(*input)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// RunUpdate executes the update command: validates inputs, applies changes via the storage engine,
// and outputs the updated task details via the Formatter.
func RunUpdate(in Input) error {
	opts, err := parseUpdateArgs(in.FlagArgs, in.Literals)
	if err != nil {
		return usage(err)
	}

	if opts.id == "" {
		return missingArgument("task ID is required", "tick update <id> [options]")
	}

	if !opts.hasChanges() {
		return usage(errors.New("at least one flag is required: --title, --description, --clear-description, --priority, --type, --clear-type, --tags, --clear-tags, --refs, --clear-refs, --parent, --blocks"))
	}

	if opts.title != nil {
		trimmed := task.TrimTitle(*opts.title)
		if err := task.ValidateTitle(trimmed); err != nil {
			if errors.Is(err, task.ErrTitleRequired) {
				return usageWithFix(err, "Omit the flag to keep the title.")
			}
			return usage(err)
		}
	}

	if opts.description != nil && opts.clearDescription {
		return usage(errors.New("--description and --clear-description are mutually exclusive"))
	}
	if opts.description != nil {
		trimmed := task.TrimDescription(*opts.description)
		if err := task.ValidateDescriptionUpdate(trimmed); err != nil {
			return usageWithFix(err, "Use --clear-description to remove the description.")
		}
		if err := task.ValidateDescription(trimmed); err != nil {
			return usage(err)
		}
	}

	if opts.taskType != nil && opts.clearType {
		return usage(errors.New("--type and --clear-type are mutually exclusive"))
	}
	var newType *task.Type
	if opts.taskType != nil {
		typ, typeErr := validateTypeFlag(*opts.taskType, "Use --clear-type to remove the type.")
		if typeErr != nil {
			return usage(typeErr)
		}
		newType = &typ
	}

	if opts.tags != nil && opts.clearTags {
		return usage(errors.New("--tags and --clear-tags are mutually exclusive"))
	}
	if opts.tags != nil {
		deduped, tagsErr := validateTagsFlag(*opts.tags, "Use --clear-tags to remove all tags.")
		if tagsErr != nil {
			return usage(tagsErr)
		}
		opts.tags = &deduped
	}

	if opts.refs != nil && opts.clearRefs {
		return usage(errors.New("--refs and --clear-refs are mutually exclusive"))
	}
	if opts.refs != nil {
		deduped, refsErr := validateRefsFlag(*opts.refs, "Use --clear-refs to remove all refs.")
		if refsErr != nil {
			return usage(refsErr)
		}
		opts.refs = &deduped
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	id, err := store.ResolveID(opts.id)
	if err != nil {
		return err
	}
	parent, err := resolveParentFlag(store, opts.parent)
	if err != nil {
		return err
	}
	blockIDs, err := resolveIDs(store, opts.blocks)
	if err != nil {
		return err
	}

	var updatedID task.ID

	// Order matters: the reopen of a done new parent is rendered before the
	// auto-completion of the original parent.
	var blocks []CascadeResult

	err = store.Mutate(func(tasks []task.Task) ([]task.Task, error) {
		idSet := idsOf(tasks)

		now := in.Now()

		// Validate referenced IDs exist and handle Rule 6 (reopen done parent).
		if parent != nil && *parent != "" {
			if *parent == id {
				return nil, fmt.Errorf("task %s cannot be its own parent", id)
			}
			if !idSet[*parent] {
				return nil, referencedNotFound(*parent, "--parent")
			}
			// Validate parent allows adding children (Rule 7: blocks cancelled parent).
			// If parent is done, trigger reopen cascade (Rule 6).
			reopen, valErr := validateAndReopenParent(tasks, *parent, now)
			if valErr != nil {
				return nil, valErr
			}
			if reopen != nil {
				blocks = append(blocks, *reopen)
			}
		}
		for _, blockID := range blockIDs {
			if !idSet[blockID] {
				return nil, referencedNotFound(blockID, "--blocks")
			}
		}

		i, found := task.Find(tasks, id)
		if !found {
			return nil, task.NotFound(id)
		}

		if opts.title != nil {
			tasks[i].Title = task.TrimTitle(*opts.title)
		}
		if opts.clearDescription {
			tasks[i].Description = ""
		} else if opts.description != nil {
			tasks[i].Description = task.TrimDescription(*opts.description)
		}
		if opts.priority != nil {
			tasks[i].Priority = *opts.priority
		}
		if opts.clearType {
			tasks[i].Type = ""
		} else if newType != nil {
			tasks[i].Type = *newType
		}
		if opts.clearTags {
			tasks[i].Tags = nil
		} else if opts.tags != nil {
			tasks[i].Tags = *opts.tags
		}
		if opts.clearRefs {
			tasks[i].Refs = nil
		} else if opts.refs != nil {
			tasks[i].Refs = *opts.refs
		}

		originalParent := tasks[i].Parent

		if parent != nil {
			tasks[i].Parent = *parent
		}
		tasks[i].Updated = now
		updatedID = tasks[i].ID

		// Evaluate Rule 3 on original parent if parent changed and original was non-empty.
		if parent != nil && originalParent != *parent && originalParent != "" {
			r3 := autoCompleteParentIfTerminal(tasks, originalParent, now)
			if r3 != nil {
				blocks = append(blocks, buildCascadeResult(r3.parentID, r3.parentTitle, r3.result, r3.cascades, tasks))
			}
		}

		if len(blockIDs) > 0 {
			applyBlocks(tasks, id, blockIDs, now)

			for _, blockID := range blockIDs {
				if err := task.ValidateAddDep(tasks, blockID, id); err != nil {
					return nil, err
				}
			}
		}

		return tasks, nil
	})
	if err != nil {
		return err
	}

	changes := &StatusChanges{Blocks: blocks}
	return outputMutationResult(store, updatedID, in.Format, in.Formatter, in.Stdout, changes)
}
