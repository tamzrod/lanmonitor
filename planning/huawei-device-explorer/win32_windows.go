//go:build windows

package main

import (
	"math"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var (
	user32    = syscall.NewLazyDLL("user32.dll")
	gdi32     = syscall.NewLazyDLL("gdi32.dll")
	kernel32  = syscall.NewLazyDLL("kernel32.dll")
	comctl32  = syscall.NewLazyDLL("comctl32.dll")
	procCache sync.Map
)

const (
	wmCreate         = 0x0001
	wmDestroy        = 0x0002
	wmSize           = 0x0005
	wmPaint          = 0x000F
	wmClose          = 0x0010
	wmEraseBkgnd     = 0x0014
	wmSetCursor      = 0x0020
	wmGetMinMaxInfo  = 0x0024
	wmSetFont        = 0x0030
	wmNotify         = 0x004E
	wmCtlColorEdit   = 0x0133
	wmCtlColorStatic = 0x0138
	wmCommand        = 0x0111
	wmTimer          = 0x0113
	wmMouseMove      = 0x0200
	wmLButtonDown    = 0x0201
	wmLButtonUp      = 0x0202
	wmCaptureChanged = 0x0215
	wmDpiChanged     = 0x02E0

	wsChild        = 0x40000000
	wsVisible      = 0x10000000
	wsClipChildren = 0x02000000
	wsClipSiblings = 0x04000000
	wsBorder       = 0x00800000
	wsCaption      = 0x00C00000
	wsSysMenu      = 0x00080000
	wsMinimizeBox  = 0x00020000
	wsMaximizeBox  = 0x00010000
	wsThickFrame   = 0x00040000
	wsTabStop      = 0x00010000
	wsVScroll      = 0x00200000

	wsExControlParent = 0x00010000
	wsExAppWindow     = 0x00040000

	esAutoHScroll = 0x0080
	esAutoVScroll = 0x0040
	esMultiline   = 0x0004
	esReadOnly    = 0x0800

	bsPushButton = 0x00000000

	lvsReport          = 0x0001
	lvsSingleSel       = 0x0004
	lvsShowSelAlways   = 0x0008
	lvsExGridLines     = 0x00000001
	lvsExFullRowSelect = 0x00000020

	lvmFirst                    = 0x1000
	lvmDeleteAllItems           = lvmFirst + 9
	lvmGetNextItem              = lvmFirst + 12
	lvmSetExtendedListViewStyle = lvmFirst + 54
	lvmInsertItemW              = lvmFirst + 77
	lvmInsertColumnW            = lvmFirst + 97
	lvmEnsureVisible            = lvmFirst + 13
	lvmSetItemState             = lvmFirst + 43
	lvmSetColumnW               = lvmFirst + 96
	lvmSetItemTextW             = lvmFirst + 116
	lvifText                    = 0x0001
	lvcfFmt                     = 0x0001
	lvcfWidth                   = 0x0002
	lvcfText                    = 0x0004
	lvcfSubItem                 = 0x0008
	lvcfmtLeft                  = 0x0000
	lvniSelected                = 0x0002
	lvisFocused                 = 0x0001
	lvisSelected                = 0x0002

	tvsHasButtons      = 0x0001
	tvsHasLines        = 0x0002
	tvsLinesAtRoot     = 0x0004
	tvsDisableDragDrop = 0x0010
	tvsShowSelAlways   = 0x0020

	tvmFirst       = 0x1100
	tvmDeleteItem  = tvmFirst + 1
	tvmExpand      = tvmFirst + 2
	tvmGetNextItem = tvmFirst + 10
	tvmSelectItem  = tvmFirst + 11
	tvmInsertItemW = tvmFirst + 50

	tvifText  = 0x0001
	tvgnCaret = 9
	tveExpand = 0x0002
	tviRoot   = 0xFFFF0000
	tviLast   = 0xFFFF0002

	pbmSetPos     = 0x0402
	pbmSetRange32 = 0x0406

	iccListviewClasses = 0x00000001
	iccTreeviewClasses = 0x00000002
	iccProgressClass   = 0x00000020
	iccStandardClasses = 0x00004000

	swShow        = 5
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010

	smCXScreen = 0
	smCYScreen = 1

	logPixelsX = 88

	fwNormal         = 400
	defaultCharset   = 1
	clearTypeQuality = 5
	stockDefaultGUI  = 17

	colorWindowBk = 0x00F5F5F5
	colorEditBk   = 0x00FFFFFF
	colorText     = 0x00202020
	colorSplit    = 0x00BEBEBE

	idiApplication = 32512
	idiSizeWE      = 32644
	idiSizeNS      = 32645

	mbOK              = 0x00000000
	mbIconInformation = 0x00000040
	mbIconWarning     = 0x00000030
)

func winProc(dll *syscall.LazyDLL, name string) *syscall.LazyProc {
	key := dll.Name + "!" + name
	if p, ok := procCache.Load(key); ok {
		return p.(*syscall.LazyProc)
	}
	p := dll.NewProc(name)
	actual, _ := procCache.LoadOrStore(key, p)
	return actual.(*syscall.LazyProc)
}

// call invokes a Win32 entry point. String arguments become NUL-terminated
// UTF-16 buffers that stay reachable until the call returns.
func call(dll *syscall.LazyDLL, name string, args ...any) uintptr {
	pinned := make([]*uint16, 0, len(args))
	raw := make([]uintptr, len(args))
	for i, a := range args {
		switch v := a.(type) {
		case string:
			p, err := syscall.UTF16PtrFromString(v)
			if err != nil {
				p, _ = syscall.UTF16PtrFromString("")
			}
			pinned = append(pinned, p)
			raw[i] = uintptr(unsafe.Pointer(p))
		case uintptr:
			raw[i] = v
		case int:
			raw[i] = uintptr(v)
		case int32:
			raw[i] = uintptr(int64(v))
		case uint32:
			raw[i] = uintptr(v)
		case bool:
			if v {
				raw[i] = 1
			}
		case unsafe.Pointer:
			raw[i] = uintptr(v)
		}
	}
	r, _, _ := winProc(dll, name).Call(raw...)
	runtime.KeepAlive(pinned)
	return r
}

func px(v int) int { return int(math.Round(float64(v) * uiScale)) }

func unpx(v int) int { return int(math.Round(float64(v) / uiScale)) }

func ptrFromUintptr(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

func rgb(r, g, b byte) uint32 {
	return uint32(r) | uint32(g)<<8 | uint32(b)<<16
}

func createFont(points, weight, italic int) uintptr {
	if h := call(gdi32, "CreateFontW", -px(points), 0, 0, 0, weight, italic, 0, 0,
		defaultCharset, 0, 0, clearTypeQuality, 0, "Segoe UI"); h != 0 {
		return h
	}
	return call(gdi32, "GetStockObject", stockDefaultGUI)
}

func createUIFont() uintptr { return createFont(9, fwNormal, 0) }

func setControlFont(hwnd, font uintptr) {
	if hwnd != 0 && font != 0 {
		call(user32, "SendMessageW", hwnd, wmSetFont, font, uintptr(1))
	}
}

func controlText(h uintptr) string {
	var buf [256]uint16
	call(user32, "GetWindowTextW", h, unsafe.Pointer(&buf[0]), len(buf))
	return syscall.UTF16ToString(buf[:])
}

func setText(h uintptr, text string) {
	if h != 0 {
		call(user32, "SetWindowTextW", h, text)
	}
}

func createChildControl(parent uintptr, class, title string, style, x, y, w, h, id int) uintptr {
	hwnd := call(user32, "CreateWindowExW", 0, class, title,
		uintptr(wsChild|wsVisible|style), px(x), px(y), px(w), px(h),
		parent, uintptr(id), instance, uintptr(0))
	if hwnd != 0 && guiFont != 0 {
		call(user32, "SendMessageW", hwnd, wmSetFont, guiFont, uintptr(1))
	}
	if hwnd != 0 {
		allControls = append(allControls, hwnd)
	}
	return hwnd
}

func createControl(class, title string, style, x, y, w, h, id int) uintptr {
	return createChildControl(mainWindow, class, title, style, x, y, w, h, id)
}

func registerWindowClass(name string, proc uintptr, background uintptr) bool {
	cls, err := syscall.UTF16FromString(name)
	if err != nil {
		return false
	}
	wc := wndClass{
		WndProc:    proc,
		Instance:   instance,
		Icon:       appIcon,
		Cursor:     call(user32, "LoadCursorW", 0, uintptr(idiApplication)),
		Background: background,
		ClassName:  uintptr(unsafe.Pointer(&cls[0])),
	}
	ok := call(user32, "RegisterClassW", unsafe.Pointer(&wc)) != 0
	runtime.KeepAlive(cls)
	return ok
}

func centerWindow(hwnd uintptr, w, h int) {
	sw := int(call(user32, "GetSystemMetrics", smCXScreen))
	sh := int(call(user32, "GetSystemMetrics", smCYScreen))
	x := (sw - px(w)) / 2
	y := (sh - px(h)) / 2
	call(user32, "SetWindowPos", hwnd, 0, uintptr(x), uintptr(y), uintptr(px(w)), uintptr(px(h)), swpNoZOrder)
}

func showError(text string) {
	call(user32, "MessageBoxW", mainWindow, text, appName, uintptr(mbOK|mbIconWarning))
}

func showInfo(text string) {
	call(user32, "MessageBoxW", mainWindow, text, appName, uintptr(mbOK|mbIconInformation))
}

func addListViewColumn(hwnd uintptr, index int, title string, width int) {
	title16, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	col := lvColumn{
		Mask:     lvcfFmt | lvcfWidth | lvcfText | lvcfSubItem,
		Fmt:      lvcfmtLeft,
		Cx:       int32(px(width)),
		PszText:  uintptr(unsafe.Pointer(title16)),
		ISubItem: int32(index),
	}
	call(user32, "SendMessageW", hwnd, lvmInsertColumnW, uintptr(index), unsafe.Pointer(&col))
	runtime.KeepAlive(title16)
}

func addListViewRow(hwnd uintptr, row int, values []string) {
	if len(values) == 0 {
		return
	}
	first, err := syscall.UTF16PtrFromString(values[0])
	if err != nil {
		return
	}
	item := lvItem{
		Mask:     lvifText,
		IItem:    int32(row),
		ISubItem: 0,
		PszText:  uintptr(unsafe.Pointer(first)),
	}
	call(user32, "SendMessageW", hwnd, lvmInsertItemW, 0, unsafe.Pointer(&item))
	runtime.KeepAlive(first)
	for i := 1; i < len(values); i++ {
		text, err := syscall.UTF16PtrFromString(values[i])
		if err != nil {
			continue
		}
		sub := lvItem{
			Mask:     lvifText,
			IItem:    int32(row),
			ISubItem: int32(i),
			PszText:  uintptr(unsafe.Pointer(text)),
		}
		call(user32, "SendMessageW", hwnd, lvmSetItemTextW, uintptr(row), unsafe.Pointer(&sub))
		runtime.KeepAlive(text)
	}
}

func setListViewColumnText(hwnd uintptr, index int, text string) {
	text16, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	col := lvColumn{Mask: lvcfText, PszText: uintptr(unsafe.Pointer(text16))}
	call(user32, "SendMessageW", hwnd, lvmSetColumnW, uintptr(index), unsafe.Pointer(&col))
	runtime.KeepAlive(text16)
}

func selectListViewRow(hwnd uintptr, row int) {
	if row < 0 {
		return
	}
	item := lvItem{State: lvisSelected | lvisFocused, StateMask: lvisSelected | lvisFocused}
	call(user32, "SendMessageW", hwnd, lvmSetItemState, uintptr(row), unsafe.Pointer(&item))
	call(user32, "SendMessageW", hwnd, lvmEnsureVisible, uintptr(row), 1)
}

func clearListView(hwnd uintptr) {
	call(user32, "SendMessageW", hwnd, lvmDeleteAllItems, 0, 0)
}

func selectedListViewRow(hwnd uintptr) int {
	return int(call(user32, "SendMessageW", hwnd, lvmGetNextItem, ^uintptr(0), lvniSelected))
}

func insertTreeItem(hwnd, parent uintptr, text string) uintptr {
	text16, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return 0
	}
	ins := tvInsertStruct{
		HParent:      parent,
		HInsertAfter: tviLast,
		Item:         tvItem{Mask: tvifText, PszText: uintptr(unsafe.Pointer(text16))},
	}
	h := call(user32, "SendMessageW", hwnd, tvmInsertItemW, 0, unsafe.Pointer(&ins))
	runtime.KeepAlive(text16)
	return h
}

func clearTree(hwnd uintptr) {
	call(user32, "SendMessageW", hwnd, tvmDeleteItem, 0, tviRoot)
}

func treeSelection(hwnd uintptr) uintptr {
	return call(user32, "SendMessageW", hwnd, tvmGetNextItem, tvgnCaret, 0)
}

func expandTreeItem(hwnd, item uintptr) {
	if item != 0 {
		call(user32, "SendMessageW", hwnd, tvmExpand, tveExpand, item)
	}
}

func selectTreeItem(hwnd, item uintptr) {
	if item != 0 {
		call(user32, "SendMessageW", hwnd, tvmSelectItem, tvgnCaret, item)
	}
}

func initCommonControls() {
	icc := initCommonControlsEx{
		Size: uint32(unsafe.Sizeof(initCommonControlsEx{})),
		ICC:  iccListviewClasses | iccTreeviewClasses | iccProgressClass | iccStandardClasses,
	}
	call(comctl32, "InitCommonControlsEx", unsafe.Pointer(&icc))
}

func setDPIAwareness() {
	if p := winProc(user32, "SetProcessDpiAwarenessContext"); p.Find() == nil {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 is -4.
		if call(user32, "SetProcessDpiAwarenessContext", ^uintptr(3)) != 0 {
			return
		}
	}
	call(user32, "SetProcessDPIAware")
}

func windowDPI(hwnd uintptr) int {
	if p := winProc(user32, "GetDpiForWindow"); p.Find() == nil && hwnd != 0 {
		if dpi := int(call(user32, "GetDpiForWindow", hwnd)); dpi > 0 {
			return dpi
		}
	}
	if dc := call(user32, "GetDC", hwnd); dc != 0 {
		dpi := int(call(gdi32, "GetDeviceCaps", dc, logPixelsX))
		call(user32, "ReleaseDC", hwnd, dc)
		if dpi > 0 {
			return dpi
		}
	}
	return 96
}

func createWindowBrush(color uint32) uintptr { return call(gdi32, "CreateSolidBrush", color) }

func deleteObject(h uintptr) {
	if h != 0 {
		call(gdi32, "DeleteObject", h)
	}
}

func fillRect(hdc uintptr, r *rect, brush uintptr) {
	if brush != 0 {
		call(user32, "FillRect", hdc, unsafe.Pointer(r), brush)
	}
}

func invalidate(hwnd uintptr) {
	if hwnd != 0 {
		call(user32, "InvalidateRect", hwnd, 0, 1)
	}
}
