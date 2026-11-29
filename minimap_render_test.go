package main

import (
	"testing"
)

// minimapTestViewports are the client areas and cameras the field report could
// produce: the default window, a maximised window on a 150 % display, and a
// small window.
var minimapTestViewports = []clientRect{
	{X: 12, Y: 126, W: 756, H: 466},
	{X: 12, Y: 126, W: 1600, H: 900},
	{X: 12, Y: 126, W: 420, H: 240},
}

// TestMinimapBitmapTilesCoverTheBitmap pins the geometry the renderer indexes
// its own bitmap with: every pixel tile lies inside the bitmap, tiles are
// contiguous, and together they cover it exactly.
func TestMinimapBitmapTilesCoverTheBitmap(t *testing.T) {
	for ones := minPrefix; ones <= maxPrefix; ones++ {
		for _, area := range minimapTestViewports {
			v := newCanvasView(1)
			v.setArea(area)
			v.setSpec(mustSpec(t, cidrForOnes(ones)))
			for _, zoom := range []float64{0, 1, 8} {
				v.fit()
				if zoom > 0 {
					v.zoom *= zoom
					v.clamp()
				}
				mm, ok := minimapFor(v.spec, v, 17)
				if !ok {
					continue
				}
				covered := make([]int, mm.W*mm.H)
				for mr := 0; mr < mm.Rows; mr++ {
					for mc := 0; mc < mm.Cols; mc++ {
						x, y, w, h := mm.pixelRectLocal(mc, mr)
						if w <= 0 || h <= 0 || x < 0 || y < 0 || x+w > mm.W || y+h > mm.H {
							t.Fatalf("/%d area %+v zoom %v: tile %d,%d = %d,%d %dx%d outside %dx%d",
								ones, area, zoom, mc, mr, x, y, w, h, mm.W, mm.H)
						}
						for yy := y; yy < y+h; yy++ {
							for xx := x; xx < x+w; xx++ {
								covered[yy*mm.W+xx]++
							}
						}
						ax, ay, aw, ah := mm.pixelRect(mc, mr)
						if ax != x+mm.X || ay != y+mm.Y || aw != w || ah != h {
							t.Fatalf("/%d: absolute rect is not the local rect offset by the minimap origin", ones)
						}
					}
				}
				for i, n := range covered {
					if n != 1 {
						t.Fatalf("/%d area %+v zoom %v: bitmap pixel %d painted %d times", ones, area, zoom, i, n)
					}
				}
			}
		}
	}
}

// TestFillMinimapPixelsStaysInsideTheBitmap exercises the exact fill the
// renderer runs. The first field crash was an out-of-range write in this loop:
// it indexed the minimap's own bitmap with client coordinates.
func TestFillMinimapPixelsStaysInsideTheBitmap(t *testing.T) {
	for ones := minPrefix; ones <= maxPrefix; ones++ {
		c := newSubnetController()
		first := c.Select(cidrForOnes(ones))
		if first.Err != nil {
			t.Fatalf("/%d: %v", ones, first.Err)
		}
		// Every host answers once, then host 1 stops answering: after the demotion
		// misses it is offline (lost) while its neighbours stay healthy, so its
		// minimap block must show the offline colour, not the healthy one.
		for i := 1; i <= first.Spec.usable; i++ {
			c.Model().Observe(first.Session, i, true, true, uint32(i%40))
		}
		for k := 0; k < demotionMisses; k++ {
			c.Model().Observe(first.Session, 1, true, false, 0)
		}
		if got := c.Model().Host(1).state; got != stateLost {
			t.Fatalf("/%d: host 1 is %v, want lost", ones, got)
		}
		for _, area := range minimapTestViewports {
			v := newCanvasView(1)
			v.setArea(area)
			v.setSpec(first.Spec)
			v.fit()
			mm, ok := minimapFor(v.spec, v, 17)
			if !ok {
				continue
			}
			states := c.Model().MinimapStates(v.spec, mm)
			px := make([]uint32, mm.W*mm.H)
			if !fillMinimapPixels(px, mm, states) {
				t.Fatalf("/%d: fill refused a correct %dx%d bitmap", ones, mm.W, mm.H)
			}
			for i, p := range px {
				if p == 0 {
					t.Fatalf("/%d: bitmap pixel %d was never written", ones, i)
				}
			}
			// The offline host must survive aggregation.
			mc, mr := mmColumnRow(mm, v.spec, 1)
			x, y, w, h := mm.pixelRectLocal(mc, mr)
			want := dibColor(stateColor(stateLost))
			for yy := y; yy < y+h; yy++ {
				for xx := x; xx < x+w; xx++ {
					if px[yy*mm.W+xx] != want {
						t.Fatalf("/%d: offline host pixel %d,%d is %#x, want %#x",
							ones, xx, yy, px[yy*mm.W+xx], want)
					}
				}
			}
		}
	}
}

func TestFillMinimapPixelsRejectsBadBuffers(t *testing.T) {
	mm := minimap{X: 10, Y: 20, W: 8, H: 8, Cols: 8, Rows: 8}
	states := make([]hostState, 64)
	if fillMinimapPixels(make([]uint32, 63), mm, states) {
		t.Error("fill accepted a buffer smaller than the bitmap")
	}
	if fillMinimapPixels(make([]uint32, 64), mm, states[:63]) {
		t.Error("fill accepted too few block states")
	}
	if fillMinimapPixels(make([]uint32, 64), minimap{}, states) {
		t.Error("fill accepted an empty minimap")
	}
}

func cidrForOnes(ones int) string {
	cidr := []string{"10.0.0.0/16", "10.0.0.0/17", "10.0.0.0/18", "10.0.0.0/19",
		"10.0.0.0/20", "10.0.0.0/21", "10.0.0.0/22", "10.0.0.0/23", "192.168.1.0/24"}
	return cidr[ones-minPrefix]
}

// mmColumnRow maps a host index to the minimap block that contains it.
func mmColumnRow(mm minimap, spec netSpec, i int) (int, int) {
	col, row := spec.slotXY(spec.slotOf(i))
	mc := col * mm.Cols / spec.cols
	mr := row * mm.Rows / spec.rows
	if mc >= mm.Cols {
		mc = mm.Cols - 1
	}
	if mr >= mm.Rows {
		mr = mm.Rows - 1
	}
	return mc, mr
}

func mmRowCol(t *testing.T, mm minimap, spec netSpec, i int) int {
	t.Helper()
	mc, mr := mmColumnRow(mm, spec, i)
	return mr*mm.Cols + mc
}
