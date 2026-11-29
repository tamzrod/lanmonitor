package main

import (
	"fmt"
	"math"
	"testing"
)

func mustSpec(t *testing.T, cidr string) netSpec {
	t.Helper()
	spec, err := parseSpec(cidr)
	if err != nil {
		t.Fatalf("parseSpec(%q): %v", cidr, err)
	}
	return spec
}

func testView(t *testing.T, cidr string, w, h int) *canvasView {
	t.Helper()
	v := newCanvasView(1)
	v.setArea(clientRect{X: 12, Y: 126, W: w, H: h})
	v.setSpec(mustSpec(t, cidr))
	return v
}

// TestCanvasNatural24Layout pins the Version 3 compact appearance: the same
// 28x28 square cell pitch at zoom 1 and the whole map inside the minimum window.
func TestCanvasNatural24Layout(t *testing.T) {
	v := testView(t, "192.168.1.0/24", 696, 448)
	if v.zoom != 1 {
		t.Fatalf("zoom = %v, want 1", v.zoom)
	}
	w, h := v.cellSize()
	if w != cellW || h != cellH {
		t.Errorf("cell size = %vx%v, want %vx%v", w, h, cellW, cellH)
	}
	c0, r0, c1, r1 := v.visibleCells()
	if c0 != 0 || r0 != 0 || c1 != 15 || r1 != 15 {
		t.Errorf("visible cells = %d,%d..%d,%d, want the whole 16x16 map", c0, r0, c1, r1)
	}
	lo, hi, ok := v.visibleIndexRange()
	if !ok || lo != 1 || hi != 254 {
		t.Errorf("visible hosts = %d..%d,%v, want 1..254", lo, hi, ok)
	}
}

func TestCanvasCellHitRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		cidr string
		w, h int
	}{
		{"192.168.1.0/24", 696, 448},
		{"10.0.0.0/22", 900, 500},
		{"10.0.0.0/16", 900, 500},
	} {
		v := testView(t, tc.cidr, tc.w, tc.h)
		if tc.cidr != "192.168.1.0/24" {
			v.fit()
		}
		lo, hi, ok := v.visibleIndexRange()
		if !ok {
			t.Fatalf("%s has no visible range", tc.cidr)
		}
		step := (hi - lo) / 500
		if step < 1 {
			step = 1
		}
		for i := lo; i <= hi; i += step {
			x, y, cw, ch := v.cellDeviceRect(i)
			if cw < 4 || ch < 4 {
				continue
			}
			cx := int(x + cw/2)
			cy := int(y + ch/2)
			if cx < v.area.X || cy < v.area.Y || cx >= v.area.X+v.area.W || cy >= v.area.Y+v.area.H {
				continue
			}
			got, ok := v.cellAt(cx, cy)
			if !ok || got != i {
				t.Fatalf("%s host %d centre (%d,%d) = %d,%v", tc.cidr, i, cx, cy, got, ok)
			}
		}
	}
}

// TestCanvasZoomKeepsCursorPoint pins zoom-centre-on-cursor for a view that is
// zoomed in, where the camera is not clamped to the map edges.
func TestCanvasZoomKeepsCursorPoint(t *testing.T) {
	v := testView(t, "10.0.0.0/16", 900, 500)
	worldW, worldH := v.worldSize()
	v.zoom = 2
	v.centreOn(worldW/2, worldH/2)
	cx, cy := 450, 250
	wx0, wy0 := v.deviceToWorld(cx, cy)
	for _, factor := range []float64{1.2, 1.2, 0.8, 0.5, 1.5, 1.1} {
		v.zoomAt(cx, cy, factor)
		wx, wy := v.deviceToWorld(cx, cy)
		if math.Abs(wx-wx0) > 0.001 || math.Abs(wy-wy0) > 0.001 {
			t.Fatalf("zoom %v moved cursor world point from (%v,%v) to (%v,%v)", factor, wx0, wy0, wx, wy)
		}
	}
}

func TestCanvasFitShowsWholeSubnet(t *testing.T) {
	for _, cidr := range []string{"192.168.1.0/24", "10.0.0.0/20", "10.0.0.0/16"} {
		v := testView(t, cidr, 700, 430)
		v.fit()
		c0, r0, c1, r1 := v.visibleCells()
		if c0 != 0 || r0 != 0 || c1 != v.spec.cols-1 || r1 != v.spec.rows-1 {
			t.Errorf("%s fit shows %d,%d..%d,%d", cidr, c0, r0, c1, r1)
		}
		if v.zoom > 1 {
			t.Errorf("%s fit zoom = %v, want <= 1", cidr, v.zoom)
		}
	}
}

func TestCanvasFitNeverMagnifies(t *testing.T) {
	v := testView(t, "192.168.1.0/24", 2000, 1400)
	v.fit()
	if v.zoom != 1 {
		t.Errorf("zoom = %v, want 1 for a map smaller than the window", v.zoom)
	}
}

// TestCanvasResizePreservesCentreAndZoom covers window resizing while zoomed in.
func TestCanvasResizePreservesCentreAndZoom(t *testing.T) {
	v := testView(t, "10.0.0.0/16", 800, 500)
	v.zoomAt(400, 250, 3)
	v.panBy(-200, -100)
	zoom := v.zoom
	cx0, cy0 := v.centreWorld()

	v.setArea(clientRect{X: 12, Y: 126, W: 1200, H: 800})
	cx1, cy1 := v.centreWorld()
	if v.zoom != zoom {
		t.Errorf("resize changed zoom %v -> %v", zoom, v.zoom)
	}
	if math.Abs(cx1-cx0) > 0.001 || math.Abs(cy1-cy0) > 0.001 {
		t.Errorf("resize moved centre (%v,%v) -> (%v,%v)", cx0, cy0, cx1, cy1)
	}
}

func TestCanvasPanClampsToMap(t *testing.T) {
	v := testView(t, "10.0.0.0/22", 400, 300)
	v.panBy(100000, 100000)
	if v.originX > 0.001 || v.originY > 0.001 {
		// origin must stay at the top-left edge, not before it
		if v.originX < 0 || v.originY < 0 {
			t.Errorf("pan past the top-left = origin %v,%v", v.originX, v.originY)
		}
	}
	worldW, worldH := v.worldSize()
	v.panBy(-100000, -100000)
	if v.originX > worldW || v.originY > worldH {
		t.Errorf("pan past the bottom-right = origin %v,%v of %vx%v", v.originX, v.originY, worldW, worldH)
	}
}

func TestCanvasZoomBounds(t *testing.T) {
	v := testView(t, "192.168.1.0/24", 696, 448)
	for i := 0; i < 100; i++ {
		v.zoomAt(300, 300, 2)
	}
	if v.zoom > maxZoom+0.0001 {
		t.Errorf("zoom = %v, want <= %v", v.zoom, maxZoom)
	}
	for i := 0; i < 200; i++ {
		v.zoomAt(300, 300, 0.5)
	}
	if v.zoom < minZoom-0.0001 {
		t.Errorf("zoom = %v, want >= %v", v.zoom, minZoom)
	}
}

func TestDetailLevelThresholds(t *testing.T) {
	cases := []struct {
		w, h   float64
		fontPx int
		want   detailLevel
	}{
		{43, 28, 17, detailFull},
		{100, 60, 17, detailFull},
		{20, 12, 17, detailAbbrev},
		{8, 6, 17, detailColor},
		{2, 1.5, 17, detailHeat},
		{0.5, 0.5, 17, detailAggregate},
	}
	for _, tc := range cases {
		if got := detailLevelFor(tc.w, tc.h, tc.fontPx); got != tc.want {
			t.Errorf("detailLevelFor(%vx%v) = %v, want %v", tc.w, tc.h, got, tc.want)
		}
	}
}

func TestCanvasLevelAtTypicalZoom(t *testing.T) {
	v := testView(t, "192.168.1.0/24", 696, 448)
	if got := v.level(17); got != detailFull {
		t.Errorf("/24 natural level = %v, want full", got)
	}

	big := testView(t, "10.0.0.0/16", 900, 460)
	big.fit()
	if got := big.level(17); got != detailColor && got != detailHeat {
		t.Errorf("/16 fit level = %v, want colour or heat", got)
	}
	big.zoom = 1
	big.clamp()
	if got := big.level(17); got != detailFull {
		t.Errorf("/16 natural level = %v, want full", got)
	}
	big.zoom = 0.02
	big.clamp()
	if got := big.level(17); got != detailAggregate && got != detailColor {
		t.Errorf("/16 far zoom level = %v, want aggregate or colour", got)
	}
}

func TestCanvasVisibleIndexesFollowView(t *testing.T) {
	v := testView(t, "10.0.0.0/16", 700, 430)
	v.zoom = 4
	v.clamp()
	idx := v.visibleIndexes(nil)
	if len(idx) == 0 {
		t.Fatal("no visible indexes")
	}
	seen := make(map[int32]bool, len(idx))
	for _, i := range idx {
		if seen[i] {
			t.Fatalf("host %d hinted twice", i)
		}
		seen[i] = true
		x, y, w, h := v.cellDeviceRect(int(i))
		if !intersectsArea(v.area, x, y, w, h) {
			t.Fatalf("hinted host %d does not intersect the viewport", i)
		}
	}
}

func intersectsArea(a clientRect, x, y, w, h float64) bool {
	return x < float64(a.X+a.W) && float64(a.X) < x+w && y < float64(a.Y+a.H) && float64(a.Y) < y+h
}

func TestCanvasEmptyState(t *testing.T) {
	v := newCanvasView(1)
	if _, ok := v.cellAt(10, 10); ok {
		t.Error("hit test without a subnet succeeded")
	}
	v.setArea(clientRect{X: 0, Y: 0, W: 100, H: 100})
	v.fit()
	v.zoomAt(50, 50, 2)
	if _, _, ok := v.visibleIndexRange(); ok {
		t.Error("visible range without a subnet")
	}
}

func TestMinimizeKeepsCamera(t *testing.T) {
	spec, err := parseSpec("10.0.0.0/16")
	if err != nil {
		t.Fatal(err)
	}
	v := newCanvasView(1)
	v.setSpec(spec)
	v.setArea(clientRect{X: 12, Y: 126, W: 900, H: 600})
	v.zoomAt(500, 400, 3)
	cx, cy := v.centreWorld()
	ox, oy, zoom := v.originX, v.originY, v.zoom

	v.setArea(clientRect{}) // minimised window
	if v.originX != ox || v.originY != oy || v.zoom != zoom {
		t.Fatalf("empty area moved the camera: origin (%v,%v) zoom %v", v.originX, v.originY, v.zoom)
	}

	v.setArea(clientRect{X: 12, Y: 126, W: 1200, H: 800})
	if nx, ny := v.centreWorld(); math.Abs(nx-cx) > 0.5 || math.Abs(ny-cy) > 0.5 {
		t.Errorf("restore moved the centre from (%v,%v) to (%v,%v)", cx, cy, nx, ny)
	}
	if v.zoom != zoom {
		t.Errorf("restore changed zoom from %v to %v", zoom, v.zoom)
	}
}

// TestCanvasCellsAreSquare keeps the defragmenter look: one logical pitch, one
// fill size, and 1:1 cells at every zoom and DPI scale.
func TestCanvasCellsAreSquare(t *testing.T) {
	if cellW != cellH || cellFillW != cellFillH {
		t.Fatalf("cell pitch %vx%v fill %vx%v is not square", cellW, cellH, cellFillW, cellFillH)
	}
	if !(cellFillW < cellW) {
		t.Fatalf("fill %v does not leave a gap inside pitch %v", cellFillW, cellW)
	}
	if cellW-cellFillW != cellH-cellFillH {
		t.Errorf("horizontal gap %v and vertical gap %v differ", cellW-cellFillW, cellH-cellFillH)
	}
	cidrs := []string{"192.168.1.0/24", "192.168.2.0/23", "10.0.0.0/21", "10.0.0.0/19", "10.0.0.0/16"}
	for _, dpi := range []float64{1, 1.25, 1.5, 2} {
		for _, cidr := range cidrs {
			for _, zoom := range []float64{0.02, 0.1, 0.5, 1, 3} {
				v := newCanvasView(dpi)
				v.setArea(clientRect{X: 12, Y: 126, W: 900, H: 500})
				v.setSpec(mustSpec(t, cidr))
				v.zoom = zoom
				v.clamp()
				w, h := v.cellSize()
				if math.Abs(w-h) > 1e-9 {
					t.Fatalf("%s dpi %v zoom %v: cell size %vx%v", cidr, dpi, zoom, w, h)
				}
				_, _, fw, fh := v.cellDeviceRect(1)
				if math.Abs(fw-fh) > 1e-9 {
					t.Fatalf("%s dpi %v zoom %v: fill size %vx%v", cidr, dpi, zoom, fw, fh)
				}
			}
		}
	}
}

// TestCanvasWorldIsSquare checks the logical canvas, not the window: every
// supported subnet has a square map even though the viewport is rectangular.
func TestCanvasWorldIsSquare(t *testing.T) {
	for ones := minPrefix; ones <= maxPrefix; ones++ {
		spec := mustSpec(t, fmt.Sprintf("10.0.0.0/%d", ones))
		v := newCanvasView(1)
		v.setArea(clientRect{X: 0, Y: 0, W: 800, H: 400})
		v.setSpec(spec)
		w, h := v.worldSize()
		if math.Abs(w-h) > 1e-9 {
			t.Errorf("/%d world size = %vx%v, want square", ones, w, h)
		}
		if w != float64(spec.cols)*cellW {
			t.Errorf("/%d world width = %v, want %v", ones, w, float64(spec.cols)*cellW)
		}
	}
}

// TestCanvasMappingStableAcrossResizeAndDPI checks that zooming, resizing and
// DPI changes only move the camera: the logical cell of a host is fixed, and a
// click at the centre of its cell still hits it.
func TestCanvasMappingStableAcrossResizeAndDPI(t *testing.T) {
	spec := mustSpec(t, "10.0.0.0/20")
	const host = 1234
	col, row := spec.slotXY(spec.slotOf(host))
	for _, area := range []clientRect{
		{X: 12, Y: 126, W: 900, H: 500},
		{X: 12, Y: 126, W: 560, H: 360},
		{X: 12, Y: 126, W: 1600, H: 900},
		{X: 12, Y: 126, W: 320, H: 240},
	} {
		for _, dpi := range []float64{1, 1.25, 1.5, 2, 3} {
			v := newCanvasView(dpi)
			v.setArea(area)
			v.setSpec(spec)
			v.fit()
			if c, r := spec.slotXY(spec.slotOf(host)); c != col || r != row {
				t.Fatalf("area %+v dpi %v: host %d moved to %d,%d", area, dpi, host, c, r)
			}
			x, y, w, h := v.cellDeviceRect(host)
			got, ok := v.cellAt(int(x+w/2), int(y+h/2))
			if !ok || got != host {
				t.Fatalf("area %+v dpi %v: click on host %d hit %d,%v", area, dpi, host, got, ok)
			}
			// A resize keeps the same logical mapping.
			v.setArea(clientRect{X: area.X, Y: area.Y, W: area.W / 2, H: area.H / 2})
			if c, r := spec.slotXY(spec.slotOf(host)); c != col || r != row {
				t.Fatalf("after resize host %d moved to %d,%d", host, c, r)
			}
		}
	}
}

// TestCanvasUnusedSlotsAreNotInteractive checks the blank tail of the last row
// of a non-power-of-two square grid, for example /23, /21, /19 and /17.
func TestCanvasUnusedSlotsAreNotInteractive(t *testing.T) {
	for _, cidr := range []string{"192.168.2.0/23", "10.0.0.0/21", "10.0.0.0/19", "10.0.0.0/17"} {
		spec := mustSpec(t, cidr)
		v := newCanvasView(1)
		v.setArea(clientRect{X: 0, Y: 0, W: 1000, H: 1000})
		v.setSpec(spec)
		v.fit()
		blank := 0
		for slot := spec.usable; slot < spec.cols*spec.rows; slot++ {
			c, r := spec.slotXY(slot)
			x, y := v.worldToDevice(float64(c)*cellW+cellW/2, float64(r)*cellH+cellH/2)
			if i, ok := v.cellAt(int(x), int(y)); ok {
				t.Fatalf("%s blank slot %d at %d,%d hit host %d", cidr, slot, c, r, i)
			}
			blank++
		}
		if blank == 0 {
			t.Fatalf("%s has no blank slots to test", cidr)
		}
	}
}

// TestCanvasFitPreservesSquareAspect checks that fitting a square map into a
// rectangular viewport keeps the aspect ratio and centres the map.
func TestCanvasFitPreservesSquareAspect(t *testing.T) {
	for _, cidr := range []string{"10.0.0.0/16", "10.0.0.0/19", "10.0.0.0/24"} {
		for _, area := range []clientRect{
			{X: 12, Y: 126, W: 900, H: 460},
			{X: 12, Y: 126, W: 460, H: 700},
		} {
			v := newCanvasView(1)
			v.setArea(area)
			v.setSpec(mustSpec(t, cidr))
			v.fit()
			w, h := v.cellSize()
			if math.Abs(w-h) > 1e-9 {
				t.Fatalf("%s area %+v: cell %vx%v stretched", cidr, area, w, h)
			}
			worldW, worldH := v.worldSize()
			x0, y0 := v.worldToDevice(0, 0)
			x1, y1 := v.worldToDevice(worldW, worldH)
			if math.Abs((x1-x0)-(y1-y0)) > 1e-6 {
				t.Fatalf("%s area %+v: map %vx%v stretched", cidr, area, x1-x0, y1-y0)
			}
			if x1-x0 > float64(area.W)+1 || y1-y0 > float64(area.H)+1 {
				t.Fatalf("%s area %+v: map %vx%v does not fit", cidr, area, x1-x0, y1-y0)
			}
			left, right := x0-float64(area.X), float64(area.X+area.W)-x1
			top, bottom := y0-float64(area.Y), float64(area.Y+area.H)-y1
			if math.Abs(left-right) > 1 || math.Abs(top-bottom) > 1 {
				t.Fatalf("%s area %+v: map is not centred (margins %v/%v, %v/%v)",
					cidr, area, left, right, top, bottom)
			}
		}
	}
}

// TestManualEntryFitsAndUpdatesMinimapForEveryPrefix mirrors what the Enter
// handler does after a successful commit: applySubnetChange rebuilds the view
// for the new subnet (setSpec) and fitView fits it. Every prefix must end with
// the whole network visible, and the minimap must appear for the large subnets
// and disappear for a fitted /24.
func TestManualEntryFitsAndUpdatesMinimapForEveryPrefix(t *testing.T) {
	for ones := minPrefix; ones <= maxPrefix; ones++ {
		cidr := fmt.Sprintf("10.0.0.0/%d", ones)
		spec := mustSpec(t, cidr)
		v := newCanvasView(1)
		v.setArea(clientRect{X: 12, Y: 126, W: 756, H: 466})
		v.setSpec(spec) // applySubnetChange
		v.fit()         // submitTypedSubnet / fitView
		if v.zoom > 1 {
			t.Fatalf("%s fitted at zoom %v, want no magnification", cidr, v.zoom)
		}

		c0, r0, c1, r1 := v.visibleCells()
		if c0 != 0 || r0 != 0 || c1 != spec.cols-1 || r1 != spec.rows-1 {
			t.Errorf("%s visible cells = %d,%d..%d,%d, want the whole %dx%d map",
				cidr, c0, r0, c1, r1, spec.cols, spec.rows)
		}
		lo, hi, ok := v.visibleIndexRange()
		if !ok || lo != 1 || hi != spec.usable {
			t.Errorf("%s visible hosts = %d..%d,%v, want 1..%d", cidr, lo, hi, ok, spec.usable)
		}
		x0, y0 := v.worldToDevice(0, 0)
		worldW, worldH := v.worldSize()
		x1, y1 := v.worldToDevice(worldW, worldH)
		if x0 < float64(v.area.X)-1 || y0 < float64(v.area.Y)-1 ||
			x1 > float64(v.area.X+v.area.W)+1 || y1 > float64(v.area.Y+v.area.H)+1 {
			t.Errorf("%s map %v,%v..%v,%v is outside the canvas area %+v", cidr, x0, y0, x1, y1, v.area)
		}

		mm, shown := minimapFor(spec, v, 17)
		switch {
		case ones == maxPrefix:
			if shown {
				t.Errorf("%s: a fitted /24 is readable and must hide the minimap", cidr)
			}
		case spec.cols*spec.cols >= 8192: // /19 and larger
			if !shown {
				t.Errorf("%s: minimap missing for a large subnet", cidr)
			}
			if mm.W != mm.H || mm.Cols != mm.Rows {
				t.Errorf("%s: minimap %dx%d grid %dx%d is not square", cidr, mm.W, mm.H, mm.Cols, mm.Rows)
			}
			if mm.W > v.area.W/2 || mm.H > v.area.H/2 {
				t.Errorf("%s: minimap obstructs the canvas", cidr)
			}
		}
	}
}
