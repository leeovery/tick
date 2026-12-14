package task

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	maxTagLength   = 30
	maxTagsPerTask = 10
)

// tagPattern matches strict kebab-case: one or more segments of lowercase alphanumeric
// characters separated by single hyphens.
var tagPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// NormalizeTag trims whitespace and lowercases a tag string.
func NormalizeTag(tag string) string {
	return strings.ToLower(strings.TrimSpace(tag))
}

// ValidateTag checks that a single tag a filter names is non-empty, matches
// kebab-case, and is at most 30 characters. A read saves nothing, so its
// refusal says nothing of saving; ValidateTags checks the tags a write saves.
func ValidateTag(tag string) error {
	return validateTag(tag, overLimit)
}

// validateTag checks tag as ValidateTag describes, refusing one past the
// length limit with tooLong.
func validateTag(tag string, tooLong func(what string, n, limit int) error) error {
	if tag == "" {
		return fmt.Errorf("tag cannot be empty")
	}
	if n := utf8.RuneCountInString(tag); n > maxTagLength {
		return tooLong(fmt.Sprintf("tag %q", tag), n, maxTagLength)
	}
	if !tagPattern.MatchString(tag) {
		return fmt.Errorf("tag %q must be kebab-case (lowercase alphanumeric segments separated by single hyphens)", tag)
	}
	return nil
}

// DeduplicateTags normalizes tags, filters empties, and returns unique tags in first-occurrence order.
func DeduplicateTags(tags []string) []string {
	return deduplicateStrings(tags, NormalizeTag)
}

// ValidateTags normalizes, filters empties, deduplicates, validates each tag, and checks count <= 10.
func ValidateTags(tags []string) error {
	if len(tags) == 0 {
		return nil
	}

	deduped := DeduplicateTags(tags)

	for _, tag := range deduped {
		if err := validateTag(tag, overLimitError); err != nil {
			return err
		}
	}

	if len(deduped) > maxTagsPerTask {
		return fmt.Errorf("too many tags: %d exceeds maximum of %d per task", len(deduped), maxTagsPerTask)
	}

	return nil
}
