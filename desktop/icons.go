package main

import _ "embed"

//go:embed resources/silta-bodyTemplate@2x.png
var trayTemplatePNG []byte

// trayIcon returns the Retina template PNG (black ink with smooth alpha on
// transparent) so macOS tints it automatically for light and dark menu bars.
func trayIcon() []byte {
	return trayTemplatePNG
}
