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

func TestTrayIconsTemplateAndAntiAliased(t *testing.T) {
	localBytes := trayIcon(true)
	onlineBytes := trayIcon(false)
	if bytes.Equal(localBytes, onlineBytes) {
		t.Fatal("local and online tray icons are identical")
	}
	for name, raw := range map[string][]byte{"local": localBytes, "online": onlineBytes} {
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("%s decode: %v", name, err)
		}
		if img.Bounds() != image.Rect(0, 0, 32, 32) {
			t.Fatalf("%s bounds = %v, want 32x32", name, img.Bounds())
		}
		if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
			t.Fatalf("%s corner pixel should be transparent, got alpha=%d", name, a)
		}
		opaque, smooth := 0, 0
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				_, _, _, a := img.At(x, y).RGBA()
				a8 := a >> 8
				if a8 == 255 {
					opaque++
				} else if a8 > 0 {
					smooth++
				}
			}
		}
		if opaque < 40 || smooth < 10 {
			t.Fatalf("%s icon looks empty or unaliased: opaque=%d smooth=%d", name, opaque, smooth)
		}
	}
}

func TestRenderTrayIconPreview(t *testing.T) {
	outDir := os.Getenv("SILTA_SNAP_DIR")
	if outDir == "" {
		t.Skip("set SILTA_SNAP_DIR to export tray icon preview")
	}
	// Render a side-by-side preview sheet: dark bar + light bar, both 1x and 4x.
	sheet := image.NewNRGBA(image.Rect(0, 0, 420, 220))
	fillRect := func(r image.Rectangle, c color.NRGBA) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				sheet.SetNRGBA(x, y, c)
			}
		}
	}
	fillRect(image.Rect(0, 0, 420, 110), color.NRGBA{R: 26, G: 24, B: 22, A: 255})
	fillRect(image.Rect(0, 110, 420, 220), color.NRGBA{R: 244, G: 240, B: 234, A: 255})

	blitTinted := func(raw []byte, dstX, dstY, scale int, tint color.NRGBA) {
		src, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		for sy := 0; sy < 32; sy++ {
			for sx := 0; sx < 32; sx++ {
				_, _, _, a16 := src.At(sx, sy).RGBA()
				a := float64(a16) / 65535.0
				if a == 0 {
					continue
				}
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						px, py := dstX+sx*scale+dx, dstY+sy*scale+dy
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
	localPNG := trayIcon(true)
	onlinePNG := trayIcon(false)

	// Dark strip: 1x (32px) and 3x (96px)
	blitTinted(localPNG, 24, 39, 1, lightInk)
	blitTinted(onlinePNG, 76, 39, 1, lightInk)
	blitTinted(localPNG, 160, 7, 3, lightInk)
	blitTinted(onlinePNG, 290, 7, 3, lightInk)

	// Light strip: 1x (32px) and 3x (96px)
	blitTinted(localPNG, 24, 149, 1, darkInk)
	blitTinted(onlinePNG, 76, 149, 1, darkInk)
	blitTinted(localPNG, 160, 117, 3, darkInk)
	blitTinted(onlinePNG, 290, 117, 3, darkInk)

	f, err := os.Create(filepath.Join(outDir, "tray-icons-preview.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, sheet); err != nil {
		t.Fatal(err)
	}
}
