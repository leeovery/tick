package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"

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
		o.id = strings.TrimSpace(arg)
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
			opts.parent = new(strings.TrimSpace(s.value))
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

// RunUpdate executes the update command: validates inputs, applies changes via the storage engine,
// and outputs the updated task details via the Formatter.
func RunUpdate(ctx context.Context, in Input) error {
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

	input, err := opts.input()
	if err != nil {
		return err
	}

	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	if err := opts.parseIDs(&input); err != nil {
		return err
	}

	var outcome task.Outcome
	err = store.Mutate(ctx, func(tasks []task.Task) ([]task.Task, error) {
		input.Now = in.Now()
		tasks, out, err := task.Update(tasks, input)
		outcome = out
		return tasks, err
	})
	if err != nil {
		return err
	}

	return outputMutationResult(ctx, in, store, outcome.Task.ID, statusChangesOf(outcome))
}

// input checks the fields o's flags give, and returns them as Update takes
// them, its IDs still to read.
func (o updateOpts) input() (task.UpdateInput, error) {
	input := task.UpdateInput{Priority: o.priority}
	var err error
	if input.Title, err = o.titleInput(); err != nil {
		return input, err
	}
	if input.Description, err = o.descriptionInput(); err != nil {
		return input, err
	}
	if input.Type, err = o.typeInput(); err != nil {
		return input, err
	}
	tags := listFlag{name: "--tags", values: o.tags, clear: o.clearTags, emptyFix: "Use --clear-tags to remove all tags.", validate: validateTagsFlag}
	if input.Tags, err = tags.input(); err != nil {
		return input, err
	}
	refs := listFlag{name: "--refs", values: o.refs, clear: o.clearRefs, emptyFix: "Use --clear-refs to remove all refs.", validate: validateRefsFlag}
	input.Refs, err = refs.input()
	return input, err
}

// titleInput is --title's value, trimmed and checked, or nil when not given.
func (o updateOpts) titleInput() (*string, error) {
	if o.title == nil {
		return nil, nil
	}
	trimmed := task.TrimTitle(*o.title)
	if err := task.ValidateTitle(trimmed); err != nil {
		if errors.Is(err, task.ErrTitleRequired) {
			return nil, usageWithFix(err, "Omit the flag to keep the title.")
		}
		return nil, usage(err)
	}
	return &trimmed, nil
}

// descriptionInput is --description's value, trimmed and checked, the empty
// description for --clear-description, or nil when neither is given.
func (o updateOpts) descriptionInput() (*string, error) {
	if o.description != nil && o.clearDescription {
		return nil, usage(errors.New("--description and --clear-description are mutually exclusive"))
	}
	if o.clearDescription {
		return new(""), nil
	}
	if o.description == nil {
		return nil, nil
	}
	trimmed := task.TrimDescription(*o.description)
	if err := task.ValidateDescriptionUpdate(trimmed); err != nil {
		return nil, usageWithFix(err, "Use --clear-description to remove the description.")
	}
	if err := task.ValidateDescription(trimmed); err != nil {
		return nil, usage(err)
	}
	return &trimmed, nil
}

// typeInput is --type's value, parsed, the empty type for --clear-type, or nil
// when neither is given.
func (o updateOpts) typeInput() (*task.Type, error) {
	if o.taskType != nil && o.clearType {
		return nil, usage(errors.New("--type and --clear-type are mutually exclusive"))
	}
	if o.clearType {
		return new(task.Type("")), nil
	}
	if o.taskType == nil {
		return nil, nil
	}
	typ, err := validateTypeFlag(*o.taskType, "Use --clear-type to remove the type.")
	if err != nil {
		return nil, usage(err)
	}
	return &typ, nil
}

// listFlag is a list flag as given: its values (nil when not given), whether
// its clear flag was given, the fix for an empty list, and the check its
// values pass.
type listFlag struct {
	name     string
	values   *[]string
	clear    bool
	emptyFix string
	validate func(values []string, emptyFix string) ([]string, error)
}

// input is f's values, checked, nil values for its clear flag, or nil when
// neither is given.
func (f listFlag) input() (*[]string, error) {
	if f.values != nil && f.clear {
		return nil, usage(fmt.Errorf("%s and --clear-%s are mutually exclusive", f.name, strings.TrimPrefix(f.name, "--")))
	}
	if f.clear {
		return new([]string(nil)), nil
	}
	if f.values == nil {
		return nil, nil
	}
	checked, err := f.validate(*f.values, f.emptyFix)
	if err != nil {
		return nil, usage(err)
	}
	return &checked, nil
}

// parseIDs reads the IDs o's arguments give, as typed, into input: the task,
// then the new parent, then the tasks to block.
func (o updateOpts) parseIDs(input *task.UpdateInput) error {
	var err error
	if input.ID, err = task.ParsePartialID(o.id); err != nil {
		return err
	}
	if o.parent != nil {
		parent, err := task.ParseParentID(*o.parent)
		if err != nil {
			return err
		}
		input.Parent = &parent
	}
	input.Blocks, err = task.ParsePartialIDs(o.blocks)
	return err
}
