package main

import (
	"fmt"
	"testing"
	"unsafe"
)

// TestSpecUsableCounts pins the usable address count of every supported CIDR.
func TestSpecUsableCounts(t *testing.T) {
	cases := []struct {
		cidr   string
		usable int
		cols   int
		rows   int
	}{
		{"192.168.1.0/24", 254, 16, 16},
		{"192.168.2.0/23", 510, 32, 16},
		{"192.168.0.0/22", 1022, 32, 32},
		{"10.0.0.0/21", 2046, 64, 32},
		{"10.0.0.0/20", 4094, 64, 64},
		{"10.0.0.0/19", 8190, 128, 64},
		{"10.0.0.0/18", 16382, 128, 128},
		{"10.0.0.0/17", 32766, 256, 128},
		{"10.0.0.0/16", 65534, 256, 256},
	}
	for _, tc := range cases {
		spec, err := parseSpec(tc.cidr)
		if err != nil {
			t.Fatalf("parseSpec(%q): %v", tc.cidr, err)
		}
		if spec.usable != tc.usable {
			t.Errorf("%s usable = %d, want %d", tc.cidr, spec.usable, tc.usable)
		}
		if spec.cols != tc.cols || spec.rows != tc.rows {
			t.Errorf("%s grid = %dx%d, want %dx%d", tc.cidr, spec.cols, spec.rows, tc.cols, tc.rows)
		}
		if spec.canonical() != tc.cidr {
			t.Errorf("canonical = %q, want %q", spec.canonical(), tc.cidr)
		}
	}
}

// TestSpecSlotsCoverUsableHosts checks that the canvas has one cell per usable
// address and that the network and broadcast slots are the only unused ones.
func TestSpecSlotsCoverUsableHosts(t *testing.T) {
	for _, cidr := range []string{"192.168.1.0/24", "192.168.0.0/22", "10.0.0.0/16"} {
		spec, err := parseSpec(cidr)
		if err != nil {
			t.Fatal(err)
		}
		seen := make(map[int]bool, spec.usable)
		for row := 0; row < spec.rows; row++ {
			for col := 0; col < spec.cols; col++ {
				i, ok := spec.cell(col, row)
				if !ok {
					continue
				}
				if i < 1 || i > spec.usable {
					t.Fatalf("%s cell(%d,%d) = %d out of range", cidr, col, row, i)
				}
				if seen[i] {
					t.Fatalf("%s cell(%d,%d) repeats host %d", cidr, col, row, i)
				}
				seen[i] = true
			}
		}
		if len(seen) != spec.usable {
			t.Errorf("%s covers %d hosts, want %d", cidr, len(seen), spec.usable)
		}
		// The map is host-packed: cell 0 is the first usable address. The two
		// trailing slots stand for the network and broadcast addresses.
		if i, ok := spec.cell(0, 0); !ok || i != 1 {
			t.Errorf("%s cell(0,0) = %d,%v, want host 1", cidr, i, ok)
		}
		for slot := spec.usable; slot < spec.slots; slot++ {
			col, row := spec.slotXY(slot)
			if i, ok := spec.cell(col, row); ok {
				t.Errorf("%s unused slot %d maps to host %d", cidr, slot, i)
			}
		}
	}
}

// TestSpecKeepsIntermediateZeroAnd255 covers the requirement that only the real
// network and broadcast addresses are excluded.
func TestSpecKeepsIntermediateZeroAnd255(t *testing.T) {
	spec, err := parseSpec("10.0.0.0/16")
	if err != nil {
		t.Fatal(err)
	}
	for _, addr := range [][4]byte{
		{10, 0, 1, 0},
		{10, 0, 1, 255},
		{10, 0, 255, 254},
		{10, 0, 128, 0},
	} {
		i, ok := spec.indexOf(addr)
		if !ok {
			t.Fatalf("%v was excluded from 10.0.0.0/16", addr)
		}
		if got := spec.addr(i); got != addr {
			t.Errorf("indexOf/add round trip = %v, want %v", got, addr)
		}
	}
	if _, ok := spec.indexOf([4]byte{10, 0, 0, 0}); ok {
		t.Error("network address was included")
	}
	if _, ok := spec.indexOf([4]byte{10, 0, 255, 255}); ok {
		t.Error("broadcast address was included")
	}
	if _, ok := spec.indexOf([4]byte{10, 1, 0, 0}); ok {
		t.Error("address outside the subnet was included")
	}
}

// TestSpecAddressMappingIsDeterministic checks that index, address and canvas
// cell always agree, for every supported size, by sampling.
func TestSpecAddressMappingIsDeterministic(t *testing.T) {
	for ones := minPrefix; ones <= maxPrefix; ones++ {
		cidr := fmt.Sprintf("10.0.0.0/%d", ones)
		spec, err := parseSpec(cidr)
		if err != nil {
			t.Fatalf("%s: %v", cidr, err)
		}
		step := spec.usable / 97
		if step < 1 {
			step = 1
		}
		for i := 1; i <= spec.usable; i += step {
			addr := spec.addr(i)
			back, ok := spec.indexOf(addr)
			if !ok || back != i {
				t.Fatalf("%s host %d -> %v -> %d,%v", cidr, i, addr, back, ok)
			}
			col, row := spec.slotXY(spec.slotOf(i))
			if got, ok := spec.cell(col, row); !ok || got != i {
				t.Fatalf("%s host %d at (%d,%d) maps to %d,%v", cidr, i, col, row, got, ok)
			}
		}
	}
}

func TestSpecNetworkAndBroadcast(t *testing.T) {
	cases := []struct {
		cidr      string
		network   [4]byte
		broadcast [4]byte
	}{
		{"192.168.1.0/24", [4]byte{192, 168, 1, 0}, [4]byte{192, 168, 1, 255}},
		{"192.168.2.0/23", [4]byte{192, 168, 2, 0}, [4]byte{192, 168, 3, 255}},
		{"10.0.0.0/16", [4]byte{10, 0, 0, 0}, [4]byte{10, 0, 255, 255}},
	}
	for _, tc := range cases {
		spec, err := parseSpec(tc.cidr)
		if err != nil {
			t.Fatal(err)
		}
		if spec.network() != tc.network || spec.broadcast() != tc.broadcast {
			t.Errorf("%s network/broadcast = %v/%v, want %v/%v",
				tc.cidr, spec.network(), spec.broadcast(), tc.network, tc.broadcast)
		}
		if spec.addr(1) != uint32ToIP(ipToUint32(tc.network)+1) {
			t.Errorf("%s first host = %v", tc.cidr, spec.addr(1))
		}
		if spec.addr(spec.usable) != uint32ToIP(ipToUint32(tc.broadcast)-1) {
			t.Errorf("%s last host = %v", tc.cidr, spec.addr(spec.usable))
		}
	}
}

func TestSpecContains(t *testing.T) {
	spec, err := parseSpec("172.16.4.0/22")
	if err != nil {
		t.Fatal(err)
	}
	for _, addr := range [][4]byte{{172, 16, 4, 0}, {172, 16, 7, 255}} {
		if !spec.contains(addr) {
			t.Errorf("%v should be inside %s", addr, spec)
		}
	}
	for _, addr := range [][4]byte{{172, 16, 3, 255}, {172, 16, 8, 0}} {
		if spec.contains(addr) {
			t.Errorf("%v should be outside %s", addr, spec)
		}
	}
}

func TestParseSpecRejectsUnsupported(t *testing.T) {
	for _, text := range []string{"10.0.0.0/15", "10.0.0.0/8", "10.0.0.0/25", "10.0.0.0/30", "10.0.0.0/0"} {
		if spec, err := parseSpec(text); err == nil {
			t.Errorf("parseSpec(%q) = %v, want an error", text, spec)
		}
	}
}

// TestHostRecordStaysSmall keeps the per-address cost low: a /16 adds 65,535
// records to the map and the record must not carry payloads or strings.
func TestHostRecordStaysSmall(t *testing.T) {
	if sz := unsafe.Sizeof(hostRecord{}); sz > 16 {
		t.Errorf("sizeof(hostRecord) = %d bytes, want <= 16", sz)
	} else {
		t.Logf("sizeof(hostRecord) = %d bytes; a /16 map costs about %d KB", sz,
			(sz*uintptr(65535))/1024)
	}
}
