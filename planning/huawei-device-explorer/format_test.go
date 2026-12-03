package main

import (
	"net"
	"strconv"
	"testing"
	"time"
)

func TestParseIPv4(t *testing.T) {
	if got, err := parseIPv4(" 192.0.2.10 "); err != nil || got != "192.0.2.10" {
		t.Fatalf("got %q err %v", got, err)
	}
	for _, bad := range []string{"", "300.1.1.1", "192.0.2", "224.0.0.1", "255.255.255.255", "0.0.0.0", "example.com"} {
		if _, err := parseIPv4(bad); err == nil {
			t.Fatalf("%q was accepted", bad)
		}
	}
}

func TestParsePort(t *testing.T) {
	if p, err := parsePort("502"); err != nil || p != 502 {
		t.Fatalf("got %d err %v", p, err)
	}
	for _, bad := range []string{"", "0", "65536", "-1", "abc"} {
		if _, err := parsePort(bad); err == nil {
			t.Fatalf("%q was accepted", bad)
		}
	}
}

func TestParseCommandLine(t *testing.T) {
	ip, port, err := parseCommandLine(nil)
	if err != nil || ip != "" || port != 502 {
		t.Fatalf("defaults ip=%q port=%d err=%v", ip, port, err)
	}
	ip, port, err = parseCommandLine([]string{"--ip", "192.0.2.1", "--port", "1502"})
	if err != nil || ip != "192.0.2.1" || port != 1502 {
		t.Fatalf("ip=%q port=%d err=%v", ip, port, err)
	}
	ip, port, err = parseCommandLine([]string{"--ip=192.0.2.2", "--port=502"})
	if err != nil || ip != "192.0.2.2" || port != 502 {
		t.Fatalf("ip=%q port=%d err=%v", ip, port, err)
	}
	if _, _, err := parseCommandLine([]string{"--ip"}); err == nil {
		t.Fatal("missing value was accepted")
	}
	if _, _, err := parseCommandLine([]string{"--unknown"}); err == nil {
		t.Fatal("unknown option was accepted")
	}
}

func TestCommandLinePrefillDoesNotDial(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	if _, _, err := parseCommandLine([]string{"--ip", "127.0.0.1", "--port", strconv.Itoa(port)}); err != nil {
		t.Fatal(err)
	}
	_ = ln.(*net.TCPListener).SetDeadline(time.Now().Add(150 * time.Millisecond))
	conn, err := ln.Accept()
	if err == nil {
		_ = conn.Close()
		t.Fatal("command-line prefill opened a network connection")
	}
}

func TestFormatHelpers(t *testing.T) {
	if got := hexCompact([]byte{0x2B, 0x0E}); got != "2B0E" {
		t.Fatalf("hexCompact %q", got)
	}
	if got := formatHex([]byte{0x2B, 0x0E}); got != "2B 0E" {
		t.Fatalf("formatHex %q", got)
	}
	if got := formatDuration(0); got != "-" {
		t.Fatalf("duration %q", got)
	}
	if got := formatProgress(Progress{Done: 1, Total: 2}); got != "1 / 2 (50.0%)" {
		t.Fatalf("progress %q", got)
	}
	if got := intPtrText(nil); got != "" {
		t.Fatalf("intPtrText %q", got)
	}
	if got := boolText(true); got != "true" {
		t.Fatalf("boolText %q", got)
	}
}

func TestRawTextHelpers(t *testing.T) {
	objects := map[byte][]byte{0x02: []byte("B"), 0x00: []byte("A")}
	if got := rawObjectsText(objects); got != "00=41;02=42" {
		t.Fatalf("objects %q", got)
	}
	blocks := map[int][]uint16{65534: {0xB001}, 65509: {5}}
	if got := rawMetadataText(blocks); got != "65509=0005;65534=B001" {
		t.Fatalf("metadata %q", got)
	}
}

func TestSessionCurrent(t *testing.T) {
	if !sessionCurrent(3, 3) {
		t.Fatal("current session rejected")
	}
	if sessionCurrent(3, 4) {
		t.Fatal("stale session accepted")
	}
}
