//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"unsafe"
)

// The program imports only kernel32.dll at load time; the other libraries are
// resolved on first use so the executable starts even when one is missing.
var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	iphlpapi = syscall.NewLazyDLL("iphlpapi.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
)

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
	// wndClass mirrors WNDCLASS, used with RegisterClassW (not WNDCLASSEXW).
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
	// nmhdr mirrors NMHDR, the header of every WM_NOTIFY payload.
	nmhdr struct {
		HwndFrom uintptr
		IDFrom   uintptr
		Code     uint32
	}
	initCommonControlsEx struct {
		Size uint32
		ICC  uint32
	}
	// minmaxinfo is the WM_GETMINMAXINFO payload.
	minmaxinfo struct {
		Reserved     point
		MaxSize      point
		MaxPosition  point
		MinTrackSize point
		MaxTrackSize point
	}
	monitorInfo struct {
		Size    uint32
		Monitor rect
		Work    rect
		Flags   uint32
	}
	// bitmap is the Win32 BITMAP filled by GetObjectW. BitsPixel is the bitmap
	// colour depth and is what the back buffer regression test asserts on.
	bitmap struct {
		Type       int32
		Width      int32
		Height     int32
		WidthBytes int32
		Planes     uint16
		BitsPixel  uint16
		Bits       uintptr
	}
)

const (
	wmDestroy       = 0x0002
	wmSize          = 0x0005
	wmPaint         = 0x000F
	wmClose         = 0x0010
	wmEraseBkgnd    = 0x0014
	wmSetFont       = 0x0030
	wmGetMinMax     = 0x0024
	wmNotify        = 0x004E
	wmCommand       = 0x0111
	wmTimer         = 0x0113
	wmKeyDown       = 0x0100
	wmMouseMove     = 0x0200
	wmLButtonDown   = 0x0201
	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmContextMenu   = 0x007B
	wmMouseWheel    = 0x020A
	wmSetIcon       = 0x0080
	wmDpiChanged    = 0x02E0
	wmNull          = 0x0000

	// Application messages posted by the probe goroutines. They carry a host
	// index in wParam so only the affected cell has to be repainted.
	wmScanProgress    = 0x8010
	wmScanDone        = 0x8011
	wmMonitorDone     = 0x8012
	wmMonitorProgress = 0x8016
	wmUiTick          = 0x8013
	wmComboCommit     = 0x8014
	wmComboRestore    = 0x8015
	wmComboSubmit     = 0x8017

	nmClick  = 0xFFFFFFFE
	nmReturn = 0xFFFFFFFF

	bmGetCheck = 0x00F0
	bmSetCheck = 0x00F1
	bstChecked = 1

	idScan    = 1
	idStop    = 2
	idMonitor = 3
	idRefresh = 4
	idFit     = 5
	idSubnet  = 10
	idTimeout = 11
	idRate    = 14
	idHint    = 12
	idStatus  = 13
	idMetrics = 16

	idAbout       = 200
	idAboutOK     = 1
	idAboutCancel = 2
	idAboutLink   = 201
	idHelpKeys    = 202
	idFullScreen  = 203
	idHelpMenu    = 210

	idPortScheme = 20
	idPortEdit   = 21
	idPortOpen   = 1
	idPortCancel = 2

	discoveryTimerID = 1
	activeTimerID    = 2
	uiTimerID        = 3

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
	wsPopup        = 0x80000000
	wsTabStop      = 0x00010000
	wsVScroll      = 0x00200000
	wsOverlapped   = 0x00CF0000 // WS_OVERLAPPEDWINDOW

	esNumber      = 0x2000
	esAutoHScroll = 0x0080

	bsAutoCheckBox    = 0x00000003
	bsDefPushButton   = 0x00000001
	ssCenter          = 0x00000001
	ssEtchedHorz      = 0x00000010
	cbsAutoHScroll    = 0x0040
	cbsDropDown       = 0x0002
	cbsDropDownList   = 0x0003
	cbAddString       = 0x0143
	cbGetCurSel       = 0x0147
	cbResetContent    = 0x014B
	cbSetCurSel       = 0x014E
	cbGetDroppedState = 0x0157
	cbnDropdown       = 7
	cbnSelEndOk       = 9
	cbnSelEndCancel   = 10
	emSetLimitText    = 0x00C5
	enChange          = 0x0300

	mfString    = 0x00000000
	mfPopup     = 0x00000010
	mfSeparator = 0x00000800

	tpmRightButton = 0x0002
	tpmReturnCmd   = 0x0100
	tpmNonotify    = 0x0080

	mbOK          = 0x00000000
	mbIconWarning = 0x00000030
	mbIconInfo    = 0x00000040

	swShow          = 5
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020
	swpShowWindow   = 0x0040
	hwndTop         = 0

	dtCell = 0x00000001 | 0x00000004 | 0x00000020 | 0x00008000 // CENTER|VCENTER|SINGLELINE|NOPREFIX
	dtLeft = 0x00000004 | 0x00000020 | 0x00008000

	iconArrow       = 32512
	iconSmall       = 0
	iconBig         = 1
	colorStock      = 5 // COLOR_WINDOW
	colorBtnFace    = 15
	stockDefaultGUI = 17
	transparentBk   = 1
	iccLinkClass    = 0x00008000

	createNewConsole = 0x00000010
	srcCopy          = 0x00CC0020
	gwlStyle         = ^uintptr(15)
	gwlpWndProc      = ^uintptr(3) // GWLP_WNDPROC is -4
	gwChild          = 5

	logPixelsX       = 88
	bitsPixel        = 12
	fwNormal         = 400
	fwBold           = 700
	defaultCharset   = 1
	clearTypeQuality = 5
	uiFontPoints     = 13
	cellFontPoints   = 13
	smallFontPoints  = 9

	sizeMinimized = 1
	sizeMaximized = 2

	vkF11    = 0x7A
	vkF1     = 0x70
	vkHome   = 0x24
	vkReturn = 0x0D

	dpiAwarenessPerMonitorV2 = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4
	monitorDefaultToNearest  = 2
)

var (
	procCache sync.Map

	// appWnd is the main window; the dialogs keep their own handles.
	mainWindow uintptr
	instance   uintptr
	guiFont    uintptr
	cellFont   uintptr
	smallFont  uintptr
	brushCache [8]uintptr

	// uiScale converts the 96-DPI layout units in canvas.go and logic.go to
	// device pixels.
	uiScale = 1.0

	fullscreen      bool
	savedStyle      uintptr
	savedPlacement  rect
	windowMaximized bool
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
// UTF-16 buffers that stay reachable until the call returns, so the garbage
// collector cannot free them while Windows is reading them.
func call(dll *syscall.LazyDLL, name string, args ...any) uintptr {
	r, _ := callErr(dll, name, args...)
	return r
}

// callErr is call with the GetLastError value, which the ICMP path needs to
// distinguish a timeout from a local execution error.
func callErr(dll *syscall.LazyDLL, name string, args ...any) (uintptr, error) {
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
	r, _, lastErr := winProc(dll, name).Call(raw...)
	runtime.KeepAlive(pinned)
	return r, lastErr
}

// px converts a layout unit (96 DPI) to device pixels.
func px(v int) int { return int(float64(v)*uiScale + 0.5) }

// unpx converts device pixels back to layout units.
func unpx(v int) int { return int(float64(v)/uiScale + 0.5) }

// ptrFromUintptr recovers a pointer that Windows passed as an LPARAM. The
// intermediate variable keeps go vet's unsafeptr check quiet without changing
// the value.
func ptrFromUintptr(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

func postMessage(hwnd uintptr, m uint32, w, l uintptr) {
	call(user32, "PostMessageW", hwnd, uintptr(m), w, l)
}

func createFont(points, weight, italic int) uintptr {
	if h := call(gdi32, "CreateFontW", -px(points), uintptr(0), uintptr(0), uintptr(0),
		uintptr(weight), uintptr(italic), uintptr(0), uintptr(0), uintptr(defaultCharset),
		uintptr(0), uintptr(0), uintptr(clearTypeQuality), uintptr(0), "Segoe UI"); h != 0 {
		return h
	}
	return call(gdi32, "GetStockObject", uintptr(stockDefaultGUI))
}

// rebuildFonts recreates the fonts for the current DPI.
func rebuildFonts() {
	for _, f := range []uintptr{guiFont, cellFont, smallFont} {
		if f != 0 && f != call(gdi32, "GetStockObject", uintptr(stockDefaultGUI)) {
			call(gdi32, "DeleteObject", f)
		}
	}
	guiFont = createFont(uiFontPoints, fwNormal, 0)
	cellFont = createFont(cellFontPoints, fwBold, 0)
	smallFont = createFont(smallFontPoints, fwNormal, 0)
}

func setControlFont(hwnd, font uintptr) {
	if hwnd != 0 && font != 0 {
		call(user32, "SendMessageW", hwnd, uintptr(wmSetFont), font, uintptr(1))
	}
}

func controlText(h uintptr) string {
	var buf [256]uint16
	call(user32, "GetWindowTextW", h, unsafe.Pointer(&buf[0]), len(buf))
	return syscall.UTF16ToString(buf[:])
}

func createChildControl(parent uintptr, class, title string, style, x, y, w, h, id int) uintptr {
	hwnd := call(user32, "CreateWindowExW", uintptr(0), class, title,
		uintptr(wsChild|wsVisible|style), px(x), px(y), px(w), px(h),
		parent, uintptr(id), instance, uintptr(0))
	if hwnd != 0 && guiFont != 0 {
		setControlFont(hwnd, guiFont)
	}
	return hwnd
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
		Cursor:     call(user32, "LoadCursorW", uintptr(0), uintptr(iconArrow)),
		Background: background,
		ClassName:  uintptr(unsafe.Pointer(&cls[0])),
	}
	ok := call(user32, "RegisterClassW", unsafe.Pointer(&wc)) != 0
	runtime.KeepAlive(cls)
	return ok
}

func createMainMenu() uintptr {
	menu := call(user32, "CreateMenu")
	if menu == 0 {
		return 0
	}
	help := call(user32, "CreatePopupMenu")
	if help == 0 {
		call(user32, "DestroyMenu", menu)
		return 0
	}
	call(user32, "AppendMenuW", help, uintptr(mfString), uintptr(idHelpKeys), "&Controls\tF1")
	call(user32, "AppendMenuW", help, uintptr(mfString), uintptr(idFullScreen), "&Full screen\tF11")
	call(user32, "AppendMenuW", help, uintptr(mfSeparator), uintptr(0), uintptr(0))
	call(user32, "AppendMenuW", help, uintptr(mfString), uintptr(idAbout), "&About")
	call(user32, "AppendMenuW", menu, uintptr(mfPopup), help, "&Help")
	return menu
}

func centerWindow(hwnd uintptr, w, h int) {
	var r rect
	if call(user32, "GetWindowRect", hwnd, unsafe.Pointer(&r)) == 0 {
		return
	}
	x := (r.Left + r.Right - int32(px(w))) / 2
	y := (r.Top + r.Bottom - int32(px(h))) / 2
	call(user32, "SetWindowPos", hwnd, uintptr(0), uintptr(int(x)), uintptr(int(y)),
		uintptr(px(w)), uintptr(px(h)), uintptr(swpNoZOrder|swpNoActivate))
}

func showErrorAt(parent uintptr, text string) {
	call(user32, "MessageBoxW", parent, text, appName, uintptr(mbOK|mbIconWarning))
}

func showError(text string) {
	showErrorAt(mainWindow, text)
}

func showInfo(text string) {
	call(user32, "MessageBoxW", mainWindow, text, appName, uintptr(mbOK|mbIconInfo))
}

// openURL hands a URL to the registered Windows handler. ShellExecuteW does not
// start a shell and does not parse the URL as a command line.
func openURL(url string) error {
	r := call(shell32, "ShellExecuteW", uintptr(0), "open", url, uintptr(0), uintptr(0), uintptr(swShow))
	if r <= 32 {
		return fmt.Errorf("ShellExecuteW failed (%d)", r)
	}
	return nil
}

func copyToClipboard(text string) error {
	if call(user32, "OpenClipboard", mainWindow) == 0 {
		return fmt.Errorf("OpenClipboard failed")
	}
	defer call(user32, "CloseClipboard")
	if call(user32, "EmptyClipboard") == 0 {
		return fmt.Errorf("EmptyClipboard failed")
	}
	utf16, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	h := call(kernel32, "GlobalAlloc", uintptr(0x0002), uintptr(len(utf16)*2)) // GMEM_MOVEABLE
	if h == 0 {
		return fmt.Errorf("GlobalAlloc failed")
	}
	p := call(kernel32, "GlobalLock", h)
	if p == 0 {
		call(kernel32, "GlobalFree", h)
		return fmt.Errorf("GlobalLock failed")
	}
	call(kernel32, "RtlMoveMemory", p, unsafe.Pointer(&utf16[0]), uintptr(len(utf16)*2))
	runtime.KeepAlive(utf16)
	call(kernel32, "GlobalUnlock", h)
	if call(user32, "SetClipboardData", uintptr(13), h) == 0 { // CF_UNICODETEXT
		call(kernel32, "GlobalFree", h)
		return fmt.Errorf("SetClipboardData failed")
	}
	return nil
}

// launch starts a prepared command. Executables receive their arguments one by
// one; no cmd.exe, shell or string interpolation is involved.
func launch(c command) error {
	switch c.Kind {
	case launchShell:
		return openURL(c.Target)
	case launchProcess:
		path, err := exec.LookPath(c.Target)
		if err != nil {
			return err
		}
		cmd := exec.Command(path, c.Args...)
		if c.NewConsole {
			cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: uint32(createNewConsole)}
		}
		if err := cmd.Start(); err != nil {
			return err
		}
		go func() { _ = cmd.Wait() }()
		return nil
	case launchClipboard:
		return copyToClipboard(c.Target)
	}
	return errUnknownAction
}

func showContextMenu() {
	var pt point
	if call(user32, "GetCursorPos", unsafe.Pointer(&pt)) == 0 {
		return
	}
	client := pt
	if call(user32, "ScreenToClient", mainWindow, unsafe.Pointer(&client)) == 0 {
		return
	}
	i, ok := view.cellAt(int(client.X), int(client.Y))
	if !ok {
		return
	}
	contextHost = i

	menu := call(user32, "CreatePopupMenu")
	if menu == 0 {
		return
	}
	for _, item := range contextMenuItems {
		if item.ID == ctxContinuousPing {
			call(user32, "AppendMenuW", menu, uintptr(mfSeparator), uintptr(0), uintptr(0))
		}
		call(user32, "AppendMenuW", menu, uintptr(mfString), uintptr(item.ID), item.Label)
	}
	call(user32, "SetForegroundWindow", mainWindow)
	cmd := call(user32, "TrackPopupMenu", menu,
		uintptr(tpmRightButton|tpmReturnCmd|tpmNonotify),
		uintptr(int(pt.X)), uintptr(int(pt.Y)), uintptr(0), mainWindow, uintptr(0))
	call(user32, "DestroyMenu", menu)
	postMessage(mainWindow, wmNull, 0, 0)
	if cmd != 0 {
		handleContextCommand(int(cmd))
	}
}

func handleContextCommand(cmd int) {
	action, ok := contextAction(cmd)
	if !ok {
		return
	}
	r := commitPendingSubnet()
	if r.Err != nil {
		showError("Enter a valid IPv4 /16 to /24 subnet before opening a host.")
		return
	}
	if r.Changed {
		startScan(true)
	}
	ip, err := hostAddress(r.Canonical, contextHost)
	if err != nil {
		showError("Enter a valid IPv4 /16 to /24 subnet before opening a host.")
		return
	}

	var custom customPort
	if action == actionCustomPort {
		custom, ok = showCustomPortDialog(ip)
		if !ok {
			return
		}
	}

	c, err := buildClientCommand(action, ip, custom)
	if err != nil {
		showError(err.Error())
		return
	}
	if err := launch(c); err != nil {
		showError(unavailableMessage(action))
		return
	}

	switch action {
	case actionCopyIP:
		setStatus("Copied " + ip)
	case actionCustomPort:
		setStatus("Opened " + custom.Scheme + " on " + ip + " port " + strconv.Itoa(int(custom.Port)))
	default:
		setStatus("Opened " + action.String() + " for " + ip)
	}
}

func showCustomPortDialog(ip string) (customPort, bool) {
	if portWindow != 0 {
		call(user32, "SetForegroundWindow", portWindow)
		return portDialogResult, portDialogOK
	}
	portDialogResult = customPort{Scheme: "http", Port: 8080}
	portDialogOK = false

	call(user32, "EnableWindow", mainWindow, 0)
	portWindow = call(user32, "CreateWindowExW", uintptr(0), "LANMonitorPortDialog",
		"Custom Port — "+ip, uintptr(wsPopup|wsCaption|wsSysMenu),
		px(200), px(200), px(360), px(230), mainWindow, uintptr(0), instance, uintptr(0))
	if portWindow == 0 {
		call(user32, "EnableWindow", mainWindow, 1)
		showError("Could not open the Custom Port dialog.")
		return customPort{}, false
	}

	createChildControl(portWindow, "STATIC", "Host: "+ip, 0, 16, 16, 320, 20, 0)
	createChildControl(portWindow, "STATIC", "Protocol", 0, 16, 50, 90, 20, 0)
	portScheme = createChildControl(portWindow, "COMBOBOX", "", cbsDropDownList|wsTabStop|wsVScroll,
		110, 48, 220, 120, idPortScheme)
	call(user32, "SendMessageW", portScheme, uintptr(cbAddString), uintptr(0), "HTTP")
	call(user32, "SendMessageW", portScheme, uintptr(cbAddString), uintptr(0), "HTTPS")
	call(user32, "SendMessageW", portScheme, uintptr(cbAddString), uintptr(0), "SSH")
	call(user32, "SendMessageW", portScheme, uintptr(cbSetCurSel), uintptr(0), uintptr(0))
	createChildControl(portWindow, "STATIC", "Port (1-65535)", 0, 16, 86, 90, 20, 0)
	portEdit = createChildControl(portWindow, "EDIT", "8080", wsBorder|esNumber|wsTabStop|esAutoHScroll,
		110, 84, 100, 24, idPortEdit)
	createChildControl(portWindow, "BUTTON", "Open", bsDefPushButton|wsTabStop, 110, 124, 90, 28, idPortOpen)
	createChildControl(portWindow, "BUTTON", "Cancel", wsTabStop, 210, 124, 90, 28, idPortCancel)
	createChildControl(portWindow, "STATIC", "HTTP and HTTPS open a URL; SSH uses -p.", 0, 16, 160, 320, 20, 0)

	centerWindow(portWindow, 360, 230)
	call(user32, "ShowWindow", portWindow, uintptr(swShow))
	call(user32, "SetFocus", portEdit)

	var m msg
	for portWindow != 0 {
		r := int32(call(user32, "GetMessageW", unsafe.Pointer(&m), uintptr(0), uintptr(0), uintptr(0)))
		if r <= 0 {
			break
		}
		if call(user32, "IsDialogMessageW", portWindow, unsafe.Pointer(&m)) != 0 {
			continue
		}
		call(user32, "TranslateMessage", unsafe.Pointer(&m))
		call(user32, "DispatchMessageW", unsafe.Pointer(&m))
	}
	call(user32, "EnableWindow", mainWindow, 1)
	call(user32, "SetForegroundWindow", mainWindow)
	return portDialogResult, portDialogOK
}

func portDialogProc(hwnd, m, w, l uintptr) uintptr {
	switch uint32(m) {
	case wmCommand:
		switch int(w & 0xffff) {
		case idPortOpen:
			idx := int(call(user32, "SendMessageW", portScheme, uintptr(cbGetCurSel), uintptr(0), uintptr(0)))
			scheme := "http"
			switch idx {
			case 1:
				scheme = "https"
			case 2:
				scheme = "ssh"
			}
			port, err := parsePort(controlText(portEdit))
			if err != nil {
				showErrorAt(hwnd, err.Error())
				call(user32, "SetFocus", portEdit)
				return 0
			}
			portDialogResult = customPort{Scheme: scheme, Port: port}
			portDialogOK = true
			call(user32, "DestroyWindow", hwnd)
		case idPortCancel:
			call(user32, "DestroyWindow", hwnd)
		}
		return 0
	case wmClose:
		call(user32, "DestroyWindow", hwnd)
		return 0
	case wmDestroy:
		portWindow = 0
		portScheme = 0
		portEdit = 0
		return 0
	}
	return call(user32, "DefWindowProcW", hwnd, m, w, l)
}

// helpText is the Help > Controls text. It documents the V4 controls that are
// not obvious from the toolbar.
const helpText = "LAN Monitor controls\n\n" +
	"Mouse wheel        Zoom around the pointer\n" +
	"Left-drag canvas   Pan the map\n" +
	"Left-drag minimap  Jump to another part of the subnet\n" +
	"Double-click       Fit the subnet to the window\n" +
	"Right-click cell   Open the host client menu\n" +
	"F11                Toggle full screen\n" +
	"F1                 Show this help\n" +
	"Home / Fit button  Fit the whole subnet\n" +
	"Enter in CIDR box  Apply the typed subnet (no scan)\n" +
	"Diagnostics        LANMONITOR_DIAG=1, see BUILD.md\n\n" +
	"Scan is a finite sweep of the whole subnet. Monitoring re-probes only the\n" +
	"devices that answered, at the configured interval."

func showAbout() {
	if aboutWindow != 0 {
		call(user32, "SetForegroundWindow", aboutWindow)
		return
	}
	const (
		aboutW = 720
		aboutH = 660
		qrSize = 240
	)
	call(user32, "EnableWindow", mainWindow, 0)
	aboutWindow = call(user32, "CreateWindowExW", uintptr(0), "LANMonitorAbout", "About LAN Monitor",
		uintptr(wsPopup|wsCaption|wsSysMenu), px(200), px(200), px(aboutW), px(aboutH),
		mainWindow, uintptr(0), instance, uintptr(0))
	if aboutWindow == 0 {
		call(user32, "EnableWindow", mainWindow, 1)
		showError("Could not open the About dialog.")
		return
	}
	setWindowIcons(aboutWindow)
	aboutMayaBitmap = 0
	aboutGCashBitmap = 0

	iconCtl := createChildControl(aboutWindow, "STATIC", "", ssIcon, 24, 20, 64, 64, 0)
	if iconCtl != 0 && aboutIcon != 0 {
		call(user32, "SendMessageW", iconCtl, uintptr(stmSetIcon), aboutIcon, uintptr(0))
	}
	title := createChildControl(aboutWindow, "STATIC", windowTitle(), 0, 104, 16, 580, 32, 0)
	setControlFont(title, aboutTitleFont)
	createChildControl(aboutWindow, "STATIC", "Portable Windows AMD64 IPv4 monitor, /16 to /24", 0, 104, 50, 580, 20, 0)
	createChildControl(aboutWindow, "STATIC", "MIT License", 0, 104, 72, 580, 20, 0)
	createChildControl(aboutWindow, "STATIC", "", ssEtchedHorz, 24, 104, 672, 2, 0)

	createChildControl(aboutWindow, "STATIC", "Project:", 0, 24, 118, 60, 20, 0)
	linkText := fmt.Sprintf(`<a href="%s">%s</a>`, projectURL, projectURL)
	aboutLink = createChildControl(aboutWindow, "SysLink", linkText, wsTabStop, 86, 116, 610, 22, idAboutLink)
	if aboutLink == 0 {
		aboutLink = createChildControl(aboutWindow, "BUTTON", projectURL, wsTabStop, 86, 114, 610, 26, idAboutLink)
	}

	quote := createChildControl(aboutWindow, "STATIC", aboutQuote, 0, 24, 148, 672, 24, 0)
	setControlFont(quote, aboutQuoteFont)

	heading := createChildControl(aboutWindow, "STATIC", "Support Development", 0, 24, 190, 672, 24, 0)
	setControlFont(heading, aboutHeadingFont)
	createChildControl(aboutWindow, "STATIC", supportMessage, 0, 24, 218, 672, 40, 0)

	createChildControl(aboutWindow, "STATIC", "Maya", ssCenter, 90, 266, qrSize, 20, 0)
	createChildControl(aboutWindow, "STATIC", "GCash", ssCenter, 390, 266, qrSize, 20, 0)

	aboutMayaBitmap = createQRControl(aboutWindow, 90, 290, qrSize, mayaQRWebP, mayaQRCrop, "Maya QR unavailable")
	aboutGCashBitmap = createQRControl(aboutWindow, 390, 290, qrSize, gcashQRWebP, gcashQRCrop, "GCash QR unavailable")

	createChildControl(aboutWindow, "BUTTON", "OK", bsDefPushButton|wsTabStop, 310, 568, 100, 32, idAboutOK)

	centerWindow(aboutWindow, aboutW, aboutH)
	call(user32, "ShowWindow", aboutWindow, uintptr(swShow))
	call(user32, "SetFocus", aboutLink)

	var m msg
	for aboutWindow != 0 {
		r := int32(call(user32, "GetMessageW", unsafe.Pointer(&m), uintptr(0), uintptr(0), uintptr(0)))
		if r <= 0 {
			break
		}
		if call(user32, "IsDialogMessageW", aboutWindow, unsafe.Pointer(&m)) != 0 {
			continue
		}
		call(user32, "TranslateMessage", unsafe.Pointer(&m))
		call(user32, "DispatchMessageW", unsafe.Pointer(&m))
	}
	call(user32, "EnableWindow", mainWindow, 1)
	call(user32, "SetForegroundWindow", mainWindow)
}

func aboutProc(hwnd, m, w, l uintptr) uintptr {
	switch uint32(m) {
	case wmCommand:
		switch int(w & 0xffff) {
		case idAboutOK, idAboutCancel:
			call(user32, "DestroyWindow", hwnd)
		case idAboutLink:
			if err := openURL(projectURL); err != nil {
				showErrorAt(hwnd, unavailableMessage(actionHTTP))
			}
		}
		return 0
	case wmNotify:
		if l != 0 {
			hdr := (*nmhdr)(ptrFromUintptr(l))
			if hdr.HwndFrom == aboutLink && (hdr.Code == nmClick || hdr.Code == nmReturn) {
				if err := openURL(projectURL); err != nil {
					showErrorAt(hwnd, unavailableMessage(actionHTTP))
				}
			}
		}
		return 0
	case wmClose:
		call(user32, "DestroyWindow", hwnd)
		return 0
	case wmDestroy:
		deleteBitmap(&aboutMayaBitmap)
		deleteBitmap(&aboutGCashBitmap)
		aboutWindow = 0
		aboutLink = 0
		return 0
	}
	return call(user32, "DefWindowProcW", hwnd, m, w, l)
}
