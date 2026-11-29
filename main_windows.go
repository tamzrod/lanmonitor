//go:build windows

package main

import (
	"context"
	"math"
	"strconv"
	"unsafe"
)

// Window layout in 96-DPI logical units. The canvas starts below the toolbar,
// the scan line and the monitoring line, so a /24 keeps its natural cell size at
// the minimum window size.
const (
	minClientW = 720
	minClientH = 606

	defaultClientW = 780
	defaultClientH = 620

	uiMargin = 12

	comboX = 12
	comboW = 340
	comboH = 200

	refreshX, refreshW = 360, 64
	scanX, scanW       = 430, 64
	stopX, stopW       = 500, 64
	fitX, fitW         = 570, 52

	monitorY = 46

	timeoutLabelX = 168
	timeoutEditX  = 224
	timeoutEditW  = 52
	timeoutUnitX  = 280

	rateLabelX = 306
	rateEditX  = 346
	rateEditW  = 58
	rateUnitX  = 408

	hintX = 436

	scanLineY    = 78
	monitorLineY = 100
	hoverLineY   = 0 // relative to the bottom: height-24
)

var (
	subnetCombo  uintptr
	monitorCheck uintptr
	statusLine   uintptr
	metricsLine  uintptr
	monitorLine  uintptr
	timeoutEdit  uintptr
	rateEdit     uintptr
	hintLabel    uintptr

	refreshButton uintptr
	scanButton    uintptr
	stopButton    uintptr
	fitButton     uintptr
	timeoutLabel  uintptr
	timeoutUnit   uintptr
	rateLabel     uintptr
	rateUnit      uintptr
	mainMenu      uintptr

	networkList []networkCandidate

	// comboUpdating suppresses ComboBox notifications caused by our own edits.
	comboUpdating bool
	// selectedNetwork is the CIDR captured when a drop-down entry is chosen.
	selectedNetwork string

	// subnet is the authoritative subnet state. The ComboBox text is only
	// pending input; every scan, monitor round, hover status and context-menu
	// action reads the committed value.
	subnet = newSubnetController()

	// view is the virtual canvas camera.
	view = newCanvasView(1)

	aboutWindow uintptr
	aboutLink   uintptr

	appIcon      uintptr
	appIconSmall uintptr
	aboutIcon    uintptr

	aboutTitleFont   uintptr
	aboutHeadingFont uintptr
	aboutQuoteFont   uintptr

	aboutMayaBitmap  uintptr
	aboutGCashBitmap uintptr

	portWindow uintptr
	portScheme uintptr
	portEdit   uintptr

	portDialogResult customPort
	portDialogOK     bool

	// contextHost is the cell that opened the current context menu.
	contextHost int

	// cfg holds the user-chosen probe timeout, request rate and concurrency.
	cfg = defaultScanConfig()

	// Discovery state. Every field is touched by the UI thread only.
	scan         *discoveryRunner
	scanSeq      uint64
	scanQueued   bool
	scanCanceled bool
	lastScan     scanSnapshot
	hasLastScan  bool

	// Monitoring state.
	monitoring    bool
	monitorRound  *monitorRunner
	monitorSeq    uint64
	monitorRounds int

	// Painting bookkeeping.
	minimized    bool
	hoverHost    int
	hintDirty    bool
	minimapDirty bool
	uiTimerOn    bool
	currentHover string

	dragMode int
	dragX    int
	dragY    int

	// Probe results are coalesced per canvas row. dirtyRows holds at most
	// spec.rows entries and is flushed by the UI timer, so a fast sweep cannot
	// drive an unbounded number of repaints.
	dirtyRows []bool

	visibleHintBuf []int32
)

const (
	dragNone = iota
	dragPan
	dragMinimap
)

// setStatus updates the hover line only when the text actually changes, so
// mouse movement does not repaint the control on every pixel.
func setStatus(text string) {
	if text == currentHover {
		return
	}
	currentHover = text
	call(user32, "SetWindowTextW", statusLine, text)
}

func setLabelText(h uintptr, text string) {
	call(user32, "SetWindowTextW", h, text)
}

// canvasRect returns the device-pixel canvas area for the current client size.
func canvasRect() clientRect {
	var r rect
	if call(user32, "GetClientRect", mainWindow, unsafe.Pointer(&r)) == 0 {
		return clientRect{}
	}
	w := int(r.Right - r.Left)
	h := int(r.Bottom - r.Top)
	return clientRect{
		X: px(canvasLeft),
		Y: px(canvasTop),
		W: w - px(canvasLeft) - px(canvasRight),
		H: h - px(canvasTop) - px(canvasFoot),
	}
}

func moveControl(h uintptr, x, y, w, hgt int) {
	if h == 0 {
		return
	}
	call(user32, "SetWindowPos", h, uintptr(0), uintptr(px(x)), uintptr(px(y)),
		uintptr(px(w)), uintptr(px(hgt)),
		uintptr(swpNoZOrder|swpNoActivate))
}

// layoutControls places the toolbar for the current client size. Window
// operations never touch scanning or monitoring state.
func layoutControls(hwnd uintptr) {
	var r rect
	if call(user32, "GetClientRect", hwnd, unsafe.Pointer(&r)) == 0 {
		return
	}
	clientW := int(r.Right - r.Left)
	clientH := int(r.Bottom - r.Top)

	moveControl(subnetCombo, comboX, uiMargin, comboW, comboH)
	moveControl(refreshButton, refreshX, uiMargin, refreshW, 26)
	moveControl(scanButton, scanX, uiMargin, scanW, 26)
	moveControl(stopButton, stopX, uiMargin, stopW, 26)
	moveControl(fitButton, fitX, uiMargin, fitW, 26)
	moveControl(monitorCheck, uiMargin, monitorY, 150, 26)
	moveControl(timeoutLabel, timeoutLabelX, monitorY+4, 52, 20)
	moveControl(timeoutEdit, timeoutEditX, monitorY, timeoutEditW, 24)
	moveControl(timeoutUnit, timeoutUnitX, monitorY+4, 22, 20)
	moveControl(rateLabel, rateLabelX, monitorY+4, 36, 20)
	moveControl(rateEdit, rateEditX, monitorY, rateEditW, 24)
	moveControl(rateUnit, rateUnitX, monitorY+4, 20, 20)
	hintW := unpx(clientW) - hintX - uiMargin
	if hintW < 120 {
		hintW = 120
	}
	moveControl(hintLabel, hintX, monitorY+4, hintW, 20)

	full := unpx(clientW) - 2*uiMargin
	moveControl(metricsLine, uiMargin, scanLineY, full, 20)
	moveControl(monitorLine, uiMargin, monitorLineY, full, 20)
	moveControl(statusLine, uiMargin, unpx(clientH)-24, full, 20)
}

// minTrackSize returns the smallest window frame that still holds the minimum
// usable client area at the current DPI.
func minTrackSize() (int, int) {
	style := uintptr(wsOverlapped)
	if fullscreen {
		style = uintptr(wsPopup)
	}
	r := rect{0, 0, int32(px(minClientW)), int32(px(minClientH))}
	call(user32, "AdjustWindowRectEx", unsafe.Pointer(&r), style, uintptr(1), uintptr(0))
	return int(r.Right - r.Left), int(r.Bottom - r.Top)
}

func ensureUITimer() {
	if uiTimerOn || mainWindow == 0 {
		return
	}
	call(user32, "SetTimer", mainWindow, uintptr(uiTimerID), uintptr(100), uintptr(0))
	uiTimerOn = true
}

func killUITimer() {
	if !uiTimerOn || mainWindow == 0 {
		return
	}
	call(user32, "KillTimer", mainWindow, uintptr(uiTimerID))
	uiTimerOn = false
}

// activeWork reports whether any background work still needs UI updates.
func activeWork() bool {
	return scan != nil || monitorRound != nil || monitoring
}

func invalidateAll() {
	if mainWindow == 0 || minimized {
		return
	}
	call(user32, "InvalidateRect", mainWindow, unsafe.Pointer(nil), uintptr(0))
}

// invalidateRow repaints one canvas row. Probe results are coalesced per row so
// a /16 sweep costs at most one invalidated strip per row per flush instead of
// one repaint per address.
func invalidateRow(row int) {
	if mainWindow == 0 || minimized || !view.spec.valid() {
		return
	}
	a := view.area
	if a.empty() {
		return
	}
	cellDevH := cellH * view.scale()
	// Use the camera transform, not the raw row offset: the map is centred when it
	// is smaller than the viewport, so the origin is not at the canvas top.
	_, y0 := view.worldToDevice(0, float64(row)*cellH)
	y := int(y0)
	h := int(math.Ceil(cellDevH)) + 2
	r := rect{
		Left:   int32(a.X),
		Top:    int32(y - 1),
		Right:  int32(a.X + a.W),
		Bottom: int32(y + h),
	}
	call(user32, "InvalidateRect", mainWindow, unsafe.Pointer(&r), uintptr(0))
}

func setScanStatus(text string) {
	setLabelText(metricsLine, text)
}

func setMonitorStatus(text string) {
	setLabelText(monitorLine, text)
}

// updateMetrics refreshes the two status rows from the current operation state.
func updateMetrics() {
	if minimized {
		return
	}
	spec := view.spec
	counts := subnet.Model().Counts()

	switch {
	case scan != nil:
		st := scan.Stats()
		pct := 0
		if spec.usable > 0 {
			pct = int(st.Completed * 100 / int64(spec.usable))
		}
		setScanStatus("Scanning: " + formatCount(st.Completed) + " / " +
			formatCount(int64(spec.usable)) + " (" + strconv.Itoa(pct) + "%) - " +
			formatCount(st.Responded) + " responding, " + formatCount(st.NoResponse) + " no response")
	case hasLastScan:
		setScanStatus(lastScan.Line(scanCanceled))
	default:
		setScanStatus("Scan: idle")
	}

	line := formatMonitorLine(monitorOff, counts, activeIntervalMS, spec.usable)
	if monitoring {
		line = formatMonitorLine(monitorOn, counts, activeIntervalMS, spec.usable)
	}
	if hasLastScan && monitoring {
		line += " | last sweep " + formatCount(lastScan.Responded) + " responding in " +
			formatDuration(lastScan.Elapsed)
	}
	setMonitorStatus(line)
}

// startScan begins one discovery cycle over the whole committed subnet. When a
// cycle is already running a manual request queues exactly one more; a periodic
// request is simply skipped, so pending sweeps cannot pile up.
func startScan(manual bool) {
	if scan != nil {
		if manual && !scanQueued {
			scanQueued = true
			setStatus("Scan running - one more cycle queued")
		}
		return
	}
	spec := view.spec
	_, canonical, session, ok := subnet.Model().Current()
	if !ok || !spec.valid() {
		setStatus("Choose a subnet between /16 and /24 first")
		return
	}
	scanSeq++
	seq := scanSeq
	scanCanceled = false
	visibleHintBuf = view.visibleIndexes(visibleHintBuf)
	scan = startDiscovery(context.Background(), spec, session, subnet.Model(), cfg, visibleHintBuf,
		func(i int32) { postMessage(mainWindow, wmScanProgress, uintptr(i), 0) },
		func(r *discoveryRunner) { postMessage(mainWindow, wmScanDone, uintptr(seq), 0) })
	ensureUITimer()
	setStatus("Scanning " + canonical + " ...")
	updateMetrics()
}

// cancelScan detaches and cancels the running cycle. Results already applied to
// the host map are kept.
func cancelScan() {
	if scan == nil {
		return
	}
	lastScan = scan.Stats()
	hasLastScan = true
	scanCanceled = true
	scanSeq++
	scan.Cancel()
	scan = nil
	scanQueued = false
}

func cancelMonitorRound() {
	if monitorRound == nil {
		return
	}
	monitorSeq++
	monitorRound.Cancel()
	monitorRound = nil
}

func handleScanDone(seq uintptr) {
	if scan == nil || uint64(seq) != scanSeq {
		return
	}
	lastScan = scan.Stats()
	hasLastScan = true
	scan = nil
	if scanQueued {
		scanQueued = false
		startScan(true)
		return
	}
	if scanCanceled {
		setStatus(lastScan.Line(true))
		return
	}
	if monitoring {
		setStatus("Monitoring - discovery complete, next sweep in 15 s")
	} else {
		setStatus(lastScan.Line(false))
	}
	updateMetrics()
}

func startMonitorRoundIfIdle() {
	if !monitoring || monitorRound != nil {
		return
	}
	_, _, session, ok := subnet.Model().Current()
	if !ok || !view.spec.valid() {
		return
	}
	mcfg := cfg
	mcfg.Concurrency = defaultMonitorConcurrency
	mcfg.Factory = cfg.Factory
	monitorSeq++
	seq := monitorSeq
	monitorRound = startMonitorRound(context.Background(), view.spec, session, subnet.Model(), mcfg, monitorRounds,
		func(i int32) { postMessage(mainWindow, wmMonitorProgress, uintptr(i), 0) },
		func(r *monitorRunner) { postMessage(mainWindow, wmMonitorDone, uintptr(seq), 0) })
	monitorRounds++
	ensureUITimer()
}

func handleMonitorDone(seq uintptr) {
	if uint64(seq) != monitorSeq {
		return
	}
	monitorRound = nil
}

// setMonitoring applies the Monitor mode check box. Enabling it commits the
// pending subnet, starts a discovery cycle immediately and arms the periodic
// sweep and the active round timers; disabling it cancels rounds.
func setMonitoring(hwnd uintptr) {
	want := call(user32, "SendMessageW", monitorCheck, uintptr(bmGetCheck), uintptr(0), uintptr(0)) == bstChecked
	call(user32, "KillTimer", hwnd, uintptr(discoveryTimerID))
	call(user32, "KillTimer", hwnd, uintptr(activeTimerID))

	if !want {
		monitoring = false
		scanQueued = false
		cancelScan()
		cancelMonitorRound()
		if !activeWork() {
			killUITimer()
		}
		setStatus("Monitoring off")
		updateMetrics()
		return
	}

	if r := commitPendingSubnet(); r.Err != nil {
		call(user32, "SendMessageW", monitorCheck, uintptr(bmSetCheck), uintptr(0), uintptr(0))
		monitoring = false
		setStatus(r.Err.Error())
		return
	}
	monitoring = true
	call(user32, "SetTimer", hwnd, uintptr(discoveryTimerID), uintptr(discoveryIntervalMS), uintptr(0))
	call(user32, "SetTimer", hwnd, uintptr(activeTimerID), uintptr(activeIntervalMS), uintptr(0))
	startScan(false)
	updateMetrics()
}

// stopAll is the Stop button: it ends monitoring, cancels rounds in flight and
// discards any queued cycle while keeping the results already collected.
func stopAll(hwnd uintptr) {
	monitoring = false
	scanQueued = false
	cancelScan()
	cancelMonitorRound()
	call(user32, "SendMessageW", monitorCheck, uintptr(bmSetCheck), uintptr(0), uintptr(0))
	call(user32, "KillTimer", hwnd, uintptr(discoveryTimerID))
	call(user32, "KillTimer", hwnd, uintptr(activeTimerID))
	if !activeWork() {
		killUITimer()
	}
	setStatus("Stopped")
	updateMetrics()
	invalidateAll()
}

// hintScanViewport tells the running cycle which cells are visible now. It only
// reorders pending work; the cycle never restarts and the counters never reset.
func hintScanViewport() {
	if scan == nil {
		return
	}
	visibleHintBuf = view.visibleIndexes(visibleHintBuf)
	scan.HintViewport(visibleHintBuf)
}

// onProbeProgress records the canvas row of a finished probe. The UI timer
// flushes the rows at a bounded rate, so results appear almost immediately
// without one repaint per address.
func onProbeProgress(i int) {
	minimapDirty = true
	if i <= 0 || !view.spec.valid() {
		invalidateAll()
		return
	}
	if minimized {
		return
	}
	if len(dirtyRows) != view.spec.rows {
		dirtyRows = make([]bool, view.spec.rows)
	}
	if _, row := view.spec.slotXY(view.spec.slotOf(i)); row >= 0 && row < len(dirtyRows) {
		dirtyRows[row] = true
	}
}

// flushDirtyRows repaints the rows touched since the last flush.
func flushDirtyRows() {
	if len(dirtyRows) != view.spec.rows {
		dirtyRows = make([]bool, view.spec.rows)
		return
	}
	for row, dirty := range dirtyRows {
		if !dirty {
			continue
		}
		dirtyRows[row] = false
		invalidateRow(row)
	}
}

// onUITick refreshes the counters, feeds viewport hints and repaints the
// minimap at a bounded rate while work is in progress.
func onUITick() {
	if minimized {
		return
	}
	if hintDirty && scan != nil {
		hintDirty = false
		hintScanViewport()
	}
	flushDirtyRows()
	updateMetrics()
	if minimapDirty {
		invalidateMinimap()
	}
	if !activeWork() {
		killUITimer()
	}
}
