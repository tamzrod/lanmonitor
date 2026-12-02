package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// Pro Mode is an optional TCP connect view. It is independent of the ICMP
// host model: a TCP result never promotes, demotes or otherwise changes a ping
// record.
const (
	proPortDefault = 502

	portScanWorkers     = 32
	portScanTimeoutMS   = 750
	portScanRateMS      = 8
	proModeExtraHeight  = 30
	proLegendFontPoints = 9
)

// portScanState is the state of one address in the Pro Mode grid.
type portScanState uint8

const (
	portUnscanned portScanState = iota
	portScanning
	portOpen
	portRefused
	portTimeout
	portCancelled
	portError
)

func (s portScanState) String() string {
	switch s {
	case portScanning:
		return "Scanning"
	case portOpen:
		return "Open"
	case portRefused:
		return "Refused"
	case portTimeout:
		return "Timeout/unreachable"
	case portCancelled:
		return "Cancelled"
	case portError:
		return "Error"
	default:
		return "Not scanned"
	}
}

// portStateColor returns the COLORREF used by the Pro Mode grid and legend.
func portStateColor(s portScanState) uintptr {
	switch s {
	case portOpen:
		return 0x00459520 // green
	case portRefused:
		return 0x000099DD // orange
	case portTimeout:
		return 0x00606060 // dark grey
	case portScanning:
		return 0x00DD8840 // blue
	case portCancelled:
		return 0x00B83D7A // purple
	case portError:
		return 0x004040D0 // red
	default:
		return 0x00AAAAAA // light grey
	}
}

func portStateTextColor(s portScanState) uintptr {
	if s == portUnscanned {
		return 0x00000000
	}
	return 0x00FFFFFF
}

type portScanResult struct {
	State     portScanState
	LatencyMS uint32
}

type portScanCounts struct {
	Done      int
	Open      int
	Refused   int
	Timeout   int
	Cancelled int
	Errors    int
	Scanning  int
}

func (c portScanCounts) Unscanned() int {
	n := hostLast - c.Done - c.Scanning
	if n < 0 {
		return 0
	}
	return n
}

type portScanSnapshot struct {
	Canonical string
	Port      uint16
	Session   uint64
	Results   [hostLast + 1]portScanResult
	Counts    portScanCounts
}

// portScanModel owns the TCP results. It is deliberately separate from
// subnetModel so ICMP state and promotion are never touched by Pro Mode.
type portScanModel struct {
	mu        sync.Mutex
	canonical string
	port      uint16
	session   uint64
	results   [hostLast + 1]portScanResult
	counts    portScanCounts
}

func newPortScanModel() *portScanModel { return &portScanModel{} }

func (m *portScanModel) resetLocked(canonical string, port uint16) uint64 {
	m.session++
	m.canonical = canonical
	m.port = port
	m.results = [hostLast + 1]portScanResult{}
	m.counts = portScanCounts{}
	return m.session
}

// Reset starts a new TCP target/session and clears every result.
func (m *portScanModel) Reset(canonical string, port uint16) uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.resetLocked(canonical, port)
}

// EnsureTarget resets only when the requested canonical subnet or port differs.
func (m *portScanModel) EnsureTarget(canonical string, port uint16) uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.canonical == canonical && m.port == port {
		return m.session
	}
	return m.resetLocked(canonical, port)
}

func (m *portScanModel) Session() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.session
}

func (m *portScanModel) Target() (string, uint16, uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.canonical, m.port, m.session
}

// Begin marks one address as scanning. It refuses a stale session or an
// address that already has a terminal result.
func (m *portScanModel) Begin(session uint64, i int) bool {
	if i < hostFirst || i > hostLast {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if session != m.session || m.canonical == "" {
		return false
	}
	r := &m.results[i]
	if r.State != portUnscanned {
		return false
	}
	r.State = portScanning
	m.counts.Scanning++
	return true
}

// Finish records one terminal result once. A stale session, a duplicate finish
// or a non-terminal state is rejected.
func (m *portScanModel) Finish(session uint64, i int, state portScanState, latencyMS uint32) bool {
	if i < hostFirst || i > hostLast || !terminalPortState(state) {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if session != m.session {
		return false
	}
	r := &m.results[i]
	if r.State != portUnscanned && r.State != portScanning {
		return false
	}
	if r.State == portScanning {
		m.counts.Scanning--
	}
	r.State = state
	r.LatencyMS = latencyMS
	m.counts.Done++
	switch state {
	case portOpen:
		m.counts.Open++
	case portRefused:
		m.counts.Refused++
	case portTimeout:
		m.counts.Timeout++
	case portCancelled:
		m.counts.Cancelled++
	case portError:
		m.counts.Errors++
	}
	return true
}

// Cancel marks every non-terminal address as Cancelled and advances the session
// so in-flight results from the old scan are rejected.
func (m *portScanModel) Cancel(session uint64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if session != m.session {
		return false
	}
	for i := hostFirst; i <= hostLast; i++ {
		r := &m.results[i]
		if r.State != portUnscanned && r.State != portScanning {
			continue
		}
		if r.State == portScanning {
			m.counts.Scanning--
		}
		r.State = portCancelled
		r.LatencyMS = 0
		m.counts.Done++
		m.counts.Cancelled++
	}
	m.session++
	return true
}

func (m *portScanModel) Snapshot() portScanSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return portScanSnapshot{
		Canonical: m.canonical,
		Port:      m.port,
		Session:   m.session,
		Results:   m.results,
		Counts:    m.counts,
	}
}

func (m *portScanModel) Host(i int) portScanResult {
	if i < hostFirst || i > hostLast {
		return portScanResult{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.results[i]
}

func terminalPortState(s portScanState) bool {
	switch s {
	case portOpen, portRefused, portTimeout, portCancelled, portError:
		return true
	default:
		return false
	}
}

func portScanTargets() []int {
	ids := make([]int, 0, hostLast)
	for i := hostFirst; i <= hostLast; i++ {
		ids = append(ids, i)
	}
	return ids
}

type portScanConfig struct {
	Workers int
	Timeout time.Duration
	Rate    time.Duration
}

func defaultPortScanConfig() portScanConfig {
	return portScanConfig{
		Workers: portScanWorkers,
		Timeout: portScanTimeoutMS * time.Millisecond,
		Rate:    portScanRateMS * time.Millisecond,
	}
}

func (c portScanConfig) normalized() portScanConfig {
	if c.Workers < 1 {
		c.Workers = 1
	}
	if c.Timeout <= 0 {
		c.Timeout = portScanTimeoutMS * time.Millisecond
	}
	if c.Rate < 0 {
		c.Rate = 0
	}
	return c
}

// Windows returns WSA error numbers from a failed connect. syscall's ECONNREFUSED
// and EHOSTUNREACH constants are invented application values on Windows, so the
// WSA values are checked explicitly as well.
const (
	wsaEconnRefused = syscall.Errno(10061)
	wsaEhostUnreach = syscall.Errno(10065)
	wsaEnetUnreach  = syscall.Errno(10051)
	wsaEtimedOut    = syscall.Errno(10060)
)

type portDialFunc func(ctx context.Context, network, address string) (net.Conn, error)

func defaultPortDial(cfg portScanConfig) portDialFunc {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		d := net.Dialer{Timeout: cfg.Timeout}
		return d.DialContext(ctx, network, address)
	}
}

// classifyPortDialError maps a connect outcome to the Pro Mode state. A timeout
// is reported as Timeout/unreachable, never as "closed".
func classifyPortDialError(ctx context.Context, err error) portScanState {
	if err == nil {
		return portOpen
	}
	if ctx != nil && ctx.Err() != nil {
		return portCancelled
	}
	if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, wsaEconnRefused) {
		return portRefused
	}
	if errors.Is(err, syscall.EHOSTUNREACH) || errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.ETIMEDOUT) ||
		errors.Is(err, wsaEhostUnreach) || errors.Is(err, wsaEnetUnreach) || errors.Is(err, wsaEtimedOut) {
		return portTimeout
	}
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return portTimeout
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return portTimeout
	}
	return portError
}

// scanPorts runs the bounded connect scan over the supplied usable-host
// indices. scanPortSubnet supplies the normal .1-.254 target list.
func scanPorts(ctx context.Context, base [4]byte, port uint16, session uint64, cfg portScanConfig, dial portDialFunc, model *portScanModel, targets []int, onProgress func()) {
	if model == nil || model.Session() != session {
		return
	}
	cfg = cfg.normalized()
	if dial == nil {
		dial = defaultPortDial(cfg)
	}

	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < cfg.Workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				scanPortTarget(ctx, base, port, session, cfg, dial, model, i, onProgress)
			}
		}()
	}

	var ticker *time.Ticker
	if cfg.Rate > 0 {
		ticker = time.NewTicker(cfg.Rate)
		defer ticker.Stop()
	}

enqueue:
	for _, i := range targets {
		if ctx.Err() != nil {
			break
		}
		if ticker != nil {
			select {
			case <-ctx.Done():
				break enqueue
			case <-ticker.C:
			}
		}
		select {
		case jobs <- i:
		case <-ctx.Done():
			break enqueue
		}
	}
	close(jobs)
	wg.Wait()
	if ctx.Err() != nil {
		model.Cancel(session)
	}
}

func scanPortSubnet(ctx context.Context, base [4]byte, port uint16, session uint64, cfg portScanConfig, dial portDialFunc, model *portScanModel, onProgress func()) {
	scanPorts(ctx, base, port, session, cfg, dial, model, portScanTargets(), onProgress)
}

func scanPortTarget(ctx context.Context, base [4]byte, port uint16, session uint64, cfg portScanConfig, dial portDialFunc, model *portScanModel, i int, onProgress func()) {
	if i < hostFirst || i > hostLast || ctx.Err() != nil {
		return
	}
	if !model.Begin(session, i) {
		return
	}
	addr := net.JoinHostPort(net.IPv4(base[0], base[1], base[2], byte(i)).String(), strconv.Itoa(int(port)))
	start := time.Now()
	conn, err := dial(ctx, "tcp", addr)
	latency := uint32(time.Since(start).Milliseconds())
	if conn != nil {
		_ = conn.Close()
	}
	state := classifyPortDialError(ctx, err)
	if model.Finish(session, i, state, latency) && onProgress != nil {
		onProgress()
	}
}

func formatPortStatus(canonical string, i int, port uint16, r portScanResult) string {
	if canonical == "" {
		canonical = "(no subnet)"
	}
	s := fmt.Sprintf("%s | Host .%d | TCP %d | %s", canonical, i, port, r.State)
	if r.LatencyMS > 0 {
		s += fmt.Sprintf(" | %d ms", r.LatencyMS)
	}
	return s
}

func formatPortCounts(c portScanCounts) string {
	return fmt.Sprintf("Open %d | Refused %d | Timeout %d | Cancelled %d | Error %d | Unscanned %d",
		c.Open, c.Refused, c.Timeout, c.Cancelled, c.Errors, c.Unscanned())
}

type portLegendItem struct {
	Label string
	State portScanState
}

var portLegendItems = []portLegendItem{
	{"Open", portOpen},
	{"Refused", portRefused},
	{"Timeout", portTimeout},
	{"Unscanned", portUnscanned},
	{"Scanning", portScanning},
	{"Cancelled", portCancelled},
	{"Error", portError},
}

func portLegendTop() int {
	return gridY + gridRows*cellHeight + 8
}

func layoutPx(v int, scale float64) int {
	return int(math.Round(float64(v) * scale))
}

func proModeClientHeight(on bool) int {
	if on {
		return clientHeight + proModeExtraHeight
	}
	return clientHeight
}

// proModeView is the pure part of the Pro Mode on/off transition. The Win32
// handler applies these values to the existing controls.
type proModeView struct {
	Active          bool
	AdvancedVisible bool
	PingEnabled     bool
	ClientHeight    int
}

func proModeViewFor(on bool) proModeView {
	return proModeView{
		Active:          on,
		AdvancedVisible: on,
		PingEnabled:     !on,
		ClientHeight:    proModeClientHeight(on),
	}
}

func advancedControlsVisible(on bool) bool { return proModeViewFor(on).AdvancedVisible }
