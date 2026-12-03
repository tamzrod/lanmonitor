package main

import (
	"context"
	"encoding/binary"
	"net"
	"sync"
	"testing"
	"time"
)

func newTestTransport(t *testing.T, s *testServer, opts transportOptions) *transport {
	t.Helper()
	ip, port := s.hostPort(t)
	tr := newTransport(ip, port, opts)
	t.Cleanup(tr.close)
	return tr
}

func TestReadRegistersNormalAndFragmented(t *testing.T) {
	for _, fragmented := range []bool{false, true} {
		s := newTestServer(t, func(req testRequest) testResponse {
			return testResponse{Frames: [][]byte{fc03Response(req.TID, req.Unit, []uint16{0x1234, 0xABCD})}}
		})
		s.setFragment(fragmented)
		tr := newTestTransport(t, s, transportOptions{Timeout: time.Second, Pacing: time.Millisecond, MaxAttempts: 1})
		out := tr.readRegisters(context.Background(), 1, 65510, 2)
		if out.Kind != outcomeOK {
			t.Fatalf("fragmented=%v kind=%v err=%v", fragmented, out.Kind, out.Err)
		}
		if len(out.Values) != 2 || out.Values[0] != 0x1234 || out.Values[1] != 0xABCD {
			t.Fatalf("values % X", out.Values)
		}
	}
}

func TestMalformedMBAPLength(t *testing.T) {
	s := newTestServer(t, func(req testRequest) testResponse {
		frame := make([]byte, 6)
		binary.BigEndian.PutUint16(frame[0:2], req.TID)
		binary.BigEndian.PutUint16(frame[2:4], 0)
		binary.BigEndian.PutUint16(frame[4:6], 0)
		return testResponse{Frames: [][]byte{frame}, Close: true}
	})
	tr := newTestTransport(t, s, transportOptions{Timeout: time.Second, Pacing: time.Millisecond, MaxAttempts: 1})
	out := tr.readRegisters(context.Background(), 1, 0, 1)
	if out.Kind != outcomeMalformed {
		t.Fatalf("kind=%v err=%v", out.Kind, out.Err)
	}
}

func TestWrongTransactionID(t *testing.T) {
	s := newTestServer(t, func(req testRequest) testResponse {
		return testResponse{Frames: [][]byte{fc03Response(req.TID+1, req.Unit, []uint16{1})}}
	})
	tr := newTestTransport(t, s, transportOptions{Timeout: time.Second, Pacing: time.Millisecond, MaxAttempts: 1})
	out := tr.readRegisters(context.Background(), 1, 0, 1)
	if out.Kind != outcomeMismatch {
		t.Fatalf("kind=%v err=%v", out.Kind, out.Err)
	}
}

func TestWrongUnitID(t *testing.T) {
	s := newTestServer(t, func(req testRequest) testResponse {
		return testResponse{Frames: [][]byte{fc03Response(req.TID, req.Unit+1, []uint16{1})}}
	})
	tr := newTestTransport(t, s, transportOptions{Timeout: time.Second, Pacing: time.Millisecond, MaxAttempts: 1})
	out := tr.readRegisters(context.Background(), 1, 0, 1)
	if out.Kind != outcomeMismatch {
		t.Fatalf("kind=%v err=%v", out.Kind, out.Err)
	}
}

func TestWrongFunctionCode(t *testing.T) {
	s := newTestServer(t, func(req testRequest) testResponse {
		return testResponse{Frames: [][]byte{mbap(req.TID, req.Unit, []byte{0x04, 0x02, 0x00, 0x01})}}
	})
	tr := newTestTransport(t, s, transportOptions{Timeout: time.Second, Pacing: time.Millisecond, MaxAttempts: 1})
	out := tr.readRegisters(context.Background(), 1, 0, 1)
	if out.Kind != outcomeMalformed {
		t.Fatalf("kind=%v err=%v", out.Kind, out.Err)
	}
}

func TestExceptionOutcome(t *testing.T) {
	s := newTestServer(t, func(req testRequest) testResponse {
		return testResponse{Frames: [][]byte{fc03Exception(req.TID, req.Unit, exceptionIllegalFunction)}}
	})
	tr := newTestTransport(t, s, transportOptions{Timeout: time.Second, Pacing: time.Millisecond, MaxAttempts: 1})
	out := tr.readRegisters(context.Background(), 1, 0, 1)
	if out.Kind != outcomeUnsupported || out.Exception != exceptionIllegalFunction {
		t.Fatalf("kind=%v exception=%02X", out.Kind, out.Exception)
	}
}

func TestTruncatedResponse(t *testing.T) {
	s := newTestServer(t, func(req testRequest) testResponse {
		full := fc03Response(req.TID, req.Unit, []uint16{1, 2})
		return testResponse{Frames: [][]byte{full[:len(full)-2]}, Close: true}
	})
	tr := newTestTransport(t, s, transportOptions{Timeout: time.Second, Pacing: time.Millisecond, MaxAttempts: 1})
	out := tr.readRegisters(context.Background(), 1, 0, 2)
	if out.Kind != outcomeDisconnected && out.Kind != outcomeMalformed {
		t.Fatalf("kind=%v err=%v", out.Kind, out.Err)
	}
}

func TestTimeout(t *testing.T) {
	s := newTestServer(t, func(req testRequest) testResponse {
		return testResponse{Silent: true}
	})
	tr := newTestTransport(t, s, transportOptions{Timeout: 120 * time.Millisecond, Pacing: time.Millisecond, MaxAttempts: 1})
	start := time.Now()
	out := tr.readRegisters(context.Background(), 1, 0, 1)
	if out.Kind != outcomeTimeout {
		t.Fatalf("kind=%v err=%v", out.Kind, out.Err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("timeout took too long: %v", elapsed)
	}
}

func TestCancellationClosesRequest(t *testing.T) {
	s := newTestServer(t, func(req testRequest) testResponse {
		return testResponse{Silent: true}
	})
	tr := newTestTransport(t, s, transportOptions{Timeout: 5 * time.Second, Pacing: time.Millisecond, MaxAttempts: 1})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(80 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	out := tr.readRegisters(ctx, 1, 0, 1)
	if out.Kind != outcomeCancelled {
		t.Fatalf("kind=%v err=%v", out.Kind, out.Err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("cancellation took too long: %v", elapsed)
	}
}

func TestRequestBudget(t *testing.T) {
	s := newTestServer(t, func(req testRequest) testResponse {
		return testResponse{Frames: [][]byte{fc03Response(req.TID, req.Unit, []uint16{1})}}
	})
	tr := newTestTransport(t, s, transportOptions{Timeout: time.Second, Pacing: time.Millisecond, MaxAttempts: 1, Budget: 1})
	if out := tr.readRegisters(context.Background(), 1, 0, 1); out.Kind != outcomeOK {
		t.Fatalf("first: kind=%v err=%v", out.Kind, out.Err)
	}
	out := tr.readRegisters(context.Background(), 1, 0, 1)
	if out.Kind != outcomeBudget {
		t.Fatalf("second: kind=%v err=%v", out.Kind, out.Err)
	}
	if s.requestCount() != 1 {
		t.Fatalf("server saw %d requests, want 1", s.requestCount())
	}
}

func TestBoundedRetryOnDisconnect(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	s := newTestServer(t, func(req testRequest) testResponse {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n == 1 {
			return testResponse{Close: true}
		}
		return testResponse{Frames: [][]byte{fc03Response(req.TID, req.Unit, []uint16{7})}}
	})
	tr := newTestTransport(t, s, transportOptions{Timeout: time.Second, Pacing: time.Millisecond, MaxAttempts: 2})
	out := tr.readRegisters(context.Background(), 1, 0, 1)
	if out.Kind != outcomeOK || len(out.Values) != 1 || out.Values[0] != 7 {
		t.Fatalf("kind=%v values=%v err=%v", out.Kind, out.Values, out.Err)
	}
	if s.connectionCount() < 2 {
		t.Fatalf("expected a fresh connection for the retry, saw %d", s.connectionCount())
	}
}

func TestExtraFrameClosesConnection(t *testing.T) {
	s := newTestServer(t, func(req testRequest) testResponse {
		first := fc03Response(req.TID, req.Unit, []uint16{1})
		second := fc03Response(req.TID, req.Unit, []uint16{2})
		return testResponse{Frames: [][]byte{append(append([]byte(nil), first...), second...)}}
	})
	tr := newTestTransport(t, s, transportOptions{Timeout: time.Second, Pacing: time.Millisecond, MaxAttempts: 1})
	if out := tr.readRegisters(context.Background(), 1, 0, 1); out.Kind != outcomeOK {
		t.Fatalf("first: %v %v", out.Kind, out.Err)
	}
	if out := tr.readRegisters(context.Background(), 1, 0, 1); out.Kind != outcomeOK {
		t.Fatalf("second: %v %v", out.Kind, out.Err)
	}
	if s.connectionCount() < 2 {
		t.Fatalf("expected the connection to be closed after an extra frame, saw %d connections", s.connectionCount())
	}
}

func TestOneOutstandingRequest(t *testing.T) {
	s := newTestServer(t, func(req testRequest) testResponse {
		return testResponse{Frames: [][]byte{fc03Response(req.TID, req.Unit, []uint16{uint16(req.TID)})}}
	})
	tr := newTestTransport(t, s, transportOptions{Timeout: time.Second, Pacing: time.Millisecond, MaxAttempts: 1})
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if out := tr.readRegisters(context.Background(), 1, 0, 1); out.Kind != outcomeOK {
				t.Errorf("kind=%v err=%v", out.Kind, out.Err)
			}
		}()
	}
	wg.Wait()
	if got := s.maxConcurrent(); got != 1 {
		t.Fatalf("max concurrent connections = %d, want 1", got)
	}
	if got := s.requestCount(); got != 2 {
		t.Fatalf("requests = %d, want 2", got)
	}
}

func TestTestTCP(t *testing.T) {
	s := newTestServer(t, func(req testRequest) testResponse { return testResponse{} })
	ip, port := s.hostPort(t)
	res := testTCP(context.Background(), ip, port, time.Second)
	if !res.Open || res.Kind != outcomeOK {
		t.Fatalf("result %+v", res)
	}
	if s.requestCount() != 0 {
		t.Fatalf("TCP test must not send a Modbus request, saw %d", s.requestCount())
	}
}

func TestTestTCPRefused(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	res := testTCP(context.Background(), "127.0.0.1", port, time.Second)
	if res.Open {
		t.Fatal("closed port reported open")
	}
	if res.Kind != outcomeRefused && res.Kind != outcomeTimeout && res.Kind != outcomeError {
		t.Fatalf("kind=%v", res.Kind)
	}
}

func TestTestTCPCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	blocking := func(ctx context.Context, network, addr string) (net.Conn, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	done := make(chan tcpResult, 1)
	go func() {
		done <- testTCPWithDial(ctx, "127.0.0.1", 502, time.Second, blocking)
	}()
	time.Sleep(40 * time.Millisecond)
	cancel()
	select {
	case res := <-done:
		if res.Kind != outcomeCancelled {
			t.Fatalf("kind=%v", res.Kind)
		}
	case <-time.After(time.Second):
		t.Fatal("dial did not cancel promptly")
	}
}

func TestLateTCPResultRejected(t *testing.T) {
	if _, ok := acceptTCPResult(true, tcpResult{Open: true}); ok {
		t.Fatal("cancelled result was accepted")
	}
	if _, ok := acceptTCPResult(false, tcpResult{Open: true}); !ok {
		t.Fatal("normal result was rejected")
	}
}
