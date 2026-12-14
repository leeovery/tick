package cli

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/leeovery/tick/internal/task"
)

// showField describes one recognised field name. bare renders the field's
// single value and is nil for the list sections. A list section carries the
// nouns, one and many, an out-of-range error counts its items with, and the
// length that error reports;
// items renders its values and is nil for a section whose items are rows
// rather than values.
type showField struct {
	bare   func(TaskDetail) string
	items  func(TaskDetail) []string
	one    string
	many   string
	length func(TaskDetail) int
}

func (f showField) isList() bool {
	return f.length != nil
}

// The field names `tick show --field` recognises, each spelled as the detail
// document spells it.
const (
	fieldID          = "id"
	fieldTitle       = "title"
	fieldStatus      = "status"
	fieldPriority    = "priority"
	fieldType        = "type"
	fieldParent      = "parent"
	fieldCreated     = "created"
	fieldUpdated     = "updated"
	fieldClosed      = "closed"
	fieldDescription = "description"
	fieldBlockedBy   = "blocked_by"
	fieldChildren    = "children"
	fieldTags        = "tags"
	fieldRefs        = "refs"
	fieldNotes       = "notes"
)

// showFields is the registry of the recognised field names. Only list sections
// accept a positional suffix.
var showFields = map[string]showField{
	fieldID:          {bare: func(d TaskDetail) string { return string(d.Task.ID) }},
	fieldTitle:       {bare: func(d TaskDetail) string { return d.Task.Title }},
	fieldStatus:      {bare: func(d TaskDetail) string { return string(d.Task.Status) }},
	fieldPriority:    {bare: func(d TaskDetail) string { return strconv.Itoa(int(d.Task.Priority)) }},
	fieldType:        {bare: func(d TaskDetail) string { return string(d.Task.Type) }},
	fieldParent:      {bare: func(d TaskDetail) string { return string(d.Task.Parent) }},
	fieldCreated:     {bare: func(d TaskDetail) string { return task.FormatTimestamp(d.Task.Created) }},
	fieldUpdated:     {bare: func(d TaskDetail) string { return task.FormatTimestamp(d.Task.Updated) }},
	fieldClosed:      {bare: bareClosed},
	fieldDescription: {bare: func(d TaskDetail) string { return d.Task.Description }},
	fieldBlockedBy:   {one: "blocker", many: "blockers", length: func(d TaskDetail) int { return len(d.Blockers) }},
	fieldChildren:    {one: "child", many: "children", length: func(d TaskDetail) int { return len(d.Children) }},
	fieldTags:        {one: "tag", many: "tags", length: func(d TaskDetail) int { return len(d.Task.Tags) }, items: func(d TaskDetail) []string { return d.Task.Tags }},
	fieldRefs:        {one: "ref", many: "refs", length: func(d TaskDetail) int { return len(d.Task.Refs) }, items: func(d TaskDetail) []string { return d.Task.Refs }},
	fieldNotes:       {one: "note", many: "notes", length: func(d TaskDetail) int { return len(d.Task.Notes) }, items: noteTexts},
}

// showListSections names the list sections in the order the toon document
// renders them, the order an out-of-range error reports the first failure in.
var showListSections = []string{fieldBlockedBy, fieldChildren, fieldTags, fieldRefs, fieldNotes}

// selectedItems narrows a section's items to the requested 1-based positions,
// returning the surviving items alongside the positions they hold in the whole
// section. Nil positions keep every item. Positions are ordered ascending and
// deduplicated, and one outside the section's range is skipped.
func selectedItems[T any](items []T, positions []int) ([]T, []int) {
	if positions == nil {
		all := make([]int, len(items))
		for i := range items {
			all[i] = i + 1
		}
		return items, all
	}

	ordered := slices.Sorted(slices.Values(positions))
	ordered = slices.Compact(ordered)

	kept := make([]T, 0, len(ordered))
	keptPositions := make([]int, 0, len(ordered))
	for _, pos := range ordered {
		if pos < 1 || pos > len(items) {
			continue
		}
		kept = append(kept, items[pos-1])
		keptPositions = append(keptPositions, pos)
	}
	return kept, keptPositions
}

func noteTexts(d TaskDetail) []string {
	texts := make([]string, len(d.Task.Notes))
	for i, n := range d.Task.Notes {
		texts[i] = n.Text
	}
	return texts
}

func bareClosed(d TaskDetail) string {
	if d.Task.Closed == nil {
		return ""
	}
	return task.FormatTimestamp(*d.Task.Closed)
}

// bareFieldValue returns the value of a selection that names exactly one field
// resolving to a single value, with ok false for every other selection. A field
// the task does not carry yields the empty string with ok true.
func bareFieldValue(detail TaskDetail, sel *FieldSelection) (string, bool) {
	name, ok := sel.Only()
	if !ok {
		return "", false
	}
	if value, ok := barePositionValue(detail, name, sel.Positions(name)); ok {
		return value, true
	}
	field := showFields[name]
	if field.bare == nil {
		return "", false
	}
	return field.bare(detail), true
}

// barePositionValue returns the value a single position names within a list
// section that holds values, with ok false for every other selection.
func barePositionValue(detail TaskDetail, name string, positions []int) (string, bool) {
	items := showFields[name].items
	if items == nil || len(positions) != 1 {
		return "", false
	}
	values, _ := selectedItems(items(detail), positions)
	if len(values) != 1 {
		return "", false
	}
	return values[0], true
}

// FieldSelection is a validated set of field names requested via --field,
// each optionally narrowed to 1-based positions within a list section.
type FieldSelection struct {
	names     []string
	whole     map[string]bool
	positions map[string][]int
}

func newFieldSelection() *FieldSelection {
	return &FieldSelection{
		whole:     make(map[string]bool),
		positions: make(map[string][]int),
	}
}

// includes reports whether name belongs in the document. A nil selection is the
// whole document and includes every name.
func (s *FieldSelection) includes(name string) bool {
	return s == nil || s.whole[name] || len(s.positions[name]) > 0
}

// Positions returns the 1-based positions requested for name, or nil when the
// name was taken whole or not requested at all. A nil selection requests no
// position, the whole section being the whole document's.
func (s *FieldSelection) Positions(name string) []int {
	if s == nil || s.whole[name] {
		return nil
	}
	return s.positions[name]
}

// Len returns the number of distinct names requested. A nil selection is the
// whole document and requests no name.
func (s *FieldSelection) Len() int {
	if s == nil {
		return 0
	}
	return len(s.names)
}

// Only returns the sole requested name, and false when several were requested.
// A nil selection is the whole document and has no sole name.
func (s *FieldSelection) Only() (string, bool) {
	if s == nil || len(s.names) != 1 {
		return "", false
	}
	return s.names[0], true
}

func (s *FieldSelection) record(name string) {
	if !s.whole[name] && len(s.positions[name]) == 0 {
		s.names = append(s.names, name)
	}
}

func (s *FieldSelection) addWhole(name string) {
	s.record(name)
	s.whole[name] = true
	delete(s.positions, name)
}

func (s *FieldSelection) addPosition(name string, pos int) {
	if s.whole[name] || slices.Contains(s.positions[name], pos) {
		return
	}
	s.record(name)
	s.positions[name] = append(s.positions[name], pos)
}

// addValue parses one --field value: a comma-separated list of names, each
// optionally suffixed with a position.
func (s *FieldSelection) addValue(value string) error {
	for part := range strings.SplitSeq(value, ",") {
		name := strings.TrimSpace(part)
		base, suffix, hasSuffix := strings.Cut(name, ".")
		if !hasSuffix {
			if _, ok := showFields[name]; !ok {
				return unknownFieldError(name)
			}
			s.addWhole(name)
			continue
		}
		if field, ok := showFields[base]; !ok || !field.isList() {
			return unknownFieldError(name)
		}
		pos, err := strconv.Atoi(suffix)
		if err != nil {
			return unknownFieldError(name)
		}
		if pos < 1 {
			return withFix(ordinalError(base+" position", suffix), helpFix("show"))
		}
		s.addPosition(base, pos)
	}
	return nil
}

// isBlankSelection reports whether a --field value names nothing at all: it
// holds only commas and white space, so it reads as a missing value.
func isBlankSelection(value string) bool {
	return strings.TrimFunc(value, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) == ""
}

func unknownFieldError(name string) error {
	return withFix(fmt.Errorf("unknown field %q for \"show\"", name), helpFix("show"))
}

// parseShowArgs separates the task ID from the field selection in show's
// arguments. The selection is nil when neither --field nor --fields appeared.
// Flags are recognised in flagArgs only; every literal is a task ID candidate.
func parseShowArgs(flagArgs, literals []string) (string, *FieldSelection, error) {
	var id string
	var selection *FieldSelection

	s := newFlagScanner(commandFlags["show"], flagArgs)
	for s.next() {
		if s.name == "--field" || s.name == "--fields" {
			if isBlankSelection(s.value) {
				return "", nil, withFix(missingValueError(s.name), helpFix("show"))
			}
			if selection == nil {
				selection = newFieldSelection()
			}
			if err := selection.addValue(s.value); err != nil {
				return "", nil, err
			}
			continue
		}
		if strings.HasPrefix(s.whole, "-") {
			continue
		}
		if id == "" {
			id = s.whole
		}
	}
	if s.err != nil {
		return "", nil, s.err
	}
	if id == "" && len(literals) > 0 {
		id = literals[0]
	}

	return id, selection, nil
}

// ValidatePositions returns an error for the first selected position past the
// end of its section in detail (parsing refuses one below 1), sections in document order and positions
// ascending. A section named whole carries no position and cannot fail.
func (s *FieldSelection) ValidatePositions(detail TaskDetail) error {
	if s == nil {
		return nil
	}
	for _, name := range showListSections {
		field := showFields[name]
		length := field.length(detail)
		for _, pos := range slices.Sorted(slices.Values(s.Positions(name))) {
			if pos > length {
				return fmt.Errorf("%s.%d out of range: task has %s", name, pos, task.CountOf(length, field.one, field.many))
			}
		}
	}
	return nil
}
