// Package task defines the core task data model, ID generation, and field validation for Tick.
package task

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxIDRetries      = 5
	idByteLength      = 3
	idPrefix          = "tick-"
	maxTitleLen       = 500
	maxDescriptionLen = 50000
)

// timestampFormat is the ISO 8601 UTC format used for all task timestamps.
const timestampFormat = "2006-01-02T15:04:05Z"

// Task represents a work item in Tick with all schema fields. Its JSON form is
// taskJSON, through MarshalJSON and UnmarshalJSON.
type Task struct {
	ID          ID
	Title       string
	Status      Status
	Priority    Priority
	Type        Type
	Tags        []string
	Refs        []string
	Description string
	Notes       []Note
	Transitions []TransitionRecord
	BlockedBy   []ID
	Parent      ID
	Seq         int // creation sequence; zero means none
	Created     time.Time
	Updated     time.Time
	Closed      *time.Time
}

// taskJSON is the JSON serialization form with string timestamps and string status.
type taskJSON struct {
	ID          string             `json:"id"`
	Title       string             `json:"title"`
	Status      string             `json:"status"`
	Priority    int                `json:"priority"`
	Type        string             `json:"type,omitempty"`
	Tags        []string           `json:"tags,omitempty"`
	Refs        []string           `json:"refs,omitempty"`
	Description string             `json:"description,omitempty"`
	Notes       []Note             `json:"notes,omitempty"`
	Transitions []TransitionRecord `json:"transitions,omitempty"`
	BlockedBy   []string           `json:"blocked_by,omitempty"`
	Parent      string             `json:"parent,omitempty"`
	Seq         int                `json:"seq,omitempty"`
	Created     string             `json:"created"`
	Updated     string             `json:"updated"`
	Closed      string             `json:"closed,omitempty"`
}

// MarshalJSON serializes a Task with timestamps formatted as ISO 8601 strings.
func (t Task) MarshalJSON() ([]byte, error) {
	jt := taskJSON{
		ID:          string(t.ID),
		Title:       t.Title,
		Status:      string(t.Status),
		Priority:    int(t.Priority),
		Type:        string(t.Type),
		Tags:        t.Tags,
		Refs:        t.Refs,
		Description: t.Description,
		Notes:       t.Notes,
		Transitions: t.Transitions,
		BlockedBy:   idStrings(t.BlockedBy),
		Parent:      string(t.Parent),
		Seq:         t.Seq,
		Created:     FormatTimestamp(t.Created),
		Updated:     FormatTimestamp(t.Updated),
	}
	if t.Closed != nil {
		jt.Closed = FormatTimestamp(*t.Closed)
	}
	return json.Marshal(jt)
}

// UnmarshalJSON deserializes a Task, parsing ISO 8601 timestamp strings and
// reading each ID it holds through ParseID. A value that doesn't load is named
// by its key, in Tick's words.
func (t *Task) UnmarshalJSON(data []byte) error {
	var jt taskJSON
	if err := decodeStored(data, &jt, ""); err != nil {
		return err
	}

	created, err := ParseTimestamp(jt.Created)
	if err != nil {
		return timestampError("created", jt.Created)
	}
	updated, err := ParseTimestamp(jt.Updated)
	if err != nil {
		return timestampError("updated", jt.Updated)
	}

	t.ID = ParseID(jt.ID)
	t.Title = jt.Title
	t.Status = Status(jt.Status)
	t.Priority = Priority(jt.Priority)
	t.Type = Type(jt.Type)
	t.Tags = jt.Tags
	t.Refs = jt.Refs
	t.Description = jt.Description
	t.Notes = jt.Notes
	t.Transitions = jt.Transitions
	t.BlockedBy = parseIDs(jt.BlockedBy)
	t.Parent = ParseID(jt.Parent)
	t.Seq = jt.Seq
	t.Created = created
	t.Updated = updated

	if jt.Closed != "" {
		closed, err := ParseTimestamp(jt.Closed)
		if err != nil {
			return timestampError("closed", jt.Closed)
		}
		t.Closed = &closed
	}

	return nil
}

// ID names a task: the "tick-" prefix and six hex digits. IDs ignore case
// (D97) and print lower case (D98), so an ID is held lower-cased and two IDs
// name the same task exactly when they are equal.
type ID string

// ParseID reads an ID from text that comes from outside the program, stored or
// typed, lower-cased. It refuses nothing: loading stays tolerant of a malformed
// stored ID, which doctor's ID format check reports, and a typed ID is checked
// as ResolveID resolves it.
func ParseID(s string) ID {
	return ID(strings.ToLower(s))
}

// parseIDs reads each of a list of IDs through ParseID; nil stays nil.
func parseIDs(values []string) []ID {
	if values == nil {
		return nil
	}
	ids := make([]ID, len(values))
	for i, v := range values {
		ids[i] = ParseID(v)
	}
	return ids
}

// idStrings is the text form of each of a list of IDs; nil stays nil.
func idStrings(ids []ID) []string {
	if ids == nil {
		return nil
	}
	values := make([]string, len(ids))
	for i, id := range ids {
		values[i] = string(id)
	}
	return values
}

// GenerateID creates a new task ID in the format tick-{6 hex chars} using crypto/rand.
// The exists function is called to check for collisions; up to 5 retries are attempted.
func GenerateID(exists func(id ID) bool) (ID, error) {
	for range maxIDRetries {
		b := make([]byte, idByteLength)
		_, _ = rand.Read(b) // never returns an error: it crashes the program instead

		id := ID(idPrefix + hex.EncodeToString(b))

		if !exists(id) {
			return id, nil
		}
	}

	return "", errors.New("could not generate a unique ID after 5 attempts - task list may be too large")
}

// Find returns the index of the first task in tasks whose ID is id, and
// whether there is one.
func Find(tasks []Task, id ID) (int, bool) {
	for i := range tasks {
		if tasks[i].ID == id {
			return i, true
		}
	}
	return -1, false
}

// cloneTasks copies tasks down to every list and time they hold, so an
// operation writes to the copy and leaves the tasks it was given as they were.
func cloneTasks(tasks []Task) []Task {
	cloned := slices.Clone(tasks)
	for i := range cloned {
		t := &cloned[i]
		t.Tags = slices.Clone(t.Tags)
		t.Refs = slices.Clone(t.Refs)
		t.Notes = slices.Clone(t.Notes)
		t.Transitions = slices.Clone(t.Transitions)
		t.BlockedBy = slices.Clone(t.BlockedBy)
		if t.Closed != nil {
			t.Closed = new(*t.Closed)
		}
	}
	return cloned
}

// ErrTitleRequired is ValidateTitle's refusal of a title that is empty or
// only whitespace.
var ErrTitleRequired = errors.New("title is required")

// NotFound is the error for an ID that names no task.
func NotFound(id ID) error {
	return fmt.Errorf("task %q not found", id)
}

// ValidateTitle checks that a title is non-empty, has no newlines, and is at most 500 characters.
// The title should be trimmed before validation using TrimTitle.
func ValidateTitle(title string) error {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return ErrTitleRequired
	}
	if strings.ContainsAny(trimmed, "\n\r") {
		return errors.New("title must be a single line (no newlines)")
	}
	if n := utf8.RuneCountInString(trimmed); n > maxTitleLen {
		return overLimitError("title", n, maxTitleLen)
	}
	return nil
}

// TrimTitle removes leading and trailing whitespace from a title.
func TrimTitle(title string) string {
	return strings.TrimSpace(title)
}

// TrimDescription removes leading and trailing whitespace from a description.
func TrimDescription(desc string) string {
	return strings.TrimSpace(desc)
}

// ValidateDescription checks that a description, after trimming, is at most
// 50,000 characters.
func ValidateDescription(desc string) error {
	n := utf8.RuneCountInString(strings.TrimSpace(desc))
	if n > maxDescriptionLen {
		return overLimitError("description", n, maxDescriptionLen)
	}
	return nil
}

// overLimitError refuses a value a write was given, named what, of n
// characters, past its limit of limit characters, saying nothing was saved.
func overLimitError(what string, n, limit int) error {
	return fmt.Errorf("%w; nothing was saved", overLimit(what, n, limit))
}

// overLimit refuses a value, named what, of n characters, past its limit of
// limit characters.
func overLimit(what string, n, limit int) error {
	return fmt.Errorf("%s is %d characters, over the %d-character limit", what, n, limit)
}

// ValidateDescriptionUpdate checks that a description update is not empty or whitespace-only.
func ValidateDescriptionUpdate(desc string) error {
	if strings.TrimSpace(desc) == "" {
		return errors.New("--description cannot be empty")
	}
	return nil
}

// FormatTimestamp formats a time.Time as ISO 8601 UTC string.
func FormatTimestamp(t time.Time) string {
	return t.UTC().Format(timestampFormat)
}

// ParseTimestamp parses an ISO 8601 UTC string in timestampFormat, truncated
// to the second. time.Parse accepts a fractional second the layout lacks, and
// FormatTimestamp would drop it on the next write; truncating here keeps what
// loads equal to what is written.
func ParseTimestamp(s string) (time.Time, error) {
	t, err := time.Parse(timestampFormat, s)
	if err != nil {
		return time.Time{}, err
	}
	return t.Truncate(time.Second), nil
}

// NextSeq returns the creation sequence a new task takes: one above the
// highest sequence in tasks, or 1 when none carries one. It refuses when that
// would be the largest int, a sequence loading refuses.
func NextSeq(tasks []Task) (int, error) {
	return newTaskSeq(tasks, 1)
}

// ValidateNewSeqRoom reports whether NextSeq can number a new task once
// BackfillSeqs has numbered every task without a sequence: it refuses, naming
// the task carrying the highest sequence, when the new task's would reach the
// largest int.
func ValidateNewSeqRoom(tasks []Task) error {
	_, err := newTaskSeq(tasks, unnumbered(tasks)+1)
	return err
}

// newTaskSeq returns the sequence a new task takes after n-1 others numbered
// above the highest in tasks, or NextSeq's refusal.
func newTaskSeq(tasks []Task, n int) (int, error) {
	next, err := seqsAbove(tasks, n)
	if err != nil {
		return 0, fmt.Errorf("%w for a new task", err)
	}
	return next, nil
}

// BackfillSeqs numbers the tasks without a sequence, in order, above the
// highest any task carries, not the highest seen so far: that would duplicate
// sequences carried further down. It refuses, numbering none, with
// ValidateSeqRoom's error.
func BackfillSeqs(tasks []Task) error {
	next, err := backfillStart(tasks)
	if err != nil {
		return err
	}
	for i := range tasks {
		if tasks[i].Seq == 0 {
			tasks[i].Seq = next
			next++
		}
	}
	return nil
}

// ValidateSeqRoom reports whether BackfillSeqs can number every task without a
// sequence: it refuses, naming the task carrying the highest sequence, when
// the last it would hand out reaches the largest int.
func ValidateSeqRoom(tasks []Task) error {
	_, err := backfillStart(tasks)
	return err
}

// backfillStart returns the sequence backfill hands the first task without
// one, or ValidateSeqRoom's refusal.
func backfillStart(tasks []Task) (int, error) {
	n := unnumbered(tasks)
	if n == 0 {
		return 0, nil
	}
	next, err := seqsAbove(tasks, n)
	if err != nil {
		return 0, fmt.Errorf("%w for the tasks stored without one", err)
	}
	return next, nil
}

// unnumbered counts the tasks without a sequence.
func unnumbered(tasks []Task) int {
	n := 0
	for _, t := range tasks {
		if t.Seq == 0 {
			n++
		}
	}
	return n
}

// seqsAbove returns the first of n sequences numbered above the highest in
// tasks, refusing, and naming the task carrying the highest, when the last
// would reach the largest int.
func seqsAbove(tasks []Task, n int) (int, error) {
	highest := -1
	for i := range tasks {
		if highest < 0 || tasks[i].Seq > tasks[highest].Seq {
			highest = i
		}
	}
	if highest < 0 || tasks[highest].Seq <= 0 {
		return 1, nil
	}
	top := tasks[highest]
	if top.Seq >= math.MaxInt-n {
		return 0, fmt.Errorf("seq %d on task %s leaves no sequence", top.Seq, top.ID)
	}
	return top.Seq + 1, nil
}
