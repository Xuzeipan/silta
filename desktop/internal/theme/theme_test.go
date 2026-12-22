package theme

import "testing"

func TestSmallLabelsStayReadable(t *testing.T) {
	for _, name := range Palettes {
		for _, dark := range []bool{false, true} {
			p := PaletteFor(name, dark)
			for _, pair := range [][2]string{
				{p.Text, p.Background},
				{p.Label, p.Background},
				{p.Label, p.Subtle},
				{p.Text, p.Subtle},
				{p.Text, p.Surface},
				{p.Label, p.Surface},
				{p.Label, p.Sidebar},
				{p.Error, p.Background},
				{p.Error, p.ErrorFill},
				{p.AccentText, p.Accent},
				{p.AccentSoftText, p.AccentSoft},
				{p.LocalText, p.LocalFill},
				{p.OnlineText, p.OnlineFill},
			} {
				ratio := Contrast(pair[0], pair[1])
				if ratio < 4.5 {
					t.Errorf("palette=%s dark=%v %s on %s contrast %.2f < 4.5", name, dark, pair[0], pair[1], ratio)
				}
			}
		}
	}
}

func TestNormalizeAndLookup(t *testing.T) {
	if Normalize("") != Terracotta || Normalize("unknown") != Terracotta {
		t.Fatalf("unexpected default normalization")
	}
	for i, id := range Palettes {
		if Normalize(id) != id || Index(id) != i || ByIndex(i) != id || Label(id) == "" {
			t.Fatalf("palette metadata mismatch for %q", id)
		}
	}
}
