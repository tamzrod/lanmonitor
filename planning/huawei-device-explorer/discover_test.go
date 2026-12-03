package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
	"time"
)

func metadataValues(unit byte, address int) ([]uint16, bool) {
	switch address {
	case regExtendedPort:
		return []uint16{5}, true
	case regDeviceSN:
		words := make([]uint16, regDeviceSNCount)
		for i := range words {
			words[i] = uint16(unit)*100 + uint16(i)
		}
		return words, true
	case regEquipmentType:
		return []uint16{2, 7, 502, uint16(unit)}, true
	case regAlias:
		return aliasWords(fmt.Sprintf("INV-%d", unit)), true
	case regStatus:
		return []uint16{0xB001}, true
	default:
		return nil, false
	}
}

func discoveryHandler(partialUnit byte, continuationNext byte) func(testRequest) testResponse {
	return func(req testRequest) testResponse {
		pdu := req.PDU
		if len(pdu) == 0 {
			return testResponse{Close: true}
		}
		switch pdu[0] {
		case fcReadDeviceIdentification:
			if len(pdu) < 4 {
				return testResponse{Close: true}
			}
			readCode, objectID := pdu[2], pdu[3]
			switch req.Unit {
			case 0:
				if readCode == readDeviceIDBasic && objectID == objectVendorName {
					return testResponse{Frames: [][]byte{deviceIDFrame(req.TID, 0, readCode, 1, 0, 0,
						basicObjects("Huawei", "SmartLogger", "V300R023C10"))}}
				}
				if readCode == readDeviceIDExtended && objectID == deviceListStartObject {
					objects := []deviceIDObject{
						{ID: deviceCountObject, Value: []byte{2}},
						{ID: 0x88, Value: []byte("1=SUN2000-5KTL;2=V100;3=Modbus;4=ESN-A;5=0")},
						{ID: 0x8A, Value: []byte("1=SUN2000-5KTL;2=V100;3=Modbus;4=ESN-A;5=0")},
					}
					more := byte(0xFF)
					next := continuationNext
					if continuationNext == 0 {
						more = 0
						next = 0
					}
					return testResponse{Frames: [][]byte{deviceIDFrame(req.TID, 0, readCode, 3, more, next, objects)}}
				}
				if readCode == readDeviceIDExtended && objectID == 0x8B {
					objects := []deviceIDObject{
						{ID: 0x8B, Value: []byte("1=SUN2000-3KTL;2=V100;3=Modbus;4=ESN-B;5=1")},
					}
					return testResponse{Frames: [][]byte{deviceIDFrame(req.TID, 0, readCode, 3, 0, 0, objects)}}
				}
				return testResponse{Frames: [][]byte{deviceIDException(req.TID, req.Unit, exceptionIllegalAddress)}}
			case 1, 2:
				if readCode == readDeviceIDBasic && objectID == objectVendorName {
					return testResponse{Frames: [][]byte{deviceIDFrame(req.TID, req.Unit, readCode, 1, 0, 0,
						basicObjects("Huawei", "SUN2000", "V100R001C00"))}}
				}
				return testResponse{Frames: [][]byte{deviceIDException(req.TID, req.Unit, exceptionIllegalFunction)}}
			default:
				return testResponse{Close: true}
			}
		case fcReadHoldingRegisters:
			if len(pdu) < 5 {
				return testResponse{Close: true}
			}
			address := int(binary.BigEndian.Uint16(pdu[1:3]))
			count := int(binary.BigEndian.Uint16(pdu[3:5]))
			if req.Unit == partialUnit && address == regStatus {
				return testResponse{Frames: [][]byte{fc03Exception(req.TID, req.Unit, exceptionIllegalAddress)}}
			}
			values, ok := metadataValues(req.Unit, address)
			if !ok || len(values) != count {
				return testResponse{Frames: [][]byte{fc03Exception(req.TID, req.Unit, exceptionIllegalAddress)}}
			}
			return testResponse{Frames: [][]byte{fc03Response(req.TID, req.Unit, values)}}
		default:
			return testResponse{Close: true}
		}
	}
}

func TestDiscoverFull(t *testing.T) {
	s := newTestServer(t, discoveryHandler(0xFF, 0x8B))
	ip, port := s.hostPort(t)
	res := discover(context.Background(), DiscoverOptions{
		Endpoint:             Endpoint{IP: ip, Port: port},
		IncludeLogicalIDScan: true,
		RequestTimeout:       200 * time.Millisecond,
		Pacing:               time.Millisecond,
		MaxAttempts:          1,
		RequestBudget:        4096,
	}, nil)
	if res.Cancelled {
		t.Fatal("unexpected cancellation")
	}
	if len(res.Devices) != 6 {
		t.Fatalf("devices = %d: %+v", len(res.Devices), res.Devices)
	}
	var smart, descriptions, routes int
	duplicateESN := 0
	for _, d := range res.Devices {
		switch d.Source {
		case SourceSmartLogger:
			smart++
			if d.Quality != QualityVerified {
				t.Fatalf("SmartLogger quality %v", d.Quality)
			}
			if d.Manufacturer != "Huawei" || d.Firmware != "V300R023C10" {
				t.Fatalf("SmartLogger identity %+v", d)
			}
			if d.Alias != "INV-0" || d.StatusText != "online (B001)" {
				t.Fatalf("SmartLogger metadata %+v", d)
			}
		case SourceDescription:
			descriptions++
			if d.Quality != QualityDescription {
				t.Fatalf("description quality %v", d.Quality)
			}
			if d.DuplicateESN {
				duplicateESN++
			}
		case SourceRoute:
			routes++
			if d.Quality != QualityVerified {
				t.Fatalf("route %v quality %v", d.LogicalIDText(), d.Quality)
			}
		}
	}
	if smart != 1 || descriptions != 3 || routes != 2 {
		t.Fatalf("smart=%d descriptions=%d routes=%d", smart, descriptions, routes)
	}
	if duplicateESN != 2 {
		t.Fatalf("duplicate ESN flags = %d, want 2", duplicateESN)
	}
	if res.DeviceCount == nil || *res.DeviceCount != 2 || !res.CountUnverified {
		t.Fatalf("device count %+v unverified=%v", res.DeviceCount, res.CountUnverified)
	}
	if len(res.UnknownIDs) != 245 {
		t.Fatalf("unknown IDs = %d, want 245", len(res.UnknownIDs))
	}
	if res.Requests == 0 {
		t.Fatal("no requests recorded")
	}
	if !hasNote(res.Notes, "unknown, not absent") {
		t.Fatalf("missing unknown note: %v", res.Notes)
	}
	if !hasNote(res.Notes, "count") {
		t.Fatalf("missing count ambiguity note: %v", res.Notes)
	}
}

func TestDiscoverPartialMetadata(t *testing.T) {
	s := newTestServer(t, discoveryHandler(1, 0))
	ip, port := s.hostPort(t)
	res := discover(context.Background(), DiscoverOptions{
		Endpoint:             Endpoint{IP: ip, Port: port},
		IncludeLogicalIDScan: true,
		RequestTimeout:       200 * time.Millisecond,
		Pacing:               time.Millisecond,
		MaxAttempts:          1,
		RequestBudget:        4096,
	}, nil)
	var route1, route2 *Device
	for i := range res.Devices {
		d := &res.Devices[i]
		if d.Source == SourceRoute && d.LogicalID != nil {
			if *d.LogicalID == 1 {
				route1 = d
			}
			if *d.LogicalID == 2 {
				route2 = d
			}
		}
	}
	if route1 == nil || route2 == nil {
		t.Fatal("routes not found")
	}
	if route1.Quality != QualityPartial {
		t.Fatalf("route 1 quality %v", route1.Quality)
	}
	if len(route1.MetadataFailures) == 0 {
		t.Fatal("route 1 metadata failure not recorded")
	}
	if route2.Quality != QualityVerified {
		t.Fatalf("route 2 quality %v", route2.Quality)
	}
}

func TestDiscoverNoResponse(t *testing.T) {
	s := newTestServer(t, func(req testRequest) testResponse { return testResponse{Silent: true} })
	ip, port := s.hostPort(t)
	res := discover(context.Background(), DiscoverOptions{
		Endpoint:       Endpoint{IP: ip, Port: port},
		RequestTimeout: 80 * time.Millisecond,
		Pacing:         time.Millisecond,
		MaxAttempts:    1,
		RequestBudget:  16,
	}, nil)
	if len(res.Devices) != 0 {
		t.Fatalf("unexpected devices %+v", res.Devices)
	}
	if !hasNote(res.Notes, "unknown, not absent") {
		t.Fatalf("missing unknown note: %v", res.Notes)
	}
}

func TestDiscoverRepeatedContinuation(t *testing.T) {
	s := newTestServer(t, discoveryHandler(0xFF, deviceListStartObject))
	ip, port := s.hostPort(t)
	res := discover(context.Background(), DiscoverOptions{
		Endpoint:       Endpoint{IP: ip, Port: port},
		RequestTimeout: 200 * time.Millisecond,
		Pacing:         time.Millisecond,
		MaxAttempts:    1,
		RequestBudget:  64,
	}, nil)
	if !hasNote(res.Notes, "did not progress") && !hasNote(res.Notes, "repeated") {
		t.Fatalf("missing continuation guard note: %v", res.Notes)
	}
}

func TestDiscoverCancellation(t *testing.T) {
	s := newTestServer(t, func(req testRequest) testResponse {
		return testResponse{Frames: [][]byte{deviceIDFrame(req.TID, req.Unit, readDeviceIDBasic, 1, 0, 0,
			basicObjects("Huawei", "SmartLogger", "V1"))}, Delay: 20 * time.Millisecond}
	})
	ip, port := s.hostPort(t)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(60 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	res := discover(ctx, DiscoverOptions{
		Endpoint:             Endpoint{IP: ip, Port: port},
		IncludeLogicalIDScan: true,
		RequestTimeout:       time.Second,
		Pacing:               time.Millisecond,
		MaxAttempts:          1,
		RequestBudget:        4096,
	}, nil)
	if !res.Cancelled {
		t.Fatalf("expected cancellation, notes=%v", res.Notes)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("cancellation took too long: %v", elapsed)
	}
}

func TestDiscoverBudget(t *testing.T) {
	s := newTestServer(t, discoveryHandler(0xFF, 0x8B))
	ip, port := s.hostPort(t)
	res := discover(context.Background(), DiscoverOptions{
		Endpoint:             Endpoint{IP: ip, Port: port},
		IncludeLogicalIDScan: true,
		RequestTimeout:       200 * time.Millisecond,
		Pacing:               time.Millisecond,
		MaxAttempts:          1,
		RequestBudget:        2,
	}, nil)
	if !res.BudgetExhausted {
		t.Fatalf("expected budget exhaustion, notes=%v", res.Notes)
	}
	if res.Requests > 3 {
		t.Fatalf("requests = %d exceeded the budget", res.Requests)
	}
}

func TestDiscoverDeviceListUnavailableStillScansIDs(t *testing.T) {
	s := newTestServer(t, func(req testRequest) testResponse {
		if len(req.PDU) == 0 {
			return testResponse{Close: true}
		}
		if req.PDU[0] == fcReadDeviceIdentification {
			if len(req.PDU) < 4 {
				return testResponse{Close: true}
			}
			readCode, objectID := req.PDU[2], req.PDU[3]
			if readCode == readDeviceIDBasic && objectID == objectVendorName && (req.Unit == 0 || req.Unit == 1) {
				return testResponse{Frames: [][]byte{deviceIDFrame(req.TID, req.Unit, readCode, 1, 0, 0,
					basicObjects("Huawei", "SmartLogger", "V1"))}}
			}
			return testResponse{Frames: [][]byte{deviceIDException(req.TID, req.Unit, exceptionIllegalFunction)}}
		}
		if req.PDU[0] == fcReadHoldingRegisters {
			address := int(binary.BigEndian.Uint16(req.PDU[1:3]))
			count := int(binary.BigEndian.Uint16(req.PDU[3:5]))
			if values, ok := metadataValues(req.Unit, address); ok && len(values) == count {
				return testResponse{Frames: [][]byte{fc03Response(req.TID, req.Unit, values)}}
			}
		}
		return testResponse{Frames: [][]byte{fc03Exception(req.TID, req.Unit, exceptionIllegalAddress)}}
	})
	ip, port := s.hostPort(t)
	res := discover(context.Background(), DiscoverOptions{
		Endpoint:             Endpoint{IP: ip, Port: port},
		IncludeLogicalIDScan: true,
		RequestTimeout:       200 * time.Millisecond,
		Pacing:               time.Millisecond,
		MaxAttempts:          1,
		RequestBudget:        4096,
	}, nil)
	if !hasNote(res.Notes, "device list unavailable") {
		t.Fatalf("missing device-list note: %v", res.Notes)
	}
	found := false
	for _, d := range res.Devices {
		if d.Source == SourceRoute && d.LogicalID != nil && *d.LogicalID == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("explicit ID scan did not proceed after the device list failed: %+v", res.Devices)
	}
}

func TestDiscoverSmartLoggerException(t *testing.T) {
	s := newTestServer(t, func(req testRequest) testResponse {
		if len(req.PDU) > 0 && req.PDU[0] == fcReadDeviceIdentification {
			return testResponse{Frames: [][]byte{deviceIDException(req.TID, req.Unit, exceptionIllegalFunction)}}
		}
		return testResponse{Frames: [][]byte{fc03Exception(req.TID, req.Unit, exceptionIllegalFunction)}}
	})
	ip, port := s.hostPort(t)
	res := discover(context.Background(), DiscoverOptions{
		Endpoint:       Endpoint{IP: ip, Port: port},
		RequestTimeout: 200 * time.Millisecond,
		Pacing:         time.Millisecond,
		MaxAttempts:    1,
		RequestBudget:  64,
	}, nil)
	if len(res.Devices) == 0 {
		t.Fatal("expected a SmartLogger row for a responding route")
	}
	if res.Devices[0].Quality != QualityIdentityOnly {
		t.Fatalf("quality %v", res.Devices[0].Quality)
	}
	if !hasNote(res.Notes, "exception") {
		t.Fatalf("missing exception note: %v", res.Notes)
	}
}

func hasNote(notes []string, substring string) bool {
	for _, note := range notes {
		if strings.Contains(note, substring) {
			return true
		}
	}
	return false
}
