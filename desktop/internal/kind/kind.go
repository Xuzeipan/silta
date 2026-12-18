// Package kind decides whether a selection is a short term or a longer
// passage. A short term gets one sentence. A longer selection gets the
// full translation beside the complete original.
package kind

import "strings"

const (
	// Brief is a single word or a short term.
	Brief = "brief"
	// Full is a log line, a sentence, or anything longer.
	Full = "full"
)

// Of classifies text. Newlines, more than four words, or more than 48
// runes are a full translation. "context deadline exceeded" and
// "nil pointer dereference" stay brief. A log line does not.
func Of(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return Brief
	}
	if strings.Contains(text, "\n") {
		return Full
	}
	words := strings.Fields(text)
	if len(words) > 4 || runeLen(text) > 48 {
		return Full
	}
	return Brief
}

func runeLen(s string) int {
	n := 0
	for range s {
		n++
	}
	return n
}
