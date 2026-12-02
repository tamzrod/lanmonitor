package main

import (
	"context"
	"errors"
	"net"
	"os"
	"syscall"
	"testing"
	"time"
)

func listenLocalUDP(t *testing.T) (*net.UDPConn, uint16) {
	t.Helper()
	pc, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("listen udp: %v", err)
	}
	return pc, uint16(pc.LocalAddr().(*net.UDPAddr).Port)
}

func TestUDPResponderConfirmsOpen(t *testing.T) {
	pc, port := listenLocalUDP(t)
	defer pc.Close()
	received := make(chan int, 1)
	go func() {
		var buf [8]byte
		n, addr, err := pc.ReadFromUDP(buf[:])
		if err != nil {
			return
		}
		received <- n
		_, _ = pc.WriteToUDP([]byte("reply"), addr)
	}()

	m := newPortScanModel()
	session := m.Reset("127.0.0.0/24", port, protoUDP)
	cfg := portScanConfig{Workers: 1, Timeout: 500 * time.Millisecond}
	scanUDPPorts(context.Background(), [4]byte{127, 0, 0, 0}, port, session, cfg, m, []int{1}, nil)

	if got := m.Host(1).State; got != portOpen {
		t.Fatalf("UDP responder state = %v, want Open", got)
	}
	select {
	case n := <-received:
		if n != 0 {
			t.Fatalf("UDP probe payload length = %d, want empty datagram", n)
		}
	case <-time.After(time.Second):
		t.Fatal("UDP responder did not receive the probe")
	}
}

func TestUDPSilentListenerIsOpenFiltered(t *testing.T) {
	pc, port := listenLocalUDP(t)
	defer pc.Close()

	m := newPortScanModel()
	session := m.Reset("127.0.0.0/24", port, protoUDP)
	cfg := portScanConfig{Workers: 1, Timeout: 100 * time.Millisecond}
	scanUDPPorts(context.Background(), [4]byte{127, 0, 0, 0}, port, session, cfg, m, []int{1}, nil)

	if got := m.Host(1).State; got != portOpenFiltered {
		t.Fatalf("silent UDP listener state = %v, want Open/Filtered", got)
	}
}

func TestUDPUnusedPortIsNotOpen(t *testing.T) {
	pc, port := listenLocalUDP(t)
	pc.Close()

	m := newPortScanModel()
	session := m.Reset("127.0.0.0/24", port, protoUDP)
	cfg := portScanConfig{Workers: 1, Timeout: 200 * time.Millisecond}
	scanUDPPorts(context.Background(), [4]byte{127, 0, 0, 0}, port, session, cfg, m, []int{1}, nil)

	got := m.Host(1).State
	if got != portRefused && got != portOpenFiltered {
		t.Fatalf("unused UDP port state = %v, want Refused or Open/Filtered", got)
	}
	t.Logf("unused UDP port classified as %v (platform-dependent ICMP delivery)", got)
}

func TestScanUDPRejectsStaleSession(t *testing.T) {
	m := newPortScanModel()
	old := m.Reset("127.0.0.0/24", 9, protoUDP)
	m.Reset("127.0.0.0/24", 9, protoTCP)
	scanUDPPorts(context.Background(), [4]byte{127, 0, 0, 0}, 9, old,
		portScanConfig{Workers: 1, Timeout: 10 * time.Millisecond}, m, []int{1}, nil)
	if got := m.Host(1).State; got != portUnscanned {
		t.Fatalf("stale UDP scan changed new session: %v", got)
	}
}

func TestUDPCancellation(t *testing.T) {
	pc, port := listenLocalUDP(t)
	defer pc.Close()

	m := newPortScanModel()
	session := m.Reset("127.0.0.0/24", port, protoUDP)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		cfg := portScanConfig{Workers: 1, Timeout: 2 * time.Second}
		scanUDPPorts(ctx, [4]byte{127, 0, 0, 0}, port, session, cfg, m, []int{1}, nil)
	}()

	deadline := time.Now().Add(time.Second)
	for m.Host(1).State != portScanning && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("UDP scan did not stop promptly")
	}
	if got := m.Host(1).State; got != portCancelled {
		t.Fatalf("cancelled UDP state = %v, want Cancelled", got)
	}
}

func TestClassifyUDPWriteError(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name string
		ctx  context.Context
		err  error
		want portScanState
	}{
		{"refused", context.Background(), syscall.ECONNREFUSED, portRefused},
		{"timeout", context.Background(), fakeTimeoutError{}, portTimeout},
		{"cancelled", cancelled, errors.New("write stopped"), portCancelled},
		{"unreachable", context.Background(), syscall.EHOSTUNREACH, portError},
	}
	for _, tt := range tests {
		if got := classifyUDPWriteError(tt.ctx, tt.err); got != tt.want {
			t.Errorf("%s = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestClassifyUDPReadError(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name string
		ctx  context.Context
		err  error
		want portScanState
	}{
		{"reply", context.Background(), nil, portOpen},
		{"cancelled", cancelled, errors.New("read stopped"), portCancelled},
		{"refused", context.Background(), syscall.ECONNREFUSED, portRefused},
		{"windows reset", context.Background(), wsaEconnReset, portRefused},
		{"timeout", context.Background(), fakeTimeoutError{}, portOpenFiltered},
		{"deadline", context.Background(), os.ErrDeadlineExceeded, portOpenFiltered},
		{"host unreachable", context.Background(), syscall.EHOSTUNREACH, portError},
	}
	for _, tt := range tests {
		if got := classifyUDPReadError(tt.ctx, tt.err); got != tt.want {
			t.Errorf("%s = %v, want %v", tt.name, got, tt.want)
		}
	}
}
