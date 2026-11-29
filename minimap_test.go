package main

import "testing"

// TestMinimapHiddenForVisible24 pins that a /24 that fits clearly shows no
// minimap, preserving the original unobstructed grid.
func TestMinimapHiddenForVisible24(t *testing.T) {
	v := testView(t, "192.168.1.0/24", 696, 448)
	if _, ok := minimapFor(v.spec, v, 17); ok {
		t.Error("minimap shown for a fully visible /24")
	}
}

// TestMinimapShownForFit16 pins that a large subnet that is visible only as
// unreadable dots gets a minimap.
func TestMinimapShownForFit16(t *testing.T) {
	v := testView(t, "10.0.0.0/16", 900, 460)
	v.fit()
	mm, ok := minimapFor(v.spec, v, 17)
	if !ok {
		t.Fatal("no minimap for a fitted /16")
	}
	if mm.W >= 900/2 || mm.H >= 460/2 {
		t.Errorf("minimap %dx%d obstructs too much of the viewport", mm.W, mm.H)
	}
	if mm.X < v.area.X || mm.Y < v.area.Y || mm.X+mm.W > v.area.X+v.area.W || mm.Y+mm.H > v.area.Y+v.area.H {
		t.Errorf("minimap %+v lies outside the canvas area", mm)
	}
}

func TestMinimapShownWhenZoomedIntoLargeSubnet(t *testing.T) {
	v := testView(t, "10.0.0.0/16", 900, 460)
	v.zoom = 3
	v.clamp()
	if _, ok := minimapFor(v.spec, v, 17); !ok {
		t.Error("no minimap for a zoomed /16")
	}
}

func TestMinimapBlocksCoverEveryCellOnce(t *testing.T) {
	v := testView(t, "10.0.0.0/16", 900, 460)
	v.fit()
	mm, ok := minimapFor(v.spec, v, 17)
	if !ok {
		t.Fatal("no minimap")
	}
	covered := make(map[[2]int]bool, v.spec.slots)
	for mr := 0; mr < mm.Rows; mr++ {
		for mc := 0; mc < mm.Cols; mc++ {
			c0, r0, c1, r1 := mm.block(v.spec, mc, mr)
			for r := r0; r <= r1; r++ {
				for c := c0; c <= c1; c++ {
					key := [2]int{c, r}
					if covered[key] {
						t.Fatalf("cell %v covered twice", key)
					}
					covered[key] = true
				}
			}
		}
	}
	if len(covered) != v.spec.slots {
		t.Errorf("minimap covers %d cells, want %d", len(covered), v.spec.slots)
	}
}

func TestMinimapAggregationNeverHidesOfflineDevices(t *testing.T) {
	cases := []struct {
		states []hostState
		want   hostState
	}{
		{[]hostState{stateResponding, stateLost}, stateLost},
		{[]hostState{stateResponding, stateSuspect}, stateSuspect},
		{[]hostState{stateResponding, stateError}, stateError},
		{[]hostState{stateUnscanned, stateResponding}, stateResponding},
		{[]hostState{stateUnscanned, stateNoResponse}, stateNoResponse},
		{[]hostState{stateUnscanned, stateUnscanned}, stateUnscanned},
		{nil, stateUnscanned},
	}
	for _, tc := range cases {
		if got := aggregateState(tc.states); got != tc.want {
			t.Errorf("aggregateState(%v) = %v, want %v", tc.states, got, tc.want)
		}
	}
}

func TestModelMinimapStatesReportsOffline(t *testing.T) {
	m := newSubnetModel()
	r := mustCommit(t, m, "10.0.0.0/16")
	if !m.Observe(r.Session, 100, true, true, 1) {
		t.Fatal("reply rejected")
	}
	if !m.Observe(r.Session, 40000, true, true, 2) {
		t.Fatal("reply rejected")
	}
	if !m.Observe(r.Session, 40001, true, true, 2) {
		t.Fatal("reply rejected")
	}
	// Demote 40000 with two discovery misses so it is offline.
	m.Observe(r.Session, 40000, true, false, 0)
	m.Observe(r.Session, 40000, true, false, 0)

	v := testView(t, "10.0.0.0/16", 900, 460)
	v.fit()
	mm, ok := minimapFor(v.spec, v, 17)
	if !ok {
		t.Fatal("no minimap")
	}
	states := m.MinimapStates(v.spec, mm)
	found := false
	for _, st := range states {
		if st == stateLost {
			found = true
		}
	}
	if !found {
		t.Error("demoted device is not visible anywhere in the minimap")
	}
}

func TestMinimapViewportRectStaysInside(t *testing.T) {
	v := testView(t, "10.0.0.0/16", 900, 460)
	v.zoom = 2
	v.centreOn(3000, 2000)
	mm, ok := minimapFor(v.spec, v, 17)
	if !ok {
		t.Fatal("no minimap")
	}
	x, y, w, h := mm.viewportRect(v.spec, v)
	if x < mm.X || y < mm.Y || x+w > mm.X+mm.W || y+h > mm.Y+mm.H {
		t.Errorf("viewport rect %d,%d %dx%d outside minimap %+v", x, y, w, h, mm)
	}
	if w <= 0 || h <= 0 {
		t.Errorf("viewport rect has no area: %dx%d", w, h)
	}
}

func TestMinimapClickMovesViewport(t *testing.T) {
	v := testView(t, "10.0.0.0/16", 900, 460)
	v.zoom = 2
	v.centreOn(1000, 1000)
	mm, ok := minimapFor(v.spec, v, 17)
	if !ok {
		t.Fatal("no minimap")
	}
	// Click the bottom-right quarter of the minimap.
	px := mm.X + mm.W*3/4
	py := mm.Y + mm.H*3/4
	wx, wy, ok := mm.worldAt(v.spec, px, py)
	if !ok {
		t.Fatal("no world point for minimap click")
	}
	if wx < float64(v.spec.cols)*cellW/2 || wy < float64(v.spec.rows)*cellH/2 {
		t.Errorf("bottom-right click maps to (%v,%v), not the bottom-right half", wx, wy)
	}
	v.centreOn(wx, wy)
	cx, cy := v.centreWorld()
	if cx < float64(v.spec.cols)*cellW/2 || cy < float64(v.spec.rows)*cellH/2 {
		t.Errorf("viewport centre after minimap click = (%v,%v)", cx, cy)
	}
}

func TestMinimapPixelRectIsContiguous(t *testing.T) {
	mm := minimap{X: 10, Y: 20, W: 100, H: 60, Cols: 50, Rows: 30}
	for mr := 0; mr < mm.Rows; mr++ {
		last := 0
		for mc := 0; mc < mm.Cols; mc++ {
			_, _, w, _ := mm.pixelRect(mc, mr)
			if w <= 0 || last < 0 {
				t.Fatalf("bad pixel width %d", w)
			}
			last = w
		}
	}
	x, y, w, h := mm.pixelRect(0, 0)
	if x != mm.X || y != mm.Y || w < 1 || h < 1 {
		t.Errorf("first pixel rect = %d,%d %dx%d", x, y, w, h)
	}
}

// TestMinimapIsSquare checks that the overview is never stretched: it is square
// like the logical canvas, its pixels are square, and it is anchored to the
// bottom-right corner of the client area.
func TestMinimapIsSquare(t *testing.T) {
	for _, cidr := range []string{"10.0.0.0/16", "10.0.0.0/19", "10.0.0.0/21", "10.0.0.0/24"} {
		for _, area := range []clientRect{
			{X: 12, Y: 126, W: 900, H: 460},
			{X: 12, Y: 126, W: 1600, H: 900},
			{X: 12, Y: 126, W: 780, H: 466},
		} {
			v := newCanvasView(1)
			v.setArea(area)
			v.setSpec(mustSpec(t, cidr))
			v.fit()
			v.zoom *= 8
			v.clamp()
			mm, ok := minimapFor(v.spec, v, 17)
			if !ok {
				t.Fatalf("%s area %+v: minimap should be shown", cidr, area)
			}
			if mm.W != mm.H {
				t.Errorf("%s area %+v: minimap %dx%d is not square", cidr, area, mm.W, mm.H)
			}
			if mm.Cols != mm.Rows {
				t.Errorf("%s area %+v: minimap grid %dx%d is not square", cidr, area, mm.Cols, mm.Rows)
			}
			if mm.Cols != mm.W || mm.Rows != mm.H {
				t.Errorf("%s area %+v: minimap pixels are not square (%dx%d grid in %dx%d px)",
					cidr, area, mm.Cols, mm.Rows, mm.W, mm.H)
			}
			if mm.X+mm.W+minimapMargin != area.X+area.W || mm.Y+mm.H+minimapMargin != area.Y+area.H {
				t.Errorf("%s area %+v: minimap is not anchored bottom-right: %+v", cidr, area, mm)
			}
			if mm.W > area.W/2 || mm.H > area.H/2 {
				t.Errorf("%s area %+v: minimap %dx%d obstructs the viewport", cidr, area, mm.W, mm.H)
			}
		}
	}
}

// TestMinimapMatchesCanvasCells checks that the minimap is a scaled copy of the
// logical canvas: canvas cell (c,r) falls inside the minimap block that covers
// it, which is the mapping a click uses in reverse.
func TestMinimapMatchesCanvasCells(t *testing.T) {
	for _, cidr := range []string{"10.0.0.0/16", "10.0.0.0/19", "10.0.0.0/21"} {
		spec := mustSpec(t, cidr)
		v := newCanvasView(1)
		v.setArea(clientRect{X: 12, Y: 126, W: 900, H: 460})
		v.setSpec(spec)
		v.fit()
		v.zoom *= 8
		v.clamp()
		mm, ok := minimapFor(spec, v, 17)
		if !ok {
			t.Fatalf("%s: minimap should be shown", cidr)
		}
		cells := [][2]int{
			{0, 0},
			{spec.cols - 1, 0},
			{0, spec.rows - 1},
			{spec.cols - 1, spec.rows - 1},
			{spec.cols / 2, spec.rows / 2},
		}
		for _, c := range cells {
			mx := mm.X + (2*c[0]+1)*mm.W/(2*spec.cols)
			my := mm.Y + (2*c[1]+1)*mm.H/(2*spec.rows)
			mc, mr, ok := mm.pixelAt(mx, my)
			if !ok {
				t.Fatalf("%s cell %v is outside the minimap", cidr, c)
			}
			c0, r0, c1, r1 := mm.block(spec, mc, mr)
			if c[0] < c0 || c[0] > c1 || c[1] < r0 || c[1] > r1 {
				t.Errorf("%s cell %v is not inside minimap block %d,%d..%d,%d",
					cidr, c, c0, r0, c1, r1)
			}
		}
	}
}

// TestMinimapViewportMatchesVisibleCells checks that the viewport frame on the
// minimap is the scaled visible cell range, not an independently computed box.
func TestMinimapViewportMatchesVisibleCells(t *testing.T) {
	for _, cidr := range []string{"10.0.0.0/16", "10.0.0.0/19"} {
		spec := mustSpec(t, cidr)
		for _, dpi := range []float64{1, 1.5, 2} {
			v := newCanvasView(dpi)
			v.setArea(clientRect{X: 12, Y: 126, W: 900, H: 460})
			v.setSpec(spec)
			v.fit()
			v.zoom *= 8
			v.centreOn(2000, 3000)
			mm, ok := minimapFor(spec, v, 17)
			if !ok {
				t.Fatalf("%s dpi %v: minimap should be shown", cidr, dpi)
			}
			c0, r0, c1, r1 := v.visibleCells()
			x, y, w, h := mm.viewportRect(spec, v)
			wantX := mm.X + c0*mm.W/spec.cols
			wantY := mm.Y + r0*mm.H/spec.rows
			wantW := (c1 - c0 + 1) * mm.W / spec.cols
			wantH := (r1 - r0 + 1) * mm.H / spec.rows
			if absInt(x-wantX) > 1 || absInt(y-wantY) > 1 {
				t.Errorf("%s dpi %v: viewport origin %d,%d, want %d,%d", cidr, dpi, x, y, wantX, wantY)
			}
			if absInt(w-wantW) > 1 || absInt(h-wantH) > 1 {
				t.Errorf("%s dpi %v: viewport size %dx%d, want %dx%d", cidr, dpi, w, h, wantW, wantH)
			}
			// The frame follows the rectangular viewport, so it need not be square.
			if w <= 0 || h <= 0 {
				t.Errorf("%s dpi %v: empty viewport frame", cidr, dpi)
			}
		}
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
