package main

import "testing"

func TestCommandDispatch(t *testing.T) {
	cases := []struct {
		id, code int
		want     commandKind
	}{
		{idIPEdit, enChange, cmdEndpointChanged},
		{idPortEdit, enChange, cmdEndpointChanged},
		{idIPEdit, 0, cmdNone},
		{idTestTCP, 0, cmdTestTCP},
		{idTestTCP, 1, cmdNone},
		{idDiscover, 0, cmdDiscover},
		{idIDScan, 0, cmdIDScan},
		{idStop, 0, cmdStop},
		{idExportCSV, 0, cmdExportCSV},
		{idExportJSON, 0, cmdExportJSON},
		{idInventory, 0, cmdNone},
	}
	for _, c := range cases {
		if got := commandFor(c.id, c.code); got != c.want {
			t.Fatalf("commandFor(%d,%d) = %v, want %v", c.id, c.code, got, c.want)
		}
	}
}

func TestNotificationDispatch(t *testing.T) {
	if got := notificationFor(lvnColumnClick); got != noteColumnClick {
		t.Fatalf("column click = %v", got)
	}
	if got := notificationFor(lvnItemChanged); got != noteItemChanged {
		t.Fatalf("item changed = %v", got)
	}
	if got := notificationFor(tvnSelChangedW); got != noteTreeSelection {
		t.Fatalf("tree sel changed W = %v", got)
	}
	if got := notificationFor(tvnSelChangedA); got != noteTreeSelection {
		t.Fatalf("tree sel changed A = %v", got)
	}
	if got := notificationFor(0x1234); got != noteNone {
		t.Fatalf("unknown notification = %v", got)
	}
}
