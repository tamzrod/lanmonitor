//go:build windows

package main

import (
	"encoding/binary"
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// icmpEchoReply mirrors ICMP_ECHO_REPLY, the first structure in the reply
// buffer filled by IcmpSendEcho.
type icmpEchoReply struct {
	Address   uint32
	Status    uint32
	RoundTrip uint32
	DataSize  uint16
	Reserved  uint16
	Data      uintptr
	Options   [16]byte
}

const (
	ipReqTimedOut = 11010 // IP_REQ_TIMED_OUT, the normal "no response" status
	ipSuccess     = 0
)

// icmpPinger is one IcmpCreateFile handle. A worker owns it for its whole
// lifetime, so a /16 sweep opens a bounded number of handles instead of one per
// address.
type icmpPinger struct {
	mu     sync.Mutex
	handle uintptr
}

func newPlatformPinger() (pinger, error) {
	h := call(iphlpapi, "IcmpCreateFile")
	if h == 0 || h == ^uintptr(0) {
		return nil, fmt.Errorf("IcmpCreateFile failed")
	}
	return &icmpPinger{handle: h}, nil
}

func (p *icmpPinger) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.handle != 0 {
		call(iphlpapi, "IcmpCloseHandle", p.handle)
		p.handle = 0
	}
}

// Ping sends one echo request. The address is passed as a DWORD whose memory
// layout equals the four octets, which is what IPAddr expects. The reply buffer
// holds an ICMP_ECHO_REPLY plus 8 bytes of ICMP header plus the payload.
//
// A zero return with IP_REQ_TIMED_OUT is a normal no-response result. Any other
// error is reported as a local execution error, which the model records as such
// rather than as an offline device.
func (p *icmpPinger) Ping(addr [4]byte, timeout time.Duration) (bool, uint32, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.handle == 0 {
		return false, 0, fmt.Errorf("ICMP handle is closed")
	}
	ms := uint32(timeout / time.Millisecond)
	if ms == 0 {
		ms = 1
	}
	payload := [pingPayloadSize]byte{'l', 'a', 'n', 'm', 'o', 'n'}
	var reply [128]byte
	n, lastErr := callErr(iphlpapi, "IcmpSendEcho", p.handle,
		uintptr(binary.LittleEndian.Uint32(addr[:])),
		unsafe.Pointer(&payload[0]), len(payload), uintptr(0),
		unsafe.Pointer(&reply[0]), len(reply), uintptr(ms))
	if n == 0 {
		if errno, ok := lastErr.(syscall.Errno); ok && errno != 0 && errno != ipReqTimedOut {
			return false, 0, fmt.Errorf("IcmpSendEcho: %v", errno)
		}
		return false, 0, nil
	}
	r := (*icmpEchoReply)(unsafe.Pointer(&reply[0]))
	if r.Status == ipSuccess {
		return true, r.RoundTrip, nil
	}
	if r.Status == ipReqTimedOut {
		return false, 0, nil
	}
	return false, 0, nil
}
