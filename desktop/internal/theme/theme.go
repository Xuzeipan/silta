// Package theme holds Silta's color palettes for light and dark appearances.
// Every text/surface pair is verified against WCAG AA (>= 4.5:1) in tests.
package theme

import "math"

const (
	// Terracotta is warm birch paper and burnt terracotta ink (default).
	Terracotta = "terracotta"
	// Moss is cool fjord slate and Nordic spruce green.
	Moss = "moss"
	// Brass is studio instrument graphite and burnished ochre brass.
	Brass = "brass"
)

// Palettes lists every selectable palette ID in display order.
var Palettes = []string{Terracotta, Moss, Brass}

// PaletteLabels lists the user-facing Chinese names matching Palettes.
var PaletteLabels = []string{"赤陶墨纸", "北欧松苔", "琥珀黄铜"}

// Normalize returns a valid palette ID, defaulting to Terracotta.
func Normalize(id string) string {
	switch id {
	case Moss:
		return Moss
	case Brass:
		return Brass
	default:
		return Terracotta
	}
}

// Label returns the display name of palette id.
func Label(id string) string {
	switch Normalize(id) {
	case Moss:
		return "北欧松苔"
	case Brass:
		return "琥珀黄铜"
	default:
		return "赤陶墨纸"
	}
}

// Index returns the index of id in Palettes.
func Index(id string) int {
	switch Normalize(id) {
	case Moss:
		return 1
	case Brass:
		return 2
	default:
		return 0
	}
}

// ByIndex returns the palette ID for index i.
func ByIndex(i int) string {
	if i >= 0 && i < len(Palettes) {
		return Palettes[i]
	}
	return Terracotta
}

// Colors is one appearance of Silta's UI. All values are #rrggbb hex strings
// calibrated from OKLCH so neutrals carry a subtle palette tint while keeping
// WCAG AA contrast for every text and badge pair.
type Colors struct {
	Background     string
	Surface        string
	SurfaceHover   string
	SurfacePressed string
	Subtle         string
	Sidebar        string
	Line           string
	Border         string
	Text           string
	Label          string
	Muted          string
	Accent         string
	AccentHover    string
	AccentPressed  string
	AccentSoft     string
	AccentSoftText string
	AccentText     string
	LocalFill      string
	LocalDot       string
	LocalText      string
	OnlineFill     string
	OnlineDot      string
	OnlineText     string
	Error          string
	ErrorFill      string
}

// Palette returns the default (Terracotta) palette for dark or light mode.
func Palette(dark bool) Colors {
	return PaletteFor(Terracotta, dark)
}

// PaletteFor returns colors for a named palette and system appearance.
func PaletteFor(name string, dark bool) Colors {
	switch Normalize(name) {
	case Moss:
		if dark {
			return Colors{
				Background:     "#131a1d",
				Surface:        "#1d272b",
				SurfaceHover:   "#243136",
				SurfacePressed: "#2c3c42",
				Subtle:         "#0e1417",
				Sidebar:        "#0f1518",
				Line:           "#233035",
				Border:         "#2f4047",
				Text:           "#edf3f2",
				Label:          "#a5b9bc",
				Muted:          "#7e969a",
				Accent:         "#4ec49b",
				AccentHover:    "#60d1aa",
				AccentPressed:  "#3eb289",
				AccentSoft:     "#16302a",
				AccentSoftText: "#7fe3be",
				AccentText:     "#0a1b16",
				LocalFill:      "#152e27",
				LocalDot:       "#4ec49b",
				LocalText:      "#83e4c0",
				OnlineFill:     "#2e2515",
				OnlineDot:      "#e5b34b",
				OnlineText:     "#f2cc7c",
				Error:          "#fca5a5",
				ErrorFill:      "#2e1619",
			}
		}
		return Colors{
			Background:     "#fbfdfc",
			Surface:        "#eef3f2",
			SurfaceHover:   "#e3ecea",
			SurfacePressed: "#d7e3e0",
			Subtle:         "#f2f6f5",
			Sidebar:        "#ebf1f0",
			Line:           "#dce5e3",
			Border:         "#cbd7d4",
			Text:           "#152224",
			Label:          "#445a5d",
			Muted:          "#5c7275",
			Accent:         "#0f7459",
			AccentHover:    "#0c614a",
			AccentPressed:  "#09503d",
			AccentSoft:     "#e1f2ec",
			AccentSoftText: "#0c5c47",
			AccentText:     "#f9fdfb",
			LocalFill:      "#e1f2ec",
			LocalDot:       "#15805e",
			LocalText:      "#0d5d44",
			OnlineFill:     "#f6ecda",
			OnlineDot:      "#b97a16",
			OnlineText:     "#774b08",
			Error:          "#b42318",
			ErrorFill:      "#fdecec",
		}

	case Brass:
		if dark {
			return Colors{
				Background:     "#161513",
				Surface:        "#211f1c",
				SurfaceHover:   "#2a2723",
				SurfacePressed: "#33302b",
				Subtle:         "#100f0d",
				Sidebar:        "#12110f",
				Line:           "#292622",
				Border:         "#39352f",
				Text:           "#f3f0ea",
				Label:          "#b6afa3",
				Muted:          "#8f887d",
				Accent:         "#d9a441",
				AccentHover:    "#e5b252",
				AccentPressed:  "#c59132",
				AccentSoft:     "#302615",
				AccentSoftText: "#f1c978",
				AccentText:     "#191308",
				LocalFill:      "#172c1e",
				LocalDot:       "#4cc374",
				LocalText:      "#84e1a1",
				OnlineFill:     "#302615",
				OnlineDot:      "#e1ad49",
				OnlineText:     "#f2cc7c",
				Error:          "#fca5a5",
				ErrorFill:      "#2f1716",
			}
		}
		return Colors{
			Background:     "#fdfcf9",
			Surface:        "#f3f0e8",
			SurfaceHover:   "#eae5d9",
			SurfacePressed: "#e0dacc",
			Subtle:         "#f6f4ee",
			Sidebar:        "#efeae0",
			Line:           "#e4dfd3",
			Border:         "#d4cdbe",
			Text:           "#1f1c16",
			Label:          "#595246",
			Muted:          "#6f6759",
			Accent:         "#8f5d0c",
			AccentHover:    "#784d08",
			AccentPressed:  "#643f06",
			AccentSoft:     "#f5ead6",
			AccentSoftText: "#6f4706",
			AccentText:     "#fdfbf7",
			LocalFill:      "#e2f3e7",
			LocalDot:       "#1e8449",
			LocalText:      "#145a32",
			OnlineFill:     "#f5ead6",
			OnlineDot:      "#b17410",
			OnlineText:     "#6f4706",
			Error:          "#b42318",
			ErrorFill:      "#fdecec",
		}

	default: // Terracotta
		if dark {
			return Colors{
				Background:     "#171513",
				Surface:        "#23201d",
				SurfaceHover:   "#2c2824",
				SurfacePressed: "#36312c",
				Subtle:         "#110f0e",
				Sidebar:        "#131110",
				Line:           "#2b2723",
				Border:         "#3b3530",
				Text:           "#f3eee8",
				Label:          "#b8aea4",
				Muted:          "#90867d",
				Accent:         "#e07043",
				AccentHover:    "#ea7f53",
				AccentPressed:  "#cd5f33",
				AccentSoft:     "#331e16",
				AccentSoftText: "#f7a480",
				AccentText:     "#1a0d07",
				LocalFill:      "#162c20",
				LocalDot:       "#4cc378",
				LocalText:      "#84e2a5",
				OnlineFill:     "#162638",
				OnlineDot:      "#5ca4f2",
				OnlineText:     "#95c5fb",
				Error:          "#fca5a5",
				ErrorFill:      "#301717",
			}
		}
		return Colors{
			Background:     "#fdfbf8",
			Surface:        "#f4efe9",
			SurfaceHover:   "#ebe4dc",
			SurfacePressed: "#e2d9cf",
			Subtle:         "#f7f3ee",
			Sidebar:        "#f1ebe4",
			Line:           "#e6ded5",
			Border:         "#d6cbc0",
			Text:           "#201a16",
			Label:          "#5c5048",
			Muted:          "#72655c",
			Accent:         "#b6441d",
			AccentHover:    "#9e3916",
			AccentPressed:  "#872f11",
			AccentSoft:     "#fae7df",
			AccentSoftText: "#8d3213",
			AccentText:     "#fffaf7",
			LocalFill:      "#e2f3e8",
			LocalDot:       "#1e8449",
			LocalText:      "#145a32",
			OnlineFill:     "#e2eefb",
			OnlineDot:      "#1f6ec4",
			OnlineText:     "#154d8c",
			Error:          "#b42318",
			ErrorFill:      "#fdecec",
		}
	}
}

// Contrast is the WCAG contrast ratio of two #rrggbb colors.
func Contrast(a, b string) float64 {
	l1 := luminance(a)
	l2 := luminance(b)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func luminance(hex string) float64 {
	r, g, b := parse(hex)
	return 0.2126*channel(r) + 0.7152*channel(g) + 0.722*channel(b)
}

func channel(v float64) float64 {
	v /= 255
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func parse(hex string) (r, g, b float64) {
	hex = stringsTrim(hex)
	if len(hex) != 6 {
		return 0, 0, 0
	}
	return float64(hexByte(hex[0:2])), float64(hexByte(hex[2:4])), float64(hexByte(hex[4:6]))
}

func stringsTrim(s string) string {
	if len(s) > 0 && s[0] == '#' {
		s = s[1:]
	}
	return s
}

func hexByte(s string) int {
	n := 0
	for _, c := range s {
		n *= 16
		switch {
		case c >= '0' && c <= '9':
			n += int(c - '0')
		case c >= 'a' && c <= 'f':
			n += int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			n += int(c-'A') + 10
		}
	}
	return n
}
