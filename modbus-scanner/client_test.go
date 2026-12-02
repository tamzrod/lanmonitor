package main

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"strconv"
	"testing"
	"time"
)

func closedLocalPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	_, portText, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("split: %v", err)
	}
	_ = ln.Close()
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatalf("port: %v", err)
	}
	return port
}

func TestReadOnceNormal(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		return normalHandler(req, conn)
	})
	host, port := srv.hostPort()
	out := readOnce(context.Background(), host, port, 1, fcReadHoldingRegisters, 5, 3, 500*time.Millisecond)
	if out.Kind != outcomeOK {
		t.Fatalf("kind = %v (%v)", out.Kind, out.Err)
	}
	if len(out.Values) != 3 || out.Values[0] != 5 || out.Values[2] != 7 {
		t.Fatalf("values = %v", out.Values)
	}
	if out.Latency <= 0 || out.Timestamp.IsZero() || len(out.Raw) == 0 {
		t.Fatalf("missing metadata: latency=%v timestamp=%v raw=%d", out.Latency, out.Timestamp, len(out.Raw))
	}
}

func TestReadOnceBits(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		return normalHandler(req, conn)
	})
	host, port := srv.hostPort()
	out := readOnce(context.Background(), host, port, 1, fcReadCoils, 0, 10, 500*time.Millisecond)
	if out.Kind != outcomeOK {
		t.Fatalf("kind = %v", out.Kind)
	}
	for i, bit := range out.Bits {
		if bit != (i%2 == 0) {
			t.Fatalf("bit %d = %v", i, bit)
		}
	}
}

func TestReadOnceExceptions(t *testing.T) {
	cases := []struct {
		code byte
		want outcomeKind
	}{
		{exceptionIllegalAddress, outcomeException},
		{exceptionIllegalFunction, outcomeUnsupported},
		{exceptionServerBusy, outcomeBusy},
		{exceptionGatewayTarget, outcomeGateway},
		{exceptionGatewayPath, outcomeGateway},
	}
	for _, tc := range cases {
		t.Run(exceptionText(tc.code), func(t *testing.T) {
			srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
				writeAllTest(conn, exceptionFrame(req, tc.code))
				return true
			})
			host, port := srv.hostPort()
			out := readOnce(context.Background(), host, port, 1, fcReadHoldingRegisters, 0, 1, 500*time.Millisecond)
			if out.Kind != tc.want {
				t.Fatalf("kind = %v, want %v", out.Kind, tc.want)
			}
			if out.Exception != tc.code {
				t.Fatalf("exception = %02X", out.Exception)
			}
			if !out.Kind.confirmsModbus() {
				t.Fatal("valid exception did not confirm Modbus")
			}
		})
	}
}

func TestReadOnceMalformedAndMismatch(t *testing.T) {
	tests := []struct {
		name  string
		want  outcomeKind
		build func(req testRequest) []byte
	}{
		{"protocol id", outcomeMalformed, func(req testRequest) []byte {
			f := registerFrame(req, []uint16{1})
			f[2] = 1
			return f
		}},
		{"zero length", outcomeMalformed, func(req testRequest) []byte {
			h := make([]byte, 7)
			binary.BigEndian.PutUint16(h[0:2], req.TID)
			binary.BigEndian.PutUint16(h[4:6], 0)
			h[6] = req.Unit
			return h
		}},
		{"byte count", outcomeMalformed, func(req testRequest) []byte {
			f := registerFrame(req, []uint16{1})
			f[8] = 4
			return f
		}},
		{"exception extra", outcomeMalformed, func(req testRequest) []byte {
			return frameFor(req.TID, req.Unit, req.FC|exceptionFlag, []byte{req.FC | exceptionFlag, 2, 0})
		}},
		{"transaction id", outcomeMismatch, func(req testRequest) []byte {
			return registerFrame(testRequest{TID: req.TID + 1, Unit: req.Unit, FC: req.FC, Offset: req.Offset, Count: req.Count}, []uint16{1})
		}},
		{"unit id", outcomeMismatch, func(req testRequest) []byte {
			return registerFrame(testRequest{TID: req.TID, Unit: req.Unit + 1, FC: req.FC, Offset: req.Offset, Count: req.Count}, []uint16{1})
		}},
		{"function code", outcomeMismatch, func(req testRequest) []byte {
			return frameFor(req.TID, req.Unit, req.FC, []byte{0x04, 0x02, 0x00, 0x01})
		}},
		{"unrelated protocol", outcomeMalformed, func(testRequest) []byte {
			return []byte("HTTP/1.1 400 Bad Request\r\n\r\n")
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
				writeAllTest(conn, tc.build(req))
				return true
			})
			host, port := srv.hostPort()
			out := readOnce(context.Background(), host, port, 1, fcReadHoldingRegisters, 0, 1, 500*time.Millisecond)
			if out.Kind != tc.want {
				t.Fatalf("kind = %v (%v), want %v", out.Kind, out.Err, tc.want)
			}
		})
	}
}

func TestReadOnceFragmented(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		frame := registerFrame(req, []uint16{0x1234, 0x5678})
		for i := 0; i < len(frame); i += 2 {
			end := i + 2
			if end > len(frame) {
				end = len(frame)
			}
			writeAllTest(conn, frame[i:end])
			time.Sleep(2 * time.Millisecond)
		}
		return true
	})
	host, port := srv.hostPort()
	out := readOnce(context.Background(), host, port, 1, fcReadHoldingRegisters, 0, 2, 1*time.Second)
	if out.Kind != outcomeOK {
		t.Fatalf("kind = %v (%v)", out.Kind, out.Err)
	}
	if out.Values[0] != 0x1234 || out.Values[1] != 0x5678 {
		t.Fatalf("values = %v", out.Values)
	}
}

func TestReadOnceCoalescedResync(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		frame := registerFrame(req, []uint16{1})
		writeAllTest(conn, frame)
		writeAllTest(conn, frame)
		return true
	})
	host, port := srv.hostPort()
	client := newModbusClient(host, port, 500*time.Millisecond)
	defer client.close()
	first := client.read(context.Background(), 1, fcReadHoldingRegisters, 0, 1)
	if first.Kind != outcomeOK {
		t.Fatalf("first kind = %v", first.Kind)
	}
	second := client.read(context.Background(), 1, fcReadHoldingRegisters, 1, 1)
	if second.Kind != outcomeOK {
		t.Fatalf("second kind = %v (%v)", second.Kind, second.Err)
	}
	connections, _, _, _ := srv.stats()
	if connections < 2 {
		t.Fatalf("connections = %d, want a resynchronised second connection", connections)
	}
}

func TestReadOnceTruncated(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		header := make([]byte, 7)
		binary.BigEndian.PutUint16(header[0:2], req.TID)
		binary.BigEndian.PutUint16(header[4:6], 10)
		header[6] = req.Unit
		writeAllTest(conn, header)
		writeAllTest(conn, []byte{0x03, 0x02, 0x00})
		return false
	})
	host, port := srv.hostPort()
	out := readOnce(context.Background(), host, port, 1, fcReadHoldingRegisters, 0, 1, 500*time.Millisecond)
	if out.Kind != outcomeDisconnected {
		t.Fatalf("kind = %v (%v)", out.Kind, out.Err)
	}
}

func TestReadOnceDisconnect(t *testing.T) {
	srv := startTestServer(t, func(*testServer, net.Conn, testRequest) bool { return false })
	host, port := srv.hostPort()
	out := readOnce(context.Background(), host, port, 1, fcReadHoldingRegisters, 0, 1, 500*time.Millisecond)
	if out.Kind != outcomeDisconnected {
		t.Fatalf("kind = %v (%v)", out.Kind, out.Err)
	}
}

func TestReadOnceTimeout(t *testing.T) {
	srv := startTestServer(t, func(*testServer, net.Conn, testRequest) bool { return true })
	host, port := srv.hostPort()
	out := readOnce(context.Background(), host, port, 1, fcReadHoldingRegisters, 0, 1, 80*time.Millisecond)
	if out.Kind != outcomeTimeout {
		t.Fatalf("kind = %v (%v)", out.Kind, out.Err)
	}
}

func TestReadOnceRefused(t *testing.T) {
	port := closedLocalPort(t)
	out := readOnce(context.Background(), "127.0.0.1", port, 1, fcReadHoldingRegisters, 0, 1, 300*time.Millisecond)
	if out.Kind != outcomeRefused {
		t.Fatalf("kind = %v (%v)", out.Kind, out.Err)
	}
}

func TestReadOnceCancellation(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		time.Sleep(300 * time.Millisecond)
		writeAllTest(conn, registerFrame(req, []uint16{1}))
		return true
	})
	host, port := srv.hostPort()
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(30 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	out := readOnce(ctx, host, port, 1, fcReadHoldingRegisters, 0, 1, 2*time.Second)
	elapsed := time.Since(start)
	if out.Kind != outcomeCancelled {
		t.Fatalf("kind = %v (%v)", out.Kind, out.Err)
	}
	if elapsed > 250*time.Millisecond {
		t.Fatalf("cancellation took %s", elapsed)
	}
}

func TestConnectionReuse(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		return normalHandler(req, conn)
	})
	host, port := srv.hostPort()
	client := newModbusClient(host, port, 500*time.Millisecond)
	defer client.close()
	for i := 0; i < 3; i++ {
		out := client.read(context.Background(), 1, fcReadHoldingRegisters, i, 1)
		if out.Kind != outcomeOK {
			t.Fatalf("read %d kind = %v (%v)", i, out.Kind, out.Err)
		}
	}
	connections, _, requests, _ := srv.stats()
	if connections != 1 {
		t.Fatalf("connections = %d, want 1 reused connection", connections)
	}
	if requests != 3 {
		t.Fatalf("requests = %d, want 3", requests)
	}
}

func TestReadOnceBoundaryRejected(t *testing.T) {
	out := readOnce(context.Background(), "127.0.0.1", 502, 1, fcReadHoldingRegisters, 65535, 2, 100*time.Millisecond)
	if out.Kind != outcomeError || !errors.Is(out.Err, errAddressBoundary) {
		t.Fatalf("kind=%v err=%v", out.Kind, out.Err)
	}
}

func TestTestTCP(t *testing.T) {
	srv := startTestServer(t, func(*testServer, net.Conn, testRequest) bool { return true })
	host, port := srv.hostPort()
	ok := testTCP(context.Background(), host, port, 500*time.Millisecond)
	if !ok.Open || ok.Kind != outcomeOK || ok.Latency <= 0 {
		t.Fatalf("testTCP = %+v", ok)
	}
	closed := testTCP(context.Background(), "127.0.0.1", closedLocalPort(t), 300*time.Millisecond)
	if closed.Open || closed.Kind != outcomeRefused {
		t.Fatalf("closed testTCP = %+v", closed)
	}
}

func TestTestTCPCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	done := make(chan tcpResult, 1)
	go func() {
		done <- testTCPWithDial(ctx, "127.0.0.1", 502, 10*time.Second,
			func(ctx context.Context, network, addr string) (net.Conn, error) {
				close(started)
				<-ctx.Done()
				return nil, ctx.Err()
			})
	}()
	<-started
	cancel()
	select {
	case r := <-done:
		if r.Kind != outcomeCancelled {
			t.Fatalf("cancelled TCP test kind = %v, want %v", r.Kind, outcomeCancelled)
		}
	case <-time.After(time.Second):
		t.Fatal("TCP test did not stop after cancellation")
	}
}

func TestLateTCPResultRejected(t *testing.T) {
	if _, ok := acceptTCPResult(true, tcpResult{Open: true, Kind: outcomeOK}); ok {
		t.Fatal("late TCP result was accepted after cancellation")
	}
	r, ok := acceptTCPResult(false, tcpResult{Open: true, Kind: outcomeOK})
	if !ok || !r.Open {
		t.Fatalf("normal TCP result rejected: %+v %v", r, ok)
	}
}
