// Package theme holds the flyout colors. They follow light and dark, and
// the small labels are checked against the panel background.
package theme

import "math"

// Colors is one appearance of the flyout.
type Colors struct {
	Background string
	Text       string
	Label      string
	Subtle     string
	Line       string
	LocalFill  string
	LocalText  string
	OnlineFill string
	OnlineText string
	Error      string
}

// Palette returns colors for the system appearance. Label on Background
// is at least WCAG AA for small text.
func Palette(dark bool) Colors {
	if dark {
		return Colors{
			Background: "#1c1c1e",
			Text:       "#f5f5f7",
			Label:      "#e5e5ea",
			Subtle:     "#2c2c2e",
			Line:       "#3a3a3c",
			LocalFill:  "#166534",
			LocalText:  "#f0fdf4",
			OnlineFill: "#1d4ed8",
			OnlineText: "#eff6ff",
			Error:      "#fecaca",
		}
	}
	return Colors{
		Background: "#ffffff",
		Text:       "#1d1d1f",
		Label:      "#3a3a3c",
		Subtle:     "#f4f4f5",
		Line:       "#d4d4d8",
		LocalFill:  "#166534",
		LocalText:  "#f0fdf4",
		OnlineFill: "#1d4ed8",
		OnlineText: "#eff6ff",
		Error:      "#991b1b",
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
	return 0.2126*channel(r) + 0.7152*channel(g) + 0.0722*channel(b)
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
