// Command verify-pe checks the Modbus Scanner PE header. It is a build
// verification tool, not part of the application.
package main

import (
	"encoding/binary"
	"fmt"
	"os"
)

func main() {
	args := os.Args[1:]
	wantSubsystem := uint16(2)
	if len(args) > 0 && args[0] == "-console" {
		wantSubsystem = 3
		args = args[1:]
	}
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: verify-pe [-console] <modbus-scanner.exe>")
		os.Exit(2)
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		fail(err)
	}
	if err := verify(data, wantSubsystem); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "verify-pe:", err)
	os.Exit(1)
}

func verify(data []byte, wantSubsystem uint16) error {
	if len(data) < 0x40 || data[0] != 'M' || data[1] != 'Z' {
		return fmt.Errorf("missing DOS header")
	}
	pe := binary.LittleEndian.Uint32(data[0x3c:])
	if pe+24 > uint32(len(data)) || string(data[pe:pe+4]) != "PE\x00\x00" {
		return fmt.Errorf("missing PE signature")
	}
	machine := readU16(data, pe+4)
	opt := pe + 24
	magic := readU16(data, opt)
	if machine != 0x8664 {
		return fmt.Errorf("machine = 0x%04x, want amd64 (0x8664)", machine)
	}
	if magic != 0x20b {
		return fmt.Errorf("optional header magic = 0x%03x, want PE32+ (0x20b)", magic)
	}
	subsystem := readU16(data, opt+68)
	if subsystem != wantSubsystem {
		kind := "Windows GUI (2)"
		if wantSubsystem == 3 {
			kind = "Windows console (3)"
		}
		return fmt.Errorf("subsystem = %d, want %s", subsystem, kind)
	}
	kind := "GUI"
	if wantSubsystem == 3 {
		kind = "console"
	}
	fmt.Printf("OK: PE32+ AMD64 %s, %d bytes\n", kind, len(data))
	return nil
}

func readU16(data []byte, off uint32) uint16 {
	if off+2 > uint32(len(data)) {
		return 0
	}
	return binary.LittleEndian.Uint16(data[off : off+2])
}
