package main

import (
	"testing"
)

func TestDefaultLayoutShowsFiveUnitRows(t *testing.T) {
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		width := int(1000 * scale)
		height := int(820 * scale)
		l := computeLayout(width, height, defaultPaneSizes(), scale)
		rowH := int(18 * scale)
		header := int(22 * scale)
		if l.UnitList.H < 5*rowH+header {
			t.Fatalf("scale %.2f unit list height %d, want at least %d", scale, l.UnitList.H, 5*rowH+header)
		}
	}
}

func TestLayoutRectsStayInsideWindow(t *testing.T) {
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		width := int(1000 * scale)
		height := int(760 * scale)
		l := computeLayout(width, height, defaultPaneSizes(), scale)
		for name, r := range map[string]paneRect{
			"port group":  l.PortGroup,
			"port list":   l.PortList,
			"unit group":  l.UnitGroup,
			"unit list":   l.UnitList,
			"test group":  l.TestGroup,
			"test output": l.TestOut,
			"reg group":   l.RegGroup,
			"map":         l.Map,
			"status":      l.Status,
			"split port":  l.SplitPort,
			"split mid":   l.SplitMid,
			"split unit":  l.SplitUnit,
		} {
			if r.W <= 0 || r.H <= 0 {
				t.Fatalf("scale %.2f %s has non-positive size %+v", scale, name, r)
			}
			if r.X < 0 || r.Y < 0 || r.X+r.W > width || r.Y+r.H > height {
				t.Fatalf("scale %.2f %s outside window: %+v in %dx%d", scale, name, r, width, height)
			}
		}
		if l.Map.Y+l.Map.H > l.Status.Y {
			t.Fatalf("scale %.2f map overlaps status: map %+v status %+v", scale, l.Map, l.Status)
		}
		if l.TestGroup.W < scaleSize(uiTestMinW, scale) {
			t.Fatalf("scale %.2f test pane too narrow: %d", scale, l.TestGroup.W)
		}
	}
}

func TestNormalizePaneSizesMinimumsAndLimits(t *testing.T) {
	p := normalizePaneSizes(paneSizes{}, 1000, 760, 1)
	if p.PortH != uiPortMinH || p.MidH != uiMidMinH || p.RegH != uiRegMinH || p.UnitW != uiUnitMinW {
		t.Fatalf("minimum panes = %+v", p)
	}
	p = normalizePaneSizes(paneSizes{PortH: 5000, MidH: 5000, RegH: 5000, UnitW: 5000}, 1000, 760, 1)
	if p.PortH > uiPortMaxH || p.MidH > uiMidMaxH || p.RegH > uiRegMaxH {
		t.Fatalf("maximum panes = %+v", p)
	}
	l := computeLayout(1000, 760, p, 1)
	if l.Map.H < scaleSize(uiMapMinH, 1) {
		t.Fatalf("map height %d below minimum", l.Map.H)
	}
	if l.PortGroup.Y+l.PortGroup.H > l.SplitPort.Y || l.SplitPort.Y+l.SplitPort.H > l.UnitGroup.Y {
		t.Fatalf("port splitter does not sit between panes: %+v %+v %+v", l.PortGroup, l.SplitPort, l.UnitGroup)
	}
	if l.Map.Y+l.Map.H > l.Status.Y {
		t.Fatalf("map overlaps status with large register pane: map %+v status %+v", l.Map, l.Status)
	}
}

func TestSplitterHitTesting(t *testing.T) {
	l := computeLayout(1000, 820, defaultPaneSizes(), 1)
	cases := []struct {
		name string
		r    paneRect
		want int
	}{
		{"port", l.SplitPort, 1},
		{"mid", l.SplitMid, 2},
		{"unit", l.SplitUnit, 3},
	}
	for _, c := range cases {
		if got := splitterAt(l, c.r.X+c.r.W/2, c.r.Y+c.r.H/2); got != c.want {
			t.Fatalf("%s splitter hit = %d, want %d", c.name, got, c.want)
		}
	}
	if got := splitterAt(l, l.Map.X+2, l.Map.Y+2); got != 0 {
		t.Fatalf("map hit = %d, want 0", got)
	}
}

func TestDragPanesClamps(t *testing.T) {
	start := defaultPaneSizes()
	p := dragPanes(start, 1, 0, 50, 1000, 820, 1)
	if p.PortH <= start.PortH {
		t.Fatalf("port pane did not grow: %+v", p)
	}
	p = dragPanes(start, 1, 0, -10000, 1000, 820, 1)
	if p.PortH != uiPortMinH {
		t.Fatalf("port pane minimum = %d", p.PortH)
	}
	p = dragPanes(start, 3, 10000, 0, 1000, 820, 1)
	l := computeLayout(1000, 820, p, 1)
	if l.TestGroup.W < uiTestMinW {
		t.Fatalf("test pane too narrow after drag: %d", l.TestGroup.W)
	}
}

func TestLayoutMapGeometryRemainsSquare(t *testing.T) {
	for _, size := range []struct{ w, h int }{{1000, 760}, {1400, 1000}, {2000, 1400}} {
		l := computeLayout(size.w, size.h, defaultPaneSizes(), float64(size.w)/1000)
		view := mapView{X: l.Map.X, Y: l.Map.Y, W: l.Map.W, H: l.Map.H}
		m := fitTransform(view)
		ox, oy, mw, mh := m.mapRect()
		if mw != mh {
			t.Fatalf("%dx%d map is not square: %vx%v", size.w, size.h, mw, mh)
		}
		if ox < float64(view.X) || oy < float64(view.Y) || ox+mw > float64(view.X+view.W) || oy+mh > float64(view.Y+view.H) {
			t.Fatalf("%dx%d map outside viewport: %+v", size.w, size.h, view)
		}
		if mm := minimapBounds(view, scaleSize(120, float64(size.w)/1000)); mm.W != mm.H {
			t.Fatalf("%dx%d minimap not square: %+v", size.w, size.h, mm)
		}
	}
}
