package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// trayIcon returns a 32x32 Retina template PNG (black ink with smooth alpha on
// transparent) so macOS tints it automatically for light and dark menu bars.
// Local is a rounded on-device chip; Online is a cloud with a 4-point sparkle.
func trayIcon(local bool) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	ink := color.NRGBA{A: 255}
	if local {
		renderSDF(img, ink, chipSDF)
	} else {
		renderSDF(img, ink, cloudSparkleSDF)
	}
	return encodePNG(img)
}

// renderSDF rasterizes a signed distance field (negative inside, positive
// outside) into img with 4x4 supersampling for crisp Retina anti-aliasing.
func renderSDF(img *image.NRGBA, ink color.NRGBA, sdf func(x, y float64) float64) {
	b := img.Bounds()
	sx := 32.0 / float64(b.Dx())
	sy := 32.0 / float64(b.Dy())
	const sub = 4
	const invSub = 1.0 / float64(sub)
	const samples = float64(sub * sub)

	for py := b.Min.Y; py < b.Max.Y; py++ {
		for px := b.Min.X; px < b.Max.X; px++ {
			cov := 0.0
			for jy := range sub {
				y := (float64(py-b.Min.Y) + (float64(jy)+0.5)*invSub) * sy
				for jx := range sub {
					x := (float64(px-b.Min.X) + (float64(jx)+0.5)*invSub) * sx
					if sdf(x, y) <= 0 {
						cov++
					}
				}
			}
			if cov == 0 {
				continue
			}
			alpha := uint8(math.Round((cov / samples) * float64(ink.A)))
			if alpha > 0 {
				img.SetNRGBA(px, py, color.NRGBA{R: ink.R, G: ink.G, B: ink.B, A: alpha})
			}
		}
	}
}

// chipSDF draws a rounded processor chip with 8 pins and a solid inner core
// (local Ollama indicator) in 32x32 coordinates.
func chipSDF(x, y float64) float64 {
	// Outer chip body outline (stroke width 2.3).
	outer := math.Abs(sdRoundBox(x-16, y-16, 7.5, 7.5, 3.4)) - 1.15
	// Inner solid silicon core.
	core := sdRoundBox(x-16, y-16, 3.0, 3.0, 1.35)
	d := math.Min(outer, core)

	// 8 pins with rounded caps (stroke width 2.2 -> radius 1.1).
	const pr = 1.1
	pins := [][4]float64{
		{12.5, 5.1, 12.5, 8.0},
		{19.5, 5.1, 19.5, 8.0},
		{12.5, 24.0, 12.5, 26.9},
		{19.5, 24.0, 19.5, 26.9},
		{5.1, 12.5, 8.0, 12.5},
		{5.1, 19.5, 8.0, 19.5},
		{24.0, 12.5, 26.9, 12.5},
		{24.0, 19.5, 26.9, 19.5},
	}
	for _, p := range pins {
		d = math.Min(d, sdSegment(x, y, p[0], p[1], p[2], p[3])-pr)
	}
	return d
}

// cloudSparkleSDF draws a smooth cloud outline with a 4-point star sparkle
// centered inside (online API indicator) in 32x32 coordinates.
func cloudSparkleSDF(x, y float64) float64 {
	// Cloud silhouette as the tangent union of 3 circular puffs + flat base.
	leftPuff := sdCircle(x-9.6, y-19.0, 4.5)
	mainDome := sdCircle(x-15.2, y-14.6, 6.6)
	rightPuff := sdCircle(x-22.0, y-18.6, 4.9)
	base := sdBox(x-15.8, y-20.5, 6.2, 3.0)
	cloud := math.Min(math.Min(leftPuff, mainDome), math.Min(rightPuff, base))

	// Crisp 2.3px outer stroke along the union silhouette.
	outline := math.Abs(cloud) - 1.15

	// 4-point star sparkle centered optically inside the cloud.
	sparkle := sdSparkle(x-16.0, y-16.9, 4.35)
	return math.Min(outline, sparkle)
}

// bridgeSDF draws a clean arched bridge for the macOS app bundle icon.
func bridgeSDF(x, y float64) float64 {
	// Outer silhouette with arched bottom cutout.
	archOuter := sdRoundBox(x-16, y-16, 11.0, 9.5, 4.5)
	archHole := sdCircle(x-16, y-21.5, 5.2)
	holeBase := sdBox(x-16, y-24.5, 5.2, 4.0)
	cutout := math.Min(archHole, holeBase)
	return math.Max(archOuter, -cutout)
}

func sdCircle(x, y, r float64) float64 {
	return math.Hypot(x, y) - r
}

func sdBox(x, y, bx, by float64) float64 {
	dx := math.Abs(x) - bx
	dy := math.Abs(y) - by
	return math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) + math.Min(math.Max(dx, dy), 0)
}

func sdRoundBox(x, y, bx, by, r float64) float64 {
	return sdBox(x, y, bx-r, by-r) - r
}

func sdSegment(px, py, ax, ay, bx, by float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	denom := bax*bax + bay*bay
	h := 0.0
	if denom > 0 {
		h = (pax*bax + pay*bay) / denom
		if h < 0 {
			h = 0
		} else if h > 1 {
			h = 1
		}
	}
	return math.Hypot(pax-bax*h, pay-bay*h)
}

// sdSparkle evaluates an analytic 4-point star (astroid-like concave diamond).
func sdSparkle(x, y, r float64) float64 {
	ax := math.Abs(x) / r
	ay := math.Abs(y) / r
	const p = 0.56
	return (math.Pow(ax, p) + math.Pow(ay, p) - 1.0) * r * 0.5
}

func appIconPNG() []byte {
	const n = 1024
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	bg := color.NRGBA{R: 23, G: 21, B: 19, A: 255}
	ink := color.NRGBA{R: 243, G: 238, B: 232, A: 255}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			img.SetNRGBA(x, y, bg)
		}
	}
	fg := image.NewNRGBA(image.Rect(0, 0, n, n))
	renderSDF(fg, ink, bridgeSDF)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			c := fg.NRGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			a := float64(c.A) / 255.0
			out := color.NRGBA{
				R: uint8(math.Round(float64(bg.R)*(1-a) + float64(c.R)*a)),
				G: uint8(math.Round(float64(bg.G)*(1-a) + float64(c.G)*a)),
				B: uint8(math.Round(float64(bg.B)*(1-a) + float64(c.B)*a)),
				A: 255,
			}
			img.SetNRGBA(x, y, out)
		}
	}
	return encodePNG(img)
}

func encodePNG(img image.Image) []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
