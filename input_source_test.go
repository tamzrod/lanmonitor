package main

import (
	"os"
	"strings"
	"testing"
)

// TestComboEditRoutesEnterToTypedCommit is a source-level guard for the V4
// field regression: pressing Enter in the editable CIDR ComboBox did nothing.
// The ComboBox sends keys to its child edit control, so the parent window never
// receives them. The edit must be subclassed, Enter must be forwarded to
// wmComboSubmit, and a SELENDOK that carries no list selection must submit the
// typed text instead of restoring the old one.
func TestComboEditRoutesEnterToTypedCommit(t *testing.T) {
	raw, err := os.ReadFile("window_windows.go")
	if err != nil {
		t.Fatalf("read window_windows.go: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		`"SetWindowLongPtrW", edit, uintptr(gwlpWndProc), comboEditProc`,
		`"CallWindowProcW", comboEditOldProc`,
		`w == vkReturn`,
		`postMessage(mainWindow, wmComboSubmit, 0, 0)`,
		"case wmComboSubmit:",
		"submitTypedSubnet()",
		"postMessage(hwnd, wmComboSubmit, 0, 0)",
		"\tsubclassComboEdit()\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("window_windows.go is missing %q", want)
		}
	}
}

// TestManualSubmitDoesNotStartWork pins the other half of the contract: Enter
// applies the network only. It must not start a scan or monitoring, and it must
// go through the normal commit, view and fit path.
func TestManualSubmitDoesNotStartWork(t *testing.T) {
	raw, err := os.ReadFile("ui_windows.go")
	if err != nil {
		t.Fatalf("read ui_windows.go: %v", err)
	}
	text := string(raw)
	start := strings.Index(text, "func submitTypedSubnet() {")
	if start < 0 {
		t.Fatal("submitTypedSubnet is missing")
	}
	rest := text[start:]
	end := strings.Index(rest, "\n}\n")
	if end < 0 {
		t.Fatal("submitTypedSubnet body has no closing brace")
	}
	body := rest[:end]

	for _, forbidden := range []string{"startScan(", "setMonitoring(", "refreshNetworks(", "toggleFullscreen("} {
		if strings.Contains(body, forbidden) {
			t.Errorf("submitTypedSubnet must not call %s", forbidden)
		}
	}
	for _, want := range []string{
		"subnet.CommitPending()",
		"applyCommit(r)",
		"fitView()",
		"r.Err != nil",
		"setStatus(r.Err.Error())",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("submitTypedSubnet is missing %q", want)
		}
	}
}
