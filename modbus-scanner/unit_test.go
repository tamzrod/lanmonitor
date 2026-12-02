package main

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"
)

func TestUnitIDs(t *testing.T) {
	ids := unitIDs()
	if len(ids) != 248 {
		t.Fatalf("len = %d", len(ids))
	}
	if ids[0] != 1 || ids[246] != 247 || ids[247] != 255 {
		t.Fatalf("ids = %v ... %v", ids[:3], ids[len(ids)-3:])
	}
	seen := map[byte]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Fatalf("duplicate unit %d", id)
		}
		seen[id] = true
	}
	for id := byte(248); id <= 254; id++ {
		if seen[id] {
			t.Fatalf("unit %d should not be scanned", id)
		}
	}
}

func TestProbeUnitOK(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		if req.Unit == 7 {
			return normalHandler(req, conn)
		}
		return true
	})
	host, port := srv.hostPort()
	client := newModbusClient(host, port, 80*time.Millisecond)
	defer client.close()
	res := probeUnit(context.Background(), client, 7)
	if res.Kind != outcomeOK {
		t.Fatalf("unit 7 = %+v", res)
	}
	ignored := probeUnit(context.Background(), client, 8)
	if ignored.Kind != outcomeTimeout {
		t.Fatalf("unit 8 = %+v", ignored)
	}
}

func TestProbeUnitException(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		writeAllTest(conn, exceptionFrame(req, exceptionIllegalAddress))
		return true
	})
	host, port := srv.hostPort()
	client := newModbusClient(host, port, 300*time.Millisecond)
	defer client.close()
	res := probeUnit(context.Background(), client, 3)
	if res.Kind != outcomeException || res.Exception != exceptionIllegalAddress {
		t.Fatalf("res = %+v", res)
	}
}

func TestProbeUnitGateway(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		writeAllTest(conn, exceptionFrame(req, exceptionGatewayTarget))
		return true
	})
	host, port := srv.hostPort()
	client := newModbusClient(host, port, 300*time.Millisecond)
	defer client.close()
	res := probeUnit(context.Background(), client, 9)
	if res.Kind != outcomeGateway {
		t.Fatalf("res = %+v", res)
	}
}

func TestProbeUnitFallback(t *testing.T) {
	var mu sync.Mutex
	var seen []byte
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		mu.Lock()
		seen = append(seen, req.FC)
		mu.Unlock()
		if req.FC == fcReadHoldingRegisters {
			writeAllTest(conn, exceptionFrame(req, exceptionIllegalFunction))
			return true
		}
		return normalHandler(req, conn)
	})
	host, port := srv.hostPort()
	client := newModbusClient(host, port, 300*time.Millisecond)
	defer client.close()
	res := probeUnit(context.Background(), client, 1)
	if res.Kind != outcomeOK || res.FC != fcReadInputRegisters {
		t.Fatalf("res = %+v", res)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 2 || seen[0] != fcReadHoldingRegisters || seen[1] != fcReadInputRegisters {
		t.Fatalf("seen = %v", seen)
	}
}

func TestProbeUnitTimeoutNoFallback(t *testing.T) {
	srv := startTestServer(t, func(*testServer, net.Conn, testRequest) bool { return true })
	host, port := srv.hostPort()
	client := newModbusClient(host, port, 80*time.Millisecond)
	defer client.close()
	res := probeUnit(context.Background(), client, 5)
	if res.Kind != outcomeTimeout {
		t.Fatalf("res = %+v", res)
	}
	if _, _, requests, _ := srv.stats(); requests != 1 {
		t.Fatalf("requests = %d, want one probe on timeout", requests)
	}
}

func TestScanUnits(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		return normalHandler(req, conn)
	})
	host, port := srv.hostPort()
	results := scanUnits(context.Background(), host, port, unitScanOptions{
		Workers: 4,
		Timeout: 500 * time.Millisecond,
		Pacing:  -1,
	}, nil, nil)
	if len(results) != len(unitIDs()) {
		t.Fatalf("results = %d", len(results))
	}
	for _, r := range results {
		if r.Kind != outcomeOK {
			t.Fatalf("unit %d = %+v", r.Unit, r)
		}
	}
	byID := map[byte]unitResult{}
	for _, r := range results {
		byID[r.Unit] = r
	}
	if byID[fallbackUnitID].Kind != outcomeOK {
		t.Fatalf("unit 255 = %+v", byID[fallbackUnitID])
	}
	if _, maxActive, _, _ := srv.stats(); maxActive > 4 {
		t.Fatalf("maxActive = %d, want <= 4", maxActive)
	}
}

func TestScanUnitsIgnoredIDs(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		if req.Unit == 7 {
			return normalHandler(req, conn)
		}
		return false
	})
	host, port := srv.hostPort()
	results := scanUnits(context.Background(), host, port, unitScanOptions{
		Workers: 4,
		Timeout: 300 * time.Millisecond,
		Pacing:  -1,
	}, nil, nil)
	if len(results) != len(unitIDs()) {
		t.Fatalf("results = %d", len(results))
	}
	byID := map[byte]unitResult{}
	for _, r := range results {
		byID[r.Unit] = r
	}
	if byID[7].Kind != outcomeOK {
		t.Fatalf("unit 7 = %+v", byID[7])
	}
	if byID[8].Kind == outcomeOK {
		t.Fatalf("unit 8 unexpectedly OK: %+v", byID[8])
	}
}

func TestScanUnitsCancellation(t *testing.T) {
	srv := startTestServer(t, func(_ *testServer, conn net.Conn, req testRequest) bool {
		time.Sleep(200 * time.Millisecond)
		return normalHandler(req, conn)
	})
	host, port := srv.hostPort()
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	results := scanUnits(ctx, host, port, unitScanOptions{
		Workers: 4,
		Timeout: 1 * time.Second,
		Pacing:  -1,
	}, nil, nil)
	elapsed := time.Since(start)
	if elapsed > 800*time.Millisecond {
		t.Fatalf("cancellation took %s", elapsed)
	}
	if len(results) >= len(unitIDs()) {
		t.Fatalf("scan completed %d units despite cancellation", len(results))
	}
}
