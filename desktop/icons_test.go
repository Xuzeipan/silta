package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestTrayIconTemplateAndAntiAliased(t *testing.T) {
	raw := trayIcon()
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("trayIcon decode: %v", err)
	}
	b := img.Bounds()
	if b.Dx() < 16 || b.Dy() != 36 {
		t.Fatalf("trayIcon bounds = %v, want 36px-tall @2x Retina template", b)
	}
	opaque, smooth, transparent := 0, 0, 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			a8 := a >> 8
			switch {
			case a8 == 0:
				transparent++
			case a8 == 255:
				opaque++
			default:
				smooth++
			}
		}
	}
	if opaque < 40 || smooth < 10 || transparent < 40 {
		t.Fatalf("trayIcon looks empty, opaque, or unaliased: opaque=%d smooth=%d transparent=%d", opaque, smooth, transparent)
	}
}

func TestRenderTrayIconPreview(t *testing.T) {
	outDir := os.Getenv("SILTA_SNAP_DIR")
	if outDir == "" {
		t.Skip("set SILTA_SNAP_DIR to export tray icon preview")
	}
	// Render a side-by-side preview sheet: dark bar + light bar, both 1x and 3x.
	sheet := image.NewNRGBA(image.Rect(0, 0, 420, 240))
	fillRect := func(r image.Rectangle, c color.NRGBA) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				sheet.SetNRGBA(x, y, c)
			}
		}
	}
	fillRect(image.Rect(0, 0, 420, 120), color.NRGBA{R: 26, G: 24, B: 22, A: 255})
	fillRect(image.Rect(0, 120, 420, 240), color.NRGBA{R: 244, G: 240, B: 234, A: 255})

	blitTinted := func(raw []byte, dstX, dstY, scale int, tint color.NRGBA) {
		src, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		sb := src.Bounds()
		for sy := sb.Min.Y; sy < sb.Max.Y; sy++ {
			for sx := sb.Min.X; sx < sb.Max.X; sx++ {
				_, _, _, a16 := src.At(sx, sy).RGBA()
				a := float64(a16) / 65535.0
				if a == 0 {
					continue
				}
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						px, py := dstX+(sx-sb.Min.X)*scale+dx, dstY+(sy-sb.Min.Y)*scale+dy
						bg := sheet.NRGBAAt(px, py)
						sheet.SetNRGBA(px, py, color.NRGBA{
							R: uint8(float64(bg.R)*(1-a) + float64(tint.R)*a),
							G: uint8(float64(bg.G)*(1-a) + float64(tint.G)*a),
							B: uint8(float64(bg.B)*(1-a) + float64(tint.B)*a),
							A: 255,
						})
					}
				}
			}
		}
	}

	lightInk := color.NRGBA{R: 243, G: 238, B: 232, A: 255}
	darkInk := color.NRGBA{R: 31, G: 26, B: 23, A: 255}
	iconPNG := trayIcon()

	// Dark strip: 1x and 3x
	blitTinted(iconPNG, 32, 42, 1, lightInk)
	blitTinted(iconPNG, 160, 6, 3, lightInk)

	// Light strip: 1x and 3x
	blitTinted(iconPNG, 32, 162, 1, darkInk)
	blitTinted(iconPNG, 160, 126, 3, darkInk)

	f, err := os.Create(filepath.Join(outDir, "tray-icons-preview.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, sheet); err != nil {
		t.Fatal(err)
	}
}
