//go:build windows

package main

import (
	"fmt"
	"strconv"
	"strings"

	"time"
)

// refreshNetworkList rebuilds the ComboBox items. With preserve, the pending
// edit text (including a manually typed CIDR) is kept and the committed subnet
// is untouched. Without preserve, the first detected network becomes the
// committed default. Detection never sends ICMP.
func refreshNetworkList(preserve bool) {
	subnet.SetText(resolveSubnetInput(controlText(subnetCombo), networkList))
	networkList = detectedNetworks()
	selectedNetwork = ""

	comboUpdating = true
	call(user32, "SendMessageW", subnetCombo, uintptr(cbResetContent), uintptr(0), uintptr(0))
	for _, c := range networkList {
		call(user32, "SendMessageW", subnetCombo, uintptr(cbAddString), uintptr(0), c.Label())
	}
	comboUpdating = false

	if !preserve {
		if len(networkList) > 0 {
			applyCommit(subnet.Select(networkList[0].CIDR))
		} else {
			subnet.SetText("")
			setComboText("")
		}
		return
	}

	text := subnet.Refresh()
	if strings.TrimSpace(text) == "" && len(networkList) > 0 {
		text = networkList[0].CIDR
		subnet.SetText(text)
	}
	setComboText(text)
}

// setComboText replaces the edit text without changing the list selection.
// Notifications caused by this programmatic edit are suppressed.
func setComboText(text string) {
	comboUpdating = true
	call(user32, "SetWindowTextW", subnetCombo, text)
	comboUpdating = false
}

func refreshNetworks() {
	refreshNetworkList(true)
	if len(networkList) == 0 {
		setStatus("No IPv4 networks detected - type a /16 to /24 manually")
		return
	}
	setStatus(fmt.Sprintf("Network list refreshed - %d network(s)", len(networkList)))
}

// selectedNetworkCIDR reads the list entry the ComboBox settled on. It runs
// from the CBN_SELENDOK notification, before the posted commit, so the commit
// never depends on the transient edit text.
func selectedNetworkCIDR() string {
	idx := int(call(user32, "SendMessageW", subnetCombo, uintptr(cbGetCurSel), uintptr(0), uintptr(0)))
	if idx < 0 || idx >= len(networkList) {
		return ""
	}
	return networkList[idx].CIDR
}

// commitSelectedNetwork applies a drop-down choice captured at CBN_SELENDOK.
func commitSelectedNetwork() {
	cidr := selectedNetwork
	selectedNetwork = ""
	if cidr == "" {
		restoreAfterDrop()
		return
	}

	r := subnet.Select(cidr)
	applyCommit(r)
	if r.Err != nil {
		restoreAfterDrop()
		setStatus(r.Err.Error())
		return
	}
	if monitoring {
		startScan(false)
		return
	}
	setStatus("Selected " + r.Canonical + " - press Scan")
}

// restoreAfterDrop handles CBN_SELENDCANCEL. If a selection was committed while
// the list was open, the committed CIDR wins; otherwise the pre-drop text
// returns. The committed subnet itself is never changed here.
func restoreAfterDrop() {
	setComboText(subnet.CancelDrop())
}

// commitPendingSubnet makes the current edit text authoritative before Scan,
// Monitor mode or a context-menu action. A subnet change discards the old map
// and every round that belongs to it.
func commitPendingSubnet() commitResult {
	subnet.SetText(resolveSubnetInput(controlText(subnetCombo), networkList))
	r := subnet.CommitPending()
	applyCommit(r)
	return r
}

// syncPendingSubnet lets a valid manually typed CIDR take effect on the next
// periodic sweep without stopping monitoring. Invalid or partial text is ignored
// and the committed subnet keeps being monitored.
func syncPendingSubnet() commitResult {
	subnet.SetText(resolveSubnetInput(controlText(subnetCombo), networkList))
	r, ok := subnet.CommitPendingIfValid()
	if !ok {
		return commitResult{}
	}
	applyCommit(r)
	return r
}

// submitTypedSubnet applies the CIDR typed into the editable ComboBox. Enter in
// the edit field calls it. It reuses the normal commit path: the text is
// trimmed, validated and normalised to its network address, and a change
// rebuilds the logical grid, clears the old results and fits the new canvas. It
// never starts a scan or monitoring. Invalid or unsupported text leaves the
// committed network, its map and the camera untouched.
func submitTypedSubnet() {
	text := controlText(subnetCombo)
	subnet.SetText(resolveSubnetInput(text, networkList))
	diagf("cidr submit: typed %q resolved %q", text, subnet.Text())
	r := subnet.CommitPending()
	diagf("cidr submit: commit canonical=%q changed=%v err=%v", r.Canonical, r.Changed, r.Err)
	applyCommit(r)
	if r.Err != nil {
		setStatus(r.Err.Error())
		return
	}

	if r.Changed {
		// applySubnetChange already reset the camera for the new grid; fitting shows
		// the whole network and gives the minimap the geometry of the new subnet.
		fitView()
	}
	setStatus("Selected " + r.Canonical + " - press Scan")
}

// applyCommit makes a successful commit visible and, when the subnet changed,
// discards the map's rounds. A failed commit leaves the edit text alone so the
// user can correct it.
func applyCommit(r commitResult) {
	if r.Err != nil {
		return
	}
	setComboText(subnet.Text())
	if r.Changed {
		applySubnetChange(r.Spec)
	}
}

// applySubnetChange cancels the rounds of the previous subnet, resets the camera
// to the new map and invalidates their completions. The host map was already
// cleared by the model.
func applySubnetChange(spec netSpec) {
	diagf("subnet change: %s grid=%dx%d usable=%d", spec.canonical(), spec.cols, spec.rows, spec.usable)
	cancelScan()
	cancelMonitorRound()
	scanQueued = false
	hasLastScan = false
	lastScan = scanSnapshot{}
	scanCanceled = false
	view.setSpec(spec)
	hintDirty = true
	minimapDirty = true
	invalidateAll()
	updateMetrics()
}

// readConfigFields applies the timeout and rate edits when they parse. Invalid
// text is ignored so it never stops the current operation.
func readConfigFields() {
	if v, err := strconv.Atoi(strings.TrimSpace(controlText(timeoutEdit))); err == nil {
		next := cfg
		next.Timeout = time.Duration(v) * time.Millisecond
		cfg = clampScanConfig(next)
	}
	if v, err := strconv.Atoi(strings.TrimSpace(controlText(rateEdit))); err == nil {
		if v < minScanRate {
			v = minScanRate
		}
		next := cfg
		next.RatePerSecond = v
		cfg = clampScanConfig(next)
	}
}
