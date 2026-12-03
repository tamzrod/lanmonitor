package main

import (
	"testing"
	"time"
)

func TestSortLogicalIDNumericAndNil(t *testing.T) {
	rows := []Device{
		{Key: "c", LogicalID: intPtr(2)},
		{Key: "a"},
		{Key: "b", LogicalID: intPtr(10)},
		{Key: "d", LogicalID: intPtr(1)},
	}
	sortDevices(rows, sortState{Column: invColLogicalID, Asc: true})
	want := []string{"a", "d", "c", "b"}
	for i, key := range want {
		if rows[i].Key != key {
			t.Fatalf("asc order %v", keys(rows))
		}
	}
	sortDevices(rows, sortState{Column: invColLogicalID, Asc: false})
	want = []string{"b", "c", "d", "a"}
	for i, key := range want {
		if rows[i].Key != key {
			t.Fatalf("desc order %v", keys(rows))
		}
	}
}

func TestSortTextQualityAndTime(t *testing.T) {
	early := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	late := early.Add(time.Hour)
	rows := []Device{
		{Key: "a", Model: "beta", Quality: QualityPartial, LastSeen: late},
		{Key: "b", Model: "Alpha", Quality: QualityVerified, LastSeen: early},
		{Key: "c", Model: "gamma", Quality: QualityDescription, LastSeen: early},
	}
	sortDevices(rows, sortState{Column: invColModel, Asc: true})
	if rows[0].Key != "b" || rows[1].Key != "a" || rows[2].Key != "c" {
		t.Fatalf("model order %v", keys(rows))
	}
	sortDevices(rows, sortState{Column: invColQuality, Asc: true})
	if rows[0].Quality != QualityDescription || rows[2].Quality != QualityVerified {
		t.Fatalf("quality order %v", keys(rows))
	}
	sortDevices(rows, sortState{Column: invColLastSeen, Asc: true})
	if rows[0].Key == "a" {
		t.Fatalf("time order %v", keys(rows))
	}
}

func TestNextSortStateAndHeader(t *testing.T) {
	st := nextSortState(sortState{Column: noSortColumn}, invColPort)
	if st.Column != invColPort || !st.Asc {
		t.Fatalf("state %+v", st)
	}
	st = nextSortState(st, invColPort)
	if st.Asc {
		t.Fatalf("state %+v", st)
	}
	if got := columnHeader("Port", sortState{Column: invColPort, Asc: true}, invColPort); got != "Port ▲" {
		t.Fatalf("header %q", got)
	}
	if got := columnHeader("Port", sortState{Column: invColPort, Asc: false}, invColPort); got != "Port ▼" {
		t.Fatalf("header %q", got)
	}
	if got := columnHeader("Port", sortState{Column: noSortColumn}, invColPort); got != "Port" {
		t.Fatalf("header %q", got)
	}
}

func TestDeviceSortInsertIndexAndIdentity(t *testing.T) {
	rows := []Device{{Key: "a", LogicalID: intPtr(1)}, {Key: "b", LogicalID: intPtr(3)}}
	idx := deviceSortInsertIndex(rows, Device{Key: "c", LogicalID: intPtr(2)}, sortState{Column: invColLogicalID, Asc: true})
	if idx != 1 {
		t.Fatalf("insert index %d", idx)
	}
	if deviceIdentityIndex(rows, "b") != 1 || deviceIdentityIndex(rows, "x") != -1 {
		t.Fatal("identity index")
	}
}

func keys(rows []Device) []string {
	out := make([]string, len(rows))
	for i, d := range rows {
		out[i] = d.Key
	}
	return out
}
