package main

import (
	"os"
	"strings"
	"testing"
)

// TestBackBufferBitmapComesFromColourDC is a source-level guard for the V4
// field regression: CreateCompatibleBitmap copies the format of the device
// context it is given, and the default bitmap of a memory DC is 1-bit
// monochrome. Handing it a memory DC turns the whole canvas into a black-and-
// white dither. The Windows regression test proves the runtime behaviour; this
// test fails fast on every platform if the buffer is ever created from a memory
// DC again.
func TestBackBufferBitmapComesFromColourDC(t *testing.T) {
	src, err := os.ReadFile("render_windows.go")
	if err != nil {
		t.Fatalf("read render_windows.go: %v", err)
	}
	text := string(src)
	if !strings.Contains(text, `"CreateCompatibleBitmap", src,`) {
		t.Error("back buffer bitmap must be created from the window/screen DC (src)")
	}
	if strings.Contains(text, `"CreateCompatibleBitmap", dc,`) {
		t.Error("back buffer bitmap must not be created from a memory DC (monochrome dither)")
	}
	if !strings.Contains(text, `"GetObjectW", bmp`) {
		t.Error("back buffer depth must be verified with GetObjectW")
	}
}
