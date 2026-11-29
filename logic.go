package main

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
)

// Application identity. Versioning is integer-only: v4.
const (
	appName        = "LAN Monitor"
	appVersion     = 4
	projectURL     = "https://github.com/tamzrod/lanmonitor"
	aboutQuote     = "Gwapong Pilipino Taas Noo Kahit Kanino!"
	supportMessage = "This software is completely free. If you find it useful, consider supporting its development."
)

// Host map bounds of the default /24. Larger subnets derive their bounds from
// the committed netSpec, so no code assumes a 254-address map any more.
const (
	hostFirst = 1
	hostLast  = 254
)

// Monitoring cadence and probe settings.
const (
	defaultPingTimeoutMS = 500
	pingPayloadSize      = 32

	// discoveryIntervalMS is the period of the periodic discovery sweep that
	// runs while monitoring is enabled.
	discoveryIntervalMS = 15000
	// activeIntervalMS is the period of the probe round sent to promoted hosts.
	activeIntervalMS = 1000
	// demotionMisses is the number of consecutive discovery sweeps a promoted
	// host may miss before it stops being polled actively.
	demotionMisses = 2
)

// Context menu command IDs. They stay clear of the main window control IDs.
const (
	ctxHTTP = 100 + iota
	ctxHTTPS
	ctxSSH
	ctxTelnet
	ctxRDP
	ctxSMB
	ctxCustomPort
	ctxContinuousPing
	ctxCopyIP
)

var (
	errInvalidIP     = errors.New("enter a valid IPv4 address")
	errInvalidPort   = errors.New("enter a port between 1 and 65535")
	errInvalidScheme = errors.New("choose HTTP, HTTPS or SSH")
	errUnknownAction = errors.New("unknown client action")
)

// clientAction identifies one entry of the IP cell context menu.
type clientAction int

const (
	actionHTTP clientAction = iota
	actionHTTPS
	actionSSH
	actionTelnet
	actionRDP
	actionSMB
	actionCustomPort
	actionContinuousPing
	actionCopyIP
)

func (a clientAction) String() string {
	switch a {
	case actionHTTP:
		return "HTTP"
	case actionHTTPS:
		return "HTTPS"
	case actionSSH:
		return "SSH"
	case actionTelnet:
		return "Telnet"
	case actionRDP:
		return "RDP"
	case actionSMB:
		return "SMB"
	case actionCustomPort:
		return "Custom Port"
	case actionContinuousPing:
		return "Continuous Ping"
	case actionCopyIP:
		return "Copy IP Address"
	default:
		return "Client"
	}
}

type contextMenuItem struct {
	ID     int
	Label  string
	Action clientAction
}

// contextMenuItems is the complete right-click menu for a valid IP cell. The
// order is the order shown to the user.
var contextMenuItems = []contextMenuItem{
	{ctxHTTP, "HTTP", actionHTTP},
	{ctxHTTPS, "HTTPS", actionHTTPS},
	{ctxSSH, "SSH", actionSSH},
	{ctxTelnet, "Telnet", actionTelnet},
	{ctxRDP, "RDP", actionRDP},
	{ctxSMB, "SMB", actionSMB},
	{ctxCustomPort, "Custom Port", actionCustomPort},
	{ctxContinuousPing, "Continuous Ping", actionContinuousPing},
	{ctxCopyIP, "Copy IP Address", actionCopyIP},
}

func contextAction(id int) (clientAction, bool) {
	for _, item := range contextMenuItems {
		if item.ID == id {
			return item.Action, true
		}
	}
	return 0, false
}

// launchKind tells the Windows layer how to start a prepared command.
type launchKind int

const (
	launchShell launchKind = iota
	launchProcess
	launchClipboard
)

// command is a validated client invocation. Args are passed to the executable
// one by one; no shell is involved.
type command struct {
	Kind       launchKind
	Target     string
	Args       []string
	NewConsole bool
}

// customPort is the user's choice in the Custom Port dialog.
type customPort struct {
	Scheme string
	Port   uint16
}

// hostState is the per-address state shown in the IP map. The states are
// distinct so a local execution error can never be mistaken for an offline
// device and a pending request is never reported as a completed result.
type hostState int

const (
	stateUnscanned hostState = iota
	stateInProgress
	stateResponding
	stateLost
	stateNoResponse
	stateSuspect
	stateError
)

func (s hostState) String() string {
	switch s {
	case stateInProgress:
		return "Scanning"
	case stateResponding:
		return "Responding"
	case stateLost:
		return "Lost response"
	case stateNoResponse:
		return "No response"
	case stateSuspect:
		return "Suspect"
	case stateError:
		return "Local error"
	default:
		return "Not scanned"
	}
}

// stateColor returns the COLORREF (0x00BBGGRR) of a cell.
// statePriority ranks states for aggregation. Losing a device outranks a
// healthy neighbour in the same aggregated pixel.
func statePriority(s hostState) int {
	switch s {
	case stateLost:
		return 7
	case stateSuspect:
		return 6
	case stateError:
		return 5
	case stateResponding:
		return 4
	case stateInProgress:
		return 3
	case stateNoResponse:
		return 2
	case stateUnscanned:
		return 1
	}
	return 0
}

// dibColor converts a COLORREF into the BGRA word a 32-bit DIB section expects.
func dibColor(c uintptr) uint32 {
	r := uint32(c & 0xff)
	g := uint32((c >> 8) & 0xff)
	b := uint32((c >> 16) & 0xff)
	return 0xFF000000 | r<<16 | g<<8 | b
}

func stateColor(s hostState) uintptr {
	switch s {
	case stateResponding:
		return 0x00459520 // green
	case stateLost:
		return 0x004040D0 // red
	case stateNoResponse:
		return 0x00606060 // dark grey
	case stateSuspect:
		return 0x000099DD // orange
	case stateInProgress:
		return 0x00C08030 // blue
	case stateError:
		return 0x00A030B0 // purple
	default:
		return 0x00AAAAAA // light grey
	}
}

// hostStateColors is the palette in state order, used for brush caching and for
// the minimap bitmap.
var hostStateColors = [...]uintptr{
	stateUnscanned:  stateColor(stateUnscanned),
	stateInProgress: stateColor(stateInProgress),
	stateResponding: stateColor(stateResponding),
	stateLost:       stateColor(stateLost),
	stateNoResponse: stateColor(stateNoResponse),
	stateSuspect:    stateColor(stateSuspect),
	stateError:      stateColor(stateError),
}

// hostRecord is the monitoring state of one address. pending is set while a
// request for the address is in flight so it can be displayed as "Scanning".
type hostRecord struct {
	state    hostState
	rttMS    uint32
	seen     bool
	promoted bool
	misses   uint8
	pending  bool
}

// observe applies one probe result.
//
// discovery distinguishes a result from the periodic full sweep from a 1 s
// active probe of an already promoted host. A discovery reply promotes the host
// and clears its miss counter. A promoted host that misses demotionMisses
// consecutive discovery sweeps is demoted, so it is no longer polled actively
// until a sweep finds it again. Active misses only change the displayed state: a
// single lost echo on a busy link is not evidence that a host has gone away.
func (h *hostRecord) observe(discovery, responded bool, rttMS uint32) {
	h.pending = false
	if responded {
		h.seen = true
		h.rttMS = rttMS
		h.state = stateResponding
		if discovery {
			h.promoted = true
			h.misses = 0
		}
		return
	}
	if discovery && h.promoted {
		h.misses++
		if int(h.misses) >= demotionMisses {
			h.promoted = false
			h.misses = 0
			h.state = stateLost
			return
		}
	}
	switch {
	case h.promoted:
		h.state = stateSuspect
	case h.seen:
		h.state = stateLost
	default:
		h.state = stateNoResponse
	}
}

// observeError records a local execution error. It deliberately leaves the
// promotion flag and the demotion counter alone, so an ICMP handle failure is
// never reported as a device failure.
func (h *hostRecord) observeError() {
	h.pending = false
	// A local execution error says nothing about a promoted device: keep its
	// last confirmed state so a broken probe path cannot look like an outage.
	if h.promoted {
		return
	}
	h.state = stateError
}

// markPending shows an in-flight request without claiming a result.
func (h *hostRecord) markPending() {
	if h.state == stateUnscanned || h.state == stateNoResponse {
		h.pending = true
		h.state = stateInProgress
	}
}

// targets returns the addresses a round must probe: every usable host for a
// discovery sweep, only promoted hosts for an active round.
func targets(discovery bool, states []hostRecord) []int {
	ids := make([]int, 0, len(states)-1)
	for i := 1; i < len(states); i++ {
		if discovery || states[i].promoted {
			ids = append(ids, i)
		}
	}
	return ids
}

// hostAddr returns the address of the i-th usable host in a /24 base. It is
// kept for the /24 helpers and tests; netSpec.addr is the general form.
func hostAddr(base [4]byte, i int) [4]byte {
	return uint32ToIP(ipToUint32(base) + uint32(i))
}

// validateIPv4 returns the canonical dotted-quad form of a unicast IPv4
// address. It rejects IPv6, CIDR notation, the unspecified address, broadcast
// and multicast, so a value that passes can be passed to a client as one
// argument without quoting or shell interpolation.
func validateIPv4(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s, "/:") {
		return "", errInvalidIP
	}
	ip := net.ParseIP(s)
	if ip == nil {
		return "", errInvalidIP
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return "", errInvalidIP
	}
	if ip4[0] == 0 || ip4[0] >= 224 {
		return "", errInvalidIP
	}
	return ip4.String(), nil
}

// hostAddress returns the validated address of host i inside the given subnet.
func hostAddress(subnet string, i int) (string, error) {
	spec, err := parseSpec(subnet)
	if err != nil {
		return "", err
	}
	if i < 1 || i > spec.usable {
		return "", errInvalidIP
	}
	return validateIPv4(formatIPv4(spec.addr(i)))
}

func formatIPv4(a [4]byte) string {
	return strconv.Itoa(int(a[0])) + "." + strconv.Itoa(int(a[1])) + "." +
		strconv.Itoa(int(a[2])) + "." + strconv.Itoa(int(a[3]))
}

// parsePort accepts a decimal port in the range 1-65535.
func parsePort(s string) (uint16, error) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 5 {
		return 0, errInvalidPort
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, errInvalidPort
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 65535 {
		return 0, errInvalidPort
	}
	return uint16(n), nil
}

// normalizeScheme accepts the three protocols supported by Custom Port.
func normalizeScheme(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "http":
		return "http", nil
	case "https":
		return "https", nil
	case "ssh":
		return "ssh", nil
	}
	return "", errInvalidScheme
}

// buildClientCommand validates the address and turns one menu action into a
// concrete command. The IP address is always validated before it is placed in a
// URL or an argument list.
func buildClientCommand(action clientAction, ip string, custom customPort) (command, error) {
	addr, err := validateIPv4(ip)
	if err != nil {
		return command{}, err
	}
	switch action {
	case actionHTTP:
		return command{Kind: launchShell, Target: "http://" + addr + "/"}, nil
	case actionHTTPS:
		return command{Kind: launchShell, Target: "https://" + addr + "/"}, nil
	case actionSSH:
		return command{Kind: launchProcess, Target: "ssh.exe", Args: []string{addr}, NewConsole: true}, nil
	case actionTelnet:
		return command{Kind: launchProcess, Target: "telnet.exe", Args: []string{addr}, NewConsole: true}, nil
	case actionRDP:
		return command{Kind: launchProcess, Target: "mstsc.exe", Args: []string{"/v:" + addr}}, nil
	case actionSMB:
		return command{Kind: launchProcess, Target: "explorer.exe", Args: []string{`\\` + addr}}, nil
	case actionCustomPort:
		return buildCustomPortCommand(addr, custom.Scheme, custom.Port)
	case actionContinuousPing:
		return command{Kind: launchProcess, Target: "ping.exe", Args: []string{"-t", addr}, NewConsole: true}, nil
	case actionCopyIP:
		return command{Kind: launchClipboard, Target: addr}, nil
	}
	return command{}, errUnknownAction
}

// buildCustomPortCommand builds an HTTP, HTTPS or SSH command on a chosen port.
func buildCustomPortCommand(ip, scheme string, port uint16) (command, error) {
	addr, err := validateIPv4(ip)
	if err != nil {
		return command{}, err
	}
	if port < 1 {
		return command{}, errInvalidPort
	}
	scheme, err = normalizeScheme(scheme)
	if err != nil {
		return command{}, err
	}
	p := strconv.FormatUint(uint64(port), 10)
	switch scheme {
	case "http":
		return command{Kind: launchShell, Target: "http://" + addr + ":" + p + "/"}, nil
	case "https":
		return command{Kind: launchShell, Target: "https://" + addr + ":" + p + "/"}, nil
	case "ssh":
		return command{Kind: launchProcess, Target: "ssh.exe", Args: []string{"-p", p, addr}, NewConsole: true}, nil
	}
	return command{}, errInvalidScheme
}

// unavailableMessage is shown when the requested client cannot be started.
func unavailableMessage(action clientAction) string {
	switch action {
	case actionHTTP, actionHTTPS:
		return "No default web browser is available for this URL."
	case actionSSH:
		return "SSH client (ssh.exe) is not available on this system."
	case actionTelnet:
		return "Telnet client (telnet.exe) is not available on this system."
	case actionRDP:
		return "Remote Desktop Connection (mstsc.exe) is not available on this system."
	case actionSMB:
		return "Windows Explorer (explorer.exe) is not available on this system."
	case actionContinuousPing:
		return "ping.exe is not available on this system."
	case actionCustomPort:
		return "The selected client is not available on this system."
	case actionCopyIP:
		return "Could not copy the IP address to the clipboard."
	default:
		return action.String() + " is not available on this system."
	}
}

// windowTitle is the exact title bar text for this release.
func windowTitle() string {
	return fmt.Sprintf("%s — Version %d", appName, appVersion)
}

// formatStatus builds the hover status for one host. The full address is shown,
// which matters on subnets larger than /24 where several hosts share a last
// octet.
func formatStatus(canonical, addr string, rec hostRecord) string {
	if canonical == "" {
		canonical = "(no subnet)"
	}
	s := canonical + " | " + addr + " | " + rec.state.String()
	if rec.state == stateResponding {
		s += fmt.Sprintf(" | %d ms", rec.rttMS)
	}
	if rec.promoted {
		s += " | Promoted"
	}
	return s
}
