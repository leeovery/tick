package cli

import (
	"errors"
	"strings"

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
			opts.parent = strings.TrimSpace(s.value)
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

	input := task.CreateInput{
		Title:       trimmedTitle,
		Description: task.TrimDescription(opts.description),
		Priority:    opts.priority,
		Type:        taskType,
		Tags:        opts.tags,
		Refs:        opts.refs,
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	var outcome task.Outcome
	err = store.Mutate(func(tasks []task.Task) ([]task.Task, error) {
		if err := opts.resolveRelations(tasks, &input); err != nil {
			return nil, err
		}
		input.Now = in.Now()
		tasks, out, err := task.Create(tasks, input)
		outcome = out
		return tasks, err
	})
	if err != nil {
		return err
	}

	return outputMutationResult(store, outcome.Task.ID, in.Format, in.Formatter, in.Stdout, statusChangesOf(outcome))
}

// resolveRelations resolves the tasks o's flags name, as typed, against tasks,
// into input.
func (o createOpts) resolveRelations(tasks []task.Task, input *task.CreateInput) error {
	var err error
	if o.parent != "" {
		if input.Parent, err = task.ResolveID(tasks, o.parent); err != nil {
			return err
		}
	}
	if input.BlockedBy, err = task.ResolveIDs(tasks, o.blockedBy); err != nil {
		return err
	}
	input.Blocks, err = task.ResolveIDs(tasks, o.blocks)
	return err
}
