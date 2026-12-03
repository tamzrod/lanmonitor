package main

import (
	"context"
	"fmt"
	"strings"
)

// Documented public device registers from the SmartLogger digest (table 2-6).
const (
	regExtendedPort    = 65509
	regDeviceSN        = 65510
	regDeviceSNCount   = 10
	regEquipmentType   = 65520
	regChangeSequence  = 65521
	regPort            = 65522
	regPhysicalAddress = 65523
	regAlias           = 65524
	regAliasCount      = 10
	regStatus          = 65534
)

type metadataBlock struct {
	Address int
	Count   int
}

// metadataBlocks groups the documented registers into five FC03 reads.
var metadataBlocks = []metadataBlock{
	{Address: regExtendedPort, Count: 1},
	{Address: regDeviceSN, Count: regDeviceSNCount},
	{Address: regEquipmentType, Count: 4},
	{Address: regAlias, Count: regAliasCount},
	{Address: regStatus, Count: 1},
}

type metadataFailure struct {
	Address int
	Count   int
	Kind    outcomeKind
	Detail  string
}

// DeviceMetadata is the decoded documented metadata. Raw words are always kept.
type DeviceMetadata struct {
	ExtendedPort    *int
	SNRaw           []uint16
	SNRawBytes      []byte
	EquipmentType   *int
	ChangeSequence  *int
	Port            *int
	PhysicalAddress *int
	AliasRaw        []byte
	Alias           string
	AliasValid      bool
	StatusCode      *int
	StatusText      string
	Blocks          map[int][]uint16
	Failures        []metadataFailure
	Notes           []string
}

func intPtr(v int) *int { return &v }

// decodeAlias decodes the documented alias field. The field is 20 bytes
// excluding a terminator; printable ASCII 20-7E is accepted except single
// quote, double quote and backslash.
func decodeAlias(raw []byte) (string, bool) {
	valid := true
	var b strings.Builder
	for _, c := range raw {
		if c == 0 {
			break
		}
		if c < 0x20 || c > 0x7E || c == '\'' || c == '"' || c == '\\' {
			valid = false
			b.WriteByte('.')
			continue
		}
		b.WriteByte(c)
	}
	return b.String(), valid
}

// statusText decodes only the documented status codes and preserves every other
// code as unknown.
func statusText(code int) string {
	switch code {
	case 0xB000:
		return "disconnected (B000)"
	case 0xB001:
		return "online (B001)"
	default:
		return fmt.Sprintf("unknown (0x%04X)", code)
	}
}

func decodeMetadata(blocks map[int][]uint16) DeviceMetadata {
	md := DeviceMetadata{Blocks: map[int][]uint16{}}
	for address, values := range blocks {
		md.Blocks[address] = append([]uint16(nil), values...)
	}
	if values, ok := blocks[regExtendedPort]; ok && len(values) >= 1 {
		md.ExtendedPort = intPtr(int(values[0]))
	}
	if values, ok := blocks[regDeviceSN]; ok && len(values) >= regDeviceSNCount {
		md.SNRaw = append([]uint16(nil), values[:regDeviceSNCount]...)
		md.SNRawBytes = make([]byte, 0, regDeviceSNCount*2)
		for _, v := range md.SNRaw {
			md.SNRawBytes = append(md.SNRawBytes, byte(v>>8), byte(v))
		}
	}
	if values, ok := blocks[regEquipmentType]; ok {
		if len(values) >= 1 {
			md.EquipmentType = intPtr(int(values[0]))
		}
		if len(values) >= 2 {
			md.ChangeSequence = intPtr(int(values[1]))
		}
		if len(values) >= 3 {
			md.Port = intPtr(int(values[2]))
		}
		if len(values) >= 4 {
			md.PhysicalAddress = intPtr(int(values[3]))
		}
	}
	if values, ok := blocks[regAlias]; ok && len(values) >= regAliasCount {
		raw := make([]byte, 0, regAliasCount*2)
		for _, v := range values[:regAliasCount] {
			raw = append(raw, byte(v>>8), byte(v))
		}
		md.AliasRaw = raw
		md.Alias, md.AliasValid = decodeAlias(raw)
		if !md.AliasValid {
			md.Notes = append(md.Notes, "alias contains non-printable or reserved characters")
		}
	}
	if values, ok := blocks[regStatus]; ok && len(values) >= 1 {
		md.StatusCode = intPtr(int(values[0]))
		md.StatusText = statusText(int(values[0]))
	}
	return md
}

// readDeviceMetadata reads the documented public metadata on a verified route.
// A network failure stops the remaining blocks so a dead route cannot consume
// the whole deadline; protocol exceptions are recorded and the next block is
// attempted.
func readDeviceMetadata(ctx context.Context, t *transport, unit byte) DeviceMetadata {
	blocks := map[int][]uint16{}
	var failures []metadataFailure
	for _, block := range metadataBlocks {
		if ctx.Err() != nil {
			failures = append(failures, metadataFailure{Address: block.Address, Count: block.Count, Kind: outcomeCancelled, Detail: "cancelled"})
			break
		}
		r := t.readRegisters(ctx, unit, block.Address, block.Count)
		if r.Kind == outcomeOK {
			blocks[block.Address] = append([]uint16(nil), r.Values...)
			continue
		}
		detail := r.Kind.String()
		if r.Exception != 0 {
			detail = exceptionText(r.Exception)
		} else if r.Err != nil {
			detail = r.Err.Error()
		}
		failures = append(failures, metadataFailure{Address: block.Address, Count: block.Count, Kind: r.Kind, Detail: detail})
		switch r.Kind {
		case outcomeTimeout, outcomeDisconnected, outcomeRefused, outcomeError, outcomeCancelled, outcomeBudget:
			return finishMetadata(decodeMetadata(blocks), failures)
		}
	}
	return finishMetadata(decodeMetadata(blocks), failures)
}

func finishMetadata(md DeviceMetadata, failures []metadataFailure) DeviceMetadata {
	md.Failures = failures
	if len(failures) > 0 {
		md.Notes = append(md.Notes, fmt.Sprintf("%d of %d metadata blocks failed", len(failures), len(metadataBlocks)))
	}
	return md
}

// metadataComplete reports whether every documented block was read.
func (md DeviceMetadata) complete() bool {
	return len(md.Failures) == 0 && len(md.Blocks) == len(metadataBlocks)
}

func snHex(words []uint16) string {
	if len(words) == 0 {
		return ""
	}
	parts := make([]string, len(words))
	for i, v := range words {
		parts[i] = fmt.Sprintf("%04X", v)
	}
	return strings.Join(parts, " ")
}

func wordsToBytes(words []uint16) []byte {
	out := make([]byte, 0, len(words)*2)
	for _, v := range words {
		out = append(out, byte(v>>8), byte(v))
	}
	return out
}
