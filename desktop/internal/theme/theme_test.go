package theme

import "testing"

func TestSmallLabelsStayReadable(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p := Palette(dark)
		for _, pair := range [][2]string{
			{p.Text, p.Background},
			{p.Label, p.Background},
			{p.Label, p.Subtle},
			{p.Text, p.Subtle},
			{p.Error, p.Background},
			{p.LocalText, p.LocalFill},
			{p.OnlineText, p.OnlineFill},
		} {
			ratio := Contrast(pair[0], pair[1])
			if ratio < 4.5 {
				t.Errorf("dark=%v %s on %s contrast %.2f", dark, pair[0], pair[1], ratio)
			}
		}
	}
}
