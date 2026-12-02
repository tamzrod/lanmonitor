package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"
)

const (
	defaultPortWorkers    = 32
	maxPortWorkers        = 64
	defaultConnectTimeout = 250 * time.Millisecond
	defaultProbeTimeout   = 400 * time.Millisecond
	defaultPortPacing     = 2 * time.Millisecond
)

// modbusPortState separates TCP reachability from Modbus confirmation.
type modbusPortState int

const (
	portStateClosed modbusPortState = iota
	portStateFiltered
	portStateUnconfirmed
	portStateConfirmed
	portStateGateway
)

func (s modbusPortState) String() string {
	switch s {
	case portStateClosed:
		return "closed"
	case portStateFiltered:
		return "filtered"
	case portStateUnconfirmed:
		return "unconfirmed"
	case portStateConfirmed:
		return "confirmed"
	case portStateGateway:
		return "gateway"
	default:
		return "unknown"
	}
}

func (s modbusPortState) confirmsModbus() bool {
	return s == portStateConfirmed || s == portStateGateway
}

type portResult struct {
	Port    int
	TCPOpen bool
	Modbus  modbusPortState
	Latency time.Duration
	Detail  string
}

type portProbe struct {
	unit byte
	fc   byte
}

// portProbeSequence is deliberately small. Port discovery must not become an
// exhaustive unit or function-code scan of every open port.
var portProbeSequence = []portProbe{
	{1, fcReadHoldingRegisters},
	{1, fcReadInputRegisters},
	{1, fcReadCoils},
	{1, fcReadDiscreteInputs},
	{fallbackUnitID, fcReadHoldingRegisters},
}

type portScanOptions struct {
	Workers        int
	ConnectTimeout time.Duration
	ProbeTimeout   time.Duration
	Pacing         time.Duration
	Dial           func(ctx context.Context, addr string, timeout time.Duration) (net.Conn, error)
	Probe          func(ctx context.Context, ip string, port int, unit, fc byte, timeout time.Duration) readOutcome
}

func (o *portScanOptions) normalize() {
	if o.Workers <= 0 {
		o.Workers = defaultPortWorkers
	}
	if o.Workers > maxPortWorkers {
		o.Workers = maxPortWorkers
	}
	if o.ConnectTimeout <= 0 {
		o.ConnectTimeout = defaultConnectTimeout
	}
	if o.ProbeTimeout <= 0 {
		o.ProbeTimeout = defaultProbeTimeout
	}
	if o.Pacing < 0 {
		o.Pacing = 0
	} else if o.Pacing == 0 {
		o.Pacing = defaultPortPacing
	}
	if o.Dial == nil {
		o.Dial = func(ctx context.Context, addr string, timeout time.Duration) (net.Conn, error) {
			d := net.Dialer{Timeout: timeout}
			return d.DialContext(ctx, "tcp", addr)
		}
	}
	if o.Probe == nil {
		o.Probe = func(ctx context.Context, ip string, port int, unit, fc byte, timeout time.Duration) readOutcome {
			return readOnce(ctx, ip, port, unit, fc, 0, 1, timeout)
		}
	}
}

// portOrder puts 502 first when it is in range, then lists every remaining port
// once in ascending order.
func portOrder(first, last int) []int {
	if first < 1 {
		first = 1
	}
	if last > 65535 {
		last = 65535
	}
	if first > last {
		return nil
	}
	ports := make([]int, 0, last-first+1)
	if first <= firstModbusPort && firstModbusPort <= last {
		ports = append(ports, firstModbusPort)
	}
	for p := first; p <= last; p++ {
		if p == firstModbusPort {
			continue
		}
		ports = append(ports, p)
	}
	return ports
}

func scanPorts(ctx context.Context, ip string, first, last int, opts portScanOptions, onResult func(portResult), onProgress func(scanned, open, filtered, closed int)) []portResult {
	opts.normalize()
	ports := portOrder(first, last)
	if len(ports) == 0 {
		return nil
	}

	jobs := make(chan int)
	results := make(chan portResult, opts.Workers*2)
	var wg sync.WaitGroup

	worker := func() {
		defer wg.Done()
		for port := range jobs {
			if ctx.Err() != nil {
				return
			}
			r := probePort(ctx, ip, port, opts)
			select {
			case results <- r:
			case <-ctx.Done():
				return
			}
			if opts.Pacing > 0 {
				select {
				case <-time.After(opts.Pacing):
				case <-ctx.Done():
					return
				}
			}
		}
	}
	for i := 0; i < opts.Workers; i++ {
		wg.Add(1)
		go worker()
	}

	go func() {
		defer close(jobs)
		for _, p := range ports {
			select {
			case jobs <- p:
			case <-ctx.Done():
				return
			}
		}
	}()

	var out []portResult
	scanned, open, filtered, closed := 0, 0, 0, 0
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(results)
		close(done)
	}()

	for r := range results {
		scanned++
		if r.TCPOpen {
			open++
		}
		switch r.Modbus {
		case portStateFiltered:
			filtered++
		case portStateClosed:
			closed++
		}
		out = append(out, r)
		if onResult != nil {
			onResult(r)
		}
		if onProgress != nil {
			onProgress(scanned, open, filtered, closed)
		}
	}
	<-done
	return out
}

func probePort(ctx context.Context, ip string, port int, opts portScanOptions) portResult {
	r := portResult{Port: port}
	addr := net.JoinHostPort(ip, fmt.Sprintf("%d", port))
	start := time.Now()
	conn, err := opts.Dial(ctx, addr, opts.ConnectTimeout)
	r.Latency = time.Since(start)
	if err != nil {
		if ctx.Err() != nil {
			r.Modbus = portStateFiltered
			r.Detail = "cancelled"
			return r
		}
		kind := classifyNetError(ctx, err)
		if kind == outcomeRefused {
			r.Modbus = portStateClosed
			r.Detail = "connection refused"
			return r
		}
		r.Modbus = portStateFiltered
		r.Detail = kind.String()
		return r
	}
	_ = conn.Close()
	r.TCPOpen = true

	var firstFailure string
	for _, probe := range portProbeSequence {
		if ctx.Err() != nil {
			r.Modbus = portStateFiltered
			r.Detail = "cancelled"
			return r
		}
		out := opts.Probe(ctx, ip, port, probe.unit, probe.fc, opts.ProbeTimeout)
		if out.Kind.confirmsModbus() {
			r.Detail = fmt.Sprintf("FC%02d unit %d: %s", probe.fc, probe.unit, out.Kind.String())
			if out.Kind == outcomeGateway {
				r.Modbus = portStateGateway
			} else {
				r.Modbus = portStateConfirmed
			}
			if out.Kind == outcomeException || out.Kind == outcomeBusy || out.Kind == outcomeUnsupported {
				r.Detail = fmt.Sprintf("FC%02d unit %d: exception %s", probe.fc, probe.unit, exceptionText(out.Exception))
			}
			return r
		}
		if firstFailure == "" && out.Kind != outcomeCancelled {
			firstFailure = out.Kind.String()
		}
	}
	r.Modbus = portStateUnconfirmed
	if firstFailure == "" {
		firstFailure = "no valid Modbus response"
	}
	r.Detail = "TCP open, Modbus unconfirmed (" + firstFailure + ")"
	return r
}

// validatePortRange is shared by the UI and tests.
func validatePortRange(first, last int) error {
	if first < 1 || first > 65535 || last < 1 || last > 65535 {
		return errors.New("ports must be between 1 and 65535")
	}
	if first > last {
		return errors.New("first port must not exceed last port")
	}
	return nil
}
