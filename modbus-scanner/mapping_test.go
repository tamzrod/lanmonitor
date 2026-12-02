package main

import (
	"testing"
)

func TestMapIndexInverse(t *testing.T) {
	for _, offset := range []int{0, 1, 255, 256, 257, 32768, 65535} {
		col, row := mapIndex(offset)
		if got := offsetAt(col, row); got != offset {
			t.Fatalf("offset %d -> col %d row %d -> %d", offset, col, row, got)
		}
	}
	col, row := mapIndex(65535)
	if col != 255 || row != 255 {
		t.Fatalf("65535 maps to %d,%d", col, row)
	}
	col, row = mapIndex(256)
	if col != 0 || row != 1 {
		t.Fatalf("256 maps to %d,%d", col, row)
	}
}

func TestStateColors(t *testing.T) {
	cases := map[addrState]uint32{
		stateValid:       0x00459520,
		stateIllegal:     0x00606060,
		stateUnscanned:   0x00AAAAAA,
		stateInProgress:  0x004088DD,
		stateTimeout:     0x00D4A017,
		stateError:       0x007A3DB8,
		stateUnsupported: 0x007A3DB8,
	}
	for state, want := range cases {
		if got := stateColor(state); got != want {
			t.Errorf("stateColor(%v) = %08X, want %08X", state, got, want)
		}
	}
}

func TestFillColorBuffer(t *testing.T) {
	snap := scanSnapshot{
		Limit: 6,
		States: []addrState{
			stateValid, stateIllegal, stateUnscanned, stateInProgress, stateTimeout, stateError,
		},
	}
	buf := make([]byte, mapCells*4)
	fillColorBuffer(snap, buf)
	check := func(offset int, b, g, r byte) {
		t.Helper()
		i := offset * 4
		if buf[i] != b || buf[i+1] != g || buf[i+2] != r || buf[i+3] != 0 {
			t.Fatalf("pixel %d = %02X %02X %02X %02X, want %02X %02X %02X 00",
				offset, buf[i], buf[i+1], buf[i+2], buf[i+3], b, g, r)
		}
	}
	check(0, 0x20, 0x95, 0x45)
	check(1, 0x60, 0x60, 0x60)
	check(2, 0xAA, 0xAA, 0xAA)
	check(3, 0xDD, 0x88, 0x40)
	check(4, 0x17, 0xA0, 0xD4)
	check(5, 0xB8, 0x3D, 0x7A)
	check(6, 0xAA, 0xAA, 0xAA)
}

func TestFillColorBufferNilStates(t *testing.T) {
	buf := make([]byte, mapCells*4)
	fillColorBuffer(scanSnapshot{Limit: addressCount}, buf)
	if buf[0] != 0xAA || buf[1] != 0xAA || buf[2] != 0xAA {
		t.Fatalf("nil states pixel = %v", buf[:4])
	}
}

func TestFitTransform(t *testing.T) {
	t1 := fitTransform(mapView{X: 0, Y: 0, W: 256, H: 256})
	if t1.scale() != 1 {
		t.Fatalf("scale = %f", t1.scale())
	}
	if offset, ok := t1.OffsetAtPoint(0, 0); !ok || offset != 0 {
		t.Fatalf("top-left = %d,%v", offset, ok)
	}
	if offset, ok := t1.OffsetAtPoint(255, 255); !ok || offset != 65535 {
		t.Fatalf("bottom-right = %d,%v", offset, ok)
	}
	if _, ok := t1.OffsetAtPoint(256, 256); ok {
		t.Fatal("point outside viewport accepted")
	}

	t2 := fitTransform(mapView{X: 100, Y: 50, W: 400, H: 200})
	if got := t2.scale(); got != 200.0/256.0 {
		t.Fatalf("scale = %f", got)
	}
	if offset, ok := t2.OffsetAtPoint(200, 50); !ok || offset != 0 {
		t.Fatalf("centred top-left = %d,%v", offset, ok)
	}
	if offset, ok := t2.OffsetAtPoint(399, 249); !ok || offset != 65278 {
		t.Fatalf("centred bottom-right = %d,%v", offset, ok)
	}
	if _, ok := t2.OffsetAtPoint(199, 50); ok {
		t.Fatal("left letterbox accepted")
	}
}

func TestZoomAnchor(t *testing.T) {
	t1 := fitTransform(mapView{W: 256, H: 256})
	before, _ := t1.OffsetAtPoint(128, 128)
	t2 := t1.ZoomAt(128, 128, 2)
	after, ok := t2.OffsetAtPoint(128, 128)
	if !ok || before != after {
		t.Fatalf("anchor moved: %d -> %d", before, after)
	}
	if t2.Zoom != 2 {
		t.Fatalf("zoom = %f", t2.Zoom)
	}
	t3 := t2.ZoomAt(128, 128, 1000)
	if t3.Zoom != maxZoom {
		t.Fatalf("max zoom = %f", t3.Zoom)
	}
	t4 := t3.ZoomAt(128, 128, 0.00001)
	if t4.Zoom != minZoom {
		t.Fatalf("min zoom = %f", t4.Zoom)
	}
}

func TestPanClamp(t *testing.T) {
	t1 := fitTransform(mapView{W: 256, H: 256})
	t1.PanX = 10000
	t1.PanY = -10000
	t2 := t1.clampPan()
	ox, oy, _, _ := t2.mapRect()
	if ox < -256+24 || ox > 256-24 {
		t.Fatalf("origin x = %f", ox)
	}
	if oy < -256+24 || oy > 256-24 {
		t.Fatalf("origin y = %f", oy)
	}
}

func TestViewportMapRect(t *testing.T) {
	t1 := fitTransform(mapView{W: 256, H: 256})
	x, y, w, h := t1.ViewportMapRect()
	if x != 0 || y != 0 || w != 256 || h != 256 {
		t.Fatalf("fit viewport = %f %f %f %f", x, y, w, h)
	}
	t2 := t1.ZoomAt(128, 128, 2)
	x, y, w, h = t2.ViewportMapRect()
	if x != 64 || y != 64 || w != 128 || h != 128 {
		t.Fatalf("zoom viewport = %f %f %f %f", x, y, w, h)
	}
}

func TestCellRect(t *testing.T) {
	t1 := fitTransform(mapView{W: 256, H: 256})
	x, y, w, h := t1.CellRect(257)
	if x != 1 || y != 1 || w != 1 || h != 1 {
		t.Fatalf("cell rect = %f %f %f %f", x, y, w, h)
	}
}

func TestMinimapBounds(t *testing.T) {
	view := mapView{X: 10, Y: 20, W: 400, H: 300}
	mm := minimapBounds(view, 120)
	if mm.W != mm.H || mm.W <= 0 {
		t.Fatalf("minimap = %+v", mm)
	}
	if mm.X < view.X || mm.Y < view.Y || mm.X+mm.W > view.X+view.W || mm.Y+mm.H > view.Y+view.H {
		t.Fatalf("minimap outside view: %+v in %+v", mm, view)
	}
	if mm.X+mm.W != view.X+view.W-8 {
		t.Fatalf("minimap not right aligned: %+v", mm)
	}
}

func TestMinimapViewport(t *testing.T) {
	view := mapView{W: 256, H: 256}
	mm := minimapBounds(view, 120)
	t1 := fitTransform(view)
	x, y, w, h := MinimapViewport(mm, t1)
	if x != mm.X || y != mm.Y || w != mm.W || h != mm.H {
		t.Fatalf("fit viewport = %d %d %d %d in %+v", x, y, w, h, mm)
	}
	t2 := t1.ZoomAt(128, 128, 2)
	x, y, w, h = MinimapViewport(mm, t2)
	if w != mm.W/2 || h != mm.H/2 {
		t.Fatalf("zoom viewport = %d %d %d %d in %+v", x, y, w, h, mm)
	}
	if x <= mm.X || y <= mm.Y {
		t.Fatalf("zoom viewport not inset: %d %d", x, y)
	}
}
