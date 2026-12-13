package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// configEntry is one key of a git config file: the section it sits in, as written
// between the brackets, the key, and its value with comments and double quotes dropped.
// A key written with no value has hasValue false.
type configEntry struct {
	section  string
	key      string
	value    string
	hasValue bool
}

// readConfigEntries returns the keys of the git config file at path, in order. It reads
// git's syntax only as far as Tick needs: comments, quoting, and a key on the section
// header's line. Includes are not followed, and an unreadable file has no keys.
func readConfigEntries(path string) []configEntry {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	var entries []configEntry
	section := ""
	for line := range strings.Lines(string(data)) {
		line = stripConfigComment(line)
		if name, rest, isHeader := cutSectionHeader(line); isHeader {
			section, line = name, rest
		}
		key, value, hasValue := strings.Cut(line, "=")
		if key = strings.TrimSpace(key); key != "" {
			entries = append(entries, configEntry{section: section, key: key, value: configValue(value), hasValue: hasValue})
		}
	}
	return entries
}

// stripConfigComment returns a git config line, trimmed, without the comment a # or ;
// opens outside double quotes.
func stripConfigComment(line string) string {
	quoted := false
	for i, r := range line {
		switch {
		case r == '"':
			quoted = !quoted
		case (r == '#' || r == ';') && !quoted:
			return strings.TrimSpace(line[:i])
		}
	}
	return strings.TrimSpace(line)
}

// cutSectionHeader splits a git config line opening with a [section] header into the
// section's name and the rest of the line. An unclosed header names no section.
func cutSectionHeader(line string) (section, rest string, isHeader bool) {
	inner, isHeader := strings.CutPrefix(line, "[")
	if !isHeader {
		return "", line, false
	}
	section, rest, closed := strings.Cut(inner, "]")
	if !closed {
		return "", "", true
	}
	return strings.TrimSpace(section), strings.TrimSpace(rest), true
}

// configValue returns a raw git config value without its double quotes, trimmed.
func configValue(raw string) string {
	return strings.TrimSpace(strings.ReplaceAll(raw, `"`, ""))
}

// isBareRepository reports whether the git config in commonDir sets core.bare to true;
// as in git, a key with no value is true. An unreadable config counts as not bare.
func isBareRepository(commonDir string) bool {
	bare := false
	for _, entry := range readConfigEntries(filepath.Join(commonDir, "config")) {
		if strings.EqualFold(entry.section, "core") && strings.EqualFold(entry.key, "bare") {
			bare = !entry.hasValue || slices.Contains([]string{"true", "yes", "on", "1"}, strings.ToLower(entry.value))
		}
	}
	return bare
}

// submodulePaths holds the slash-separated paths, relative to a checkout's root, that its
// .gitmodules lists for submodules.
type submodulePaths map[string]bool

// readSubmodulePaths returns the submodule paths the .gitmodules file in root lists. A
// missing or unreadable .gitmodules lists none.
func readSubmodulePaths(root string) submodulePaths {
	paths := submodulePaths{}
	for _, entry := range readConfigEntries(filepath.Join(root, ".gitmodules")) {
		if isSubmoduleSection(entry.section) && strings.EqualFold(entry.key, "path") {
			paths[entry.value] = true
		}
	}
	return paths
}

// isSubmoduleSection reports whether a config section, as written between the brackets,
// is a named submodule's: submodule "name", or the older submodule.name.
func isSubmoduleSection(section string) bool {
	if prefix, _, quoted := strings.Cut(section, `"`); quoted {
		return strings.EqualFold(strings.TrimSpace(prefix), "submodule")
	}
	prefix, name, dotted := strings.Cut(section, ".")
	return dotted && name != "" && strings.EqualFold(prefix, "submodule")
}

// lists reports whether dir, at or below root, is at a path paths lists.
func (paths submodulePaths) lists(root, dir string) bool {
	rel, err := filepath.Rel(root, dir)
	return err == nil && paths[filepath.ToSlash(rel)]
}
