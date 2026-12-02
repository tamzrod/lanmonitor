package main

import (
	"context"
	"net"
	"strconv"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestPortOrder(t *testing.T) {
	got := portOrder(500, 505)
	want := []int{502, 500, 501, 503, 504, 505}
	if len(got) != len(want) {
		t.Fatalf("order = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
	if got := portOrder(1, 3); len(got) != 3 || got[0] != 1 || got[2] != 3 {
		t.Fatalf("range without 502 = %v", got)
	}
	if got := portOrder(502, 503); len(got) != 2 || got[0] != 502 || got[1] != 503 {
		t.Fatalf("range starting at 502 = %v", got)
	}
	if got := portOrder(0, 0); got != nil {
		t.Fatalf("empty range = %v", got)
	}
	seen := map[int]bool{}
	for _, p := range portOrder(1, 65535) {
		if seen[p] {
			t.Fatalf("duplicate port %d", p)
		}
		seen[p] = true
	}
	if len(seen) != 65535 {
		t.Fatalf("coverage = %d", len(seen))
	}
	if err := validatePortRange(1, 65535); err != nil {
		t.Fatalf("valid range: %v", err)
	}
	if err := validatePortRange(0, 1); err == nil {
		t.Fatal("port 0 accepted")
	}
	if err := validatePortRange(10, 5); err == nil {
		t.Fatal("reversed range accepted")
	}
}

func fastPortOptions() portScanOptions {
	return portScanOptions{
		Workers:        1,
		ConnectTimeout: 300 * time.Millisecond,
		ProbeTimeout:   400 * time.Millisecond,
		Pacing:         -1,
	}
}

func TestScanPortsConfirmed(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		return normalHandler(req, conn)
	})
	host, port := srv.hostPort()
	var progress [4]int
	results := scanPorts(context.Background(), host, port, port, fastPortOptions(), nil,
		func(scanned, open, filtered, closed int) {
			progress = [4]int{scanned, open, filtered, closed}
		})
	if len(results) != 1 {
		t.Fatalf("results = %d", len(results))
	}
	r := results[0]
	if !r.TCPOpen || r.Modbus != portStateConfirmed {
		t.Fatalf("result = %+v", r)
	}
	if progress != [4]int{1, 1, 0, 0} {
		t.Fatalf("progress = %v", progress)
	}
	if _, _, requests, _ := srv.stats(); requests != 1 {
		t.Fatalf("requests = %d, want probing to stop after confirmation", requests)
	}
}

func TestScanPortsExceptionConfirms(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		writeAllTest(conn, exceptionFrame(req, exceptionIllegalAddress))
		return true
	})
	host, port := srv.hostPort()
	results := scanPorts(context.Background(), host, port, port, fastPortOptions(), nil, nil)
	if len(results) != 1 || results[0].Modbus != portStateConfirmed {
		t.Fatalf("results = %+v", results)
	}
}

func TestScanPortsGateway(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		writeAllTest(conn, exceptionFrame(req, exceptionGatewayTarget))
		return true
	})
	host, port := srv.hostPort()
	results := scanPorts(context.Background(), host, port, port, fastPortOptions(), nil, nil)
	if len(results) != 1 || results[0].Modbus != portStateGateway {
		t.Fatalf("results = %+v", results)
	}
	if !results[0].Modbus.confirmsModbus() {
		t.Fatal("gateway did not confirm Modbus")
	}
}

func TestScanPortsUnconfirmedNonModbus(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, _ testRequest) bool {
		writeAllTest(conn, []byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
		return true
	})
	host, port := srv.hostPort()
	results := scanPorts(context.Background(), host, port, port, fastPortOptions(), nil, nil)
	if len(results) != 1 {
		t.Fatalf("results = %d", len(results))
	}
	r := results[0]
	if !r.TCPOpen || r.Modbus != portStateUnconfirmed {
		t.Fatalf("result = %+v", r)
	}
	if _, _, requests, _ := srv.stats(); requests != len(portProbeSequence) {
		t.Fatalf("requests = %d, want %d bounded probes", requests, len(portProbeSequence))
	}
}

func TestScanPortsFallback(t *testing.T) {
	var mu sync.Mutex
	var seen []byte
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		mu.Lock()
		seen = append(seen, req.FC)
		mu.Unlock()
		if req.FC == fcReadHoldingRegisters {
			return true
		}
		return normalHandler(req, conn)
	})
	host, port := srv.hostPort()
	opts := fastPortOptions()
	opts.ProbeTimeout = 100 * time.Millisecond
	results := scanPorts(context.Background(), host, port, port, opts, nil, nil)
	if len(results) != 1 || results[0].Modbus != portStateConfirmed {
		t.Fatalf("results = %+v", results)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) < 2 || seen[0] != fcReadHoldingRegisters || seen[1] != fcReadInputRegisters {
		t.Fatalf("probe sequence = %v", seen)
	}
}

func TestScanPortsClosed(t *testing.T) {
	port := closedLocalPort(t)
	var progress [4]int
	results := scanPorts(context.Background(), "127.0.0.1", port, port, fastPortOptions(), nil,
		func(scanned, open, filtered, closed int) {
			progress = [4]int{scanned, open, filtered, closed}
		})
	if len(results) != 1 || results[0].TCPOpen || results[0].Modbus != portStateClosed {
		t.Fatalf("results = %+v", results)
	}
	if progress[3] != 1 {
		t.Fatalf("progress = %v", progress)
	}
}

func TestScanPortsFiltered(t *testing.T) {
	opts := fastPortOptions()
	opts.Dial = func(context.Context, string, time.Duration) (net.Conn, error) {
		return nil, timeoutError{}
	}
	results := scanPorts(context.Background(), "127.0.0.1", 1000, 1000, opts, nil, nil)
	if len(results) != 1 || results[0].Modbus != portStateFiltered || results[0].TCPOpen {
		t.Fatalf("results = %+v", results)
	}
}

func TestScanPorts502First(t *testing.T) {
	var mu sync.Mutex
	var order []int
	opts := fastPortOptions()
	opts.Dial = func(_ context.Context, addr string, _ time.Duration) (net.Conn, error) {
		_, portText, _ := net.SplitHostPort(addr)
		p, _ := strconv.Atoi(portText)
		mu.Lock()
		order = append(order, p)
		mu.Unlock()
		return nil, syscall.ECONNREFUSED
	}
	scanPorts(context.Background(), "127.0.0.1", 500, 505, opts, nil, nil)
	mu.Lock()
	defer mu.Unlock()
	if len(order) != 6 {
		t.Fatalf("order = %v", order)
	}
	if order[0] != firstModbusPort {
		t.Fatalf("first port = %d, want 502; order=%v", order[0], order)
	}
	seen := map[int]bool{}
	for _, p := range order {
		if seen[p] {
			t.Fatalf("duplicate port %d in %v", p, order)
		}
		seen[p] = true
	}
}

func TestScanPortsConcurrencyBound(t *testing.T) {
	var mu sync.Mutex
	active, maxActive := 0, 0
	opts := fastPortOptions()
	opts.Workers = 4
	opts.Dial = func(context.Context, string, time.Duration) (net.Conn, error) {
		mu.Lock()
		active++
		if active > maxActive {
			maxActive = active
		}
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		active--
		mu.Unlock()
		return nil, timeoutError{}
	}
	scanPorts(context.Background(), "127.0.0.1", 1000, 1039, opts, nil, nil)
	mu.Lock()
	defer mu.Unlock()
	if maxActive > 4 {
		t.Fatalf("maxActive = %d, want <= 4", maxActive)
	}
	if maxActive < 2 {
		t.Fatalf("maxActive = %d, want concurrency", maxActive)
	}
}

func TestScanPortsCancellation(t *testing.T) {
	opts := fastPortOptions()
	opts.Workers = 4
	opts.Dial = func(ctx context.Context, _ string, _ time.Duration) (net.Conn, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	results := scanPorts(ctx, "127.0.0.1", 1, 1000, opts, nil, nil)
	elapsed := time.Since(start)
	if elapsed > 1*time.Second {
		t.Fatalf("cancellation took %s", elapsed)
	}
	if len(results) >= 1000 {
		t.Fatalf("scan completed %d ports despite cancellation", len(results))
	}
}
