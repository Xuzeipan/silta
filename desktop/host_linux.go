//go:build linux

package main

import (
	"strings"

	"github.com/Xuzeipan/silta/desktop/internal/capture"
	"github.com/Xuzeipan/silta/desktop/internal/clip"
	"github.com/egoist/mygo"
)

// Linux does not read the selection out of another application. The
// shortcut translates the plain text already on the clipboard, which the
// user copied themselves. That is enough to exercise the flyout, the
// short and long layouts, and the local translator. The text stays on
// the clipboard.
func grab(float64) capture.Result {
	text := strings.TrimSpace(mygo.Clipboard.ReadText())
	if text == "" {
		return capture.Result{Kind: clip.Empty}
	}
	return capture.Result{Kind: clip.Text, Via: capture.Clipboard, Text: text}
}

func accessibilityTrusted() bool { return false }

func promptTrust()            {}
func namingSelection() string { return "" }
