// Package clip decides what a simulated copy is allowed to do.
// Concealed pasteboard items (org.nspasteboard.ConcealedType, used by
// 1Password and similar tools) are not translated and are not kept.
package clip

import "strings"

const (
	// Text is a selection that should be translated. It stays on the clipboard.
	Text = "text"
	// Concealed means the copy landed on a hidden pasteboard item.
	Concealed = "concealed"
	// Empty means the copy did not produce a selection.
	Empty = "empty"
)

// State is the pasteboard after a copy, from the app's point of view.
// Text is empty when Concealed is set: callers must not read a secret
// into this field.
type State struct {
	Concealed bool
	Text      string
}

// Decision is what to do with that pasteboard.
type Decision struct {
	Kind string
	// Text is the selection to translate. It is empty unless Kind is Text.
	Text string
	// Restore reports whether the previous pasteboard should be put back.
	// A real selection stays, which is the product: the English original
	// remains available to paste. A concealed copy is put back so the
	// secret does not stay as the clipboard contents we just created.
	Restore bool
}

// Decide classifies a copy. changed is false when the pasteboard change
// count did not move, which means the front app did not copy anything:
// the text still on the clipboard is the previous contents, not a selection.
func Decide(after State, changed bool) Decision {
	if after.Concealed {
		return Decision{Kind: Concealed, Restore: true}
	}
	text := strings.TrimSpace(after.Text)
	if !changed || text == "" {
		return Decision{Kind: Empty, Restore: changed}
	}
	return Decision{Kind: Text, Text: text, Restore: false}
}
