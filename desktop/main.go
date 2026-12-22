// Silta is a macOS menu-bar translator. One shortcut reads the selection
// in the front app, leaves that English text on the clipboard, and shows
// the translation in a flyout that does not take the keyboard.
package main

import (
	"log"

	"github.com/egoist/mygo"
)

func main() {
	mygo.App.SetName("Silta")
	mygo.App.SetVersion(appVersion)
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	app := newApp()
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(app.ready)
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
