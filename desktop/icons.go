package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// trayIcon is a 32×32 template image: black on transparent, so macOS tints
// it for the menu bar. Local is a bridge. Online is a globe. The title
// next to the icon says the same word as the flyout corner.
func trayIcon(local bool) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	ink := color.NRGBA{A: 255}
	if local {
		drawBridge(img, ink)
	} else {
		drawGlobe(img, ink)
	}
	return encodePNG(img)
}

func drawBridge(img *image.NRGBA, ink color.NRGBA) {
	for x := 5; x <= 26; x++ {
		for y := 13; y <= 16; y++ {
			img.SetNRGBA(x, y, ink)
		}
	}
	for _, x0 := range []int{7, 21} {
		for x := x0; x <= x0+3; x++ {
			for y := 16; y <= 26; y++ {
				img.SetNRGBA(x, y, ink)
			}
		}
	}
	for x := 12; x <= 19; x++ {
		img.SetNRGBA(x, 12, ink)
	}
}

func drawGlobe(img *image.NRGBA, ink color.NRGBA) {
	cx, cy, r := 15.5, 15.5, 10.0
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			dx, dy := float64(x)-cx, float64(y)-cy
			d := dx*dx + dy*dy
			ring := d <= r*r && d >= (r-1.6)*(r-1.6)
			meridian := dx*dx <= 1.2 && d <= r*r
			parallel := dy*dy <= 1.2 && d <= r*r
			if ring || meridian || parallel {
				img.SetNRGBA(x, y, ink)
			}
		}
	}
}

func appIconPNG() []byte {
	const n = 1024
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	bg := color.NRGBA{R: 28, G: 28, B: 30, A: 255}
	ink := color.NRGBA{R: 245, G: 245, B: 247, A: 255}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			img.SetNRGBA(x, y, bg)
		}
	}
	scale := n / 32
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	drawBridge(src, ink)
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			if src.NRGBAAt(x, y).A == 0 {
				continue
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					img.SetNRGBA(x*scale+dx, y*scale+dy, ink)
				}
			}
		}
	}
	return encodePNG(img)
}

func encodePNG(img image.Image) []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
