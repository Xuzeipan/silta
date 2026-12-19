//go:build darwin && !ios

package main

import (
	"time"

	"github.com/Xuzeipan/silta/desktop/internal/capture"
	"github.com/Xuzeipan/silta/desktop/internal/clip"
	"github.com/Xuzeipan/silta/desktop/internal/macos"
	"github.com/egoist/mygo"
)

func grab(primaryHeight float64) capture.Result {
	return capture.Grab(macAX{h: primaryHeight}, macBoard{}, macos.PostCopy, time.Sleep)
}

func accessibilityTrusted() bool { return macos.Trusted() }

func promptTrust() { macos.PromptTrust() }

type macAX struct{ h float64 }

func (m macAX) Trusted() bool { return macos.Trusted() }

func (m macAX) Focused() (capture.Selection, error) {
	return macos.FocusedSelection(m.h)
}

type macBoard struct{}

func (macBoard) ChangeCount() int { return macos.ChangeCount() }

func (macBoard) State() clip.State {
	if macos.Concealed() {
		return clip.State{Concealed: true}
	}
	return clip.State{Text: mygo.Clipboard.ReadText()}
}

func (macBoard) Snapshot() capture.Snapshot { return macos.TakeSnapshot() }

func (macBoard) Restore(s capture.Snapshot) error {
	snap, ok := s.(*macos.Snap)
	if !ok || snap == nil {
		return nil
	}
	return snap.Restore()
}

func (macBoard) WriteText(text string) error {
	mygo.Clipboard.WriteText(text)
	return nil
}

// Read only the explicit selection. Never simulate Copy for a naming draft.
func namingSelection() string {
	if !macos.Trusted() || macos.Concealed() {
		return ""
	}
	sel, err := macos.FocusedSelection(0)
	if err != nil {
		return ""
	}
	return sel.Text
}
