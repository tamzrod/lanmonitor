package main

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestParseIPv4(t *testing.T) {
	valid := map[string]string{
		"192.168.1.1":     "192.168.1.1",
		" 10.0.0.1 ":      "10.0.0.1",
		"127.0.0.1":       "127.0.0.1",
		"223.255.255.254": "223.255.255.254",
	}
	for in, want := range valid {
		got, err := parseIPv4(in)
		if err != nil || got != want {
			t.Errorf("parseIPv4(%q) = %q,%v; want %q", in, got, err, want)
		}
	}
	invalid := []string{"", "999.1.1.1", "::1", "0.0.0.0", "224.0.0.1", "255.255.255.255", "192.168.1.1/24", "host"}
	for _, in := range invalid {
		if _, err := parseIPv4(in); !errors.Is(err, errIPv4) {
			t.Errorf("parseIPv4(%q) error = %v", in, err)
		}
	}
}

func TestParseNumbers(t *testing.T) {
	for _, text := range []string{"1", "502", "65535"} {
		if _, err := parsePort(text); err != nil {
			t.Errorf("parsePort(%q): %v", text, err)
		}
	}
	for _, text := range []string{"0", "65536", "-1", "abc"} {
		if _, err := parsePort(text); !errors.Is(err, errPort) {
			t.Errorf("parsePort(%q) error = %v", text, err)
		}
	}
	for _, text := range []string{"0", "1", "255"} {
		if _, err := parseUnit(text); err != nil {
			t.Errorf("parseUnit(%q): %v", text, err)
		}
	}
	for _, text := range []string{"256", "-1", "x"} {
		if _, err := parseUnit(text); !errors.Is(err, errUnit) {
			t.Errorf("parseUnit(%q) error = %v", text, err)
		}
	}
	for _, text := range []string{"0", "65535"} {
		if _, err := parseOffset(text); err != nil {
			t.Errorf("parseOffset(%q): %v", text, err)
		}
	}
	for _, text := range []string{"65536", "-1", "x"} {
		if _, err := parseOffset(text); !errors.Is(err, errOffset) {
			t.Errorf("parseOffset(%q) error = %v", text, err)
		}
	}
	if _, err := parseCount("125", fcReadHoldingRegisters); err != nil {
		t.Errorf("register count 125: %v", err)
	}
	if _, err := parseCount("126", fcReadHoldingRegisters); !errors.Is(err, errCount) {
		t.Errorf("register count 126 error = %v", err)
	}
	if _, err := parseCount("2000", fcReadCoils); err != nil {
		t.Errorf("bit count 2000: %v", err)
	}
	if _, err := parseCount("2001", fcReadCoils); !errors.Is(err, errCount) {
		t.Errorf("bit count 2001 error = %v", err)
	}
	for _, text := range []string{"1", "2", "4", "8", "16"} {
		if _, err := parseWorkers(text); err != nil {
			t.Errorf("parseWorkers(%q): %v", text, err)
		}
	}
	for _, text := range []string{"0", "3", "32", "x"} {
		if _, err := parseWorkers(text); !errors.Is(err, errWorkers) {
			t.Errorf("parseWorkers(%q) error = %v", text, err)
		}
	}
}

func TestParsePortRange(t *testing.T) {
	if first, last, err := parsePortRange("1", "65535"); err != nil || first != 1 || last != 65535 {
		t.Fatalf("range = %d,%d,%v", first, last, err)
	}
	if _, _, err := parsePortRange("10", "5"); err == nil {
		t.Fatal("reversed range accepted")
	}
	if _, _, err := parsePortRange("0", "1"); !errors.Is(err, errPort) {
		t.Fatalf("port 0 error = %v", err)
	}
}

func TestParseCommandLine(t *testing.T) {
	if ip, err := parseCommandLine(nil); err != nil || ip != "" {
		t.Fatalf("no args = %q,%v", ip, err)
	}
	if ip, err := parseCommandLine([]string{"--ip", "192.168.1.5"}); err != nil || ip != "192.168.1.5" {
		t.Fatalf("--ip = %q,%v", ip, err)
	}
	if ip, err := parseCommandLine([]string{"--ip=10.0.0.1"}); err != nil || ip != "10.0.0.1" {
		t.Fatalf("--ip= = %q,%v", ip, err)
	}
	for _, args := range [][]string{{"--ip"}, {"--ip", "bad"}, {"--foo"}, {"--ip", "1.2.3.4", "extra"}} {
		if _, err := parseCommandLine(args); !errors.Is(err, errCommandLine) && !errors.Is(err, errIPv4) {
			t.Errorf("parseCommandLine(%v) error = %v", args, err)
		}
	}
}

func TestFormatHelpers(t *testing.T) {
	if got := formatHex(nil); got != "-" {
		t.Errorf("formatHex(nil) = %q", got)
	}
	if got := formatHex([]byte{0, 1, 0xAB}); got != "00 01 AB" {
		t.Errorf("formatHex = %q", got)
	}
	if got := formatDuration(0); got != "-" {
		t.Errorf("formatDuration(0) = %q", got)
	}
	if got := formatDuration(2 * time.Millisecond); !strings.Contains(got, "ms") {
		t.Errorf("formatDuration = %q", got)
	}
	if got := formatPortSummary(10, 2, 1, 7); got != "Scanned 10 ports: 2 open, 1 filtered, 7 closed" {
		t.Errorf("summary = %q", got)
	}
}

func TestFormatReadReport(t *testing.T) {
	ok := readOutcome{
		Kind: outcomeOK, Unit: 1, FC: fcReadHoldingRegisters, Offset: 0, Count: 2,
		Values: []uint16{0x1234, 0x5678}, Raw: []byte{0, 1, 0, 0, 0, 7, 1, 3, 4, 0x12, 0x34, 0x56, 0x78},
		Latency: 2 * time.Millisecond,
	}
	report := formatReadReport(ok)
	for _, want := range []string{"FC03", "unit 1", "OK", "Raw:", "Values:", "0x1234"} {
		if !strings.Contains(report, want) {
			t.Errorf("report missing %q: %s", want, report)
		}
	}
	exception := readOutcome{Kind: outcomeException, Unit: 1, FC: fcReadHoldingRegisters, Exception: exceptionIllegalAddress, Latency: time.Millisecond}
	if got := formatReadReport(exception); !strings.Contains(got, "Illegal Data Address") {
		t.Errorf("exception report = %q", got)
	}
}

func TestFormatProgressAndHover(t *testing.T) {
	snap := scanSnapshot{
		Limit: 4, FC: fcReadHoldingRegisters, Unit: 1,
		States:   []addrState{stateValid, stateIllegal, stateTimeout, stateError},
		Values:   []uint16{0x1234, 0, 0, 0},
		Stamps:   []int64{1700000000, 0, 0, 0},
		Errs:     []scanError{scanErrNone, scanErrNone, scanErrTimeout, scanErrGateway},
		Terminal: 4,
	}
	if got := formatProgress(snap); !strings.Contains(got, "4 / 4") {
		t.Errorf("progress = %q", got)
	}
	text := hoverText(snap, 0, 1, fcReadHoldingRegisters)
	for _, want := range []string{"Offset 0", "FC03", "Unit 1", "valid", "0x1234", "2023-11-14"} {
		if !strings.Contains(text, want) {
			t.Errorf("hover missing %q: %s", want, text)
		}
	}
	text = hoverText(snap, 3, 1, fcReadHoldingRegisters)
	if !strings.Contains(text, "gateway") {
		t.Errorf("hover error = %s", text)
	}
}

func TestSessionCurrent(t *testing.T) {
	if !sessionCurrent(5, 5) {
		t.Fatal("same session rejected")
	}
	if sessionCurrent(5, 6) {
		t.Fatal("stale session accepted")
	}
}
