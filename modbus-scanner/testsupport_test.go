package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"
)

type testRequest struct {
	TID    uint16
	Unit   byte
	FC     byte
	Offset int
	Count  int
}

type testServer struct {
	t       testing.TB
	ln      net.Listener
	handler func(*testServer, net.Conn, testRequest) bool

	mu          sync.Mutex
	connections int
	active      int
	maxActive   int
	requests    int
	conns       map[net.Conn]bool
	wg          sync.WaitGroup
	closed      bool
}

func startTestServer(t testing.TB, handler func(*testServer, net.Conn, testRequest) bool) *testServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	s := &testServer{t: t, ln: ln, handler: handler, conns: map[net.Conn]bool{}}
	go s.acceptLoop()
	t.Cleanup(s.close)
	return s
}

func (s *testServer) hostPort() (string, int) {
	host, portText, err := net.SplitHostPort(s.ln.Addr().String())
	if err != nil {
		s.t.Fatalf("split addr: %v", err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		s.t.Fatalf("port: %v", err)
	}
	return host, port
}

func (s *testServer) acceptLoop() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			_ = conn.Close()
			return
		}
		s.connections++
		s.active++
		if s.active > s.maxActive {
			s.maxActive = s.active
		}
		s.conns[conn] = true
		s.mu.Unlock()
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer func() {
				s.mu.Lock()
				s.active--
				delete(s.conns, conn)
				s.mu.Unlock()
				_ = conn.Close()
			}()
			s.serve(conn)
		}()
	}
}

func (s *testServer) serve(conn net.Conn) {
	reader := bufio.NewReader(conn)
	for {
		req, err := readTestRequest(reader)
		if err != nil {
			return
		}
		s.mu.Lock()
		s.requests++
		s.mu.Unlock()
		if !s.handler(s, conn, req) {
			return
		}
	}
}

func (s *testServer) stats() (connections, maxActive, requests, active int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.connections, s.maxActive, s.requests, s.active
}

func (s *testServer) close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	conns := make([]net.Conn, 0, len(s.conns))
	for c := range s.conns {
		conns = append(conns, c)
	}
	s.mu.Unlock()
	_ = s.ln.Close()
	for _, c := range conns {
		_ = c.Close()
	}
	s.wg.Wait()
}

func readTestRequest(reader *bufio.Reader) (testRequest, error) {
	var req testRequest
	header := make([]byte, 7)
	if _, err := io.ReadFull(reader, header); err != nil {
		return req, err
	}
	length := int(binary.BigEndian.Uint16(header[4:6]))
	if length < 2 || length > 254 {
		return req, fmt.Errorf("bad length %d", length)
	}
	body := make([]byte, length-1)
	if _, err := io.ReadFull(reader, body); err != nil {
		return req, err
	}
	if len(body) < 5 {
		return req, fmt.Errorf("short PDU")
	}
	req.TID = binary.BigEndian.Uint16(header[0:2])
	req.Unit = header[6]
	req.FC = body[0]
	req.Offset = int(binary.BigEndian.Uint16(body[1:3]))
	req.Count = int(binary.BigEndian.Uint16(body[3:5]))
	return req, nil
}

func writeAllTest(conn net.Conn, data []byte) {
	for len(data) > 0 {
		n, err := conn.Write(data)
		if err != nil {
			return
		}
		data = data[n:]
	}
}

func frameFor(tid uint16, unit, fc byte, pdu []byte) []byte {
	frame := make([]byte, 7+len(pdu))
	binary.BigEndian.PutUint16(frame[0:2], tid)
	binary.BigEndian.PutUint16(frame[2:4], 0)
	binary.BigEndian.PutUint16(frame[4:6], uint16(1+len(pdu)))
	frame[6] = unit
	copy(frame[7:], pdu)
	return frame
}

func registerFrame(req testRequest, values []uint16) []byte {
	pdu := make([]byte, 2+len(values)*2)
	pdu[0] = req.FC
	pdu[1] = byte(len(values) * 2)
	for i, v := range values {
		binary.BigEndian.PutUint16(pdu[2+i*2:], v)
	}
	return frameFor(req.TID, req.Unit, req.FC, pdu)
}

func bitsFrame(req testRequest, bits []bool) []byte {
	byteCount := (len(bits) + 7) / 8
	pdu := make([]byte, 2+byteCount)
	pdu[0] = req.FC
	pdu[1] = byte(byteCount)
	for i, b := range bits {
		if b {
			pdu[2+i/8] |= 1 << uint(i%8)
		}
	}
	return frameFor(req.TID, req.Unit, req.FC, pdu)
}

func exceptionFrame(req testRequest, code byte) []byte {
	return frameFor(req.TID, req.Unit, req.FC|exceptionFlag, []byte{req.FC | exceptionFlag, code})
}

func normalHandler(req testRequest, conn net.Conn) bool {
	if req.FC == fcReadCoils || req.FC == fcReadDiscreteInputs {
		bits := make([]bool, req.Count)
		for i := range bits {
			bits[i] = (req.Offset+i)%2 == 0
		}
		writeAllTest(conn, bitsFrame(req, bits))
		return true
	}
	values := make([]uint16, req.Count)
	for i := range values {
		values[i] = uint16(req.Offset + i)
	}
	writeAllTest(conn, registerFrame(req, values))
	return true
}

func rangesOverlap(offset, count, start, end int) bool {
	return offset < end && start < offset+count
}

type timeoutError struct{}

func (timeoutError) Error() string   { return "test timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

func waitFor(t *testing.T, timeout time.Duration, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("condition not met within %s", timeout)
}
