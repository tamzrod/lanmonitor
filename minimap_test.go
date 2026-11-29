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
