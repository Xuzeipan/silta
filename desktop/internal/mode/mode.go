// Package mode is the single source of the local/online labels.
// The menu-bar title, the flyout corner, and the flyout footer all come
// from Present, so they cannot disagree.
package mode

const (
	// Local is Ollama on the machine the user configured.
	Local = "local"
	// Online is the OpenAI-compatible endpoint the user configured.
	Online = "online"
)

// Presentation is every user-visible name for one mode.
type Presentation struct {
	ID      string
	Tray    string // menu-bar title, next to the icon
	Corner  string // flyout corner mark
	Channel string // flyout footer
	Icon    string // which tray drawing to use
}

// Present returns the labels for mode. Unknown values are local: that is
// the mode that does not send text off the machine.
func Present(id string) Presentation {
	if id == Online {
		return Presentation{ID: Online, Tray: "在线", Corner: "在线", Channel: "在线", Icon: Online}
	}
	return Presentation{ID: Local, Tray: "本地", Corner: "本地", Channel: "本地 Ollama", Icon: Local}
}

// Normalize returns Local or Online.
func Normalize(id string) string {
	if id == Online {
		return Online
	}
	return Local
}
