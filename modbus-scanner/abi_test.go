package main

import (
	"testing"
	"unsafe"
)

// The Win32 structures are passed to the API by pointer, so their size and
// field offsets must match the windows/amd64 ABI. These checks run on the host
// and on Windows because the structures are platform-independent.
func TestWin32StructLayout(t *testing.T) {
	sizes := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"rect", unsafe.Sizeof(rect{}), 16},
		{"point", unsafe.Sizeof(point{}), 8},
		{"msg", unsafe.Sizeof(msg{}), 48},
		{"wndClass", unsafe.Sizeof(wndClass{}), 72},
		{"paintStruct", unsafe.Sizeof(paintStruct{}), 72},
		{"nmhdr", unsafe.Sizeof(nmhdr{}), 24},
		{"nmlistView", unsafe.Sizeof(nmlistView{}), 64},
		{"initCommonControlsEx", unsafe.Sizeof(initCommonControlsEx{}), 8},
		{"minMaxInfo", unsafe.Sizeof(minMaxInfo{}), 40},
		{"lvColumn", unsafe.Sizeof(lvColumn{}), 56},
		{"lvItem", unsafe.Sizeof(lvItem{}), 88},
		{"bitmapInfoHeader", unsafe.Sizeof(bitmapInfoHeader{}), 40},
		{"bitmapInfo", unsafe.Sizeof(bitmapInfo{}), 44},
	}
	for _, s := range sizes {
		if s.got != s.want {
			t.Errorf("sizeof(%s) = %d, want %d", s.name, s.got, s.want)
		}
	}
}

func TestWin32StructOffsets(t *testing.T) {
	offsets := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"msg.WParam", unsafe.Offsetof(msg{}.WParam), 16},
		{"msg.LParam", unsafe.Offsetof(msg{}.LParam), 24},
		{"msg.Pt", unsafe.Offsetof(msg{}.Pt), 36},
		{"msg.Private", unsafe.Offsetof(msg{}.Private), 44},
		{"wndClass.WndProc", unsafe.Offsetof(wndClass{}.WndProc), 8},
		{"wndClass.Instance", unsafe.Offsetof(wndClass{}.Instance), 24},
		{"wndClass.ClassName", unsafe.Offsetof(wndClass{}.ClassName), 64},
		{"paintStruct.DC", unsafe.Offsetof(paintStruct{}.DC), 0},
		{"paintStruct.Paint", unsafe.Offsetof(paintStruct{}.Paint), 12},
		{"paintStruct.Restore", unsafe.Offsetof(paintStruct{}.Restore), 28},
		{"paintStruct.Reserved", unsafe.Offsetof(paintStruct{}.Reserved), 36},
		{"nmhdr.Code", unsafe.Offsetof(nmhdr{}.Code), 16},
		{"nmlistView.ISubItem", unsafe.Offsetof(nmlistView{}.ISubItem), 28},
		{"nmlistView.LParam", unsafe.Offsetof(nmlistView{}.LParam), 56},
		{"minMaxInfo.PtMinTrackSize", unsafe.Offsetof(minMaxInfo{}.PtMinTrackSize), 24},
		{"lvColumn.PszText", unsafe.Offsetof(lvColumn{}.PszText), 16},
		{"lvColumn.CxIdeal", unsafe.Offsetof(lvColumn{}.CxIdeal), 48},
		{"lvItem.PszText", unsafe.Offsetof(lvItem{}.PszText), 24},
		{"lvItem.LParam", unsafe.Offsetof(lvItem{}.LParam), 40},
		{"lvItem.PuColumns", unsafe.Offsetof(lvItem{}.PuColumns), 64},
		{"lvItem.IGroup", unsafe.Offsetof(lvItem{}.IGroup), 80},
		{"bitmapInfoHeader.BitCount", unsafe.Offsetof(bitmapInfoHeader{}.BitCount), 14},
		{"bitmapInfoHeader.Compression", unsafe.Offsetof(bitmapInfoHeader{}.Compression), 16},
		{"bitmapInfo.Colors", unsafe.Offsetof(bitmapInfo{}.Colors), 40},
	}
	for _, o := range offsets {
		if o.got != o.want {
			t.Errorf("offsetof(%s) = %d, want %d", o.name, o.got, o.want)
		}
	}
}
