package main

import (
	"errors"
	"fmt"
	"math"
	"net"
	"strings"
)

// IPv4 prefixes supported by the monitor. /24 keeps the original 254-cell map;
// /16 is the largest supported subnet.
const (
	minPrefix = 16
	maxPrefix = 24
)

var (
	errSubnetSyntax = errors.New("enter an IPv4 subnet between /16 and /24, for example 192.168.1.0/24")
	errSubnetIPv4   = errors.New("only IPv4 subnets are supported")
	errSubnetSize   = errors.New("only IPv4 /16 to /24 subnets are supported")
)

// netSpec is the immutable address map and canvas geometry of one subnet.
//
// Host index i runs from 1 to usable and maps to the i-th address after the
// network address. Only the network and broadcast addresses of the configured
// subnet are excluded, so 10.0.1.0 and 10.0.1.255 stay scannable inside a /16.
// The mapping index -> address -> slot is deterministic and independent of the
// window size, which keeps the canvas stable across resizes.
type netSpec struct {
	base   [4]byte
	ones   int
	slots  int // 1 << (32-ones), includes network and broadcast
	usable int // slots - 2
	cols   int // canvas columns
	rows   int // canvas rows
}

func ipToUint32(a [4]byte) uint32 {
	return uint32(a[0])<<24 | uint32(a[1])<<16 | uint32(a[2])<<8 | uint32(a[3])
}

func uint32ToIP(v uint32) [4]byte {
	return [4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}
}

func (s netSpec) valid() bool { return s.ones >= minPrefix && s.ones <= maxPrefix }

func (s netSpec) network() [4]byte { return s.base }

func (s netSpec) broadcast() [4]byte {
	return uint32ToIP(ipToUint32(s.base) + uint32(s.slots) - 1)
}

// addr returns the address of usable host i. i must be in 1..usable.
func (s netSpec) addr(i int) [4]byte {
	return uint32ToIP(ipToUint32(s.base) + uint32(i))
}

// indexOf returns the usable host index of addr, or 0 when addr is outside the
// usable range (including the network and broadcast addresses).
func (s netSpec) indexOf(addr [4]byte) (int, bool) {
	d := int64(ipToUint32(addr)) - int64(ipToUint32(s.base))
	if d < 1 || d > int64(s.usable) {
		return 0, false
	}
	return int(d), true
}

func (s netSpec) contains(addr [4]byte) bool {
	d := int64(ipToUint32(addr)) - int64(ipToUint32(s.base))
	return d >= 0 && d < int64(s.slots)
}

// slotOf maps a usable host index to its zero-based canvas slot.
func (s netSpec) slotOf(i int) int { return i - 1 }

// slotXY returns the column and row of a canvas slot.
func (s netSpec) slotXY(slot int) (col, row int) {
	return slot % s.cols, slot / s.cols
}

// cell returns the host index drawn in a canvas cell. The network and broadcast
// slots - and any unused trailing slot of the last row - are not hosts.
func (s netSpec) cell(col, row int) (int, bool) {
	if col < 0 || col >= s.cols || row < 0 || row >= s.rows {
		return 0, false
	}
	i := row*s.cols + col + 1
	if i < 1 || i > s.usable {
		return 0, false
	}
	return i, true
}

func (s netSpec) canonical() string {
	return fmt.Sprintf("%d.%d.%d.%d/%d", s.base[0], s.base[1], s.base[2], s.base[3], s.ones)
}

func (s netSpec) String() string { return s.canonical() }

// parseSpec validates an IPv4 CIDR between /16 and /24 and derives the canvas
// grid. The grid is always square: side = ceil(sqrt(total addresses)), so /24
// is 16x16, /23 is 23x23, /19 is 91x91 and /16 is 256x256. The square canvas
// keeps the cells square and the minimap an exact scaled copy of the map.
func parseSpec(text string) (netSpec, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return netSpec{}, errSubnetSyntax
	}
	_, network, err := net.ParseCIDR(text)
	if err != nil {
		return netSpec{}, errSubnetSyntax
	}
	ip4 := network.IP.To4()
	if ip4 == nil {
		return netSpec{}, errSubnetIPv4
	}
	ones, bits := network.Mask.Size()
	if bits != 32 {
		return netSpec{}, errSubnetIPv4
	}
	if ones < minPrefix || ones > maxPrefix {
		return netSpec{}, errSubnetSize
	}

	var base [4]byte
	copy(base[:], ip4)
	hostBits := 32 - ones
	slots := 1 << hostBits
	side := int(math.Ceil(math.Sqrt(float64(slots))))
	return netSpec{
		base:   base,
		ones:   ones,
		slots:  slots,
		usable: slots - 2,
		cols:   side,
		rows:   side,
	}, nil
}

// parseSubnet keeps the original two-value shape for callers that only need the
// network address and the canonical text.
func parseSubnet(s string) (base [4]byte, canonical string, err error) {
	spec, err := parseSpec(s)
	if err != nil {
		return [4]byte{}, "", err
	}
	return spec.base, spec.canonical(), nil
}
