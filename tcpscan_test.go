package main

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestPortScanTargetsCoverUsableSubnet(t *testing.T) {
	targets := portScanTargets()
	if len(targets) != hostLast {
		t.Fatalf("target count = %d, want %d", len(targets), hostLast)
	}
	if targets[0] != hostFirst || targets[len(targets)-1] != hostLast {
		t.Fatalf("target range = %d..%d, want %d..%d", targets[0], targets[len(targets)-1], hostFirst, hostLast)
	}
	seen := make(map[int]bool, len(targets))
	for _, i := range targets {
		if seen[i] {
			t.Fatalf("duplicate target %d", i)
		}
		seen[i] = true
		if got := hostAddr([4]byte{192, 168, 1, 0}, i); got[3] != byte(i) {
			t.Fatalf("hostAddr(%d) = %v", i, got)
		}
	}
}

func TestPortScanModelProgressCountsOnce(t *testing.T) {
	m := newPortScanModel()
	session := m.Reset("192.168.1.0/24", 502, protoTCP)
	if !m.Begin(session, 1) {
		t.Fatal("Begin rejected")
	}
	if !m.Finish(session, 1, portOpen, 12) {
		t.Fatal("Finish rejected")
	}
	if m.Finish(session, 1, portTimeout, 0) {
		t.Fatal("duplicate Finish accepted")
	}
	snap := m.Snapshot()
	if snap.Counts.Done != 1 || snap.Counts.Open != 1 || snap.Counts.Scanning != 0 {
		t.Fatalf("counts = %+v", snap.Counts)
	}
	if snap.Counts.Unscanned() != hostLast-1 {
		t.Fatalf("unscanned = %d, want %d", snap.Counts.Unscanned(), hostLast-1)
	}
}

func TestPortScanModelCountsOpenFiltered(t *testing.T) {
	m := newPortScanModel()
	session := m.Reset("192.168.1.0/24", 502, protoUDP)
	if !m.Begin(session, 1) || !m.Finish(session, 1, portOpenFiltered, 750) {
		t.Fatal("Open/Filtered result rejected")
	}
	snap := m.Snapshot()
	if snap.Counts.OpenFiltered != 1 || snap.Counts.Done != 1 || snap.Counts.Open != 0 || snap.Counts.Refused != 0 {
		t.Fatalf("counts = %+v", snap.Counts)
	}
}

func TestPortScanModelCancelMarksNonTerminal(t *testing.T) {
	m := newPortScanModel()
	session := m.Reset("192.168.1.0/24", 502, protoTCP)
	m.Begin(session, 1)
	m.Finish(session, 2, portOpen, 5)
	m.Begin(session, 3)
	if !m.Cancel(session) {
		t.Fatal("Cancel rejected current session")
	}
	snap := m.Snapshot()
	if snap.Results[1].State != portCancelled || snap.Results[2].State != portOpen || snap.Results[3].State != portCancelled {
		t.Fatalf("states = %v, %v, %v", snap.Results[1].State, snap.Results[2].State, snap.Results[3].State)
	}
	if snap.Counts.Done != hostLast || snap.Counts.Open != 1 || snap.Counts.Cancelled != hostLast-1 || snap.Counts.Scanning != 0 {
		t.Fatalf("counts = %+v", snap.Counts)
	}
	if snap.Counts.Unscanned() != 0 {
		t.Fatalf("unscanned after cancel = %d", snap.Counts.Unscanned())
	}
}

func TestPortScanModelRejectsStaleSession(t *testing.T) {
	m := newPortScanModel()
	session := m.Reset("192.168.1.0/24", 502, protoTCP)
	m.Cancel(session)
	if m.Begin(session, 1) {
		t.Fatal("Begin accepted stale session")
	}
	if m.Finish(session, 1, portOpen, 1) {
		t.Fatal("Finish accepted stale session")
	}
	if m.Cancel(session) {
		t.Fatal("Cancel accepted stale session")
	}
}

func TestPortScanModelProtocolChangeResets(t *testing.T) {
	m := newPortScanModel()
	session := m.Reset("192.168.1.0/24", 502, protoTCP)
	m.Finish(session, 1, portOpen, 2)
	next := m.EnsureTarget("192.168.1.0/24", 502, protoUDP)
	if next == session {
		t.Fatal("protocol change did not start a new session")
	}
	snap := m.Snapshot()
	if snap.Protocol != protoUDP {
		t.Fatalf("snapshot protocol = %v, want UDP", snap.Protocol)
	}
	if got := m.Host(1).State; got != portUnscanned {
		t.Fatalf("protocol change state = %v, want unscanned", got)
	}
}

func TestProtocolFromIndex(t *testing.T) {
	tests := []struct {
		idx  int
		want portProtocol
	}{
		{-1, protoTCP},
		{0, protoTCP},
		{1, protoUDP},
		{2, protoTCP},
	}
	for _, tt := range tests {
		if got := protocolFromIndex(tt.idx); got != tt.want {
			t.Errorf("protocolFromIndex(%d) = %v, want %v", tt.idx, got, tt.want)
		}
	}
}

func TestPortScanModelEnsureTarget(t *testing.T) {
	m := newPortScanModel()
	session := m.Reset("192.168.1.0/24", 502, protoTCP)
	m.Finish(session, 1, portRefused, 2)
	if got := m.EnsureTarget("192.168.1.0/24", 502, protoTCP); got != session {
		t.Fatalf("same target session = %d, want %d", got, session)
	}
	if got := m.Host(1).State; got != portRefused {
		t.Fatalf("same target cleared result: %v", got)
	}
	next := m.EnsureTarget("192.168.1.0/24", 443, protoTCP)
	if next == session {
		t.Fatal("new port did not start a new session")
	}
	if got := m.Host(1).State; got != portUnscanned {
		t.Fatalf("new target state = %v, want unscanned", got)
	}
}

type fakeTimeoutError struct{}

func (fakeTimeoutError) Error() string   { return "timeout" }
func (fakeTimeoutError) Timeout() bool   { return true }
func (fakeTimeoutError) Temporary() bool { return true }

func TestClassifyPortDialError(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name string
		ctx  context.Context
		err  error
		want portScanState
	}{
		{"open", context.Background(), nil, portOpen},
		{"cancelled", cancelled, errors.New("dial stopped"), portCancelled},
		{"refused", context.Background(), syscall.ECONNREFUSED, portRefused},
		{"windows refused", context.Background(), wsaEconnRefused, portRefused},
		{"unreachable", context.Background(), syscall.EHOSTUNREACH, portTimeout},
		{"windows unreachable", context.Background(), wsaEhostUnreach, portTimeout},
		{"deadline", context.Background(), os.ErrDeadlineExceeded, portTimeout},
		{"net timeout", context.Background(), fakeTimeoutError{}, portTimeout},
		{"other", context.Background(), errors.New("boom"), portError},
	}
	for _, tc := range tests {
		if got := classifyPortDialError(tc.ctx, tc.err); got != tc.want {
			t.Errorf("%s: classify = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPortScanLocalListenerAndRefusal(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := uint16(ln.Addr().(*net.TCPAddr).Port)
	cfg := portScanConfig{Workers: 1, Timeout: 200 * time.Millisecond}

	openModel := newPortScanModel()
	session := openModel.Reset("127.0.0.0/24", port, protoTCP)
	scanPorts(context.Background(), [4]byte{127, 0, 0, 0}, port, session, cfg, nil, openModel, []int{1}, nil)
	if got := openModel.Host(1).State; got != portOpen {
		t.Fatalf("local listener state = %v, want Open", got)
	}
	_ = ln.Close()

	refusedModel := newPortScanModel()
	session = refusedModel.Reset("127.0.0.0/24", port, protoTCP)
	scanPorts(context.Background(), [4]byte{127, 0, 0, 0}, port, session, cfg, nil, refusedModel, []int{1}, nil)
	if got := refusedModel.Host(1).State; got != portRefused {
		t.Fatalf("closed local port state = %v, want Refused", got)
	}
}

func TestPortScanTimeoutState(t *testing.T) {
	dial := func(context.Context, string, string) (net.Conn, error) {
		return nil, fakeTimeoutError{}
	}
	m := newPortScanModel()
	session := m.Reset("192.168.1.0/24", 502, protoTCP)
	scanPorts(context.Background(), [4]byte{192, 168, 1, 0}, 502, session,
		portScanConfig{Workers: 1, Timeout: time.Second}, dial, m, []int{1}, nil)
	if got := m.Host(1).State; got != portTimeout {
		t.Fatalf("timeout state = %v, want Timeout/unreachable", got)
	}
}

func TestScanPortsConcurrencyBound(t *testing.T) {
	var active, maximum int32
	dial := func(context.Context, string, string) (net.Conn, error) {
		n := atomic.AddInt32(&active, 1)
		for {
			old := atomic.LoadInt32(&maximum)
			if n <= old || atomic.CompareAndSwapInt32(&maximum, old, n) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
		atomic.AddInt32(&active, -1)
		return nil, syscall.ECONNREFUSED
	}
	targets := make([]int, 32)
	for i := range targets {
		targets[i] = i + 1
	}
	m := newPortScanModel()
	session := m.Reset("192.168.1.0/24", 502, protoTCP)
	scanPorts(context.Background(), [4]byte{192, 168, 1, 0}, 502, session,
		portScanConfig{Workers: 4, Timeout: time.Second}, dial, m, targets, nil)
	if maximum > 4 {
		t.Fatalf("maximum concurrency = %d, want <= 4", maximum)
	}
	if maximum < 2 {
		t.Fatalf("scan did not run concurrently: max = %d", maximum)
	}
	if got := m.Snapshot().Counts.Refused; got != len(targets) {
		t.Fatalf("refused = %d, want %d", got, len(targets))
	}
}

func TestScanPortsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	var once sync.Once
	dial := func(ctx context.Context, _, _ string) (net.Conn, error) {
		once.Do(func() { close(started) })
		<-ctx.Done()
		return nil, ctx.Err()
	}
	m := newPortScanModel()
	session := m.Reset("192.168.1.0/24", 502, protoTCP)
	done := make(chan struct{})
	go func() {
		defer close(done)
		scanPorts(ctx, [4]byte{192, 168, 1, 0}, 502, session,
			portScanConfig{Workers: 4, Timeout: time.Second}, dial, m, portScanTargets(), nil)
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("scan did not start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cancelled scan did not stop promptly")
	}
	snap := m.Snapshot()
	if snap.Counts.Done != hostLast || snap.Counts.Cancelled == 0 || snap.Counts.Scanning != 0 || snap.Counts.Unscanned() != 0 {
		t.Fatalf("cancelled counts = %+v", snap.Counts)
	}
}

func TestScanPortsRejectsStaleSession(t *testing.T) {
	dial := func(context.Context, string, string) (net.Conn, error) {
		t.Fatal("stale scan called dial")
		return nil, nil
	}
	m := newPortScanModel()
	old := m.Reset("192.168.1.0/24", 502, protoTCP)
	m.Reset("192.168.1.0/24", 443, protoTCP)
	scanPorts(context.Background(), [4]byte{192, 168, 1, 0}, 502, old,
		portScanConfig{Workers: 1, Timeout: time.Second}, dial, m, []int{1}, nil)
	if got := m.Host(1).State; got != portUnscanned {
		t.Fatalf("stale scan wrote state %v", got)
	}
}

func TestScanPortsProgressOnce(t *testing.T) {
	var progress int32
	dial := func(context.Context, string, string) (net.Conn, error) {
		return nil, syscall.ECONNREFUSED
	}
	m := newPortScanModel()
	session := m.Reset("192.168.1.0/24", 502, protoTCP)
	targets := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	scanPorts(context.Background(), [4]byte{192, 168, 1, 0}, 502, session,
		portScanConfig{Workers: 4, Timeout: time.Second}, dial, m, targets,
		func() { atomic.AddInt32(&progress, 1) })
	if got := atomic.LoadInt32(&progress); got != int32(len(targets)) {
		t.Fatalf("progress callbacks = %d, want %d", got, len(targets))
	}
	if got := m.Snapshot().Counts.Done; got != len(targets) {
		t.Fatalf("done = %d, want %d", got, len(targets))
	}
}

func TestPortScanStateIsolatedFromICMP(t *testing.T) {
	sm := newSubnetModel()
	r := sm.Commit("192.168.1.0/24")
	sm.Observe(r.Session, 5, true, true, 7)

	pm := newPortScanModel()
	session := pm.Reset("192.168.1.0/24", 502, protoTCP)
	pm.Begin(session, 5)
	pm.Finish(session, 5, portOpen, 3)

	host := sm.Host(5)
	if host.state != stateResponding || !host.promoted || host.rttMS != 7 {
		t.Fatalf("ICMP record changed by TCP scan: %+v", host)
	}
	if got := sm.Host(6).state; got != stateUnscanned {
		t.Fatalf("ICMP host 6 changed: %v", got)
	}
	if got := pm.Host(5).State; got != portOpen {
		t.Fatalf("TCP host 5 = %v, want Open", got)
	}
}

func TestProModeDefaultsAndVisibility(t *testing.T) {
	if proPortDefault != 502 {
		t.Fatalf("default port = %d, want 502", proPortDefault)
	}
	if p, err := parsePort("502"); err != nil || p != 502 {
		t.Fatalf("parsePort(502) = %d, %v", p, err)
	}
	if advancedControlsVisible(false) {
		t.Fatal("advanced controls visible when Pro Mode is off")
	}
	if !advancedControlsVisible(true) {
		t.Fatal("advanced controls hidden when Pro Mode is on")
	}
	if got := proModeClientHeight(false); got != clientHeight {
		t.Fatalf("off height = %d, want %d", got, clientHeight)
	}
	if got := proModeClientHeight(true); got != clientHeight+proModeExtraHeight {
		t.Fatalf("on height = %d, want %d", got, clientHeight+proModeExtraHeight)
	}
	if portLegendTop() <= gridY+gridRows*cellHeight {
		t.Fatalf("legend top %d overlaps grid", portLegendTop())
	}
	for _, scale := range []float64{1, 1.25, 1.5, 2} {
		if layoutPx(portLegendTop(), scale)+layoutPx(20, scale) > layoutPx(proModeClientHeight(true), scale) {
			t.Fatalf("scale %.2f legend overflows Pro Mode client height", scale)
		}
	}
	var proMode bool
	if proMode {
		t.Fatal("zero-value Pro Mode is not off")
	}
}

// The Windows field failure was missing WM_COMMAND and custom-message
// dispatch, which pure state tests cannot observe. This guard pins the wiring;
// actual Win32 event delivery still requires the native GUI checklist.
func TestProModeWindowDispatchWiring(t *testing.T) {
	src, err := os.ReadFile("main_windows.go")
	if err != nil {
		t.Fatalf("read main_windows.go: %v", err)
	}
	for _, want := range []string{
		"case idProMode:",
		"case idPortScan:",
		"case idProPort:",
		"case idProProto:",
		"cbnSelChange",
		"case wmPortScanProgress:",
		"case wmPortScanDone:",
		`stopPortScan("Port scan stopped")`,
		"if proMode || !monitoring {",
	} {
		if !strings.Contains(string(src), want) {
			t.Fatalf("main_windows.go is missing Pro Mode dispatch: %q", want)
		}
	}
}

func TestProModeViewTransition(t *testing.T) {
	offView := proModeViewFor(false)
	if offView.Active || offView.AdvancedVisible || !offView.PingEnabled || offView.ClientHeight != clientHeight {
		t.Fatalf("off view = %+v", offView)
	}
	onView := proModeViewFor(true)
	if !onView.Active || !onView.AdvancedVisible || onView.PingEnabled || onView.ClientHeight != clientHeight+proModeExtraHeight {
		t.Fatalf("on view = %+v", onView)
	}
}

func TestPortStatesUseDistinctColours(t *testing.T) {
	states := []portScanState{portUnscanned, portScanning, portOpen, portRefused, portOpenFiltered, portTimeout, portCancelled, portError}
	seen := make(map[uintptr]portScanState, len(states))
	for _, st := range states {
		c := portStateColor(st)
		if prev, ok := seen[c]; ok {
			t.Fatalf("states %v and %v share colour %#x", prev, st, c)
		}
		seen[c] = st
	}
}

func TestPortLegendAndHoverText(t *testing.T) {
	if len(portLegendItemsFor(protoTCP)) == 0 {
		t.Fatal("empty TCP port legend")
	}
	if len(portLegendItemsFor(protoUDP)) == 0 {
		t.Fatal("empty UDP port legend")
	}
	udpScanning := false
	for _, item := range portLegendItemsFor(protoUDP) {
		if item.State == portOpenFiltered && item.Label != "Open/Filtered" {
			t.Fatalf("UDP ambiguity label = %q", item.Label)
		}
		if item.State == portScanning {
			udpScanning = true
		}
		if item.State.String() == "Closed" || item.Label == "Closed" {
			t.Fatalf("UDP legend must not call a timeout/refusal closed: %+v", item)
		}
	}
	if !udpScanning {
		t.Fatal("UDP legend does not explain the Scanning colour")
	}
	for _, item := range portLegendItemsFor(protoTCP) {
		if item.Label == "" {
			t.Fatalf("empty legend label for %v", item.State)
		}
		if item.State.String() == "Closed" || item.Label == "Closed" {
			t.Fatalf("legend must not call a timeout/refusal closed: %+v", item)
		}
	}
	status := formatPortStatus("192.168.1.0/24", 10, 502, protoTCP, portScanResult{State: portOpen, LatencyMS: 12})
	for _, want := range []string{"192.168.1.0/24", "Host .10", "TCP 502", "Open", "12 ms"} {
		if !strings.Contains(status, want) {
			t.Fatalf("hover status %q missing %q", status, want)
		}
	}
	if got := formatPortStatus("192.168.1.0/24", 10, 502, protoTCP, portScanResult{State: portTimeout}); strings.Contains(got, "Closed") {
		t.Fatalf("timeout hover claims closed: %q", got)
	}
	udpStatus := formatPortStatus("192.168.1.0/24", 10, 502, protoUDP, portScanResult{State: portOpenFiltered})
	for _, want := range []string{"UDP 502", "Open/Filtered"} {
		if !strings.Contains(udpStatus, want) {
			t.Fatalf("UDP hover %q missing %q", udpStatus, want)
		}
	}
	udpCounts := formatPortCounts(protoUDP, portScanCounts{OpenFiltered: 2})
	for _, want := range []string{"Open/Filtered 2", "Unscanned"} {
		if !strings.Contains(udpCounts, want) {
			t.Fatalf("UDP counts %q missing %q", udpCounts, want)
		}
	}
}
