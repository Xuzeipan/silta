// Package capture turns one shortcut into the text to translate.
// Accessibility is preferred. A simulated copy is the fallback, and a
// concealed pasteboard is never treated as a selection.
package capture

import (
	"strings"
	"time"

	"github.com/Xuzeipan/silta/desktop/internal/clip"
	"github.com/Xuzeipan/silta/desktop/internal/geom"
)

const (
	// Accessibility means the focused control reported the selection.
	Accessibility = "accessibility"
	// Clipboard means a simulated copy reported the selection.
	Clipboard = "clipboard"
	// Permission means Accessibility is off and no selection was read.
	Permission = "permission"
	// Unsupported means this operating system cannot read a selection.
	Unsupported = "unsupported"
)

// Selection is text and geometry from the focused control.
type Selection struct {
	Text      string
	Context   string
	Bounds    geom.Rect
	HasBounds bool
	NextLine  *geom.Rect
}

// AccessibilityClient reads the focused control.
type AccessibilityClient interface {
	Trusted() bool
	Focused() (Selection, error)
}

// Board is the system clipboard, seen only through the clip policy.
type Board interface {
	ChangeCount() int
	State() clip.State
	// Snapshot copies whatever is needed to restore the pasteboard.
	// Implementations must not log the bytes.
	Snapshot() Snapshot
	Restore(Snapshot) error
	WriteText(string) error
}

// Snapshot is an opaque pasteboard backup.
type Snapshot interface {
	// Wipe zeros any secret the snapshot still holds.
	Wipe()
}

// Result is what the shortcut should show.
type Result struct {
	Kind      string
	Via       string
	Text      string
	Context   string
	Bounds    geom.Rect
	HasBounds bool
	NextLine  *geom.Rect
}

// Grab reads the selection. copy simulates the system copy shortcut.
// sleep waits for the pasteboard change count and must stay short.
func Grab(ax AccessibilityClient, board Board, copy func() error, sleep func(time.Duration)) Result {
	if ax != nil && ax.Trusted() {
		sel, err := ax.Focused()
		if err == nil {
			text := strings.TrimSpace(sel.Text)
			if text != "" {
				if board != nil {
					_ = board.WriteText(text)
				}
				sel.Text = text
				return fromSelection(sel, clip.Text, Accessibility)
			}
		}
	}
	if board == nil || copy == nil {
		return denied(ax)
	}
	before := board.ChangeCount()
	snap := board.Snapshot()
	if snap != nil {
		defer snap.Wipe()
	}
	if err := copy(); err != nil {
		return denied(ax)
	}
	if sleep == nil {
		sleep = func(time.Duration) {}
	}
	for range 16 {
		if board.ChangeCount() != before {
			break
		}
		sleep(20 * time.Millisecond)
	}
	changed := board.ChangeCount() != before
	decision := clip.Decide(board.State(), changed)
	if decision.Restore && snap != nil {
		_ = board.Restore(snap)
	}
	if decision.Kind != clip.Text {
		if decision.Kind == clip.Concealed {
			return Result{Kind: clip.Concealed, Via: Clipboard}
		}
		return denied(ax)
	}
	return Result{Kind: clip.Text, Via: Clipboard, Text: decision.Text}
}

func fromSelection(sel Selection, kind, via string) Result {
	return Result{
		Kind:      kind,
		Via:       via,
		Text:      sel.Text,
		Context:   strings.TrimSpace(sel.Context),
		Bounds:    sel.Bounds,
		HasBounds: sel.HasBounds,
		NextLine:  sel.NextLine,
	}
}

func denied(ax AccessibilityClient) Result {
	if ax == nil || !ax.Trusted() {
		return Result{Kind: Permission}
	}
	return Result{Kind: clip.Empty}
}
