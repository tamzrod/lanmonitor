package main

// Win32 structures, laid out for windows/amd64.
type (
	rect struct {
		Left, Top, Right, Bottom int32
	}
	point struct {
		X, Y int32
	}
	msg struct {
		Hwnd    uintptr
		Message uint32
		WParam  uintptr
		LParam  uintptr
		Time    uint32
		Pt      point
		Private uint32
	}
	wndClass struct {
		Style      uint32
		WndProc    uintptr
		ClsExtra   int32
		WndExtra   int32
		Instance   uintptr
		Icon       uintptr
		Cursor     uintptr
		Background uintptr
		MenuName   uintptr
		ClassName  uintptr
	}
	paintStruct struct {
		DC        uintptr
		Erase     int32
		Paint     rect
		Restore   int32
		IncUpdate int32
		Reserved  [32]byte
	}
	nmhdr struct {
		HwndFrom uintptr
		IDFrom   uintptr
		Code     uint32
	}
	nmlistView struct {
		Hdr       nmhdr
		IItem     int32
		ISubItem  int32
		UNewState uint32
		UOldState uint32
		UChanged  uint32
		PtAction  point
		LParam    uintptr
	}
	initCommonControlsEx struct {
		Size uint32
		ICC  uint32
	}
	minMaxInfo struct {
		PtReserved     point
		PtMaxSize      point
		PtMaxPosition  point
		PtMinTrackSize point
		PtMaxTrackSize point
	}
	lvColumn struct {
		Mask       uint32
		Fmt        int32
		Cx         int32
		PszText    uintptr
		CchTextMax int32
		ISubItem   int32
		IImage     int32
		IOrder     int32
		CxMin      int32
		CxDefault  int32
		CxIdeal    int32
	}
	lvItem struct {
		Mask       uint32
		IItem      int32
		ISubItem   int32
		State      uint32
		StateMask  uint32
		PszText    uintptr
		CchTextMax int32
		IImage     int32
		LParam     uintptr
		IIndent    int32
		IGroupID   int32
		CColumns   uint32
		PuColumns  uintptr
		PiColFmt   uintptr
		IGroup     int32
	}
	bitmapInfoHeader struct {
		Size          uint32
		Width         int32
		Height        int32
		Planes        uint16
		BitCount      uint16
		Compression   uint32
		SizeImage     uint32
		XPelsPerMeter int32
		YPelsPerMeter int32
		ClrUsed       uint32
		ClrImportant  uint32
	}
	bitmapInfo struct {
		Header bitmapInfoHeader
		Colors [1]uint32
	}
)
