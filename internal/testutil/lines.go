package testutil

import "strings"

// NumberedLine is one line of a tasks.jsonl reference reading.
type NumberedLine struct {
	Num  int
	Text string
}

// ReferenceLines reads input the plain way tasks.jsonl's line reader is
// specified: split at each "\n", drop one "\r" from each line's end, and keep
// the lines left non-empty, each numbered by its 1-based place in the input.
func ReferenceLines(input string) []NumberedLine {
	var lines []NumberedLine
	for i, text := range strings.Split(input, "\n") {
		if text = strings.TrimSuffix(text, "\r"); text != "" {
			lines = append(lines, NumberedLine{Num: i + 1, Text: text})
		}
	}
	return lines
}
