package main

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"sync"
	"testing"
	"time"
)

type testRequest struct {
	TID  uint16
	Unit byte
	PDU  []byte
	Raw  []byte
}

type testResponse struct {
	Frames [][]byte
	Delay  time.Duration
	Close  bool
	Silent bool
}

type testServer struct {
	ln      net.Listener
	handler func(testRequest) testResponse
	frag    bool

	mu       sync.Mutex
	requests []testRequest
	conns    int
	active   int
	maxConns int
	wg       sync.WaitGroup
	done     chan struct{}
}

func newTestServer(t *testing.T, handler func(testRequest) testResponse) *testServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	s := &testServer{ln: ln, handler: handler, done: make(chan struct{})}
	s.wg.Add(1)
	go s.acceptLoop()
	t.Cleanup(s.close)
	return s
}

func (s *testServer) acceptLoop() {
	defer s.wg.Done()
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		s.conns++
		s.active++
		if s.active > s.maxConns {
			s.maxConns = s.active
		}
		s.mu.Unlock()
		s.wg.Add(1)
		go s.handle(conn)
	}
}

func (s *testServer) handle(conn net.Conn) {
	defer s.wg.Done()
	defer conn.Close()
	defer func() {
		s.mu.Lock()
		s.active--
		s.mu.Unlock()
	}()
	reader := bufio.NewReader(conn)
	for {
		header := make([]byte, 6)
		if _, err := io.ReadFull(reader, header); err != nil {
			return
		}
		length := int(binary.BigEndian.Uint16(header[4:6]))
		if length < 0 || length > 4096 {
			return
		}
		body := make([]byte, length)
		if _, err := io.ReadFull(reader, body); err != nil {
			return
		}
		raw := append(append([]byte(nil), header...), body...)
		req := testRequest{
			TID:  binary.BigEndian.Uint16(header[0:2]),
			Unit: body[0],
			PDU:  append([]byte(nil), body[1:]...),
			Raw:  raw,
		}
		s.mu.Lock()
		s.requests = append(s.requests, req)
		s.mu.Unlock()
		resp := s.handler(req)
		s.mu.Lock()
		frag := s.frag
		s.mu.Unlock()
		if resp.Delay > 0 {
			select {
			case <-time.After(resp.Delay):
			case <-s.done:
				return
			}
		}
		if resp.Silent {
			continue
		}
		for _, frame := range resp.Frames {
			if frame == nil {
				continue
			}
			if frag {
				if err := writeFragmented(conn, frame); err != nil {
					return
				}
			} else if _, err := conn.Write(frame); err != nil {
				return
			}
		}
		if resp.Close {
			return
		}
	}
}

func writeFragmented(conn net.Conn, frame []byte) error {
	for i := 0; i < len(frame); i += 2 {
		end := i + 2
		if end > len(frame) {
			end = len(frame)
		}
		if _, err := conn.Write(frame[i:end]); err != nil {
			return err
		}
		time.Sleep(200 * time.Microsecond)
	}
	return nil
}

func (s *testServer) close() {
	select {
	case <-s.done:
		return
	default:
		close(s.done)
	}
	_ = s.ln.Close()
	s.wg.Wait()
}

func (s *testServer) hostPort(t *testing.T) (string, int) {
	t.Helper()
	addr := s.ln.Addr().(*net.TCPAddr)
	return addr.IP.String(), addr.Port
}

func (s *testServer) requestCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.requests)
}

func (s *testServer) requestsSnapshot() []testRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]testRequest(nil), s.requests...)
}

func (s *testServer) maxConcurrent() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.maxConns
}

func (s *testServer) connectionCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conns
}

func (s *testServer) setFragment(on bool) {
	s.mu.Lock()
	s.frag = on
	s.mu.Unlock()
}

func mbap(tid uint16, unit byte, pdu []byte) []byte {
	frame := make([]byte, 6+1+len(pdu))
	binary.BigEndian.PutUint16(frame[0:2], tid)
	binary.BigEndian.PutUint16(frame[2:4], 0)
	binary.BigEndian.PutUint16(frame[4:6], uint16(1+len(pdu)))
	frame[6] = unit
	copy(frame[7:], pdu)
	return frame
}

func fc03Response(tid uint16, unit byte, values []uint16) []byte {
	pdu := make([]byte, 2+len(values)*2)
	pdu[0] = fcReadHoldingRegisters
	pdu[1] = byte(len(values) * 2)
	for i, v := range values {
		binary.BigEndian.PutUint16(pdu[2+i*2:], v)
	}
	return mbap(tid, unit, pdu)
}

func fc03Exception(tid uint16, unit, code byte) []byte {
	return mbap(tid, unit, []byte{fcReadHoldingRegisters | exceptionFlag, code})
}

func deviceIDFrame(tid uint16, unit, readCode, conformity, more, next byte, objects []deviceIDObject) []byte {
	pdu := []byte{fcReadDeviceIdentification, meiTypeReadDeviceID, readCode, conformity, more, next, byte(len(objects))}
	for _, obj := range objects {
		pdu = append(pdu, obj.ID, byte(len(obj.Value)))
		pdu = append(pdu, obj.Value...)
	}
	return mbap(tid, unit, pdu)
}

func deviceIDException(tid uint16, unit, code byte) []byte {
	return mbap(tid, unit, []byte{fcReadDeviceIdentification | exceptionFlag, code})
}

func deviceIDExceptionC1(tid uint16, unit, code byte) []byte {
	return mbap(tid, unit, []byte{fc2bAlternateException, code})
}

func basicObjects(manufacturer, product, revision string) []deviceIDObject {
	return []deviceIDObject{
		{ID: objectVendorName, Value: []byte(manufacturer)},
		{ID: objectProductCode, Value: []byte(product)},
		{ID: objectMajorMinorRevision, Value: []byte(revision)},
	}
}

func metadataFrames(tid uint16, unit byte, values map[int][]uint16) map[int][]byte {
	out := map[int][]byte{}
	for _, block := range metadataBlocks {
		if vals, ok := values[block.Address]; ok {
			out[block.Address] = fc03Response(tid, unit, vals)
		}
	}
	return out
}
