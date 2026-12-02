package main

import (
	"testing"
	"time"
)

func portRowsForSort() []portResult {
	return []portResult{
		{Port: 10, TCPOpen: true, Modbus: portStateConfirmed, Latency: 100 * time.Millisecond, Detail: "zeta"},
		{Port: 2, TCPOpen: false, Modbus: portStateClosed, Latency: 2 * time.Millisecond, Detail: "alpha"},
		{Port: 1, TCPOpen: true, Modbus: portStateUnconfirmed, Latency: 10 * time.Millisecond, Detail: "beta"},
	}
}

func TestSortPortNumeric(t *testing.T) {
	rows := portRowsForSort()
	sortPortResults(rows, sortState{Column: 0, Asc: true})
	if rows[0].Port != 1 || rows[1].Port != 2 || rows[2].Port != 10 {
		t.Fatalf("ascending ports = %d,%d,%d", rows[0].Port, rows[1].Port, rows[2].Port)
	}
	sortPortResults(rows, sortState{Column: 0, Asc: false})
	if rows[0].Port != 10 || rows[1].Port != 2 || rows[2].Port != 1 {
		t.Fatalf("descending ports = %d,%d,%d", rows[0].Port, rows[1].Port, rows[2].Port)
	}
}

func TestSortPortLatencyUsesDuration(t *testing.T) {
	rows := portRowsForSort()
	sortPortResults(rows, sortState{Column: 3, Asc: true})
	if rows[0].Latency != 2*time.Millisecond || rows[1].Latency != 10*time.Millisecond || rows[2].Latency != 100*time.Millisecond {
		t.Fatalf("latency order = %v,%v,%v", rows[0].Latency, rows[1].Latency, rows[2].Latency)
	}
}

func TestSortPortStatusRank(t *testing.T) {
	rows := []portResult{
		{Port: 1, Modbus: portStateConfirmed},
		{Port: 2, Modbus: portStateClosed},
		{Port: 3, Modbus: portStateGateway},
		{Port: 4, Modbus: portStateFiltered},
		{Port: 5, Modbus: portStateUnconfirmed},
	}
	sortPortResults(rows, sortState{Column: 2, Asc: true})
	want := []modbusPortState{portStateClosed, portStateFiltered, portStateUnconfirmed, portStateGateway, portStateConfirmed}
	for i, w := range want {
		if rows[i].Modbus != w {
			t.Fatalf("row %d state = %v, want %v", i, rows[i].Modbus, w)
		}
	}
}

func TestSortPortTieBreaksByPort(t *testing.T) {
	rows := []portResult{
		{Port: 3, Latency: time.Millisecond},
		{Port: 1, Latency: time.Millisecond},
		{Port: 2, Latency: time.Millisecond},
	}
	sortPortResults(rows, sortState{Column: 3, Asc: true})
	if rows[0].Port != 1 || rows[1].Port != 2 || rows[2].Port != 3 {
		t.Fatalf("tie order = %d,%d,%d", rows[0].Port, rows[1].Port, rows[2].Port)
	}
}

func TestSortUnitNumeric(t *testing.T) {
	rows := []unitResult{{Unit: 10}, {Unit: 2}, {Unit: 1}}
	sortUnitResults(rows, sortState{Column: 0, Asc: true})
	if rows[0].Unit != 1 || rows[1].Unit != 2 || rows[2].Unit != 10 {
		t.Fatalf("unit order = %d,%d,%d", rows[0].Unit, rows[1].Unit, rows[2].Unit)
	}
}

func TestSortUnitResultRank(t *testing.T) {
	rows := []unitResult{
		{Unit: 9, Kind: outcomeTimeout},
		{Unit: 8, Kind: outcomeException},
		{Unit: 7, Kind: outcomeOK},
	}
	sortUnitResults(rows, sortState{Column: 1, Asc: true})
	if rows[0].Kind != outcomeOK || rows[1].Kind != outcomeException || rows[2].Kind != outcomeTimeout {
		t.Fatalf("result order = %v,%v,%v", rows[0].Kind, rows[1].Kind, rows[2].Kind)
	}
}

func TestNextSortState(t *testing.T) {
	st := sortState{Column: noSortColumn}
	st = nextSortState(st, 0)
	if st.Column != 0 || !st.Asc {
		t.Fatalf("first click = %+v", st)
	}
	st = nextSortState(st, 0)
	if st.Column != 0 || st.Asc {
		t.Fatalf("second click = %+v", st)
	}
	st = nextSortState(st, 3)
	if st.Column != 3 || !st.Asc {
		t.Fatalf("new column = %+v", st)
	}
}

func TestSortInsertIndexAndIncomingOrder(t *testing.T) {
	var rows []portResult
	st := sortState{Column: 0, Asc: true}
	for _, p := range []int{10, 2, 7, 1, 9, 3} {
		r := portResult{Port: p}
		i := portSortInsertIndex(rows, r, st)
		rows = append(rows, portResult{})
		copy(rows[i+1:], rows[i:])
		rows[i] = r
	}
	want := []int{1, 2, 3, 7, 9, 10}
	for i, w := range want {
		if rows[i].Port != w {
			t.Fatalf("incoming row %d = %d, want %d", i, rows[i].Port, w)
		}
	}
}

func TestPortAndUnitIdentityIndex(t *testing.T) {
	ports := []portResult{{Port: 4}, {Port: 9}}
	if got := portIdentityIndex(ports, 9); got != 1 {
		t.Fatalf("port index = %d", got)
	}
	if got := portIdentityIndex(ports, 7); got != -1 {
		t.Fatalf("missing port index = %d", got)
	}
	units := []unitResult{{Unit: 2}, {Unit: 255}}
	if got := unitIdentityIndex(units, 255); got != 1 {
		t.Fatalf("unit index = %d", got)
	}
	if got := unitIdentityIndex(units, 3); got != -1 {
		t.Fatalf("missing unit index = %d", got)
	}
}

func TestColumnHeaderIndicator(t *testing.T) {
	if got := columnHeader("Port", sortState{Column: noSortColumn}, 0); got != "Port" {
		t.Fatalf("inactive header = %q", got)
	}
	if got := columnHeader("Port", sortState{Column: 0, Asc: true}, 0); got != "Port ▲" {
		t.Fatalf("ascending header = %q", got)
	}
	if got := columnHeader("Port", sortState{Column: 0, Asc: false}, 0); got != "Port ▼" {
		t.Fatalf("descending header = %q", got)
	}
}
