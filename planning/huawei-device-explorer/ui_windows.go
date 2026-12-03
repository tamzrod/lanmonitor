//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"
)

const (
	appName    = "Huawei Device Explorer"
	appVersion = 1

	clientWidth  = 1180
	clientHeight = 820

	timerID = 1
)

var (
	instance   uintptr
	appIcon    uintptr
	mainWindow uintptr
	guiFont    uintptr
	fonts      []uintptr
	uiScale    = 1.0
	clientW    int
	clientH    int

	allControls []uintptr

	windowBrush uintptr
	editBrush   uintptr
	splitBrush  uintptr

	ipLabel     uintptr
	ipEdit      uintptr
	portLabel   uintptr
	portEdit    uintptr
	testTCPBtn  uintptr
	discoverBtn uintptr
	stopBtn     uintptr
	idScanBtn   uintptr
	exportCSV   uintptr
	exportJSON  uintptr
	tcpStatus   uintptr

	treeView      uintptr
	inventoryList uintptr
	detailsEdit   uintptr
	progressBar   uintptr
	progressText  uintptr
	statusLine    uintptr

	panes         paneSizes
	currentLayout uiLayout

	splitDrag       int
	splitStartX     int
	splitStartY     int
	splitStartPanes paneSizes

	inventoryRows  []Device
	invSort        = sortState{Column: noSortColumn}
	appliedDevices int
	appliedNotes   int
	treeHandles    map[uintptr]string

	currentStatus string
	lastEndpoint  Endpoint
	lastResult    *DiscoveryResult
	lastNotes     []string

	suppressChanges bool
	uiSession       uint64

	opMu     sync.Mutex
	activeOp *operationState
	timerOn  bool
)

var inventoryColumnWidths = []int{
	120, // Alias
	120, // Model
	210, // ESN / SN
	100, // Firmware
	70,  // Proto
	70,  // Logical ID
	70,  // Phys Addr
	55,  // Port
	90,  // Equip Type
	130, // Status
	90,  // Quality
	130, // Last Seen
	260, // Notes
}

type opKind int

const (
	opTCP opKind = iota
	opDiscover
)

type operationState struct {
	kind      opKind
	session   uint64
	cancel    context.CancelFunc
	done      bool
	cancelled bool

	tcp      tcpResult
	devices  []Device
	progress Progress
	notes    []string
	result   *DiscoveryResult
}

type opView struct {
	kind      opKind
	done      bool
	stale     bool
	cancelled bool
	tcp       tcpResult
	devices   []Device
	progress  Progress
	notes     []string
	result    *DiscoveryResult
}

func windowTitle() string {
	return fmt.Sprintf("%s — Version %d", appName, appVersion)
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
	invSort = sortState{Column: noSortColumn}

	ipLabel = createControl("STATIC", "IP", 0, 12, 16, 24, 20, 0)
	ipEdit = createControl("EDIT", "", wsBorder|esAutoHScroll|wsTabStop, 38, 13, 130, 26, idIPEdit)
	portLabel = createControl("STATIC", "Port", 0, 178, 16, 36, 20, 0)
	portEdit = createControl("EDIT", "502", wsBorder|esAutoHScroll|wsTabStop, 216, 13, 56, 26, idPortEdit)
	testTCPBtn = createControl("BUTTON", "Test TCP", bsPushButton|wsTabStop, 284, 12, 82, 28, idTestTCP)
	discoverBtn = createControl("BUTTON", "Discover", bsPushButton|wsTabStop, 372, 12, 82, 28, idDiscover)
	stopBtn = createControl("BUTTON", "Stop", bsPushButton|wsTabStop, 460, 12, 62, 28, idStop)
	idScanBtn = createControl("BUTTON", "Scan IDs 1-247", bsPushButton|wsTabStop, 528, 12, 126, 28, idIDScan)
	exportCSV = createControl("BUTTON", "Export CSV", bsPushButton|wsTabStop, 660, 12, 96, 28, idExportCSV)
	exportJSON = createControl("BUTTON", "Export JSON", bsPushButton|wsTabStop, 762, 12, 104, 28, idExportJSON)
	tcpStatus = createControl("STATIC", "Not tested", 0, 874, 16, 292, 20, idTCPStatus)

	treeView = createControl("SysTreeView32", "",
		wsBorder|wsTabStop|tvsHasButtons|tvsHasLines|tvsLinesAtRoot|tvsShowSelAlways|tvsDisableDragDrop,
		8, 48, 320, 600, idTree)

	inventoryList = createListView(336, 48, 836, 480, idInventory)
	for i, title := range inventoryColumnTitles {
		addListViewColumn(inventoryList, i, title, inventoryColumnWidths[i])
	}

	detailsEdit = createControl("EDIT", "Select a device to see raw identity and metadata.",
		wsBorder|esMultiline|esReadOnly|esAutoVScroll|wsVScroll|wsTabStop,
		336, 540, 836, 120, idDetails)

	progressBar = createControl("msctls_progress32", "", wsBorder, 8, 700, 760, 22, idProgress)
	call(user32, "SendMessageW", progressBar, pbmSetRange32, 0, 1)
	progressText = createControl("STATIC", "Idle - no network activity at startup", 0, 776, 700, 396, 22, idProgressTx)
	statusLine = createControl("STATIC", "Ready - no network activity at startup", 0, 8, 770, 1164, 20, idStatus)
	currentStatus = "Ready - no network activity at startup"

	call(user32, "EnableWindow", stopBtn, 0)
	updateInventoryHeaders()
	rebuildTree()
}

func move(hwnd uintptr, x, y, w, h int) {
	if hwnd != 0 {
		call(user32, "MoveWindow", hwnd, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)
	}
}

func movePane(hwnd uintptr, r paneRect) {
	move(hwnd, r.X, r.Y, r.W, r.H)
}

func layoutControls(width, height int) {
	if width <= 0 || height <= 0 {
		return
	}
	clientW, clientH = width, height
	L := computeLayout(width, height, panes, uiScale)
	currentLayout = L

	move(ipLabel, px(12), px(16), px(24), px(20))
	move(ipEdit, px(38), px(13), px(130), px(26))
	move(portLabel, px(178), px(16), px(36), px(20))
	move(portEdit, px(216), px(13), px(56), px(26))
	move(testTCPBtn, px(284), px(12), px(82), px(28))
	move(discoverBtn, px(372), px(12), px(82), px(28))
	move(stopBtn, px(460), px(12), px(62), px(28))
	move(idScanBtn, px(528), px(12), px(126), px(28))
	move(exportCSV, px(660), px(12), px(96), px(28))
	move(exportJSON, px(762), px(12), px(104), px(28))
	tcpW := width - px(886)
	if tcpW < px(80) {
		tcpW = px(80)
	}
	move(tcpStatus, px(874), px(16), tcpW, px(20))

	movePane(treeView, L.Tree)
	movePane(inventoryList, L.Inventory)
	movePane(detailsEdit, L.Details)

	progressW := L.Progress.W * 2 / 3
	move(progressBar, L.Progress.X, L.Progress.Y, progressW, L.Progress.H)
	move(progressText, L.Progress.X+progressW+px(8), L.Progress.Y, L.Progress.W-progressW-px(8), L.Progress.H)
	movePane(statusLine, L.Status)

	invalidate(mainWindow)
}

func setStatus(text string) {
	if text == currentStatus {
		return
	}
	currentStatus = text
	setText(statusLine, text)
}

func setProgress(done, total int, message string) {
	if total > 0 {
		call(user32, "SendMessageW", progressBar, pbmSetRange32, 0, uintptr(total))
		call(user32, "SendMessageW", progressBar, pbmSetPos, uintptr(done), 0)
		setText(progressText, formatProgress(Progress{Done: done, Total: total, Message: message}))
		return
	}
	call(user32, "SendMessageW", progressBar, pbmSetRange32, 0, 1)
	call(user32, "SendMessageW", progressBar, pbmSetPos, 0, 0)
	setText(progressText, message)
}

func setBusyUI(busy bool) {
	for _, b := range []uintptr{testTCPBtn, discoverBtn, idScanBtn, exportCSV, exportJSON} {
		call(user32, "EnableWindow", b, !busy)
	}
	call(user32, "EnableWindow", stopBtn, busy)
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
	for _, h := range allControls {
		setControlFont(h, guiFont)
	}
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

func operationActive() bool {
	opMu.Lock()
	defer opMu.Unlock()
	return activeOp != nil
}

func startOperation(kind opKind, session uint64, run func(context.Context, *operationState)) bool {
	opMu.Lock()
	if activeOp != nil {
		opMu.Unlock()
		setStatus("Operation in progress - press Stop first")
		return false
	}
	ctx, cancel := context.WithCancel(context.Background())
	op := &operationState{kind: kind, session: session, cancel: cancel}
	activeOp = op
	opMu.Unlock()

	setBusyUI(true)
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

func resetInventory() {
	inventoryRows = nil
	appliedDevices = 0
	appliedNotes = 0
	clearListView(inventoryList)
	treeHandles = nil
	setText(detailsEdit, "Select a device to see raw identity and metadata.")
	setProgress(0, 0, "Idle")
	lastResult = nil
	lastNotes = nil
	rebuildTree()
}

func targetChanged() {
	if suppressChanges {
		return
	}
	uiSession++
	cancelActive()
	resetInventory()
	setText(tcpStatus, "Not tested")
	setStatus("Target changed - previous results cleared")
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
		tcp:       op.tcp,
		progress:  op.progress,
	}
	if len(op.devices) > appliedDevices {
		v.devices = append([]Device(nil), op.devices[appliedDevices:]...)
	}
	if len(op.notes) > appliedNotes {
		v.notes = append([]string(nil), op.notes[appliedNotes:]...)
	}
	if op.result != nil {
		v.result = op.result
	}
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
	for _, d := range view.devices {
		appliedDevices++
		appendInventoryDevice(d)
	}
	for _, note := range view.notes {
		appliedNotes++
		setStatus(note)
	}
	if view.progress.Message != "" || view.progress.Total > 0 {
		setProgress(view.progress.Done, view.progress.Total, view.progress.Message)
	}
	if len(view.devices) > 0 {
		rebuildTree()
	}
}

func applyFinal(view opView) {
	switch view.kind {
	case opTCP:
		if view.cancelled {
			setText(tcpStatus, "Cancelled")
			setStatus("TCP test cancelled")
			setProgress(0, 0, "TCP test cancelled")
			return
		}
		if view.tcp.Open {
			setText(tcpStatus, fmt.Sprintf("TCP connected, %s (Modbus not proven)", formatDuration(view.tcp.Latency)))
			setStatus(fmt.Sprintf("TCP connected to %s:%s in %s", controlText(ipEdit), controlText(portEdit), formatDuration(view.tcp.Latency)))
		} else {
			setText(tcpStatus, "TCP failed: "+view.tcp.Kind.String())
			setStatus("TCP test failed: " + view.tcp.Kind.String())
		}
		setProgress(1, 1, "TCP test complete")
	case opDiscover:
		res := view.result
		if res == nil {
			setStatus("Discovery ended without a result")
			return
		}
		lastResult = res
		lastNotes = append([]string(nil), res.Notes...)
		inventoryRows = append([]Device(nil), res.Devices...)
		sortDevices(inventoryRows, invSort)
		rebuildInventoryList()
		rebuildTree()
		verified, partial, descriptions := 0, 0, 0
		for _, d := range res.Devices {
			switch d.Quality {
			case QualityVerified:
				verified++
			case QualityPartial, QualityIdentityOnly:
				partial++
			case QualityDescription:
				descriptions++
			}
		}
		switch {
		case res.Cancelled:
			setStatus(fmt.Sprintf("Discovery cancelled: %d rows (%d verified, %d partial, %d descriptions)", len(res.Devices), verified, partial, descriptions))
			setProgress(0, 0, "Discovery cancelled")
		case res.BudgetExhausted:
			setStatus(fmt.Sprintf("Discovery stopped: request budget exhausted (%d rows)", len(res.Devices)))
			setProgress(0, 0, "Request budget exhausted")
		default:
			setStatus(fmt.Sprintf("Discovery complete: %d rows (%d verified, %d partial, %d descriptions)", len(res.Devices), verified, partial, descriptions))
			setProgress(1, 1, "Discovery complete")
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
		setStatus("Operation cancelled: target changed")
	}
}

func onTestTCP() {
	if operationActive() {
		setStatus("Operation in progress - press Stop first")
		return
	}
	ip, ok := currentIP()
	if !ok {
		return
	}
	port, ok := currentPort()
	if !ok {
		return
	}
	setText(tcpStatus, "Testing...")
	setStatus(fmt.Sprintf("Testing TCP connection to %s:%d...", ip, port))
	session := uiSession
	startOperation(opTCP, session, func(ctx context.Context, op *operationState) {
		r := testTCP(ctx, ip, port, 3*time.Second)
		opMu.Lock()
		cancelled := op.cancelled
		opMu.Unlock()
		if accepted, ok := acceptTCPResult(cancelled, r); ok {
			opMu.Lock()
			op.tcp = accepted
			opMu.Unlock()
		}
	})
}

func onDiscover(includeLogicalIDs bool) {
	if operationActive() {
		setStatus("Operation in progress - press Stop first")
		return
	}
	ip, ok := currentIP()
	if !ok {
		return
	}
	port, ok := currentPort()
	if !ok {
		return
	}
	ep := Endpoint{IP: ip, Port: port}
	resetInventory()
	lastEndpoint = ep
	setText(tcpStatus, "Not tested")
	session := uiSession
	startOperation(opDiscover, session, func(ctx context.Context, op *operationState) {
		opts := DiscoverOptions{
			Endpoint:             ep,
			IncludeLogicalIDScan: includeLogicalIDs,
			RequestTimeout:       2 * time.Second,
			Pacing:               80 * time.Millisecond,
			MaxAttempts:          2,
			RequestBudget:        4096,
		}
		res := discover(ctx, opts, func(u DiscoveryUpdate) {
			opMu.Lock()
			if u.Device != nil {
				op.devices = append(op.devices, *u.Device)
			}
			if u.Progress != nil {
				op.progress = *u.Progress
			}
			if u.Note != "" {
				op.notes = append(op.notes, u.Note)
			}
			opMu.Unlock()
		})
		opMu.Lock()
		op.result = &res
		op.notes = append([]string(nil), res.Notes...)
		opMu.Unlock()
	})
}

func onStop() {
	cancelActive()
	setStatus("Stopping...")
}

func onExport(asJSON bool) {
	if len(inventoryRows) == 0 {
		showError("No inventory to export")
		return
	}
	ep := lastEndpoint
	if ep.IP == "" {
		ip, err := parseIPv4(controlText(ipEdit))
		if err != nil {
			ip = strings.TrimSpace(controlText(ipEdit))
		}
		port, err := parsePort(controlText(portEdit))
		if err != nil {
			port = defaultPort
		}
		ep = Endpoint{IP: ip, Port: port}
	}
	doc := buildExportDocument(ep, inventoryRows, lastNotes, lastResult, time.Now())
	ext := ".csv"
	var data []byte
	var err error
	if asJSON {
		ext = ".json"
		data, err = marshalInventoryJSON(doc)
	} else {
		data, err = marshalInventoryCSV(doc)
	}
	if err != nil {
		showError("Export failed: " + err.Error())
		return
	}
	dir := exportDirectory()
	name := "HuaweiDeviceExplorer-inventory-" + time.Now().Format("20060102-150405") + ext
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		showError("Export failed: " + err.Error())
		return
	}
	showInfo(fmt.Sprintf("Exported %d rows to:\r\n%s\r\n\r\n%d bytes", len(inventoryRows), path, len(data)))
	setStatus("Exported inventory to " + path)
}

func exportDirectory() string {
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if writableDir(dir) {
			return dir
		}
	}
	return os.TempDir()
}

func writableDir(dir string) bool {
	f, err := os.CreateTemp(dir, ".hde-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

func appendInventoryDevice(d Device) {
	selectedKey := selectedDeviceKey()
	if invSort.Column == noSortColumn {
		inventoryRows = append(inventoryRows, d)
		addListViewRow(inventoryList, len(inventoryRows)-1, inventoryRowValues(d))
	} else {
		idx := deviceSortInsertIndex(inventoryRows, d, invSort)
		inventoryRows = append(inventoryRows, Device{})
		copy(inventoryRows[idx+1:], inventoryRows[idx:])
		inventoryRows[idx] = d
		addListViewRow(inventoryList, idx, inventoryRowValues(d))
	}
	if selectedKey != "" {
		if idx := deviceIdentityIndex(inventoryRows, selectedKey); idx >= 0 {
			selectListViewRow(inventoryList, idx)
		}
	}
}

func inventoryRowValues(d Device) []string {
	quality := d.Quality.String()
	if d.DuplicateESN || d.DuplicateRoute {
		quality += " (duplicate)"
	}
	return []string{
		d.AliasText(),
		orUnknown(d.Model),
		d.IdentityText(),
		orUnknown(d.Firmware),
		orUnknown(d.ProtocolVersion),
		d.LogicalIDText(),
		d.PhysicalAddressText(),
		d.PortText(),
		d.EquipmentTypeText(),
		d.StatusTextValue(),
		quality,
		d.LastSeenText(),
		joinNotes(d.Notes),
	}
}

func orUnknown(text string) string {
	if text == "" {
		return "unknown"
	}
	return text
}

func updateInventoryHeaders() {
	for i, title := range inventoryColumnTitles {
		setListViewColumnText(inventoryList, i, columnHeader(title, invSort, i))
	}
}

func rebuildInventoryList() {
	selectedKey := selectedDeviceKey()
	clearListView(inventoryList)
	for i, d := range inventoryRows {
		addListViewRow(inventoryList, i, inventoryRowValues(d))
	}
	updateInventoryHeaders()
	if selectedKey != "" {
		if idx := deviceIdentityIndex(inventoryRows, selectedKey); idx >= 0 {
			selectListViewRow(inventoryList, idx)
		}
	}
}

func selectedDeviceKey() string {
	row := selectedListViewRow(inventoryList)
	if row >= 0 && row < len(inventoryRows) {
		return inventoryRows[row].Key
	}
	return ""
}

func sortInventoryBy(column int) {
	if column < 0 || column >= invColCount {
		return
	}
	invSort = nextSortState(invSort, column)
	sortDevices(inventoryRows, invSort)
	rebuildInventoryList()
	setStatus("Inventory sorted by " + inventoryColumnTitles[column])
}

func deviceTreeLabel(d Device) string {
	switch {
	case d.Alias != "":
		return d.Alias
	case d.Model != "":
		return d.Model
	case d.Manufacturer != "":
		return d.Manufacturer
	case d.ESN != "":
		return "ESN " + d.ESN
	default:
		return d.Quality.String()
	}
}

func descriptionObjectID(d Device) byte {
	if d.Description != nil {
		return d.Description.ObjectID
	}
	return 0
}

func rebuildTree() {
	if treeView == 0 {
		return
	}
	selectedKey := ""
	if item := treeSelection(treeView); item != 0 {
		selectedKey = treeHandles[item]
	}
	clearTree(treeView)
	treeHandles = make(map[uintptr]string)
	endpoint := lastEndpoint
	if endpoint.IP == "" {
		endpoint = Endpoint{IP: controlText(ipEdit), Port: defaultPort}
	}
	rootText := "No discovery yet"
	if len(inventoryRows) > 0 || lastResult != nil {
		rootText = "SmartLogger " + endpoint.String()
	}
	root := insertTreeItem(treeView, tviRoot, rootText)
	expandTreeItem(treeView, root)
	if len(inventoryRows) == 0 {
		addTreeMeta(root)
		return
	}
	for _, d := range inventoryRows {
		if d.Source == SourceSmartLogger {
			child := insertTreeItem(treeView, root, "Unit 0 — "+deviceTreeLabel(d))
			treeHandles[child] = d.Key
		}
	}
	var descriptions, routes []Device
	for _, d := range inventoryRows {
		switch d.Source {
		case SourceDescription:
			descriptions = append(descriptions, d)
		case SourceRoute:
			if d.LogicalID != nil && *d.LogicalID != 0 {
				routes = append(routes, d)
			}
		}
	}
	if len(descriptions) > 0 {
		cat := insertTreeItem(treeView, root, fmt.Sprintf("Device list (%d descriptions)", len(descriptions)))
		expandTreeItem(treeView, cat)
		for _, d := range descriptions {
			child := insertTreeItem(treeView, cat, fmt.Sprintf("obj 0x%02X — %s", descriptionObjectID(d), deviceTreeLabel(d)))
			treeHandles[child] = d.Key
		}
	}
	if len(routes) > 0 {
		cat := insertTreeItem(treeView, root, fmt.Sprintf("Verified routes (%d)", len(routes)))
		expandTreeItem(treeView, cat)
		for _, d := range routes {
			child := insertTreeItem(treeView, cat, fmt.Sprintf("ID %s — %s", d.LogicalIDText(), deviceTreeLabel(d)))
			treeHandles[child] = d.Key
		}
	}
	addTreeMeta(root)
	if selectedKey != "" {
		for item, key := range treeHandles {
			if key == selectedKey {
				selectTreeItem(treeView, item)
				break
			}
		}
	}
}

func addTreeMeta(root uintptr) {
	if lastResult == nil {
		return
	}
	if len(lastResult.UnknownIDs) > 0 {
		insertTreeItem(treeView, root, fmt.Sprintf("Unidentified IDs: %d (unknown, not absent)", len(lastResult.UnknownIDs)))
	}
	if len(lastResult.Notes) > 0 {
		cat := insertTreeItem(treeView, root, fmt.Sprintf("Notes (%d)", len(lastResult.Notes)))
		expandTreeItem(treeView, cat)
		for i, note := range lastResult.Notes {
			if i >= 12 {
				break
			}
			insertTreeItem(treeView, cat, note)
		}
	}
}

func onTreeSelChanged() {
	item := treeSelection(treeView)
	key, ok := treeHandles[item]
	if !ok || key == "" {
		return
	}
	if idx := deviceIdentityIndex(inventoryRows, key); idx >= 0 {
		selectListViewRow(inventoryList, idx)
		showDetails(inventoryRows[idx])
	}
}

func showSelectedDetails() {
	row := selectedListViewRow(inventoryList)
	if row < 0 || row >= len(inventoryRows) {
		setText(detailsEdit, "Select a device to see raw identity and metadata.")
		return
	}
	showDetails(inventoryRows[row])
}

func showDetails(d Device) {
	setText(detailsEdit, formatDeviceDetails(d))
}

func formatDeviceDetails(d Device) string {
	var b strings.Builder
	line := func(format string, args ...any) {
		fmt.Fprintf(&b, format+"\r\n", args...)
	}
	line("Key: %s", d.Key)
	line("Source: %s | Route verified: %v | Quality: %s", d.Source.String(), d.RouteVerified, d.Quality.String())
	line("Logical ID: %s | Unit: %s", d.LogicalIDText(), intPtrText(d.Unit))
	line("Alias: %s (valid=%v) | Model: %s", d.AliasText(), d.AliasValid, orUnknown(d.Model))
	line("Manufacturer: %s | Product code: %s", orUnknown(d.Manufacturer), orUnknown(d.ProductCode))
	line("ESN: %s", orUnknown(d.ESN))
	line("SN raw: %s", orUnknown(snHex(d.SNRaw)))
	line("Firmware: %s | Protocol: %s", orUnknown(d.Firmware), orUnknown(d.ProtocolVersion))
	line("Physical address: %s | Port: %s | Extended port: %s", d.PhysicalAddressText(), d.PortText(), intPtrText(d.ExtendedPort))
	line("Equipment type: %s | Change sequence: %s", d.EquipmentTypeText(), intPtrText(d.ChangeSequence))
	line("Status: %s", d.StatusTextValue())
	line("Device number: %s | Parallel network: %s", intPtrText(d.DeviceNumber), orUnknown(d.ParallelNetwork))
	line("Last seen: %s", d.LastSeenText())
	line("Raw identity: %s", formatHex(d.RawIdentity))
	line("Raw objects: %s", orUnknown(rawObjectsText(d.RawObjects)))
	line("Raw description: %s", orUnknown(d.RawDescription))
	line("Raw metadata: %s", orUnknown(rawMetadataText(d.RawMetadata)))
	for _, failure := range d.MetadataFailures {
		line("Metadata failure: %d count %d: %s (%s)", failure.Address, failure.Count, failure.Kind.String(), failure.Detail)
	}
	for _, note := range d.Notes {
		line("Note: %s", note)
	}
	return b.String()
}

func onCommand(w uintptr) {
	id := int(w & 0xffff)
	code := int((w >> 16) & 0xffff)
	switch commandFor(id, code) {
	case cmdEndpointChanged:
		targetChanged()
	case cmdTestTCP:
		onTestTCP()
	case cmdDiscover:
		onDiscover(false)
	case cmdIDScan:
		onDiscover(true)
	case cmdStop:
		onStop()
	case cmdExportCSV:
		onExport(false)
	case cmdExportJSON:
		onExport(true)
	}
}

func onNotify(l uintptr) {
	if l == 0 {
		return
	}
	hdr := (*nmhdr)(ptrFromUintptr(l))
	switch notificationFor(hdr.Code) {
	case noteColumnClick:
		if hdr.HwndFrom == inventoryList {
			nv := (*nmlistView)(ptrFromUintptr(l))
			sortInventoryBy(int(nv.ISubItem))
		}
	case noteItemChanged:
		if hdr.HwndFrom == inventoryList {
			showSelectedDetails()
		}
	case noteTreeSelection:
		if hdr.HwndFrom == treeView {
			onTreeSelChanged()
		}
	}
}

func onMouseMove(l uintptr) {
	x := int(int16(l & 0xffff))
	y := int(int16((l >> 16) & 0xffff))
	if splitDrag != 0 {
		panes = dragPanes(splitStartPanes, splitDrag, x-splitStartX, y-splitStartY, clientW, clientH, uiScale)
		layoutControls(clientW, clientH)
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
	}
}

func onLButtonUp() {
	if splitDrag != 0 {
		splitDrag = 0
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
	if currentLayout.SplitTree.contains(x, y) {
		call(user32, "SetCursor", call(user32, "LoadCursorW", 0, uintptr(idiSizeWE)))
		return true
	}
	if currentLayout.SplitDetail.contains(x, y) {
		call(user32, "SetCursor", call(user32, "LoadCursorW", 0, uintptr(idiSizeNS)))
		return true
	}
	return false
}

func onGetMinMaxInfo(l uintptr) {
	if l == 0 {
		return
	}
	info := (*minMaxInfo)(ptrFromUintptr(l))
	info.PtMinTrackSize.X = int32(px(1000))
	info.PtMinTrackSize.Y = int32(px(620))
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
	invalidate(mainWindow)
}

func paintWindow(hwnd uintptr) {
	var ps paintStruct
	hdc := call(user32, "BeginPaint", hwnd, unsafe.Pointer(&ps))
	var rc rect
	call(user32, "GetClientRect", hwnd, unsafe.Pointer(&rc))
	fillRect(hdc, &rc, windowBrush)
	fillPane(hdc, currentLayout.SplitTree)
	fillPane(hdc, currentLayout.SplitDetail)
	call(user32, "EndPaint", hwnd, unsafe.Pointer(&ps))
}

func fillPane(hdc uintptr, r paneRect) {
	rect := rect{
		Left:   int32(r.X),
		Top:    int32(r.Y),
		Right:  int32(r.X + r.W),
		Bottom: int32(r.Y + r.H),
	}
	fillRect(hdc, &rect, splitBrush)
}

func windowProc(hwnd, m, w, l uintptr) uintptr {
	switch uint32(m) {
	case wmDestroy:
		cancelActive()
		setTimer(false)
		for _, f := range fonts {
			deleteObject(f)
		}
		deleteObject(windowBrush)
		deleteObject(editBrush)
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
		call(gdi32, "SetBkMode", hdc, 1)
		call(gdi32, "SetTextColor", hdc, colorText)
		call(gdi32, "SetBkColor", hdc, colorWindowBk)
		return windowBrush
	case wmCtlColorEdit:
		hdc := w
		call(gdi32, "SetBkMode", hdc, 1)
		call(gdi32, "SetTextColor", hdc, colorText)
		call(gdi32, "SetBkColor", hdc, colorEditBk)
		return editBrush
	}
	return call(user32, "DefWindowProcW", hwnd, m, w, l)
}
