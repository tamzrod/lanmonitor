//go:build windows

package main

import (
	"testing"
	"unsafe"
)

// TestDIBColorFromColorref checks the COLORREF-to-DIB conversion used by the
// minimap and the aggregated view. COLORREF is 0x00BBGGRR; a 32-bit BI_RGB DIB
// pixel is 0x00RRGGBB, and these buffers are filled as fully opaque 0xFFRRGGBB.
func TestDIBColorFromColorref(t *testing.T) {
	cases := []struct {
		state hostState
		want  uint32
	}{
		{stateResponding, 0xFF209545}, // green
		{stateNoResponse, 0xFF606060}, // dark grey
		{stateUnscanned, 0xFFAAAAAA},  // light grey
		{stateLost, 0xFFD04040},       // red
		{stateSuspect, 0xFFDD9900},    // orange
	}
	for _, c := range cases {
		if got := dibColor(stateColor(c.state)); got != c.want {
			t.Errorf("dibColor(%v) = %#08x, want %#08x", c.state, got, c.want)
		}
	}
	// A neutral grey must stay neutral after the conversion.
	if px := dibColor(stateColor(stateNoResponse)); (px>>16)&0xff != (px>>8)&0xff || (px>>8)&0xff != px&0xff {
		t.Errorf("grey %#08x is not neutral", px)
	}
}

// TestBackBufferIsColour is the regression test for the field report where
// every cell was a black-and-white checkerboard and no green was visible.
// The double buffer was created with CreateCompatibleBitmap on a memory DC,
// whose default bitmap is 1-bit monochrome, so every solid brush fill was
// dithered. The buffer must be at least 8 bits per pixel and a solid fill must
// read back as the exact brush colour.
func TestBackBufferIsColour(t *testing.T) {
	var b gdiBuffer
	defer b.release()
	if !b.ensure(32, 16) {
		t.Fatalf("back buffer could not be created")
	}
	if b.depth < 8 {
		t.Fatalf("back buffer depth = %d, want >= 8 bits per pixel", b.depth)
	}
	for _, st := range []hostState{stateResponding, stateNoResponse, stateUnscanned} {
		br := createSolid(stateColor(st))
		if br == 0 {
			t.Fatalf("brush for %v could not be created", st)
		}
		r := rect{0, 0, 16, 16}
		call(user32, "FillRect", b.dc, unsafe.Pointer(&r), br)
		got := call(gdi32, "GetPixel", b.dc, 8, 8)
		call(gdi32, "DeleteObject", br)
		if got != stateColor(st) {
			t.Errorf("fill for %v read back %#x, want %#x (dithered buffer?)", st, got, stateColor(st))
		}
	}
}

// TestMinimapDIBIsColourDeep guards the minimap buffer format. A DIB section
// must be 32-bit BI_RGB so the aggregated colours are written, not dithered.
func TestMinimapDIBIsColourDeep(t *testing.T) {
	var d dibSection
	defer d.release()
	if !d.ensure(8, 4) {
		t.Fatalf("DIB section could not be created")
	}
	px := d.pixels()
	if len(px) != 32 {
		t.Fatalf("DIB pixel buffer length = %d, want 32", len(px))
	}
	px[0] = dibColor(stateColor(stateResponding))
	if got := call(gdi32, "GetPixel", d.dc, 0, 0); got != stateColor(stateResponding) {
		t.Errorf("DIB pixel read back %#x, want %#x", got, stateColor(stateResponding))
	}
}
