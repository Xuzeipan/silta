//go:build (!darwin || ios) && !linux

package main

import "github.com/Xuzeipan/silta/desktop/internal/capture"

func grab(float64) capture.Result {
	return capture.Result{Kind: capture.Unsupported}
}

func accessibilityTrusted() bool { return false }

func promptTrust()            {}
func namingSelection() string { return "" }
