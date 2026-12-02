package main

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestInitialBlocksAndInterleave(t *testing.T) {
	blocks := initialBlocks(64, 8)
	if len(blocks) != 8 {
		t.Fatalf("blocks = %d", len(blocks))
	}
	for i, b := range blocks {
		if b.offset != i*8 || b.count != 8 {
			t.Fatalf("block %d = %+v", i, b)
		}
	}
	last := initialBlocks(10, 4)
	if len(last) != 3 || last[2].offset != 8 || last[2].count != 2 {
		t.Fatalf("tail blocks = %+v", last)
	}
	order := interleaveBlocks(blocks)
	if len(order) != len(blocks) {
		t.Fatalf("order length = %d", len(order))
	}
	seen := map[int]bool{}
	for _, b := range order {
		if seen[b.offset] {
			t.Fatalf("duplicate block offset %d", b.offset)
		}
		seen[b.offset] = true
	}
	if order[0].offset == 0 && order[1].offset == 8 && order[2].offset == 16 {
		t.Fatalf("order is sequential: %v", order[:3])
	}
	if gcd(149, 525) != 1 {
		t.Fatal("stride 149 is not coprime with 525")
	}
}

func runRegisterScan(t *testing.T, cfg registerScanConfig) (*registerScan, scanSnapshot) {
	t.Helper()
	scan, err := newRegisterScan(cfg)
	if err != nil {
		t.Fatalf("newRegisterScan: %v", err)
	}
	scan.run(context.Background())
	return scan, scan.snapshot()
}

func TestRegisterScanContiguous(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		return normalHandler(req, conn)
	})
	host, port := srv.hostPort()
	_, snap := runRegisterScan(t, registerScanConfig{
		IP: host, Port: port, Unit: 1, FC: fcReadHoldingRegisters,
		Workers: 2, Timeout: 300 * time.Millisecond, Pacing: -1,
		RetryBase: time.Millisecond, MaxRetries: 1, Limit: 64, BlockSize: 8,
	})
	if !snap.Done || snap.Terminal != 64 || snap.Progress() != 1 {
		t.Fatalf("snap done=%v terminal=%d progress=%f", snap.Done, snap.Terminal, snap.Progress())
	}
	for i := 0; i < 64; i++ {
		if snap.States[i] != stateValid {
			t.Fatalf("state[%d] = %v", i, snap.States[i])
		}
		if v, _ := snap.ValueAt(i); v != uint16(i) {
			t.Fatalf("value[%d] = %d", i, v)
		}
	}
	connections, maxActive, requests, _ := srv.stats()
	if requests != 8 {
		t.Fatalf("requests = %d, want 8", requests)
	}
	if maxActive > 2 {
		t.Fatalf("maxActive = %d, want <= 2", maxActive)
	}
	if connections > 2 {
		t.Fatalf("connections = %d, want <= 2 reused connections", connections)
	}
}

func TestRegisterScanSparseIllegalIsolation(t *testing.T) {
	var mu sync.Mutex
	var requests []testRequest
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		mu.Lock()
		requests = append(requests, req)
		mu.Unlock()
		if req.FC != fcReadHoldingRegisters {
			writeAllTest(conn, exceptionFrame(req, exceptionIllegalFunction))
			return true
		}
		if rangesOverlap(req.Offset, req.Count, 20, 21) {
			writeAllTest(conn, exceptionFrame(req, exceptionIllegalAddress))
			return true
		}
		return normalHandler(req, conn)
	})
	host, port := srv.hostPort()
	_, snap := runRegisterScan(t, registerScanConfig{
		IP: host, Port: port, Unit: 1, FC: fcReadHoldingRegisters,
		Workers: 1, Timeout: 300 * time.Millisecond, Pacing: -1,
		RetryBase: time.Millisecond, MaxRetries: 1, Limit: 32, BlockSize: 8,
	})
	if snap.Terminal != 32 {
		t.Fatalf("terminal = %d", snap.Terminal)
	}
	for i := 0; i < 32; i++ {
		want := stateValid
		if i == 20 {
			want = stateIllegal
		}
		if snap.States[i] != want {
			t.Fatalf("state[%d] = %v, want %v", i, snap.States[i], want)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	foundSingle := false
	for _, req := range requests {
		if req.Offset == 20 && req.Count == 1 {
			foundSingle = true
		}
	}
	if !foundSingle {
		t.Fatalf("illegal address was not isolated: %+v", requests)
	}
}

func TestRegisterScanTimeoutNotSubdivided(t *testing.T) {
	var mu sync.Mutex
	var requests []testRequest
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		mu.Lock()
		requests = append(requests, req)
		mu.Unlock()
		if rangesOverlap(req.Offset, req.Count, 16, 24) {
			return true
		}
		return normalHandler(req, conn)
	})
	host, port := srv.hostPort()
	_, snap := runRegisterScan(t, registerScanConfig{
		IP: host, Port: port, Unit: 1, FC: fcReadHoldingRegisters,
		Workers: 1, Timeout: 50 * time.Millisecond, Pacing: -1,
		RetryBase: time.Millisecond, MaxRetries: 1, Limit: 32, BlockSize: 8,
	})
	for i := 16; i < 24; i++ {
		if snap.States[i] != stateTimeout {
			t.Fatalf("state[%d] = %v, want timeout", i, snap.States[i])
		}
		if snap.Errs[i] != scanErrTimeout {
			t.Fatalf("err[%d] = %v", i, snap.Errs[i])
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for _, req := range requests {
		if req.Count < 8 && rangesOverlap(req.Offset, req.Count, 16, 24) {
			t.Fatalf("timeout block was subdivided: %+v", req)
		}
	}
	if len(requests) > 6 {
		t.Fatalf("requests = %d, want bounded retry without subdivision", len(requests))
	}
}

func TestRegisterScanUnsupportedStops(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		writeAllTest(conn, exceptionFrame(req, exceptionIllegalFunction))
		return true
	})
	host, port := srv.hostPort()
	_, snap := runRegisterScan(t, registerScanConfig{
		IP: host, Port: port, Unit: 1, FC: fcReadHoldingRegisters,
		Workers: 2, Timeout: 300 * time.Millisecond, Pacing: -1,
		RetryBase: time.Millisecond, MaxRetries: 1, Limit: 64, BlockSize: 8,
	})
	if !snap.Unsupported {
		t.Fatal("unsupported flag not set")
	}
	if snap.Terminal != 64 {
		t.Fatalf("terminal = %d", snap.Terminal)
	}
	for i := 0; i < 64; i++ {
		if snap.States[i] != stateUnsupported {
			t.Fatalf("state[%d] = %v", i, snap.States[i])
		}
	}
	if _, _, requests, _ := srv.stats(); requests > 4 {
		t.Fatalf("requests = %d, want scan to stop promptly", requests)
	}
}

func TestRegisterScanBusyRetry(t *testing.T) {
	var count atomic.Int32
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		if count.Add(1) == 1 {
			writeAllTest(conn, exceptionFrame(req, exceptionServerBusy))
			return true
		}
		return normalHandler(req, conn)
	})
	host, port := srv.hostPort()
	_, snap := runRegisterScan(t, registerScanConfig{
		IP: host, Port: port, Unit: 1, FC: fcReadHoldingRegisters,
		Workers: 1, Timeout: 300 * time.Millisecond, Pacing: -1,
		RetryBase: time.Millisecond, MaxRetries: 2, Limit: 8, BlockSize: 8,
	})
	if snap.States[0] != stateValid {
		t.Fatalf("state = %v", snap.States[0])
	}
	if _, _, requests, _ := srv.stats(); requests < 2 {
		t.Fatalf("requests = %d, want a retry", requests)
	}
}

func TestRegisterScanGatewayRetryThenError(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		writeAllTest(conn, exceptionFrame(req, exceptionGatewayTarget))
		return true
	})
	host, port := srv.hostPort()
	_, snap := runRegisterScan(t, registerScanConfig{
		IP: host, Port: port, Unit: 1, FC: fcReadHoldingRegisters,
		Workers: 1, Timeout: 300 * time.Millisecond, Pacing: -1,
		RetryBase: time.Millisecond, MaxRetries: 1, Limit: 8, BlockSize: 8,
	})
	for i := 0; i < 8; i++ {
		if snap.States[i] != stateError {
			t.Fatalf("state[%d] = %v", i, snap.States[i])
		}
		if snap.Errs[i] != scanErrGateway {
			t.Fatalf("err[%d] = %v", i, snap.Errs[i])
		}
	}
	if snap.Unsupported {
		t.Fatal("gateway marked unsupported")
	}
	if _, _, requests, _ := srv.stats(); requests != 2 {
		t.Fatalf("requests = %d, want initial plus one retry", requests)
	}
}

func TestRegisterScanBits(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		return normalHandler(req, conn)
	})
	host, port := srv.hostPort()
	_, snap := runRegisterScan(t, registerScanConfig{
		IP: host, Port: port, Unit: 1, FC: fcReadCoils,
		Workers: 1, Timeout: 300 * time.Millisecond, Pacing: -1,
		RetryBase: time.Millisecond, MaxRetries: 1, Limit: 16, BlockSize: 8,
	})
	for i := 0; i < 16; i++ {
		want := uint16(0)
		if i%2 == 0 {
			want = 1
		}
		if v, _ := snap.ValueAt(i); v != want {
			t.Fatalf("bit value[%d] = %d, want %d", i, v, want)
		}
	}
	if snap.FC != fcReadCoils {
		t.Fatalf("FC = %02X", snap.FC)
	}
}

func TestRegisterScanCancellation(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		time.Sleep(200 * time.Millisecond)
		return normalHandler(req, conn)
	})
	host, port := srv.hostPort()
	scan, err := newRegisterScan(registerScanConfig{
		IP: host, Port: port, Unit: 1, FC: fcReadHoldingRegisters,
		Workers: 2, Timeout: 1 * time.Second, Pacing: -1,
		RetryBase: time.Millisecond, MaxRetries: 1, Limit: 64, BlockSize: 8,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	start := time.Now()
	go func() {
		scan.run(ctx)
		close(done)
	}()
	time.Sleep(30 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(1 * time.Second):
		t.Fatal("scan did not stop after cancellation")
	}
	if elapsed := time.Since(start); elapsed > 700*time.Millisecond {
		t.Fatalf("cancellation took %s", elapsed)
	}
	snap := scan.snapshot()
	if !snap.Cancelled {
		t.Fatal("cancelled flag not set")
	}
	if snap.Terminal >= 64 {
		t.Fatalf("terminal = %d, want partial coverage", snap.Terminal)
	}
	waitFor(t, 500*time.Millisecond, func() bool {
		_, _, _, active := srv.stats()
		return active == 0
	})
}

func TestRegisterScanBudget(t *testing.T) {
	srv := startTestServer(t, func(*testServer, net.Conn, testRequest) bool { return true })
	host, port := srv.hostPort()
	_, snap := runRegisterScan(t, registerScanConfig{
		IP: host, Port: port, Unit: 1, FC: fcReadHoldingRegisters,
		Workers: 2, Timeout: 30 * time.Millisecond, Pacing: -1,
		RetryBase: time.Millisecond, MaxRetries: 2, Limit: 64, BlockSize: 8,
		Budget: 5,
	})
	if !snap.Aborted {
		t.Fatal("aborted flag not set")
	}
	if snap.Terminal != 64 {
		t.Fatalf("terminal = %d", snap.Terminal)
	}
	if _, _, requests, _ := srv.stats(); requests > 5+2 {
		t.Fatalf("requests = %d, want budget plus worker slack", requests)
	}
}

func TestRegisterScanWorkerBoundAndReuse(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		time.Sleep(10 * time.Millisecond)
		return normalHandler(req, conn)
	})
	host, port := srv.hostPort()
	_, snap := runRegisterScan(t, registerScanConfig{
		IP: host, Port: port, Unit: 1, FC: fcReadHoldingRegisters,
		Workers: 4, Timeout: 500 * time.Millisecond, Pacing: -1,
		RetryBase: time.Millisecond, MaxRetries: 1, Limit: 64, BlockSize: 8,
	})
	if snap.Terminal != 64 {
		t.Fatalf("terminal = %d", snap.Terminal)
	}
	connections, maxActive, requests, _ := srv.stats()
	if maxActive > 4 {
		t.Fatalf("maxActive = %d", maxActive)
	}
	if connections > 4 {
		t.Fatalf("connections = %d, want one per worker", connections)
	}
	if requests != 8 {
		t.Fatalf("requests = %d", requests)
	}
}
