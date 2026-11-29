//go:build windows

package main

import (
	"math"
	"runtime"
	"strconv"
	"syscall"
	"unsafe"
)

func windowProc(hwnd, m, w, l uintptr) uintptr {
	switch uint32(m) {
	case wmDestroy:
		shutdownUI()
		return 0
	case wmSize:
		onSize(hwnd, w)
		return 0
	case wmGetMinMax:
		if l != 0 {
			mi := (*minmaxinfo)(ptrFromUintptr(l))
			mw, mh := minTrackSize()
			mi.MinTrackSize = point{X: int32(mw), Y: int32(mh)}
		}
		return 0
	case wmDpiChanged:
		onDPIChanged(hwnd, w, l)
		return 0
	case wmPaint:
		paintWindow()
		return 0
	case wmEraseBkgnd:
		return 1
	case wmCommand:
		onCommand(hwnd, w)
		return 0
	case wmTimer:
		onTimer(w)
		return 0
	case wmKeyDown:
		if w == vkHome {
			fitView()
			return 0
		}
	case wmMouseWheel:
		onWheel(w, l)
		return 0
	case wmLButtonDown:
		onLButtonDown(l)
		return 0
	case wmLButtonDblClk:
		fitView()
		return 0
	case wmMouseMove:
		onMouseMove(l)
		return 0
	case wmLButtonUp:
		onLButtonUp()
		return 0
	case wmContextMenu:
		showContextMenu()
		return 0
	case wmScanProgress, wmMonitorProgress:
		onProbeProgress(int(w))
		return 0
	case wmScanDone:
		handleScanDone(w)
		return 0
	case wmMonitorDone:
		handleMonitorDone(w)
		return 0
	case wmComboCommit:
		commitSelectedNetwork()
		return 0
	case wmComboRestore:
		restoreAfterDrop()
		return 0
	case wmComboSubmit:
		diagf("cidr submit: message received")
		submitTypedSubnet()
		return 0
	}
	return call(user32, "DefWindowProcW", hwnd, m, w, l)
}

func onCommand(hwnd, w uintptr) {
	id := int(w & 0xffff)
	code := int(uint32(w) >> 16)
	switch id {
	case idScan:
		readConfigFields()
		if r := commitPendingSubnet(); r.Err != nil {
			setStatus(r.Err.Error())
		} else {
			startScan(true)
		}
	case idStop:
		stopAll(hwnd)
	case idMonitor:
		readConfigFields()
		setMonitoring(hwnd)
	case idRefresh:
		refreshNetworks()
	case idFit:
		fitView()
	case idAbout:
		showAbout()
	case idHelpKeys:
		showInfo(helpText)
	case idFullScreen:
		toggleFullscreen(hwnd)
	case idTimeout, idRate:
		if code == enChange {
			readConfigFields()
		}
	case idSubnet:
		if !comboUpdating {
			// The selected CIDR is captured here, while the control still knows
			// its list index. The posted commit then runs after the native
			// control has finished, and never reads the edit text.
			switch uint32(w) >> 16 {
			case cbnDropdown:
				selectedNetwork = ""
				subnet.BeginDrop(controlText(subnetCombo))
			case cbnSelEndOk:
				selectedNetwork = selectedNetworkCIDR()
				if selectedNetwork == "" {
					// An editable ComboBox reports SELENDOK with no
					// selection when Enter is pressed on typed text.
					// Submit that text instead of discarding it.
					postMessage(hwnd, wmComboSubmit, 0, 0)
					return
				}
				postMessage(hwnd, wmComboCommit, 0, 0)
			case cbnSelEndCancel:
				postMessage(hwnd, wmComboRestore, 0, 0)
			}
		}
	}
}

func onSize(hwnd, w uintptr) {
	switch int(w) {
	case sizeMinimized:
		minimized = true
		killUITimer()
		// The client area is empty while minimised; leaving the camera and the
		// control layout alone keeps the map stable across restore.
		return
	default:
		minimized = false
		if activeWork() {
			ensureUITimer()
		}
	}
	layoutControls(hwnd)
	view.setArea(canvasRect())
	minimapDirty = true
	hintDirty = true
	invalidateAll()
}

func onDPIChanged(hwnd, w, l uintptr) {
	dpi := int(w & 0xffff)
	if dpi <= 0 {
		return
	}
	uiScale = float64(dpi) / 96
	view.setDPI(uiScale)
	rebuildFonts()
	for _, h := range []uintptr{subnetCombo, monitorCheck, statusLine, metricsLine, monitorLine,
		timeoutEdit, rateEdit, hintLabel, refreshButton, scanButton, stopButton, fitButton,
		timeoutLabel, timeoutUnit, rateLabel, rateUnit} {
		setControlFont(h, guiFont)
	}
	if l != 0 {
		suggested := (*rect)(ptrFromUintptr(l))
		call(user32, "SetWindowPos", hwnd, uintptr(0),
			uintptr(suggested.Left), uintptr(suggested.Top),
			uintptr(suggested.Right-suggested.Left), uintptr(suggested.Bottom-suggested.Top),
			uintptr(swpNoZOrder|swpNoActivate))
	}
	layoutControls(hwnd)
	view.setArea(canvasRect())
	invalidateAll()
}

func onTimer(w uintptr) {
	switch w {
	case uintptr(uiTimerID):
		onUITick()
	case uintptr(discoveryTimerID):
		if !monitoring {
			return
		}
		if r := syncPendingSubnet(); r.Err == nil && r.Changed && scan == nil {
			startScan(false)
			return
		}
		startScan(false)
	case uintptr(activeTimerID):
		if !monitoring {
			return
		}
		startMonitorRoundIfIdle()
	}
}

func fitView() {
	view.fit()
	diagf("fit: zoom=%.4f origin=(%.2f,%.2f) area=%dx%d", view.zoom, view.originX, view.originY, view.area.W, view.area.H)
	minimapDirty = true
	hintDirty = true
	invalidateAll()
}

func inCanvas(x, y int) bool {
	a := view.area
	return x >= a.X && y >= a.Y && x < a.X+a.W && y < a.Y+a.H
}

// onWheel zooms around the mouse cursor. WM_MOUSEWHEEL carries screen
// coordinates in lParam and the wheel delta in the high word of wParam.
func onWheel(w, l uintptr) {
	x := int(int16(l & 0xffff))
	y := int(int16((l >> 16) & 0xffff))
	var client point
	client.X = int32(x)
	client.Y = int32(y)
	call(user32, "ScreenToClient", mainWindow, unsafe.Pointer(&client))
	if !inCanvas(int(client.X), int(client.Y)) {
		return
	}
	if mm, ok := currentMinimap(); ok && mm.contains(int(client.X), int(client.Y)) {
		return
	}
	notches := float64(int16(uint16(w>>16))) / 120
	view.zoomAt(int(client.X), int(client.Y), math.Pow(1.2, notches))
	minimapDirty = true
	hintDirty = true
	invalidateAll()
	updateHover(int(client.X), int(client.Y))
}

func onLButtonDown(l uintptr) {
	x := int(int16(l & 0xffff))
	y := int(int16((l >> 16) & 0xffff))
	if mm, ok := currentMinimap(); ok && mm.contains(x, y) {
		dragMode = dragMinimap
		call(user32, "SetCapture", mainWindow)
		if wx, wy, ok := mm.worldAt(view.spec, x, y); ok {
			view.centreOn(wx, wy)
		}
		minimapDirty = true
		hintDirty = true
		invalidateAll()
		return
	}
	if !inCanvas(x, y) {
		return
	}
	dragMode = dragPan
	dragX, dragY = x, y
	call(user32, "SetCapture", mainWindow)
}

func onMouseMove(l uintptr) {
	x := int(int16(l & 0xffff))
	y := int(int16((l >> 16) & 0xffff))
	switch dragMode {
	case dragPan:
		view.panBy(x-dragX, y-dragY)
		dragX, dragY = x, y
		minimapDirty = true
		hintDirty = true
		invalidateAll()
		return
	case dragMinimap:
		if mm, ok := currentMinimap(); ok {
			if wx, wy, ok := mm.worldAt(view.spec, x, y); ok {
				view.centreOn(wx, wy)
				minimapDirty = true
				hintDirty = true
				invalidateAll()
			}
		}
		return
	}
	updateHover(x, y)
}

// updateHover shows the address under a client point, or clears the line when
// the point is outside the map. It runs after zooming as well as on mouse
// movement, because the address under the pointer changes without the pointer
// moving.
func updateHover(x, y int) {
	i, ok := view.cellAt(x, y)
	if !ok {
		if hoverHost != 0 {
			hoverHost = 0
			setStatus("")
		}
		return
	}
	if i == hoverHost {
		return
	}
	hoverHost = i
	_, canonical, _, _ := subnet.Model().Current()
	setStatus(formatStatus(canonical, formatIPv4(view.spec.addr(i)), subnet.Model().Host(i)))
}

func onLButtonUp() {
	if dragMode != dragNone {
		dragMode = dragNone
		call(user32, "ReleaseCapture")
	}
}

func toggleFullscreen(hwnd uintptr) {
	if !fullscreen {
		savedStyle = call(user32, "GetWindowLongPtrW", hwnd, uintptr(gwlStyle))
		call(user32, "GetWindowRect", hwnd, unsafe.Pointer(&savedPlacement))
		windowMaximized = call(user32, "IsZoomed", hwnd) != 0
		call(user32, "SetMenu", hwnd, 0)
		style := (savedStyle &^ uintptr(wsCaption|wsThickFrame|wsSysMenu|wsMinimizeBox|wsMaximizeBox)) |
			uintptr(wsPopup|wsVisible)
		call(user32, "SetWindowLongPtrW", hwnd, uintptr(gwlStyle), style)
		var mi monitorInfo
		mi.Size = uint32(unsafe.Sizeof(mi))
		mon := call(user32, "MonitorFromWindow", hwnd, uintptr(monitorDefaultToNearest))
		call(user32, "GetMonitorInfoW", mon, unsafe.Pointer(&mi))
		call(user32, "SetWindowPos", hwnd, uintptr(hwndTop),
			uintptr(mi.Monitor.Left), uintptr(mi.Monitor.Top),
			uintptr(mi.Monitor.Right-mi.Monitor.Left), uintptr(mi.Monitor.Bottom-mi.Monitor.Top),
			uintptr(swpFrameChanged|swpNoActivate))
		fullscreen = true
	} else {
		call(user32, "SetWindowLongPtrW", hwnd, uintptr(gwlStyle), savedStyle)
		if mainMenu != 0 {
			call(user32, "SetMenu", hwnd, mainMenu)
			call(user32, "DrawMenuBar", hwnd)
		}
		call(user32, "SetWindowPos", hwnd, uintptr(hwndTop),
			uintptr(savedPlacement.Left), uintptr(savedPlacement.Top),
			uintptr(savedPlacement.Right-savedPlacement.Left), uintptr(savedPlacement.Bottom-savedPlacement.Top),
			uintptr(swpFrameChanged|swpNoActivate))
		fullscreen = false
	}
	layoutControls(hwnd)
	view.setArea(canvasRect())
	invalidateAll()
}

func shutdownUI() {
	monitoring = false
	cancelScan()
	cancelMonitorRound()
	killUITimer()
	call(user32, "KillTimer", mainWindow, uintptr(discoveryTimerID))
	call(user32, "KillTimer", mainWindow, uintptr(activeTimerID))
	releaseRenderResources()
	call(user32, "PostQuitMessage", uintptr(0))
}

// enableProcessDPIAwareness opts into per-monitor DPI awareness v2 when the
// Windows version supports it and falls back to system DPI awareness otherwise.
func enableProcessDPIAwareness() float64 {
	if call(user32, "SetProcessDpiAwarenessContext", dpiAwarenessPerMonitorV2) != 0 {
		return 1
	}
	call(user32, "SetProcessDPIAware")
	return 1
}

func systemDPI() float64 {
	if dpi := int(call(user32, "GetDpiForSystem")); dpi > 0 {
		return float64(dpi) / 96
	}
	if dc := call(user32, "GetDC", uintptr(0)); dc != 0 {
		dpi := int(call(gdi32, "GetDeviceCaps", dc, uintptr(logPixelsX)))
		call(user32, "ReleaseDC", uintptr(0), dc)
		if dpi > 0 {
			return float64(dpi) / 96
		}
	}
	return 1
}

func windowDPI(hwnd uintptr) float64 {
	if dpi := int(call(user32, "GetDpiForWindow", hwnd)); dpi > 0 {
		return float64(dpi) / 96
	}
	return systemDPI()
}

// comboEditOldProc is the ComboBox edit field's original window procedure.
var comboEditOldProc uintptr

// comboEditProc is the subclass procedure installed on the CIDR edit field.
// Enter is posted, not handled inline, so the edit control finishes its own key
// handling first and the commit runs on a clean stack.
var comboEditProc = syscall.NewCallback(onComboEditKey)

func onComboEditKey(hwnd, m, w, l uintptr) uintptr {
	if uint32(m) == wmKeyDown && w == vkReturn {
		dropped := call(user32, "SendMessageW", subnetCombo, uintptr(cbGetDroppedState), 0, 0) != 0
		diagf("cidr edit: Enter, list dropped=%v", dropped)
		if !dropped {
			postMessage(mainWindow, wmComboSubmit, 0, 0)
			return 0
		}
	}
	return call(user32, "CallWindowProcW", comboEditOldProc, hwnd, m, w, l)
}

// subclassComboEdit routes Enter from the editable CIDR field to the commit
// path. The ComboBox passes keys to its child edit control, so the parent window
// never receives them. With the list open the native handling wins and the
// normal CBN_SELENDOK commit applies the highlighted entry.
func subclassComboEdit() {
	edit := call(user32, "GetWindow", subnetCombo, uintptr(gwChild))
	if edit == 0 {
		return
	}
	old := call(user32, "SetWindowLongPtrW", edit, uintptr(gwlpWndProc), comboEditProc)
	if old == 0 {
		return
	}
	comboEditOldProc = old
}

func createControls() {
	subnetCombo = createChildControl(mainWindow, "COMBOBOX", "",
		cbsDropDown|cbsAutoHScroll|wsVScroll|wsTabStop, comboX, uiMargin, comboW, comboH, idSubnet)
	subclassComboEdit()
	refreshButton = createChildControl(mainWindow, "BUTTON", "Refresh", 0, refreshX, uiMargin, refreshW, 26, idRefresh)
	scanButton = createChildControl(mainWindow, "BUTTON", "Scan", 0, scanX, uiMargin, scanW, 26, idScan)
	stopButton = createChildControl(mainWindow, "BUTTON", "Stop", 0, stopX, uiMargin, stopW, 26, idStop)
	fitButton = createChildControl(mainWindow, "BUTTON", "Fit", 0, fitX, uiMargin, fitW, 26, idFit)
	monitorCheck = createChildControl(mainWindow, "BUTTON", "Monitor mode", bsAutoCheckBox,
		uiMargin, monitorY, 150, 26, idMonitor)
	timeoutLabel = createChildControl(mainWindow, "STATIC", "Timeout", 0, timeoutLabelX, monitorY+4, 52, 20, 0)
	timeoutEdit = createChildControl(mainWindow, "EDIT", "500",
		wsBorder|esNumber|wsTabStop|esAutoHScroll, timeoutEditX, monitorY, timeoutEditW, 24, idTimeout)
	timeoutUnit = createChildControl(mainWindow, "STATIC", "ms", 0, timeoutUnitX, monitorY+4, 22, 20, 0)
	rateLabel = createChildControl(mainWindow, "STATIC", "Rate", 0, rateLabelX, monitorY+4, 36, 20, 0)
	rateEdit = createChildControl(mainWindow, "EDIT", strconv.Itoa(defaultScanRate),
		wsBorder|esNumber|wsTabStop|esAutoHScroll, rateEditX, monitorY, rateEditW, 24, idRate)
	rateUnit = createChildControl(mainWindow, "STATIC", "/s", 0, rateUnitX, monitorY+4, 20, 20, 0)
	hintLabel = createChildControl(mainWindow, "STATIC", "wheel: zoom - drag: pan - F11: full screen",
		0, hintX, monitorY+4, 300, 20, idHint)
	metricsLine = createChildControl(mainWindow, "STATIC", "Scan: idle", 0,
		uiMargin, scanLineY, minClientW-2*uiMargin, 20, idMetrics)
	monitorLine = createChildControl(mainWindow, "STATIC", "Monitor: off", 0,
		uiMargin, monitorLineY, minClientW-2*uiMargin, 20, idStatus)
	statusLine = createChildControl(mainWindow, "STATIC", "Ready - monitoring off", 0,
		uiMargin, minClientH-24, minClientW-2*uiMargin, 20, 0)
	call(user32, "SendMessageW", timeoutEdit, uintptr(emSetLimitText), 5, 0)
	call(user32, "SendMessageW", rateEdit, uintptr(emSetLimitText), 5, 0)
}

func main() {
	runtime.LockOSThread()
	enableProcessDPIAwareness()
	uiScale = systemDPI()

	instance = call(kernel32, "GetModuleHandleW", uintptr(0))
	createBrushes()
	appIcon, appIconSmall = loadAppIcons()
	aboutIcon = loadIconSize(px(64), px(64))
	if aboutIcon == 0 {
		aboutIcon = appIcon
	}
	rebuildFonts()
	aboutTitleFont = createFont(20, fwBold, 0)
	if aboutTitleFont == 0 {
		aboutTitleFont = guiFont
	}
	aboutHeadingFont = createFont(15, fwBold, 0)
	if aboutHeadingFont == 0 {
		aboutHeadingFont = guiFont
	}
	aboutQuoteFont = createFont(uiFontPoints, fwNormal, 1)
	if aboutQuoteFont == 0 {
		aboutQuoteFont = guiFont
	}

	icc := initCommonControlsEx{Size: uint32(unsafe.Sizeof(initCommonControlsEx{})), ICC: iccLinkClass}
	call(comctl32, "InitCommonControlsEx", unsafe.Pointer(&icc))

	registerWindowClass("LANMonitorWindow", syscall.NewCallback(windowProc), uintptr(colorStock))
	registerWindowClass("LANMonitorAbout", syscall.NewCallback(aboutProc), uintptr(colorBtnFace))
	registerWindowClass("LANMonitorPortDialog", syscall.NewCallback(portDialogProc), uintptr(colorBtnFace))

	style := uintptr(wsOverlapped | wsClipChildren)
	frame := rect{0, 0, int32(px(defaultClientW)), int32(px(defaultClientH))}
	call(user32, "AdjustWindowRectEx", unsafe.Pointer(&frame), style, uintptr(1), uintptr(0))
	mainWindow = call(user32, "CreateWindowExW", uintptr(0), "LANMonitorWindow", windowTitle(),
		style, px(100), px(100),
		int(frame.Right-frame.Left), int(frame.Bottom-frame.Top),
		uintptr(0), uintptr(0), instance, uintptr(0))
	if mainWindow == 0 {
		return
	}
	setWindowIcons(mainWindow)
	uiScale = windowDPI(mainWindow)
	view.setDPI(uiScale)
	createControls()
	mainMenu = createMainMenu()
	if mainMenu != 0 {
		call(user32, "SetMenu", mainWindow, mainMenu)
		call(user32, "DrawMenuBar", mainWindow)
	}
	layoutControls(mainWindow)
	view.setArea(canvasRect())
	refreshNetworkList(false)
	if len(networkList) == 0 {
		setStatus("No IPv4 networks detected - type a /16 to /24 manually")
	}
	updateMetrics()

	const fvirtKey = 0x01
	accels := []accel{
		{FVirt: fvirtKey, Key: vkF11, Cmd: idFullScreen},
		{FVirt: fvirtKey, Key: vkF1, Cmd: idHelpKeys},
	}
	hAccel := call(user32, "CreateAcceleratorTableW", unsafe.Pointer(&accels[0]), uintptr(len(accels)))

	call(user32, "ShowWindow", mainWindow, uintptr(swShow))
	call(user32, "UpdateWindow", mainWindow)

	var m msg
	for {
		r := int32(call(user32, "GetMessageW", unsafe.Pointer(&m), uintptr(0), uintptr(0), uintptr(0)))
		if r <= 0 {
			break
		}
		if hAccel != 0 && call(user32, "TranslateAcceleratorW", mainWindow, hAccel, unsafe.Pointer(&m)) != 0 {
			continue
		}
		call(user32, "TranslateMessage", unsafe.Pointer(&m))
		call(user32, "DispatchMessageW", unsafe.Pointer(&m))
	}
	releaseRenderResources()
}

type accel struct {
	FVirt uint8
	Key   uint16
	Cmd   uint16
}
