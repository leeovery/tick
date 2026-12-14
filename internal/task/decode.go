package task

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
)

// decodeStored decodes data, part of a stored task, into v, a pointer to one
// of the package's JSON forms, saying a value of the wrong JSON type in Tick's
// words rather than encoding/json's, whose wording names Go types and changes
// with the toolchain. part names what data is ("" for the task itself, "note"
// or "transition"), so the error can say where the value sits.
func decodeStored(data []byte, v any, part string) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return notAnObject(part)
	}
	err := json.Unmarshal(data, v)
	typeErr, ok := errors.AsType[*json.UnmarshalTypeError](err)
	if !ok {
		return err
	}
	key, _, inList := strings.Cut(typeErr.Field, ".")
	if key == "" {
		return notAnObject(part)
	}
	typ := typeErr.Type
	if inList {
		typ = reflect.SliceOf(typ)
	}
	key = storedKey(v, key)
	return fmt.Errorf("%s must be %s", storedField(part, key), jsonKind(typ, key))
}

// notAnObject is the error for a stored task, or a part of one, that isn't a
// JSON object.
func notAnObject(part string) error {
	if part == "" {
		return errors.New("not a JSON object")
	}
	return fmt.Errorf("a %s must be a JSON object", part)
}

// timestampError is the error for a stored timestamp, named label, holding
// value, which doesn't parse. An absent or empty timestamp is named alone; a
// long one is quoted only as far as quotedLength characters.
func timestampError(label, value string) error {
	if value != "" {
		label += " " + quoteCapped(value)
	}
	return fmt.Errorf("%s must be a timestamp such as 2026-01-15T10:30:00Z", label)
}

// quotedLength is how many characters of a stored value a load error quotes.
const quotedLength = 40

// quoteCapped quotes value, cut to its first quotedLength characters and
// marked "…" when it holds more.
func quoteCapped(value string) string {
	if runes := []rune(value); len(runes) > quotedLength {
		return strconv.Quote(string(runes[:quotedLength])) + "…"
	}
	return strconv.Quote(value)
}

// storedField names key, a key of part, as a load error says it: bare for the
// task's own keys, "a note's text" for a part's, and a transition's at by what
// it holds, its time.
func storedField(part, key string) string {
	switch {
	case part == "":
		return key
	case key == "at":
		return "a " + part + "'s time"
	default:
		return "a " + part + "'s " + key
	}
}

// storedKey returns the key of *v's JSON form that key, as a line spells it,
// loads into: encoding/json matches keys ignoring case, so "Priority" loads
// into priority.
func storedKey(v any, key string) string {
	for field := range reflect.TypeOf(v).Elem().Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if strings.EqualFold(name, key) {
			return name
		}
	}
	return key
}

// jsonKind says what JSON value a field of type t, keyed key, holds: a list of
// notes or transitions is named for its key.
func jsonKind(t reflect.Type, key string) string {
	switch t.Kind() {
	case reflect.String:
		return "a string"
	case reflect.Bool:
		return "true or false"
	case reflect.Int:
		return "a whole number"
	case reflect.Slice:
		if t.Elem().Kind() == reflect.String {
			return "a list of strings"
		}
		return "a list of " + key
	default:
		return "a JSON object"
	}
}
