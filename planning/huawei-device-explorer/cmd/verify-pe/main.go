// Command verify-pe checks the release executable's PE headers. It is a build
// verification tool, not part of the application.
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"os"
)

func main() {
	console := flag.Bool("console", false, "expect the Windows console subsystem instead of GUI")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: verify-pe [-console] <HuaweiDeviceExplorer.exe>")
		os.Exit(2)
	}
	data, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		fail(err)
	}
	if err := verify(data, *console); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "verify-pe:", err)
	os.Exit(1)
}

func verify(data []byte, console bool) error {
	pe, err := u32(data, 0x3c)
	if err != nil {
		return fmt.Errorf("DOS header: %w", err)
	}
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
	want := uint16(2)
	name := "Windows GUI"
	if console {
		want = 3
		name = "Windows console"
	}
	if subsystem != want {
		return fmt.Errorf("subsystem = %d, want %s (%d)", subsystem, name, want)
	}
	fmt.Printf("OK: PE32+ AMD64, subsystem %d (%s)\n", subsystem, name)
	return nil
}

func readU16(data []byte, off uint32) uint16 {
	if off+2 > uint32(len(data)) {
		return 0
	}
	return binary.LittleEndian.Uint16(data[off : off+2])
}

func u32(data []byte, off uint32) (uint32, error) {
	if off+4 > uint32(len(data)) {
		return 0, fmt.Errorf("offset %d is outside the file", off)
	}
	return binary.LittleEndian.Uint32(data[off : off+4]), nil
}
