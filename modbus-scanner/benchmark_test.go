package main

import (
	"context"
	"io"
	"net"
	"testing"
	"time"
)

// Simulated benchmarks. They measure the scanner against a local in-process
// server, not real Modbus equipment.
func BenchmarkRegisterScanFullRangeSimulated(b *testing.B) {
	for _, workers := range []int{1, 4, 16} {
		b.Run("workers-"+itoa(workers), func(b *testing.B) {
			srv := startTestServer(b, func(_ *testServer, conn net.Conn, req testRequest) bool {
				return normalHandler(req, conn)
			})
			host, port := srv.hostPort()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				scan, err := newRegisterScan(registerScanConfig{
					IP: host, Port: port, Unit: 1, FC: fcReadHoldingRegisters,
					Workers: workers, Timeout: time.Second, Pacing: -1,
					RetryBase: time.Millisecond, MaxRetries: 1,
				})
				if err != nil {
					b.Fatal(err)
				}
				scan.run(context.Background())
				if snap := scan.snapshot(); snap.Terminal != addressCount {
					b.Fatalf("terminal = %d", snap.Terminal)
				}
			}
			b.StopTimer()
			connections, _, requests, _ := srv.stats()
			b.ReportMetric(float64(connections)/float64(b.N), "connections/op")
			b.ReportMetric(float64(requests)/float64(b.N), "requests/op")
			b.ReportMetric(float64(addressCount)/(float64(b.Elapsed().Nanoseconds())/float64(b.N))*1e9, "addresses/s")
			srv.close()
		})
	}
}

type dummyConn struct{}

func (dummyConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (dummyConn) Write(p []byte) (int, error)      { return len(p), nil }
func (dummyConn) Close() error                     { return nil }
func (dummyConn) LocalAddr() net.Addr              { return dummyAddr{} }
func (dummyConn) RemoteAddr() net.Addr             { return dummyAddr{} }
func (dummyConn) SetDeadline(time.Time) error      { return nil }
func (dummyConn) SetReadDeadline(time.Time) error  { return nil }
func (dummyConn) SetWriteDeadline(time.Time) error { return nil }

type dummyAddr struct{}

func (dummyAddr) Network() string { return "tcp" }
func (dummyAddr) String() string  { return "dummy" }

func BenchmarkPortScanSimulated(b *testing.B) {
	opts := portScanOptions{
		Workers:        32,
		ConnectTimeout: time.Second,
		ProbeTimeout:   time.Second,
		Pacing:         -1,
		Dial: func(context.Context, string, time.Duration) (net.Conn, error) {
			return dummyConn{}, nil
		},
		Probe: func(context.Context, string, int, byte, byte, time.Duration) readOutcome {
			return readOutcome{Kind: outcomeOK}
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		results := scanPorts(context.Background(), "127.0.0.1", 1, 1000, opts, nil, nil)
		if len(results) != 1000 {
			b.Fatalf("results = %d", len(results))
		}
	}
}

func BenchmarkColorBuffer(b *testing.B) {
	snap := scanSnapshot{Limit: addressCount, States: make([]addrState, addressCount)}
	buf := make([]byte, mapCells*4)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fillColorBuffer(snap, buf)
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var digits [8]byte
	i := len(digits)
	for v > 0 {
		i--
		digits[i] = byte('0' + v%10)
		v /= 10
	}
	return string(digits[i:])
}
