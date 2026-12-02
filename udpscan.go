package main

import (
	"context"
	"errors"
	"net"
	"os"
	"strconv"
	"syscall"
	"time"
)

// Windows reports an ICMP port-unreachable for a connected UDP socket as
// WSAECONNRESET on the next receive. WSAECONNREFUSED is also accepted.
const wsaEconnReset = syscall.Errno(10054)

func scanUDPPortSubnet(ctx context.Context, base [4]byte, port uint16, session uint64, cfg portScanConfig, model *portScanModel, onProgress func()) {
	scanUDPPorts(ctx, base, port, session, cfg, model, portScanTargets(), onProgress)
}

func scanUDPPorts(ctx context.Context, base [4]byte, port uint16, session uint64, cfg portScanConfig, model *portScanModel, targets []int, onProgress func()) {
	cfg = cfg.normalized()
	runPortScanPool(ctx, session, cfg, model, targets, onProgress, func(ctx context.Context, i int) portScanState {
		return probeUDP(ctx, base, port, cfg, i)
	})
}

// probeUDP sends one empty datagram. A UDP send is never proof of an open
// service: only a received datagram is Open. Silence after the deadline is
// Open/Filtered, and an ICMP port-unreachable is Refused.
func probeUDP(ctx context.Context, base [4]byte, port uint16, cfg portScanConfig, i int) portScanState {
	addr := net.JoinHostPort(net.IPv4(base[0], base[1], base[2], byte(i)).String(), strconv.Itoa(int(port)))
	d := net.Dialer{Timeout: cfg.Timeout}
	conn, err := d.DialContext(ctx, "udp", addr)
	if err != nil {
		return classifyUDPWriteError(ctx, err)
	}
	defer conn.Close()

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-stop:
		}
	}()

	deadline := time.Now().Add(cfg.Timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetWriteDeadline(deadline)
	_ = conn.SetReadDeadline(deadline)

	if _, err := conn.Write([]byte{}); err != nil {
		return classifyUDPWriteError(ctx, err)
	}
	var reply [1]byte
	if _, err := conn.Read(reply[:]); err != nil {
		return classifyUDPReadError(ctx, err)
	}
	return portOpen
}

func classifyUDPReadError(ctx context.Context, err error) portScanState {
	if err == nil {
		return portOpen
	}
	if ctx != nil && ctx.Err() != nil {
		return portCancelled
	}
	if isUDPRefusal(err) {
		return portRefused
	}
	if isUDPTimeout(err) {
		return portOpenFiltered
	}
	return portError
}

func classifyUDPWriteError(ctx context.Context, err error) portScanState {
	if err == nil {
		return portOpen
	}
	if ctx != nil && ctx.Err() != nil {
		return portCancelled
	}
	if isUDPRefusal(err) {
		return portRefused
	}
	if isUDPTimeout(err) {
		return portTimeout
	}
	return portError
}

func isUDPRefusal(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, wsaEconnRefused) || errors.Is(err, wsaEconnReset)
}

func isUDPTimeout(err error) bool {
	if errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, syscall.ETIMEDOUT) || errors.Is(err, wsaEtimedOut) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}
