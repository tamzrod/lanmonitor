package main

import "testing"

func TestLayoutRectsInsideWindow(t *testing.T) {
	for _, scale := range []float64{1.0, 1.25, 1.5, 2.0} {
		logical := [][2]int{{1000, 800}, {1400, 1000}, {900, 620}}
		for _, base := range logical {
			size := [2]int{scaleSize(base[0], scale), scaleSize(base[1], scale)}
			l := computeLayout(size[0], size[1], defaultPaneSizes(), scale)
			rects := []paneRect{l.Top, l.Tree, l.SplitTree, l.Inventory, l.SplitDetail, l.Details, l.Progress, l.Status}
			for _, r := range rects {
				if r.X < 0 || r.Y < 0 || r.X+r.W > size[0] || r.Y+r.H > size[1] {
					t.Fatalf("scale=%v size=%v rect=%+v outside window", scale, size, r)
				}
				if r.W <= 0 || r.H <= 0 {
					t.Fatalf("scale=%v size=%v rect=%+v empty", scale, size, r)
				}
			}
			if l.Tree.W < scaleSize(uiTreeMinW, scale) {
				t.Fatalf("tree too narrow: %+v", l.Tree)
			}
			if l.Inventory.W < scaleSize(uiInventoryMinW, scale) {
				t.Fatalf("inventory too narrow: %+v", l.Inventory)
			}
			if l.Details.H < scaleSize(uiDetailsMinH, scale) {
				t.Fatalf("details too short: %+v", l.Details)
			}
		}
	}
}

func TestSplitterHitTesting(t *testing.T) {
	l := computeLayout(1200, 900, defaultPaneSizes(), 1.0)
	if got := splitterAt(l, l.SplitTree.X+1, l.SplitTree.Y+1); got != 1 {
		t.Fatalf("tree splitter hit = %d", got)
	}
	if got := splitterAt(l, l.SplitDetail.X+1, l.SplitDetail.Y+1); got != 2 {
		t.Fatalf("detail splitter hit = %d", got)
	}
	if got := splitterAt(l, 0, 0); got != 0 {
		t.Fatalf("unexpected hit = %d", got)
	}
}

func TestDragPanesClamps(t *testing.T) {
	p := defaultPaneSizes()
	p = dragPanes(p, 1, 10000, 0, 1000, 800, 1.0)
	maxTreeW := 1000 - (2*uiMargin + uiSplitterW + uiInventoryMinW)
	if p.TreeW > maxTreeW {
		t.Fatalf("tree width not clamped: %d > %d", p.TreeW, maxTreeW)
	}
	p = dragPanes(p, 1, -10000, 0, 1000, 800, 1.0)
	if p.TreeW < uiTreeMinW {
		t.Fatalf("tree width below minimum: %d", p.TreeW)
	}
	p = dragPanes(defaultPaneSizes(), 2, 0, -10000, 1000, 800, 1.0)
	if p.DetailsH > uiDetailsMaxH {
		t.Fatalf("details height not clamped: %d", p.DetailsH)
	}
	p = dragPanes(defaultPaneSizes(), 2, 0, 10000, 1000, 800, 1.0)
	if p.DetailsH < uiDetailsMinH {
		t.Fatalf("details height below minimum: %d", p.DetailsH)
	}
}

func TestLayoutDPIScaling(t *testing.T) {
	a := computeLayout(1200, 900, defaultPaneSizes(), 1.0)
	b := computeLayout(1200, 900, defaultPaneSizes(), 1.5)
	if b.Tree.W <= a.Tree.W {
		t.Fatalf("tree did not scale: %d vs %d", a.Tree.W, b.Tree.W)
	}
	if b.Top.H <= a.Top.H {
		t.Fatalf("top bar did not scale: %d vs %d", a.Top.H, b.Top.H)
	}
}
