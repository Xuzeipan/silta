// Package place positions the translation panel against a selection.
// The rule matches the Silta prototype: default just under the selection,
// lined up with its left edge. If that would cover the next line or leave
// the screen, the panel moves above or to the side, and stays attached to
// the selection instead of jumping to a corner.
package place

// Box is an axis-aligned rectangle in top-left screen coordinates.
type Box struct {
	Left, Top, Right, Bottom float64
}

// Point is the panel's top-left corner.
type Point struct {
	Left, Top float64
}

func overlaps(a, b Box) bool {
	return a.Left < b.Right && a.Right > b.Left && a.Top < b.Bottom && a.Bottom > b.Top
}

func onScreen(bounds, box Box) bool {
	return box.Left >= bounds.Left-0.5 &&
		box.Top >= bounds.Top-0.5 &&
		box.Right <= bounds.Right+0.5 &&
		box.Bottom <= bounds.Bottom+0.5
}

func boxAt(left, top, width, height float64) Box {
	return Box{Left: left, Top: top, Right: left + width, Bottom: top + height}
}

// alignLeft keeps the panel's left edge on the selection, shifting only
// enough to stay on screen.
func alignLeft(selection Box, width float64, bounds Box) float64 {
	maxLeft := bounds.Left
	if bounds.Right-width > maxLeft {
		maxLeft = bounds.Right - width
	}
	left := selection.Left
	if left < bounds.Left {
		left = bounds.Left
	}
	if left > maxLeft {
		left = maxLeft
	}
	return left
}

// Input is the geometry Place needs. NextLine is nil when the selection
// has no following line. Gap defaults to 10.
type Input struct {
	Selection Box
	NextLine  *Box
	Width     float64
	Height    float64
	Bounds    Box
	Gap       float64
}

// Place returns where the panel's top-left corner should go.
func Place(in Input) Point {
	gap := in.Gap
	if gap == 0 {
		gap = 10
	}
	selection, width, height, bounds := in.Selection, in.Width, in.Height, in.Bounds
	left := alignLeft(selection, width, bounds)
	besideTop := selection.Top
	if in.NextLine != nil {
		lifted := in.NextLine.Top - gap - height
		if selection.Top < lifted {
			besideTop = selection.Top
		} else {
			besideTop = lifted
		}
	}
	candidates := []Point{
		{Left: left, Top: selection.Bottom + gap},
		{Left: left, Top: selection.Top - gap - height},
		{Left: selection.Right + gap, Top: besideTop},
		{Left: selection.Left - gap - width, Top: besideTop},
	}
	for _, candidate := range candidates {
		placed := boxAt(candidate.Left, candidate.Top, width, height)
		if !onScreen(bounds, placed) {
			continue
		}
		if overlaps(placed, selection) {
			continue
		}
		if in.NextLine != nil && overlaps(placed, *in.NextLine) {
			continue
		}
		return candidate
	}

	belowTop := selection.Bottom + gap
	belowBox := boxAt(left, belowTop, width, height)
	belowBlocked := belowTop+height > bounds.Bottom || (in.NextLine != nil && overlaps(belowBox, *in.NextLine))
	rawTop := belowTop
	if belowBlocked {
		rawTop = selection.Top - gap - height
	}
	top := rawTop
	if top < bounds.Top {
		top = bounds.Top
	}
	maxTop := bounds.Top
	if bounds.Bottom-height > maxTop {
		maxTop = bounds.Bottom - height
	}
	if top > maxTop {
		top = maxTop
	}
	return Point{Left: left, Top: top}
}

// PanelSize estimates the flyout before the translation arrives, so the
// placement decision sees the panel that will actually show. Full panels
// reserve room for the original and the translation. The height is capped;
// the view scrolls inside that cap instead of ellipsizing the text.
func PanelSize(full bool, text string) (width, height float64) {
	if !full {
		return 360, 156
	}
	width = 420
	lines := wrappedLines(text, 22)
	body := float64(lines*2*22 + 132)
	if body < 240 {
		body = 240
	}
	if body > 560 {
		body = 560
	}
	return width, body
}

func wrappedLines(text string, perLine int) int {
	if perLine < 1 {
		perLine = 1
	}
	if text == "" {
		return 1
	}
	lines := 0
	start := 0
	for i := 0; i <= len(text); i++ {
		if i == len(text) || text[i] == '\n' {
			n := runeCount(text[start:i])
			rows := n / perLine
			if n%perLine != 0 || n == 0 {
				rows++
			}
			lines += rows
			start = i + 1
		}
	}
	if lines < 1 {
		return 1
	}
	return lines
}

func runeCount(s string) int {
	n := 0
	for range s {
		n++
	}
	return n
}
