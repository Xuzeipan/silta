package geom

import "testing"

func TestQuartzToTopLeft(t *testing.T) {
	bottom := QuartzToTopLeft(0, 0, 100, 20, 900)
	if bottom.Y != 880 || bottom.X != 0 || bottom.W != 100 || bottom.H != 20 {
		t.Fatalf("bottom = %+v", bottom)
	}
	top := QuartzToTopLeft(10, 880, 40, 20, 900)
	if top.Y != 0 || top.X != 10 {
		t.Fatalf("top = %+v", top)
	}
	above := QuartzToTopLeft(0, 900, 10, 10, 900)
	if above.Y != -10 {
		t.Fatalf("display above primary = %+v", above)
	}
}
