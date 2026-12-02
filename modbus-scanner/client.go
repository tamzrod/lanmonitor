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
	"syscall"
	"time"
)

// outcomeKind classifies a TCP or Modbus operation without losing the
// difference between absence, refusal, timeout and malformed data.
type outcomeKind int

const (
	outcomeOK outcomeKind = iota
	outcomeException
	outcomeGateway
	outcomeBusy
	outcomeUnsupported
	outcomeMalformed
	outcomeMismatch
	outcomeTimeout
	outcomeRefused
	outcomeDisconnected
	outcomeCancelled
	outcomeError
)

func (k outcomeKind) String() string {
	switch k {
	case outcomeOK:
		return "OK"
	case outcomeException:
		return "Modbus exception"
	case outcomeGateway:
		return "gateway exception"
	case outcomeBusy:
		return "server busy"
	case outcomeUnsupported:
		return "unsupported function"
	case outcomeMalformed:
		return "malformed response"
	case outcomeMismatch:
		return "mismatched response"
	case outcomeTimeout:
		return "timeout"
	case outcomeRefused:
		return "connection refused"
	case outcomeDisconnected:
		return "disconnected"
	case outcomeCancelled:
		return "cancelled"
	default:
		return "error"
	}
}

// confirmsModbus reports whether the outcome proves that a Modbus server is
// present. Any structurally valid response, including an exception, does.
func (k outcomeKind) confirmsModbus() bool {
	switch k {
	case outcomeOK, outcomeException, outcomeGateway, outcomeBusy, outcomeUnsupported:
		return true
	default:
		return false
	}
}

type readOutcome struct {
	Kind      outcomeKind
	Unit      byte
	FC        byte
	Offset    int
	Count     int
	Values    []uint16
	Bits      []bool
	Exception byte
	Raw       []byte
	Latency   time.Duration
	Timestamp time.Time
	Err       error
}

func (o readOutcome) ErrorText() string {
	switch o.Kind {
	case outcomeOK:
		return ""
	case outcomeException, outcomeGateway, outcomeBusy, outcomeUnsupported:
		return fmt.Sprintf("%s (%02X)", exceptionText(o.Exception), o.Exception)
	default:
		if o.Err != nil {
			return o.Err.Error()
		}
		return o.Kind.String()
	}
}

type modbusClient struct {
	addr    string
	timeout time.Duration
	dialer  net.Dialer
	conn    net.Conn
	reader  *bufio.Reader
	tid     uint16
}

func newModbusClient(ip string, port int, timeout time.Duration) *modbusClient {
	return &modbusClient{
		addr:    net.JoinHostPort(ip, fmt.Sprintf("%d", port)),
		timeout: timeout,
		dialer:  net.Dialer{Timeout: timeout},
		tid:     1,
	}
}

func (c *modbusClient) close() {
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
		c.reader = nil
	}
}

func (c *modbusClient) ensureConn(ctx context.Context) error {
	if c.conn != nil {
		return nil
	}
	conn, err := c.dialer.DialContext(ctx, "tcp", c.addr)
	if err != nil {
		return err
	}
	c.conn = conn
	c.reader = bufio.NewReaderSize(conn, 512)
	return nil
}

// read sends one read request and reads one complete response. The client is
// single-flight: the caller must not invoke read concurrently on the same
// instance. A malformed, mismatched or extra-byte response closes the
// connection so the next request starts on a clean stream.
func (c *modbusClient) read(ctx context.Context, unit, fc byte, offset, count int) readOutcome {
	out := c.readAttempt(ctx, unit, fc, offset, count)
	if out.Kind == outcomeMismatch && errors.Is(out.Err, errTransactionID) && ctx.Err() == nil {
		// A stale or coalesced frame from a previous response desynchronised the
		// stream. readAttempt closed the connection; retry once on a clean one.
		out = c.readAttempt(ctx, unit, fc, offset, count)
	}
	return out
}

func (c *modbusClient) readAttempt(ctx context.Context, unit, fc byte, offset, count int) readOutcome {
	out := readOutcome{Unit: unit, FC: fc, Offset: offset, Count: count}
	if err := validateReadRequest(fc, offset, count); err != nil {
		out.Kind = outcomeError
		out.Err = err
		return out
	}
	if err := ctx.Err(); err != nil {
		out.Kind = outcomeCancelled
		out.Err = err
		return out
	}
	if err := c.ensureConn(ctx); err != nil {
		out.Kind = classifyNetError(ctx, err)
		out.Err = err
		return out
	}

	tid := c.tid
	c.tid++
	request := encodeReadRequest(tid, unit, fc, offset, count)

	deadline := time.Now().Add(c.timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := c.conn.SetDeadline(deadline); err != nil {
		out.Kind = classifyNetError(ctx, err)
		out.Err = err
		c.close()
		return out
	}

	conn := c.conn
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
	err := writeAll(c.conn, request)
	if err == nil {
		var frame []byte
		frame, err = readFrame(c.reader)
		if err == nil {
			out.Latency = time.Since(start)
			out.Timestamp = time.Now()
			resp, verr := validateResponse(tid, unit, fc, count, frame)
			if verr != nil {
				out.Kind = classifyProtocolError(verr)
				out.Err = verr
				out.Raw = append([]byte(nil), frame...)
				c.close()
				close(stopWatch)
				<-watchDone
				return out
			}
			out.Raw = resp.Raw
			out.Exception = resp.Exception
			out.Values = resp.Values
			out.Bits = resp.Bits
			switch {
			case resp.Exception == 0:
				out.Kind = outcomeOK
			case isGatewayException(resp.Exception):
				out.Kind = outcomeGateway
			case resp.Exception == exceptionServerBusy:
				out.Kind = outcomeBusy
			case resp.Exception == exceptionIllegalFunction:
				out.Kind = outcomeUnsupported
			default:
				out.Kind = outcomeException
			}
			if c.reader.Buffered() > 0 {
				c.close()
			}
			close(stopWatch)
			<-watchDone
			return out
		}
	}
	out.Latency = time.Since(start)
	out.Timestamp = time.Now()
	if errors.Is(err, errMBAPLength) {
		out.Kind = outcomeMalformed
	} else {
		out.Kind = classifyNetError(ctx, err)
	}
	out.Err = err
	c.close()
	close(stopWatch)
	<-watchDone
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

// readFrame reads exactly one MBAP frame. The length field is validated before
// the body is allocated so a hostile length cannot cause a large allocation.
func readFrame(reader *bufio.Reader) ([]byte, error) {
	header := make([]byte, mbapHeaderLen)
	if _, err := io.ReadFull(reader, header); err != nil {
		return nil, err
	}
	length := int(binary.BigEndian.Uint16(header[4:6]))
	if length < minMBAPLength || length > maxMBAPLength {
		return nil, errMBAPLength
	}
	frame := make([]byte, 6+length)
	copy(frame, header)
	if _, err := io.ReadFull(reader, frame[mbapHeaderLen:]); err != nil {
		return nil, err
	}
	return frame, nil
}

func classifyProtocolError(err error) outcomeKind {
	switch {
	case errors.Is(err, errTransactionID), errors.Is(err, errUnitID), errors.Is(err, errFunctionCode):
		return outcomeMismatch
	default:
		return outcomeMalformed
	}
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
	if ctx.Err() != nil {
		return classifyNetError(ctx, ctx.Err())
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

// testTCP only proves that a TCP connection can be established.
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

// readOnce performs one logical read on a fresh connection and closes it.
func readOnce(ctx context.Context, ip string, port int, unit, fc byte, offset, count int, timeout time.Duration) readOutcome {
	client := newModbusClient(ip, port, timeout)
	defer client.close()
	return client.read(ctx, unit, fc, offset, count)
}
