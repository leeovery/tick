package task

import (
	"strconv"
	"strings"
)

// deduplicateStrings normalizes each item using the provided function, filters empties,
// and returns unique items in first-occurrence order.
func deduplicateStrings(items []string, normalize func(string) string) []string {
	seen := make(map[string]bool)
	var result []string
	for _, item := range items {
		normalized := normalize(item)
		if normalized == "" {
			continue
		}
		if !seen[normalized] {
			seen[normalized] = true
			result = append(result, normalized)
		}
	}
	return result
}

// JoinValues joins a vocabulary's values for text that lists them: sep between
// each pair, and lastSep before the last, as "a, b or c".
func JoinValues[T ~string](values []T, sep, lastSep string) string {
	names := make([]string, len(values))
	for i, v := range values {
		names[i] = string(v)
	}
	if len(names) < 2 {
		return strings.Join(names, sep)
	}
	last := len(names) - 1
	return strings.Join(names[:last], sep) + lastSep + names[last]
}

// CountOf says n of something for text: "1 task", or "2 tasks" with many, the
// plural, for any other count.
func CountOf(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
