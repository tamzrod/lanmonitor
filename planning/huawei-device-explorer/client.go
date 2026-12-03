package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	defaultPort           = 502
	defaultRequestTimeout = 2 * time.Second
	defaultPacing         = 80 * time.Millisecond
	defaultMaxAttempts    = 2
	defaultRequestBudget  = 4096
)

var errBudgetExceeded = errors.New("request budget exhausted")

type transportOptions struct {
	Timeout     time.Duration
	Pacing      time.Duration
	MaxAttempts int
	Budget      int
}

func (o transportOptions) normalize() transportOptions {
	if o.Timeout <= 0 {
		o.Timeout = defaultRequestTimeout
	}
	if o.Pacing < 0 {
		o.Pacing = 0
	}
	if o.Pacing == 0 {
		o.Pacing = defaultPacing
	}
	if o.MaxAttempts <= 0 {
		o.MaxAttempts = defaultMaxAttempts
	}
	if o.MaxAttempts > 3 {
		o.MaxAttempts = 3
	}
	if o.Budget <= 0 {
		o.Budget = defaultRequestBudget
	}
	return o
}

type exchangeResult struct {
	Unit      byte
	PDU       []byte
	Raw       []byte
	Latency   time.Duration
	Timestamp time.Time
	Kind      outcomeKind
	Err       error
}

// transport is a single-flight, read-only Modbus TCP client. Every exchange is
// serialised, paced and bounded by a request budget.
type transport struct {
	addr   string
	opts   transportOptions
	dialer net.Dialer
	conn   net.Conn
	reader *bufio.Reader
	tid    uint16
	mu     sync.Mutex
	used   int
}

func newTransport(ip string, port int, opts transportOptions) *transport {
	opts = opts.normalize()
	return &transport{
		addr:   net.JoinHostPort(ip, fmt.Sprintf("%d", port)),
		opts:   opts,
		dialer: net.Dialer{Timeout: opts.Timeout},
		tid:    1,
	}
}

func (t *transport) close() {
	if t.conn != nil {
		_ = t.conn.Close()
		t.conn = nil
		t.reader = nil
	}
}

func (t *transport) requests() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.used
}

func (t *transport) ensureConn(ctx context.Context) error {
	if t.conn != nil {
		return nil
	}
	conn, err := t.dialer.DialContext(ctx, "tcp", t.addr)
	if err != nil {
		return err
	}
	t.conn = conn
	t.reader = bufio.NewReaderSize(conn, 512)
	return nil
}

// exchange sends one request and reads one complete response. It retries only
// transient network failures, on a fresh connection, within the attempt and
// budget limits.
func (t *transport) exchange(ctx context.Context, unit byte, pdu []byte) exchangeResult {
	return t.exchangeAttempts(ctx, unit, pdu, t.opts.MaxAttempts)
}

func (t *transport) exchangeAttempts(ctx context.Context, unit byte, pdu []byte, maxAttempts int) exchangeResult {
	if maxAttempts <= 0 {
		maxAttempts = 1
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	var last exchangeResult
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return exchangeResult{Unit: unit, Kind: outcomeCancelled, Err: err}
		}
		if t.used >= t.opts.Budget {
			return exchangeResult{Unit: unit, Kind: outcomeBudget, Err: errBudgetExceeded}
		}
		t.used++
		last = t.exchangeOnce(ctx, unit, pdu)
		if last.Kind == outcomeOK {
			t.pace(ctx)
			return last
		}
		if !retryable(last.Kind) || attempt+1 >= maxAttempts {
			t.pace(ctx)
			return last
		}
		t.close()
		if !t.pace(ctx) {
			return exchangeResult{Unit: unit, Kind: outcomeCancelled, Err: ctx.Err()}
		}
	}
	return last
}

func retryable(k outcomeKind) bool {
	switch k {
	case outcomeTimeout, outcomeDisconnected, outcomeError:
		return true
	default:
		return false
	}
}

func (t *transport) pace(ctx context.Context) bool {
	if t.opts.Pacing <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(t.opts.Pacing)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (t *transport) exchangeOnce(ctx context.Context, unit byte, pdu []byte) exchangeResult {
	out := exchangeResult{Unit: unit}
	if err := t.ensureConn(ctx); err != nil {
		out.Kind = classifyNetError(ctx, err)
		out.Err = err
		return out
	}

	tid := t.tid
	t.tid++
	frame := encodeMBAP(tid, unit, pdu)

	deadline := time.Now().Add(t.opts.Timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := t.conn.SetDeadline(deadline); err != nil {
		out.Kind = classifyNetError(ctx, err)
		out.Err = err
		t.close()
		return out
	}

	conn := t.conn
	stopWatch := make(chan struct{})
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		select {
		case <-ctx.Done():
			_ = conn.SetDeadline(time.Now())
		case <-stopWatch:
		}
	}()

	start := time.Now()
	err := writeAll(t.conn, frame)
	var raw []byte
	if err == nil {
		raw, err = readFrame(t.reader)
	}
	out.Latency = time.Since(start)
	out.Timestamp = time.Now()
	close(stopWatch)
	<-watchDone

	if err != nil {
		if errors.Is(err, errMBAPLength) {
			out.Kind = outcomeMalformed
		} else {
			out.Kind = classifyNetError(ctx, err)
		}
		out.Err = err
		t.close()
		return out
	}

	m, verr := validateExchange(raw, tid, unit)
	if verr != nil {
		out.Kind = classifyProtocolError(verr)
		out.Err = verr
		out.Raw = raw
		t.close()
		return out
	}
	out.PDU = m.PDU
	out.Raw = m.Raw
	out.Kind = outcomeOK
	if t.reader.Buffered() > 0 {
		t.close()
	}
	return out
}

func writeAll(conn net.Conn, b []byte) error {
	for len(b) > 0 {
		n, err := conn.Write(b)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrUnexpectedEOF
		}
		b = b[n:]
	}
	return nil
}

// readFrame reads exactly one MBAP frame. The length is validated before the
// body is allocated so a hostile length cannot cause a large allocation.
func readFrame(reader *bufio.Reader) ([]byte, error) {
	header := make([]byte, 6)
	if _, err := io.ReadFull(reader, header); err != nil {
		return nil, err
	}
	length := int(binary.BigEndian.Uint16(header[4:6]))
	if length < minMBAPLength || length > maxMBAPLength {
		return nil, errMBAPLength
	}
	frame := make([]byte, 6+length)
	copy(frame, header)
	if _, err := io.ReadFull(reader, frame[6:]); err != nil {
		return nil, err
	}
	return frame, nil
}

func classifyNetError(ctx context.Context, err error) outcomeKind {
	if err == nil {
		return outcomeOK
	}
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return outcomeCancelled
		}
		return outcomeTimeout
	}
	if errors.Is(err, context.Canceled) {
		return outcomeCancelled
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return outcomeTimeout
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return outcomeTimeout
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return outcomeRefused
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, net.ErrClosed) || errors.Is(err, syscall.ECONNRESET) {
		return outcomeDisconnected
	}
	text := strings.ToLower(err.Error())
	switch {
	case strings.Contains(text, "refused"):
		return outcomeRefused
	case strings.Contains(text, "reset"), strings.Contains(text, "closed"):
		return outcomeDisconnected
	}
	return outcomeError
}

type tcpResult struct {
	Open    bool
	Latency time.Duration
	Kind    outcomeKind
	Err     error
}

// testTCP only proves that a TCP connection can be established. It is not
// identification and never sends a Modbus request.
func testTCP(ctx context.Context, ip string, port int, timeout time.Duration) tcpResult {
	return testTCPWithDial(ctx, ip, port, timeout, nil)
}

type dialContextFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// acceptTCPResult rejects a dial result that arrived after the user cancelled.
func acceptTCPResult(cancelled bool, r tcpResult) (tcpResult, bool) {
	if cancelled {
		return tcpResult{}, false
	}
	return r, true
}

func testTCPWithDial(ctx context.Context, ip string, port int, timeout time.Duration, dial dialContextFunc) tcpResult {
	addr := net.JoinHostPort(ip, fmt.Sprintf("%d", port))
	start := time.Now()
	var conn net.Conn
	var err error
	if dial != nil {
		conn, err = dial(ctx, "tcp", addr)
	} else {
		dialer := net.Dialer{Timeout: timeout}
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	latency := time.Since(start)
	if err != nil {
		return tcpResult{Kind: classifyNetError(ctx, err), Err: err}
	}
	_ = conn.Close()
	return tcpResult{Open: true, Latency: latency, Kind: outcomeOK}
}

type registerRead struct {
	Values    []uint16
	Exception byte
	Kind      outcomeKind
	Raw       []byte
	Latency   time.Duration
	Timestamp time.Time
	Err       error
}

func (t *transport) readRegisters(ctx context.Context, unit byte, address, count int) registerRead {
	pdu, err := encodeReadHoldingRegisters(address, count)
	if err != nil {
		return registerRead{Kind: outcomeError, Err: err}
	}
	ex := t.exchange(ctx, unit, pdu)
	out := registerRead{Raw: ex.Raw, Latency: ex.Latency, Timestamp: ex.Timestamp, Kind: ex.Kind, Err: ex.Err}
	if ex.Kind != outcomeOK {
		return out
	}
	res, derr := decodeReadResponse(ex.PDU, count)
	if derr != nil {
		out.Kind = outcomeMalformed
		out.Err = derr
		return out
	}
	out.Values = res.Values
	out.Exception = res.Exception
	if res.Exception != 0 {
		out.Kind = classifyException(res.Exception)
	}
	return out
}

type deviceIDRead struct {
	Response  deviceIDResponse
	Exception byte
	Kind      outcomeKind
	Raw       []byte
	Latency   time.Duration
	Timestamp time.Time
	Notes     []string
	Err       error
}

func (t *transport) readDeviceID(ctx context.Context, unit, readCode, objectID byte) deviceIDRead {
	return t.readDeviceIDAttempts(ctx, unit, readCode, objectID, t.opts.MaxAttempts)
}

func (t *transport) readDeviceIDAttempts(ctx context.Context, unit, readCode, objectID byte, attempts int) deviceIDRead {
	pdu := encodeReadDeviceID(readCode, objectID)
	ex := t.exchangeAttempts(ctx, unit, pdu, attempts)
	out := deviceIDRead{Raw: ex.Raw, Latency: ex.Latency, Timestamp: ex.Timestamp, Kind: ex.Kind, Err: ex.Err}
	if ex.Kind != outcomeOK {
		return out
	}
	res, code, notes, derr := decodeDeviceIDResponse(ex.PDU, readCode)
	out.Notes = notes
	if derr != nil {
		out.Kind = outcomeMalformed
		out.Err = derr
		return out
	}
	res.Raw = ex.Raw
	res.RawPDU = ex.PDU
	res.Latency = ex.Latency
	res.Timestamp = ex.Timestamp
	out.Response = res
	out.Exception = code
	if code != 0 {
		out.Kind = classifyException(code)
	}
	return out
}
