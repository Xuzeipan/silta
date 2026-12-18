// Package geom converts macOS Quartz rectangles into the top-left
// coordinates MyGo uses for windows.
package geom

// Rect is a rectangle in device-independent pixels.
type Rect struct {
	X, Y, W, H float64
}

// Empty reports whether the rectangle has no area.
func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

// QuartzToTopLeft converts a rectangle whose origin is the bottom-left
// of the primary display, with y growing upward, into top-left coordinates
// with y growing downward. primaryHeight is the primary display's height
// in points. Displays above the primary produce a negative Y, which is
// what MyGo uses for those screens.
func QuartzToTopLeft(x, y, w, h, primaryHeight float64) Rect {
	return Rect{X: x, Y: primaryHeight - (y + h), W: w, H: h}
}
