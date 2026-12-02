//go:build windows

package main

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	appName    = "Modbus Scanner"
	appVersion = 1

	clientWidth  = 1000
	clientHeight = 820

	idIPEdit      = 100
	idPortEdit    = 101
	idTestTCP     = 102
	idTCPStatus   = 103
	idStopTCP     = 104
	idPortFrom    = 110
	idPortTo      = 111
	idScanPorts   = 112
	idPortList    = 113
	idPortSummary = 114
	idUnitEdit    = 120
	idScanUnits   = 121
	idUnitList    = 122
	idFC          = 130
	idOffset      = 131
	idCount       = 132
	idScanTest    = 133
	idTestOutput  = 134
	idWorkers     = 140
	idScanRegs    = 141
	idStop        = 142
	idFit         = 143
	idProgress    = 144
	idProgressTxt = 145
	idStatus      = 150

	timerID = 1

	maxFilteredRows = 500
)

var (
	instance   uintptr
	appIcon    uintptr
	mainWindow uintptr
	guiFont    uintptr
	fonts      []uintptr
	uiScale    = 1.0

	windowBrush    uintptr
	editBrush      uintptr
	mapBgBrush     uintptr
	mapBorderBrush uintptr
	hoverBrush     uintptr

	ipEdit      uintptr
	portEdit    uintptr
	tcpBtn      uintptr
	tcpStatus   uintptr
	portFrom    uintptr
	portTo      uintptr
	portScanBtn uintptr
	portSummary uintptr
	portList    uintptr

	unitEdit    uintptr
	unitScanBtn uintptr
	unitList    uintptr

	fcCombo     uintptr
	offsetEdit  uintptr
	countEdit   uintptr
	scanTestBtn uintptr
	testOutput  uintptr

	workersCombo uintptr
	scanRegsBtn  uintptr
	stopBtn      uintptr
	fitBtn       uintptr
	progressBar  uintptr
	progressText uintptr

	statusLine uintptr

	tcpStopBtn uintptr

	portGroup uintptr
	unitGroup uintptr
	testGroup uintptr
	regGroup  uintptr

	unitLabel    uintptr
	fcLabel      uintptr
	offsetLabel  uintptr
	countLabel   uintptr
	workersLabel uintptr

	splitBrush uintptr

	panes         paneSizes
	currentLayout uiLayout

	splitDrag       int
	splitStartX     int
	splitStartY     int
	splitStartPanes paneSizes

	portSort sortState
	unitSort sortState

	currentStatus string
	baseStatus    string

	clientW = px(clientWidth)
	clientH = px(clientHeight)

	layouts []controlLayout

	mapViewRect mapView
	mapT        mapTransform
	mapSnap     scanSnapshot
	mapHasSnap  bool
	mapVersion  uint64
	renderedVer uint64
	mapDirty    bool
	mapDC       uintptr
	mapBMP      uintptr
	mapPixels   []byte
	mapBMI      bitmapInfo

	hoverOffset int
	hoverValid  bool
	dragging    bool
	dragStartX  int
	dragStartY  int
	dragPanX    float64
	dragPanY    float64

	portRows     []portResult
	unitRows     []unitResult
	appliedPorts int
	appliedUnits int
	filteredRows int

	uiSession       uint64
	suppressChanges bool

	opMu     sync.Mutex
	activeOp *operationState
	timerOn  bool
)

type controlLayout struct {
	hwnd       uintptr
	x, y, w, h int
	stretch    bool
}

type opKind int

const (
	opTCP opKind = iota
	opPorts
	opUnits
	opTest
	opRegisters
)

type operationState struct {
	kind      opKind
	session   uint64
	cancel    context.CancelFunc
	done      bool
	cancelled bool

	tcp  tcpResult
	test readOutcome

	ports     []portResult
	scanned   int
	open      int
	filtered  int
	closed    int
	portTotal int

	units     []unitResult
	unitDone  int
	unitTotal int

	regs *registerScan
}

func windowTitle() string {
	return fmt.Sprintf("%s — Version %d", appName, appVersion)
}

func addLayout(hwnd uintptr, x, y, w, h int, stretch bool) {
	if hwnd == 0 {
		return
	}
	layouts = append(layouts, controlLayout{hwnd: hwnd, x: x, y: y, w: w, h: h, stretch: stretch})
}

func createListView(x, y, w, h, id int) uintptr {
	hwnd := createControl("SysListView32", "",
		wsBorder|lvsReport|lvsSingleSel|lvsShowSelAlways|wsTabStop,
		x, y, w, h, id)
	style := uintptr(lvsExGridLines | lvsExFullRowSelect)
	call(user32, "SendMessageW", hwnd, lvmSetExtendedListViewStyle, style, style)
	return hwnd
}

func createControls() {
	panes = defaultPaneSizes()
	portSort = sortState{Column: noSortColumn}
	unitSort = sortState{Column: noSortColumn}
	createControl("STATIC", "IP", 0, 12, 16, 24, 20, 0)
	ipEdit = createControl("EDIT", "", wsBorder|esAutoHScroll|wsTabStop, 38, 13, 150, 26, idIPEdit)
	addLayout(ipEdit, 38, 13, 150, 26, false)
	createControl("STATIC", "Port", 0, 200, 16, 36, 20, 0)
	portEdit = createControl("EDIT", "502", wsBorder|esNumber|esAutoHScroll|wsTabStop, 238, 13, 60, 26, idPortEdit)
	addLayout(portEdit, 238, 13, 60, 26, false)
	tcpBtn = createControl("BUTTON", "Test TCP", bsPushButton|wsTabStop, 310, 12, 90, 28, idTestTCP)
	addLayout(tcpBtn, 310, 12, 90, 28, false)
	tcpStopBtn = createControl("BUTTON", "Stop", bsPushButton|wsTabStop, 406, 12, 70, 28, idStopTCP)
	call(user32, "EnableWindow", tcpStopBtn, 0)
	addLayout(tcpStopBtn, 406, 12, 70, 28, false)
	tcpStatus = createControl("STATIC", "No TCP test yet", 0, 484, 16, 496, 20, idTCPStatus)
	addLayout(tcpStatus, 484, 16, 496, 20, true)

	portGroup = createControl("BUTTON", "Port discovery (1-65535)", bsGroupBox, 8, 48, 984, 168, 0)
	addLayout(portGroup, 8, 48, 984, 168, true)
	createControl("STATIC", "From", 0, 24, 64, 36, 20, 0)
	portFrom = createControl("EDIT", "1", wsBorder|esNumber|esAutoHScroll|wsTabStop, 62, 61, 60, 24, idPortFrom)
	addLayout(portFrom, 62, 61, 60, 24, false)
	createControl("STATIC", "to", 0, 130, 64, 18, 20, 0)
	portTo = createControl("EDIT", "65535", wsBorder|esNumber|esAutoHScroll|wsTabStop, 150, 61, 66, 24, idPortTo)
	addLayout(portTo, 150, 61, 66, 24, false)
	portScanBtn = createControl("BUTTON", "Scan Ports", bsPushButton|wsTabStop, 230, 60, 100, 28, idScanPorts)
	addLayout(portScanBtn, 230, 60, 100, 28, false)
	portSummary = createControl("STATIC", "Ports not scanned", 0, 344, 64, 636, 20, idPortSummary)
	addLayout(portSummary, 344, 64, 636, 20, true)
	portList = createListView(20, 94, 960, 110, idPortList)
	addLayout(portList, 20, 94, 960, 110, true)
	addListViewColumn(portList, 0, "Port", 70)
	addListViewColumn(portList, 1, "TCP", 60)
	addListViewColumn(portList, 2, "Modbus", 130)
	addListViewColumn(portList, 3, "Latency", 90)
	addListViewColumn(portList, 4, "Detail", 600)

	unitGroup = createControl("BUTTON", "Unit ID discovery", bsGroupBox, 8, 224, 488, 104, 0)
	addLayout(unitGroup, 8, 224, 488, 104, false)
	unitLabel = createControl("STATIC", "Unit ID", 0, 24, 244, 60, 20, 0)
	unitEdit = createControl("EDIT", "1", wsBorder|esNumber|esAutoHScroll|wsTabStop, 90, 241, 60, 24, idUnitEdit)
	addLayout(unitEdit, 90, 241, 60, 24, false)
	unitScanBtn = createControl("BUTTON", "Scan Unit ID", bsPushButton|wsTabStop, 160, 240, 110, 28, idScanUnits)
	addLayout(unitScanBtn, 160, 240, 110, 28, false)
	unitList = createListView(20, 272, 464, 48, idUnitList)
	addLayout(unitList, 20, 272, 464, 48, false)
	addListViewColumn(unitList, 0, "Unit", 60)
	addListViewColumn(unitList, 1, "Result", 130)
	addListViewColumn(unitList, 2, "Latency", 80)
	addListViewColumn(unitList, 3, "Detail", 190)

	testGroup = createControl("BUTTON", "Scan Test", bsGroupBox, 504, 224, 488, 104, 0)
	addLayout(testGroup, 504, 224, 488, 104, false)
	fcLabel = createControl("STATIC", "FC", 0, 520, 244, 24, 20, 0)
	fcCombo = createControl("COMBOBOX", "", cbsDropDownList|wsTabStop|wsVScroll, 548, 241, 104, 120, idFC)
	addLayout(fcCombo, 548, 241, 104, 120, false)
	call(user32, "SendMessageW", fcCombo, cbAddString, 0, "01 - Read Coils")
	call(user32, "SendMessageW", fcCombo, cbAddString, 0, "02 - Read Discrete Inputs")
	call(user32, "SendMessageW", fcCombo, cbAddString, 0, "03 - Read Holding Registers")
	call(user32, "SendMessageW", fcCombo, cbAddString, 0, "04 - Read Input Registers")
	call(user32, "SendMessageW", fcCombo, cbSetCurSel, 2, 0)
	offsetLabel = createControl("STATIC", "Offset", 0, 660, 244, 44, 20, 0)
	offsetEdit = createControl("EDIT", "0", wsBorder|esNumber|esAutoHScroll|wsTabStop, 706, 241, 60, 24, idOffset)
	addLayout(offsetEdit, 706, 241, 60, 24, false)
	countLabel = createControl("STATIC", "Count", 0, 776, 244, 44, 20, 0)
	countEdit = createControl("EDIT", "1", wsBorder|esNumber|esAutoHScroll|wsTabStop, 822, 241, 60, 24, idCount)
	addLayout(countEdit, 822, 241, 60, 24, false)
	scanTestBtn = createControl("BUTTON", "Scan Test", bsPushButton|wsTabStop, 520, 272, 90, 26, idScanTest)
	addLayout(scanTestBtn, 520, 272, 90, 26, false)
	testOutput = createControl("EDIT", "No read yet", wsBorder|esMultiline|esReadOnly|esAutoVScroll|wsVScroll|wsTabStop,
		616, 270, 364, 50, idTestOutput)
	addLayout(testOutput, 616, 270, 364, 50, false)

	regGroup = createControl("BUTTON", "Register discovery (full 0-65535)", bsGroupBox, 8, 336, 984, 80, 0)
	addLayout(regGroup, 8, 336, 984, 80, true)
	workersLabel = createControl("STATIC", "Workers", 0, 24, 356, 58, 20, 0)
	workersCombo = createControl("COMBOBOX", "", cbsDropDownList|wsTabStop|wsVScroll, 88, 353, 60, 100, idWorkers)
	addLayout(workersCombo, 88, 353, 60, 100, false)
	for _, w := range []string{"1", "2", "4", "8", "16"} {
		call(user32, "SendMessageW", workersCombo, cbAddString, 0, w)
	}
	call(user32, "SendMessageW", workersCombo, cbSetCurSel, 0, 0)
	scanRegsBtn = createControl("BUTTON", "Scan Registers", bsPushButton|wsTabStop, 160, 352, 120, 28, idScanRegs)
	addLayout(scanRegsBtn, 160, 352, 120, 28, false)
	stopBtn = createControl("BUTTON", "Stop", bsPushButton|wsTabStop, 290, 352, 70, 28, idStop)
	addLayout(stopBtn, 290, 352, 70, 28, false)
	fitBtn = createControl("BUTTON", "Fit", bsPushButton|wsTabStop, 370, 352, 60, 28, idFit)
	addLayout(fitBtn, 370, 352, 60, 28, false)
	progressBar = createControl("msctls_progress32", "", wsBorder, 442, 356, 380, 20, idProgress)
	addLayout(progressBar, 442, 356, 380, 20, false)
	call(user32, "SendMessageW", progressBar, pbmSetRange32, 0, addressCount)
	call(user32, "SendMessageW", progressBar, pbmSetPos, 0, 0)
	progressText = createControl("STATIC", "0 / 65536 (0.0%)", 0, 830, 356, 150, 20, idProgressTxt)
	addLayout(progressText, 830, 356, 150, 20, false)

	statusLine = createControl("STATIC", "Ready - no network activity at startup", 0, 12, 790, 976, 20, idStatus)
	currentStatus = "Ready - no network activity at startup"
	baseStatus = currentStatus
}

func moveRect(hwnd uintptr, r paneRect) {
	if hwnd != 0 {
		call(user32, "MoveWindow", hwnd, uintptr(r.X), uintptr(r.Y), uintptr(r.W), uintptr(r.H), 1)
	}
}

func layoutControls(width, height int) {
	if width <= 0 || height <= 0 {
		return
	}
	clientW, clientH = width, height
	for _, l := range layouts {
		call(user32, "MoveWindow", l.hwnd, px(l.x), px(l.y), px(l.w), px(l.h), 1)
	}

	L := computeLayout(width, height, panes, uiScale)
	currentLayout = L

	call(user32, "MoveWindow", ipEdit, px(38), px(13), px(150), px(26), 1)
	call(user32, "MoveWindow", portEdit, px(238), px(13), px(60), px(26), 1)
	call(user32, "MoveWindow", tcpBtn, px(310), px(12), px(90), px(28), 1)
	call(user32, "MoveWindow", tcpStopBtn, px(406), px(12), px(70), px(28), 1)
	call(user32, "MoveWindow", tcpStatus, px(484), px(16), width-px(496), px(20), 1)

	moveRect(portGroup, L.PortGroup)
	call(user32, "MoveWindow", portFrom, px(62), px(61), px(60), px(24), 1)
	call(user32, "MoveWindow", portTo, px(150), px(61), px(66), px(24), 1)
	call(user32, "MoveWindow", portScanBtn, px(230), px(60), px(100), px(28), 1)
	call(user32, "MoveWindow", portSummary, L.PortGroup.X+px(336), L.PortGroup.Y+px(16), L.PortGroup.W-px(348), px(20), 1)
	moveRect(portList, L.PortList)

	moveRect(unitGroup, L.UnitGroup)
	moveRect(unitLabel, paneRect{X: L.UnitGroup.X + px(16), Y: L.UnitGroup.Y + px(20), W: px(60), H: px(20)})
	moveRect(unitEdit, paneRect{X: L.UnitGroup.X + px(82), Y: L.UnitGroup.Y + px(17), W: px(60), H: px(24)})
	moveRect(unitScanBtn, paneRect{X: L.UnitGroup.X + px(152), Y: L.UnitGroup.Y + px(16), W: px(110), H: px(28)})
	moveRect(unitList, L.UnitList)

	moveRect(testGroup, L.TestGroup)
	moveRect(fcLabel, paneRect{X: L.TestGroup.X + px(16), Y: L.TestGroup.Y + px(20), W: px(24), H: px(20)})
	moveRect(fcCombo, paneRect{X: L.TestGroup.X + px(44), Y: L.TestGroup.Y + px(17), W: px(104), H: px(120)})
	moveRect(offsetLabel, paneRect{X: L.TestGroup.X + px(156), Y: L.TestGroup.Y + px(20), W: px(44), H: px(20)})
	moveRect(offsetEdit, paneRect{X: L.TestGroup.X + px(202), Y: L.TestGroup.Y + px(17), W: px(60), H: px(24)})
	moveRect(countLabel, paneRect{X: L.TestGroup.X + px(272), Y: L.TestGroup.Y + px(20), W: px(44), H: px(20)})
	moveRect(countEdit, paneRect{X: L.TestGroup.X + px(318), Y: L.TestGroup.Y + px(17), W: px(60), H: px(24)})
	moveRect(scanTestBtn, paneRect{X: L.TestGroup.X + px(16), Y: L.TestGroup.Y + px(48), W: px(90), H: px(26)})
	moveRect(testOutput, L.TestOut)

	moveRect(regGroup, L.RegGroup)
	moveRect(workersLabel, paneRect{X: L.RegGroup.X + px(16), Y: L.RegGroup.Y + px(20), W: px(58), H: px(20)})
	moveRect(workersCombo, paneRect{X: L.RegGroup.X + px(80), Y: L.RegGroup.Y + px(17), W: px(60), H: px(100)})
	moveRect(scanRegsBtn, paneRect{X: L.RegGroup.X + px(152), Y: L.RegGroup.Y + px(16), W: px(120), H: px(28)})
	moveRect(stopBtn, paneRect{X: L.RegGroup.X + px(282), Y: L.RegGroup.Y + px(16), W: px(70), H: px(28)})
	moveRect(fitBtn, paneRect{X: L.RegGroup.X + px(362), Y: L.RegGroup.Y + px(16), W: px(60), H: px(28)})
	progressW := L.RegGroup.W - px(434) - px(170)
	if progressW < px(120) {
		progressW = px(120)
	}
	moveRect(progressBar, paneRect{X: L.RegGroup.X + px(434), Y: L.RegGroup.Y + px(20), W: progressW, H: px(20)})
	moveRect(progressText, paneRect{X: L.RegGroup.X + px(822), Y: L.RegGroup.Y + px(20), W: L.RegGroup.W - px(834), H: px(20)})

	moveRect(statusLine, L.Status)
	mapViewRect = mapView{X: L.Map.X, Y: L.Map.Y, W: L.Map.W, H: L.Map.H}
	if mapT.View.W == 0 {
		mapT = fitTransform(mapViewRect)
	} else {
		mapT.View = mapViewRect
		mapT = mapT.clampPan()
	}
	mapDirty = true
	call(user32, "InvalidateRect", mainWindow, 0, 0)
}

func setBusyUI(busy bool) {
	for _, b := range []uintptr{tcpBtn, portScanBtn, unitScanBtn, scanTestBtn, scanRegsBtn} {
		call(user32, "EnableWindow", b, !busy)
	}
	call(user32, "EnableWindow", stopBtn, busy)
	call(user32, "EnableWindow", tcpStopBtn, 0)
}

func setTimer(on bool) {
	if on && !timerOn {
		call(user32, "SetTimer", mainWindow, timerID, 100, 0)
		timerOn = true
		return
	}
	if !on && timerOn {
		call(user32, "KillTimer", mainWindow, timerID)
		timerOn = false
	}
}

func recreateFonts() {
	guiFont = createUIFont()
	fonts = append(fonts, guiFont)
	for _, l := range layouts {
		setControlFont(l.hwnd, guiFont)
	}
	setControlFont(statusLine, guiFont)
}

func selectedFC() byte {
	sel := int(call(user32, "SendMessageW", fcCombo, cbGetCurSel, 0, 0))
	if sel < 0 || sel > 3 {
		sel = 2
	}
	return byte(sel + 1)
}

func selectedWorkers() int {
	sel := int(call(user32, "SendMessageW", workersCombo, cbGetCurSel, 0, 0))
	values := []int{1, 2, 4, 8, 16}
	if sel < 0 || sel >= len(values) {
		return 1
	}
	return values[sel]
}

func currentIP() (string, bool) {
	ip, err := parseIPv4(controlText(ipEdit))
	if err != nil {
		showError(err.Error())
		return "", false
	}
	return ip, true
}

func currentPort() (int, bool) {
	port, err := parsePort(controlText(portEdit))
	if err != nil {
		showError(err.Error())
		return 0, false
	}
	return port, true
}

func currentUnit() (byte, bool) {
	unit, err := parseUnit(controlText(unitEdit))
	if err != nil {
		showError(err.Error())
		return 0, false
	}
	return unit, true
}

func startOperation(kind opKind, session uint64, run func(context.Context, *operationState)) bool {
	opMu.Lock()
	if activeOp != nil {
		opMu.Unlock()
		setBaseStatus("Operation in progress - press Stop first")
		return false
	}
	ctx, cancel := context.WithCancel(context.Background())
	op := &operationState{kind: kind, session: session, cancel: cancel}
	activeOp = op
	opMu.Unlock()

	setBusyUI(true)
	call(user32, "EnableWindow", tcpStopBtn, kind == opTCP)
	setTimer(true)
	go func() {
		defer func() {
			opMu.Lock()
			op.done = true
			op.cancel = nil
			opMu.Unlock()
		}()
		run(ctx, op)
	}()
	return true
}

func cancelActive() {
	opMu.Lock()
	if activeOp != nil {
		activeOp.cancelled = true
		if activeOp.cancel != nil {
			activeOp.cancel()
		}
	}
	opMu.Unlock()
}

func targetChanged(clearPorts bool) {
	if suppressChanges {
		return
	}
	uiSession++
	cancelActive()
	if clearPorts {
		resetPortResults()
	}
	resetUnitResults()
	resetTestOutput()
	resetMap(selectedFC(), 0, addressCount)
	setBaseStatus("Target changed - previous results cleared")
}

func resetPortResults() {
	portRows = nil
	appliedPorts = 0
	filteredRows = 0
	clearListView(portList)
	setText(portSummary, "Ports not scanned")
}

func resetUnitResults() {
	unitRows = nil
	appliedUnits = 0
	clearListView(unitList)
}

func resetTestOutput() {
	setText(testOutput, "No read yet")
}

func resetMap(fc byte, unit byte, limit int) {
	if limit <= 0 {
		limit = addressCount
	}
	mapSnap = scanSnapshot{Limit: limit, FC: fc, Unit: unit}
	mapHasSnap = false
	mapVersion = 0
	mapDirty = true
	hoverValid = false
	ensureMapBitmap()
	setProgress(0, limit, formatProgress(mapSnap))
	invalidateMap()
}

func ensureMapBitmap() {
	if mapPixels == nil {
		mapPixels = make([]byte, mapCells*4)
	}
	if mapDC != 0 && mapBMP != 0 {
		return
	}
	if mainWindow == 0 {
		return
	}
	hdc := call(user32, "GetDC", mainWindow)
	if hdc == 0 {
		return
	}
	mapDC = call(gdi32, "CreateCompatibleDC", hdc)
	mapBMP = call(gdi32, "CreateCompatibleBitmap", hdc, mapSide, mapSide)
	if mapDC != 0 && mapBMP != 0 {
		call(gdi32, "SelectObject", mapDC, mapBMP)
	}
	call(user32, "ReleaseDC", mainWindow, hdc)
}

func renderMapBitmap() {
	ensureMapBitmap()
	if mapDC == 0 || mapBMP == 0 || len(mapPixels) < mapCells*4 {
		return
	}
	fillColorBuffer(mapSnap, mapPixels)
	mapBMI.Header.Size = uint32(unsafe.Sizeof(bitmapInfoHeader{}))
	mapBMI.Header.Width = mapSide
	mapBMI.Header.Height = -mapSide
	mapBMI.Header.Planes = 1
	mapBMI.Header.BitCount = 32
	mapBMI.Header.Compression = 0
	call(gdi32, "SetDIBits", mapDC, mapBMP, 0, mapSide,
		unsafe.Pointer(&mapPixels[0]), unsafe.Pointer(&mapBMI), dibRGBColors)
	call(gdi32, "GdiFlush")
	renderedVer = mapVersion
	mapDirty = false
}

func applySnapshot(snap scanSnapshot) {
	mapSnap = snap
	mapHasSnap = true
	mapVersion = snap.Version
	mapDirty = true
	renderMapBitmap()
	setProgress(snap.Terminal, snap.Limit, formatProgress(snap))
	invalidateMap()
}

func invalidateMap() {
	r := rect{
		Left:   int32(mapViewRect.X),
		Top:    int32(mapViewRect.Y),
		Right:  int32(mapViewRect.X + mapViewRect.W),
		Bottom: int32(mapViewRect.Y + mapViewRect.H),
	}
	call(user32, "InvalidateRect", mainWindow, unsafe.Pointer(&r), 0)
}

func setProgress(pos, max int, text string) {
	if max < 1 {
		max = 1
	}
	if pos < 0 {
		pos = 0
	}
	if pos > max {
		pos = max
	}
	call(user32, "SendMessageW", progressBar, pbmSetRange32, 0, uintptr(max))
	call(user32, "SendMessageW", progressBar, pbmSetPos, uintptr(pos), 0)
	setText(progressText, text)
}

func portRowValues(r portResult) []string {
	tcp := "no"
	if r.TCPOpen {
		tcp = "yes"
	}
	return []string{
		strconv.Itoa(r.Port),
		tcp,
		r.Modbus.String(),
		formatDuration(r.Latency),
		r.Detail,
	}
}

func unitRowValues(r unitResult) []string {
	return []string{
		strconv.Itoa(int(r.Unit)),
		r.Kind.String(),
		formatDuration(r.Latency),
		r.Detail,
	}
}

var (
	portHeaders = []string{"Port", "TCP", "Modbus", "Latency", "Detail"}
	unitHeaders = []string{"Unit", "Result", "Latency", "Detail"}
)

func updatePortHeaders() {
	for i, base := range portHeaders {
		setListViewColumnText(portList, i, columnHeader(base, portSort, i))
	}
}

func updateUnitHeaders() {
	for i, base := range unitHeaders {
		setListViewColumnText(unitList, i, columnHeader(base, unitSort, i))
	}
}

func selectedPortIdentity() int {
	row := selectedListViewRow(portList)
	if row >= 0 && row < len(portRows) {
		return portRows[row].Port
	}
	return -1
}

func selectedUnitIdentity() int {
	row := selectedListViewRow(unitList)
	if row >= 0 && row < len(unitRows) {
		return int(unitRows[row].Unit)
	}
	return -1
}

func restorePortSelection(port int) {
	if port < 0 {
		return
	}
	if i := portIdentityIndex(portRows, port); i >= 0 {
		selectListViewRow(portList, i)
	}
}

func restoreUnitSelection(unit int) {
	if unit < 0 {
		return
	}
	if i := unitIdentityIndex(unitRows, byte(unit)); i >= 0 {
		selectListViewRow(unitList, i)
	}
}

func refreshPortList() {
	clearListView(portList)
	for i, r := range portRows {
		addListViewRow(portList, i, portRowValues(r))
	}
}

func refreshUnitList() {
	clearListView(unitList)
	for i, r := range unitRows {
		addListViewRow(unitList, i, unitRowValues(r))
	}
}

func appendPortResult(r portResult) {
	selected := -1
	if portSort.Column != noSortColumn {
		selected = selectedPortIdentity()
	}
	idx := portSortInsertIndex(portRows, r, portSort)
	portRows = append(portRows, portResult{})
	copy(portRows[idx+1:], portRows[idx:])
	portRows[idx] = r
	addListViewRow(portList, idx, portRowValues(r))
	restorePortSelection(selected)
}

func appendUnitResult(r unitResult) {
	selected := -1
	if unitSort.Column != noSortColumn {
		selected = selectedUnitIdentity()
	}
	idx := unitSortInsertIndex(unitRows, r, unitSort)
	unitRows = append(unitRows, unitResult{})
	copy(unitRows[idx+1:], unitRows[idx:])
	unitRows[idx] = r
	addListViewRow(unitList, idx, unitRowValues(r))
	restoreUnitSelection(selected)
}

func sortPortBy(column int) {
	if column < 0 || column >= len(portHeaders) {
		return
	}
	selected := selectedPortIdentity()
	portSort = nextSortState(portSort, column)
	sortPortResults(portRows, portSort)
	refreshPortList()
	restorePortSelection(selected)
	updatePortHeaders()
	setBaseStatus("Port results sorted by " + portHeaders[column])
}

func sortUnitBy(column int) {
	if column < 0 || column >= len(unitHeaders) {
		return
	}
	selected := selectedUnitIdentity()
	unitSort = nextSortState(unitSort, column)
	sortUnitResults(unitRows, unitSort)
	refreshUnitList()
	restoreUnitSelection(selected)
	updateUnitHeaders()
	setBaseStatus("Unit results sorted by " + unitHeaders[column])
}

type opView struct {
	kind      opKind
	done      bool
	stale     bool
	cancelled bool
	tcp       tcpResult
	test      readOutcome
	ports     []portResult
	units     []unitResult
	scanned   int
	open      int
	filtered  int
	closed    int
	portTotal int
	unitDone  int
	unitTotal int
	regs      *registerScan
}

func readOpView() (opView, bool) {
	opMu.Lock()
	defer opMu.Unlock()
	if activeOp == nil {
		return opView{}, false
	}
	op := activeOp
	v := opView{
		kind:      op.kind,
		done:      op.done,
		stale:     !sessionCurrent(op.session, uiSession),
		cancelled: op.cancelled,
	}
	if v.stale {
		return v, true
	}
	if len(op.ports) > appliedPorts {
		v.ports = append([]portResult(nil), op.ports[appliedPorts:]...)
	}
	if len(op.units) > appliedUnits {
		v.units = append([]unitResult(nil), op.units[appliedUnits:]...)
	}
	v.scanned = op.scanned
	v.open = op.open
	v.filtered = op.filtered
	v.closed = op.closed
	v.portTotal = op.portTotal
	v.unitDone = op.unitDone
	v.unitTotal = op.unitTotal
	v.tcp = op.tcp
	v.test = op.test
	v.regs = op.regs
	return v, true
}

func onOperationTimer() {
	view, ok := readOpView()
	if !ok {
		setTimer(false)
		return
	}
	if !view.stale {
		applyLive(view)
	}
	if view.done {
		if !view.stale {
			applyFinal(view)
		}
		finishOperation(view.stale)
	}
}

func applyLive(view opView) {
	for _, r := range view.ports {
		appliedPorts++
		if !r.TCPOpen && r.Modbus == portStateFiltered {
			if filteredRows >= maxFilteredRows {
				continue
			}
			filteredRows++
		}
		appendPortResult(r)
	}
	if view.portTotal > 0 {
		setText(portSummary, formatPortSummary(view.scanned, view.open, view.filtered, view.closed))
		setProgress(view.scanned, view.portTotal, fmt.Sprintf("%d / %d ports", view.scanned, view.portTotal))
	}
	for _, r := range view.units {
		appliedUnits++
		appendUnitResult(r)
	}
	if view.unitTotal > 0 {
		setProgress(view.unitDone, view.unitTotal, fmt.Sprintf("%d / %d units", view.unitDone, view.unitTotal))
	}
	if view.regs != nil {
		snap := view.regs.snapshot()
		if snap.Version != mapVersion || mapDirty {
			applySnapshot(snap)
		} else {
			setProgress(snap.Terminal, snap.Limit, formatProgress(snap))
		}
	}
}

func applyFinal(view opView) {
	switch view.kind {
	case opTCP:
		if view.cancelled {
			setText(tcpStatus, "Cancelled")
			setBaseStatus("TCP test cancelled")
			setProgress(0, 1, "TCP test cancelled")
			return
		}
		if view.tcp.Open {
			setText(tcpStatus, fmt.Sprintf("TCP connected, %s (Modbus not proven)", formatDuration(view.tcp.Latency)))
			setBaseStatus(fmt.Sprintf("TCP connected to %s:%s in %s", controlText(ipEdit), controlText(portEdit), formatDuration(view.tcp.Latency)))
		} else {
			setText(tcpStatus, "TCP failed: "+view.tcp.Kind.String())
			setBaseStatus("TCP test failed: " + view.tcp.Kind.String())
		}
		setProgress(1, 1, "TCP test complete")
	case opPorts:
		if view.open == 0 {
			setBaseStatus(formatPortSummary(view.scanned, view.open, view.filtered, view.closed) + " - no open ports")
		} else {
			setBaseStatus(formatPortSummary(view.scanned, view.open, view.filtered, view.closed))
		}
		if view.portTotal > 0 {
			setProgress(view.scanned, view.portTotal, fmt.Sprintf("%d / %d ports", view.scanned, view.portTotal))
		}
	case opUnits:
		responding := 0
		for _, r := range unitRows {
			if r.Kind.confirmsModbus() {
				responding++
			}
		}
		if view.cancelled {
			setBaseStatus(fmt.Sprintf("Unit scan stopped: %d responding IDs", responding))
		} else {
			setBaseStatus(fmt.Sprintf("Unit scan complete: %d responding IDs", responding))
		}
		setProgress(view.unitDone, view.unitTotal, fmt.Sprintf("%d / %d units", view.unitDone, view.unitTotal))
	case opTest:
		setText(testOutput, formatReadReport(view.test))
		setBaseStatus("Scan Test: " + view.test.Kind.String())
		setProgress(1, 1, "Read complete")
	case opRegisters:
		if view.regs != nil {
			snap := view.regs.snapshot()
			applySnapshot(snap)
			switch {
			case snap.Unsupported:
				setBaseStatus("Register scan stopped: function not supported")
			case snap.Aborted:
				setBaseStatus("Register scan stopped: request budget exhausted")
			case snap.Cancelled:
				setBaseStatus("Register scan stopped")
			default:
				setBaseStatus("Register scan complete: " + snap.Summary())
			}
		}
	}
}

func finishOperation(stale bool) {
	opMu.Lock()
	activeOp = nil
	opMu.Unlock()
	setTimer(false)
	setBusyUI(false)
	if stale {
		setBaseStatus("Operation cancelled: target changed")
	}
}

func onTestTCP() {
	ip, ok := currentIP()
	if !ok {
		return
	}
	port, ok := currentPort()
	if !ok {
		return
	}
	session := uiSession
	if !startOperation(opTCP, session, func(ctx context.Context, op *operationState) {
		r := testTCP(ctx, ip, port, 2*time.Second)
		opMu.Lock()
		if v, ok := acceptTCPResult(op.cancelled, r); ok {
			op.tcp = v
		}
		opMu.Unlock()
	}) {
		return
	}
	setText(tcpStatus, "Connecting...")
	setBaseStatus(fmt.Sprintf("Testing TCP %s:%d", ip, port))
	setProgress(0, 1, "TCP test running")
}

func onStopTCP() {
	opMu.Lock()
	active := activeOp != nil && activeOp.kind == opTCP
	opMu.Unlock()
	if !active {
		setBaseStatus("No TCP test to stop")
		return
	}
	cancelActive()
	call(user32, "EnableWindow", tcpStopBtn, 0)
	setText(tcpStatus, "Cancelling...")
	setBaseStatus("TCP test cancelled")
}

func onScanPorts() {
	ip, ok := currentIP()
	if !ok {
		return
	}
	first, last, err := parsePortRange(controlText(portFrom), controlText(portTo))
	if err != nil {
		showError(err.Error())
		return
	}
	session := uiSession
	total := last - first + 1
	if !startOperation(opPorts, session, func(ctx context.Context, op *operationState) {
		opMu.Lock()
		op.portTotal = total
		opMu.Unlock()
		scanPorts(ctx, ip, first, last, portScanOptions{}, func(r portResult) {
			if !r.TCPOpen && r.Modbus != portStateFiltered {
				return
			}
			opMu.Lock()
			op.ports = append(op.ports, r)
			opMu.Unlock()
		}, func(scanned, open, filtered, closed int) {
			opMu.Lock()
			op.scanned = scanned
			op.open = open
			op.filtered = filtered
			op.closed = closed
			opMu.Unlock()
		})
	}) {
		return
	}
	resetPortResults()
	setProgress(0, total, fmt.Sprintf("0 / %d ports", total))
	setBaseStatus(fmt.Sprintf("Scanning ports %d-%d on %s", first, last, ip))
}

func onScanUnits() {
	ip, ok := currentIP()
	if !ok {
		return
	}
	port, ok := currentPort()
	if !ok {
		return
	}
	session := uiSession
	total := len(unitIDs())
	if !startOperation(opUnits, session, func(ctx context.Context, op *operationState) {
		scanUnits(ctx, ip, port, unitScanOptions{}, func(r unitResult) {
			opMu.Lock()
			op.units = append(op.units, r)
			opMu.Unlock()
		}, func(done, all int) {
			opMu.Lock()
			op.unitDone = done
			op.unitTotal = all
			opMu.Unlock()
		})
	}) {
		return
	}
	resetUnitResults()
	setProgress(0, total, fmt.Sprintf("0 / %d units", total))
	setBaseStatus(fmt.Sprintf("Scanning unit IDs on %s:%d", ip, port))
}

func onScanTest() {
	ip, ok := currentIP()
	if !ok {
		return
	}
	port, ok := currentPort()
	if !ok {
		return
	}
	unit, ok := currentUnit()
	if !ok {
		return
	}
	fc := selectedFC()
	offset, err := parseOffset(controlText(offsetEdit))
	if err != nil {
		showError(err.Error())
		return
	}
	count, err := parseCount(controlText(countEdit), fc)
	if err != nil {
		showError(err.Error())
		return
	}
	if err := validateReadRequest(fc, offset, count); err != nil {
		showError(err.Error())
		return
	}
	session := uiSession
	if !startOperation(opTest, session, func(ctx context.Context, op *operationState) {
		out := scanTest(ctx, ip, port, unit, fc, offset, count, 2*time.Second)
		opMu.Lock()
		op.test = out
		opMu.Unlock()
	}) {
		return
	}
	setBaseStatus(fmt.Sprintf("Reading FC%02d unit %d offset %d count %d", fc, unit, offset, count))
	setProgress(0, 1, "Reading")
}

func onScanRegisters() {
	ip, ok := currentIP()
	if !ok {
		return
	}
	port, ok := currentPort()
	if !ok {
		return
	}
	unit, ok := currentUnit()
	if !ok {
		return
	}
	fc := selectedFC()
	cfg := registerScanConfig{
		IP:      ip,
		Port:    port,
		Unit:    unit,
		FC:      fc,
		Workers: selectedWorkers(),
	}
	scan, err := newRegisterScan(cfg)
	if err != nil {
		showError(err.Error())
		return
	}
	session := uiSession
	if !startOperation(opRegisters, session, func(ctx context.Context, op *operationState) {
		opMu.Lock()
		op.regs = scan
		opMu.Unlock()
		scan.run(ctx)
	}) {
		return
	}
	resetMap(fc, unit, scan.cfg.Limit)
	setBaseStatus(fmt.Sprintf("Scanning FC%02d unit %d with %d worker(s)", fc, unit, scan.cfg.Workers))
}

func onStop() {
	opMu.Lock()
	active := activeOp != nil
	opMu.Unlock()
	if !active {
		setBaseStatus("Nothing to stop")
		return
	}
	cancelActive()
	setBaseStatus("Stopping...")
}

func onFit() {
	mapT = fitTransform(mapViewRect)
	mapDirty = true
	invalidateMap()
}

func windowProc(hwnd, m, w, l uintptr) uintptr {
	switch uint32(m) {
	case wmDestroy:
		cancelActive()
		setTimer(false)
		if mapDC != 0 {
			call(gdi32, "DeleteDC", mapDC)
			mapDC = 0
		}
		if mapBMP != 0 {
			deleteObject(mapBMP)
			mapBMP = 0
		}
		for _, f := range fonts {
			deleteObject(f)
		}
		deleteObject(windowBrush)
		deleteObject(editBrush)
		deleteObject(mapBgBrush)
		deleteObject(mapBorderBrush)
		deleteObject(hoverBrush)
		deleteObject(splitBrush)
		call(user32, "PostQuitMessage", 0)
		return 0
	case wmClose:
		call(user32, "DestroyWindow", hwnd)
		return 0
	case wmSize:
		width := int(l & 0xffff)
		height := int((l >> 16) & 0xffff)
		if width > 0 && height > 0 {
			layoutControls(width, height)
		}
		return 0
	case wmPaint:
		paintWindow(hwnd)
		return 0
	case wmEraseBkgnd:
		return 1
	case wmCommand:
		onCommand(w)
		return 0
	case wmNotify:
		onNotify(l)
		return 0
	case wmTimer:
		if int(w) == timerID {
			onOperationTimer()
		}
		return 0
	case wmMouseMove:
		onMouseMove(l)
		return 0
	case wmLButtonDown:
		onLButtonDown(l)
		return 0
	case wmLButtonUp:
		onLButtonUp()
		return 0
	case wmCaptureChanged:
		splitDrag = 0
		dragging = false
		return 0
	case wmMouseWheel:
		onMouseWheel(w, l)
		return 0
	case wmSetCursor:
		if setSplitterCursor() {
			return 1
		}
		return call(user32, "DefWindowProcW", hwnd, m, w, l)
	case wmGetMinMaxInfo:
		onGetMinMaxInfo(l)
		return 0
	case wmDpiChanged:
		onDPIChanged(w, l)
		return 0
	case wmCtlColorStatic:
		hdc := w
		call(gdi32, "SetBkMode", hdc, transparent)
		call(gdi32, "SetTextColor", hdc, colorText)
		call(gdi32, "SetBkColor", hdc, colorWindowBk)
		return windowBrush
	case wmCtlColorEdit:
		hdc := w
		call(gdi32, "SetBkMode", hdc, transparent)
		call(gdi32, "SetTextColor", hdc, colorText)
		call(gdi32, "SetBkColor", hdc, colorEditBk)
		return editBrush
	}
	return call(user32, "DefWindowProcW", hwnd, m, w, l)
}

func onCommand(w uintptr) {
	id := int(w & 0xffff)
	code := int((w >> 16) & 0xffff)
	switch id {
	case idIPEdit, idPortEdit, idUnitEdit:
		if code == enChange {
			targetChanged(id == idIPEdit)
		}
	case idFC:
		if code == cbnSelChange {
			onFCChanged()
		}
	case idTestTCP:
		if code == 0 {
			onTestTCP()
		}
	case idStopTCP:
		if code == 0 {
			onStopTCP()
		}
	case idScanPorts:
		if code == 0 {
			onScanPorts()
		}
	case idScanUnits:
		if code == 0 {
			onScanUnits()
		}
	case idScanTest:
		if code == 0 {
			onScanTest()
		}
	case idScanRegs:
		if code == 0 {
			onScanRegisters()
		}
	case idStop:
		if code == 0 {
			onStop()
		}
	case idFit:
		if code == 0 {
			onFit()
		}
	}
}

func onFCChanged() {
	if suppressChanges {
		return
	}
	fc := selectedFC()
	if _, err := parseCount(controlText(countEdit), fc); err != nil {
		suppressChanges = true
		setText(countEdit, "1")
		suppressChanges = false
	}
	targetChanged(false)
}

func onNotify(l uintptr) {
	if l == 0 {
		return
	}
	hdr := (*nmhdr)(ptrFromUintptr(l))
	switch hdr.Code {
	case nmDblClk:
		switch hdr.HwndFrom {
		case portList:
			row := selectedListViewRow(portList)
			if row >= 0 && row < len(portRows) && portRows[row].Modbus.confirmsModbus() {
				selectPort(portRows[row].Port)
			}
		case unitList:
			row := selectedListViewRow(unitList)
			if row >= 0 && row < len(unitRows) {
				selectUnit(unitRows[row].Unit)
			}
		}
	case lvnColumnClick:
		nv := (*nmlistView)(ptrFromUintptr(l))
		switch hdr.HwndFrom {
		case portList:
			sortPortBy(int(nv.ISubItem))
		case unitList:
			sortUnitBy(int(nv.ISubItem))
		}
	}
}

func selectPort(port int) {
	suppressChanges = true
	setText(portEdit, strconv.Itoa(port))
	suppressChanges = false
	targetChanged(false)
	setBaseStatus(fmt.Sprintf("Selected port %d", port))
}

func selectUnit(unit byte) {
	suppressChanges = true
	setText(unitEdit, strconv.Itoa(int(unit)))
	suppressChanges = false
	targetChanged(false)
	setBaseStatus(fmt.Sprintf("Selected unit %d", unit))
}

func currentUnitOrZero() byte {
	unit, err := parseUnit(controlText(unitEdit))
	if err != nil {
		return 0
	}
	return unit
}

func onMouseMove(l uintptr) {
	x := int(int16(l & 0xffff))
	y := int(int16((l >> 16) & 0xffff))
	if splitDrag != 0 {
		panes = dragPanes(splitStartPanes, splitDrag, x-splitStartX, y-splitStartY, clientW, clientH, uiScale)
		layoutControls(clientW, clientH)
		return
	}
	if dragging {
		mapT.PanX = dragPanX + float64(x-dragStartX)
		mapT.PanY = dragPanY + float64(y-dragStartY)
		mapT = mapT.clampPan()
		invalidateMap()
		return
	}
	offset, ok := mapT.OffsetAtPoint(x, y)
	if ok {
		if !hoverValid || offset != hoverOffset {
			old := hoverOffset
			was := hoverValid
			hoverOffset = offset
			hoverValid = true
			if was {
				invalidateCell(old)
			}
			invalidateCell(offset)
			unit := currentUnitOrZero()
			if mapHasSnap {
				unit = mapSnap.Unit
			}
			setStatus(hoverText(mapSnap, offset, unit, selectedFC()))
		}
		return
	}
	if hoverValid {
		hoverValid = false
		invalidateCell(hoverOffset)
		setStatus(baseStatus)
	}
}

func onLButtonDown(l uintptr) {
	x := int(int16(l & 0xffff))
	y := int(int16((l >> 16) & 0xffff))
	if s := splitterAt(currentLayout, x, y); s != 0 {
		splitDrag = s
		splitStartX = x
		splitStartY = y
		splitStartPanes = panes
		call(user32, "SetCapture", mainWindow)
		return
	}
	if x < mapViewRect.X || y < mapViewRect.Y || x >= mapViewRect.X+mapViewRect.W || y >= mapViewRect.Y+mapViewRect.H {
		return
	}
	dragging = true
	dragStartX = x
	dragStartY = y
	dragPanX = mapT.PanX
	dragPanY = mapT.PanY
	call(user32, "SetCapture", mainWindow)
}

func onLButtonUp() {
	if splitDrag != 0 {
		splitDrag = 0
		call(user32, "ReleaseCapture")
		return
	}
	if dragging {
		dragging = false
		call(user32, "ReleaseCapture")
	}
}

func setSplitterCursor() bool {
	var pt point
	if call(user32, "GetCursorPos", unsafe.Pointer(&pt)) == 0 {
		return false
	}
	if call(user32, "ScreenToClient", mainWindow, unsafe.Pointer(&pt)) == 0 {
		return false
	}
	x, y := int(pt.X), int(pt.Y)
	if currentLayout.SplitUnit.contains(x, y) {
		call(user32, "SetCursor", call(user32, "LoadCursorW", 0, uintptr(32644)))
		return true
	}
	if currentLayout.SplitPort.contains(x, y) || currentLayout.SplitMid.contains(x, y) {
		call(user32, "SetCursor", call(user32, "LoadCursorW", 0, uintptr(32645)))
		return true
	}
	return false
}

func onMouseWheel(w, l uintptr) {
	delta := int(int16(w >> 16))
	if delta == 0 {
		return
	}
	factor := 1.2
	if delta < 0 {
		factor = 1 / 1.2
	}
	var pt point
	pt.X = int32(int16(l & 0xffff))
	pt.Y = int32(int16((l >> 16) & 0xffff))
	call(user32, "ScreenToClient", mainWindow, unsafe.Pointer(&pt))
	x, y := int(pt.X), int(pt.Y)
	if x < mapViewRect.X || y < mapViewRect.Y || x >= mapViewRect.X+mapViewRect.W || y >= mapViewRect.Y+mapViewRect.H {
		return
	}
	mapT = mapT.ZoomAt(x, y, factor)
	invalidateMap()
}

func onGetMinMaxInfo(l uintptr) {
	if l == 0 {
		return
	}
	info := (*minMaxInfo)(ptrFromUintptr(l))
	info.PtMinTrackSize.X = int32(px(1000))
	info.PtMinTrackSize.Y = int32(px(760))
}

func onDPIChanged(w, l uintptr) {
	dpi := int(w & 0xffff)
	if dpi <= 0 {
		return
	}
	uiScale = float64(dpi) / 96
	recreateFonts()
	layoutControls(clientW, clientH)
	if l != 0 {
		r := (*rect)(ptrFromUintptr(l))
		call(user32, "SetWindowPos", mainWindow, 0,
			uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top),
			swpNoZOrder|swpNoActivate)
	}
	mapDirty = true
	call(user32, "InvalidateRect", mainWindow, 0, 1)
}

func invalidateCell(offset int) {
	x, y, w, h := mapT.CellRect(offset)
	r := rect{
		Left:   int32(math.Floor(x)) - 2,
		Top:    int32(math.Floor(y)) - 2,
		Right:  int32(math.Ceil(x+w)) + 2,
		Bottom: int32(math.Ceil(y+h)) + 2,
	}
	call(user32, "InvalidateRect", mainWindow, unsafe.Pointer(&r), 0)
}

func fillRect(hdc uintptr, r *rect, brush uintptr) {
	if brush != 0 {
		call(user32, "FillRect", hdc, unsafe.Pointer(r), brush)
	}
}

func frameRect(hdc uintptr, r *rect, brush uintptr) {
	if brush != 0 {
		call(user32, "FrameRect", hdc, unsafe.Pointer(r), brush)
	}
}

func drawText(hdc uintptr, x, y int, text string, color uint32) {
	call(gdi32, "SetBkMode", hdc, transparent)
	call(gdi32, "SetTextColor", hdc, color)
	u, err := syscall.UTF16FromString(text)
	if err != nil {
		return
	}
	call(gdi32, "TextOutW", hdc, x, y, unsafe.Pointer(&u[0]), len(u)-1)
	runtime.KeepAlive(u)
}

func registerScanActive() bool {
	opMu.Lock()
	defer opMu.Unlock()
	return activeOp != nil && activeOp.kind == opRegisters
}

func paintWindow(hwnd uintptr) {
	var ps paintStruct
	hdc := call(user32, "BeginPaint", hwnd, unsafe.Pointer(&ps))
	if hdc == 0 {
		return
	}
	var rc rect
	call(user32, "GetClientRect", hwnd, unsafe.Pointer(&rc))
	memDC := call(gdi32, "CreateCompatibleDC", hdc)
	memBMP := call(gdi32, "CreateCompatibleBitmap", hdc, rc.Right, rc.Bottom)
	var old uintptr
	if memDC != 0 && memBMP != 0 {
		old = call(gdi32, "SelectObject", memDC, memBMP)
	}
	if memDC != 0 {
		fillRect(memDC, &rc, windowBrush)
		paintSplitters(memDC)
		paintMap(memDC)
		call(gdi32, "BitBlt", hdc, 0, 0, uintptr(rc.Right), uintptr(rc.Bottom), memDC, 0, 0, srcCopy)
	}
	if old != 0 {
		call(gdi32, "SelectObject", memDC, old)
	}
	if memBMP != 0 {
		deleteObject(memBMP)
	}
	if memDC != 0 {
		call(gdi32, "DeleteDC", memDC)
	}
	call(user32, "EndPaint", hwnd, unsafe.Pointer(&ps))
}

func paintSplitters(hdc uintptr) {
	for _, r := range []paneRect{currentLayout.SplitPort, currentLayout.SplitMid, currentLayout.SplitUnit} {
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		fillRect(hdc, &rect{Left: int32(r.X), Top: int32(r.Y), Right: int32(r.X + r.W), Bottom: int32(r.Y + r.H)}, splitBrush)
	}
}

func paintMap(hdc uintptr) {
	if mapViewRect.empty() {
		return
	}
	ensureMapBitmap()
	if mapDC == 0 {
		return
	}
	if mapDirty || renderedVer != mapVersion {
		renderMapBitmap()
	}
	view := rect{
		Left:   int32(mapViewRect.X),
		Top:    int32(mapViewRect.Y),
		Right:  int32(mapViewRect.X + mapViewRect.W),
		Bottom: int32(mapViewRect.Y + mapViewRect.H),
	}
	fillRect(hdc, &view, mapBgBrush)

	ox, oy, w, h := mapT.mapRect()
	if w > 0 && h > 0 {
		call(gdi32, "SetStretchBltMode", hdc, colorOnColor)
		call(gdi32, "StretchBlt", hdc,
			uintptr(int32(math.Round(ox))), uintptr(int32(math.Round(oy))),
			uintptr(int32(math.Round(w))), uintptr(int32(math.Round(h))),
			mapDC, 0, 0, mapSide, mapSide, srcCopy)
	}
	frameRect(hdc, &view, mapBorderBrush)

	if hoverValid {
		x, y, cw, ch := mapT.CellRect(hoverOffset)
		hr := rect{
			Left:   int32(math.Floor(x)),
			Top:    int32(math.Floor(y)),
			Right:  int32(math.Ceil(x + cw)),
			Bottom: int32(math.Ceil(y + ch)),
		}
		frameRect(hdc, &hr, hoverBrush)
	}

	mm := minimapBounds(mapViewRect, px(120))
	if mm.W > 0 {
		mr := rect{
			Left:   int32(mm.X),
			Top:    int32(mm.Y),
			Right:  int32(mm.X + mm.W),
			Bottom: int32(mm.Y + mm.H),
		}
		fillRect(hdc, &mr, mapBgBrush)
		call(gdi32, "SetStretchBltMode", hdc, colorOnColor)
		call(gdi32, "StretchBlt", hdc, uintptr(mm.X), uintptr(mm.Y), uintptr(mm.W), uintptr(mm.H),
			mapDC, 0, 0, mapSide, mapSide, srcCopy)
		frameRect(hdc, &mr, mapBorderBrush)
		vx, vy, vw, vh := MinimapViewport(mm, mapT)
		vr := rect{Left: int32(vx), Top: int32(vy), Right: int32(vx + vw), Bottom: int32(vy + vh)}
		frameRect(hdc, &vr, hoverBrush)
		inner := rect{Left: vr.Left + 1, Top: vr.Top + 1, Right: vr.Right - 1, Bottom: vr.Bottom - 1}
		if inner.Right > inner.Left && inner.Bottom > inner.Top {
			frameRect(hdc, &inner, mapBorderBrush)
		}
	}

	if !mapHasSnap {
		text := "No register scan yet - choose a target and press Scan Registers"
		if registerScanActive() {
			text = "Scanning registers..."
		}
		drawText(hdc, mapViewRect.X+12, mapViewRect.Y+12, text, rgb(235, 235, 235))
	}
}
