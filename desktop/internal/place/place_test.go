package place

import "testing"

func bounds() Box {
	return Box{Left: 16, Top: 60, Right: 1424, Bottom: 800}
}

func TestPlaceDefaultsBelowSelection(t *testing.T) {
	pos := Place(Input{
		Selection: Box{Left: 200, Top: 200, Right: 480, Bottom: 222},
		Width:     420,
		Height:    160,
		Bounds:    bounds(),
	})
	if pos.Left != 200 || pos.Top != 232 {
		t.Fatalf("below = %+v, want left 200 top 232", pos)
	}
}

func TestPlaceMovesAboveWhenBelowCoversNextLine(t *testing.T) {
	next := Box{Left: 80, Top: 422, Right: 900, Bottom: 444}
	pos := Place(Input{
		Selection: Box{Left: 180, Top: 400, Right: 520, Bottom: 422},
		NextLine:  &next,
		Width:     420,
		Height:    180,
		Bounds:    bounds(),
	})
	if pos.Left != 180 || pos.Top != 210 {
		t.Fatalf("above = %+v, want left 180 top 210", pos)
	}
	if pos.Top+180 > 422 {
		t.Fatalf("panel bottom %v covers the next line", pos.Top+180)
	}
}

func TestPlaceStaysAboveLongLog(t *testing.T) {
	pos := Place(Input{
		Selection: Box{Left: 220, Top: 640, Right: 1100, Bottom: 760},
		Width:     640,
		Height:    360,
		Bounds:    bounds(),
	})
	if pos.Left != 220 || pos.Top != 270 {
		t.Fatalf("long = %+v, want left 220 top 270", pos)
	}
	if pos.Left >= 400 {
		t.Fatalf("panel jumped away from the selection: left %v", pos.Left)
	}
}

func TestPlaceUsesSideWhenAboveLeavesScreen(t *testing.T) {
	next := Box{Left: 40, Top: 220, Right: 700, Bottom: 242}
	pos := Place(Input{
		Selection: Box{Left: 80, Top: 200, Right: 280, Bottom: 220},
		NextLine:  &next,
		Width:     200,
		Height:    140,
		Bounds:    bounds(),
	})
	if pos.Left != 290 || pos.Top != 70 {
		t.Fatalf("side = %+v, want left 290 top 70", pos)
	}
}

func TestPanelSizeBriefIsShorterThanFull(t *testing.T) {
	bw, bh := PanelSize(false, "context deadline exceeded")
	fw, fh := PanelSize(true, "dial tcp 10.1.2.3:6379: connect: connection refused")
	if bh >= fh {
		t.Fatalf("brief height %v is not shorter than full %v", bh, fh)
	}
	if bw < 280 || fw < 280 {
		t.Fatalf("widths %v %v", bw, fw)
	}
	_, tall := PanelSize(true, repeat("context deadline exceeded\n", 80))
	if tall > 560 {
		t.Fatalf("tall panel %v exceeded the scroll cap", tall)
	}
}

func repeat(s string, n int) string {
	out := ""
	for range n {
		out += s
	}
	return out
}
