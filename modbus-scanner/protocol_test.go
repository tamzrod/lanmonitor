package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func TestEncodeReadRequest(t *testing.T) {
	got := encodeReadRequest(0x1234, 1, fcReadHoldingRegisters, 100, 2)
	want := []byte{0x12, 0x34, 0x00, 0x00, 0x00, 0x06, 0x01, 0x03, 0x00, 0x64, 0x00, 0x02}
	if !bytes.Equal(got, want) {
		t.Fatalf("encodeReadRequest = % X, want % X", got, want)
	}
}

func TestValidateReadRequest(t *testing.T) {
	tests := []struct {
		name   string
		fc     byte
		offset int
		count  int
		want   error
	}{
		{"fc01 max", fcReadCoils, 0, 2000, nil},
		{"fc01 too many", fcReadCoils, 0, 2001, errInvalidCount},
		{"fc02 max", fcReadDiscreteInputs, 0, 2000, nil},
		{"fc03 max", fcReadHoldingRegisters, 0, 125, nil},
		{"fc03 too many", fcReadHoldingRegisters, 0, 126, errInvalidCount},
		{"fc04 max", fcReadInputRegisters, 0, 125, nil},
		{"last address", fcReadHoldingRegisters, 65535, 1, nil},
		{"boundary overflow", fcReadHoldingRegisters, 65535, 2, errAddressBoundary},
		{"offset too high", fcReadHoldingRegisters, 65536, 1, errInvalidOffset},
		{"negative offset", fcReadHoldingRegisters, -1, 1, errInvalidOffset},
		{"zero count", fcReadHoldingRegisters, 0, 0, errInvalidCount},
		{"negative count", fcReadHoldingRegisters, 0, -1, errInvalidCount},
		{"write function", 0x06, 0, 1, errInvalidFunction},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateReadRequest(tc.fc, tc.offset, tc.count)
			if tc.want == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestValidateResponseRegisters(t *testing.T) {
	frame := frameFor(7, 1, fcReadHoldingRegisters, []byte{0x03, 0x04, 0x12, 0x34, 0x56, 0x78})
	resp, err := validateResponse(7, 1, fcReadHoldingRegisters, 2, frame)
	if err != nil {
		t.Fatalf("validateResponse: %v", err)
	}
	if resp.Values[0] != 0x1234 || resp.Values[1] != 0x5678 {
		t.Fatalf("values = %04X %04X", resp.Values[0], resp.Values[1])
	}
	if !bytes.Equal(resp.Raw, frame) {
		t.Fatalf("raw not preserved")
	}
}

func TestValidateResponseBits(t *testing.T) {
	// 10 bits, 2 bytes: 0xCD = 1100 1101, 0x01 = 0000 0001.
	frame := frameFor(1, 1, fcReadCoils, []byte{0x01, 0x02, 0xCD, 0x01})
	resp, err := validateResponse(1, 1, fcReadCoils, 10, frame)
	if err != nil {
		t.Fatalf("validateResponse: %v", err)
	}
	want := []bool{true, false, true, true, false, false, true, true, true, false}
	for i, w := range want {
		if resp.Bits[i] != w {
			t.Fatalf("bit %d = %v, want %v", i, resp.Bits[i], w)
		}
	}
}

func TestValidateResponseExceptions(t *testing.T) {
	frame := frameFor(9, 3, fcReadInputRegisters, []byte{0x84, 0x02})
	resp, err := validateResponse(9, 3, fcReadInputRegisters, 1, frame)
	if err != nil {
		t.Fatalf("validateResponse: %v", err)
	}
	if resp.Exception != exceptionIllegalAddress {
		t.Fatalf("exception = %02X", resp.Exception)
	}
}

func TestValidateResponseErrors(t *testing.T) {
	good := frameFor(1, 1, fcReadHoldingRegisters, []byte{0x03, 0x02, 0x00, 0x01})
	tests := []struct {
		name  string
		frame []byte
		want  error
	}{
		{"truncated header", good[:5], errTruncatedFrame},
		{"protocol id", mutate(good, 2, 1), errProtocolID},
		{"length too small", mutateU16(good, 4, 1), errMBAPLength},
		{"length too large", mutateU16(good, 4, 255), errMBAPLength},
		{"length mismatch", good[:len(good)-1], errMBAPLength},
		{"transaction id", mutateU16(good, 0, 2), errTransactionID},
		{"unit id", mutate(good, 6, 2), errUnitID},
		{"function code", mutate(good, 7, 0x04), errFunctionCode},
		{"byte count", mutate(good, 8, 4), errByteCount},
		{"exception extra", frameFor(1, 1, fcReadHoldingRegisters, []byte{0x83, 0x02, 0x00}), errExceptionPayload},
		{"exception code zero", frameFor(1, 1, fcReadHoldingRegisters, []byte{0x83, 0x00}), errExceptionCode},
		{"exception code high", frameFor(1, 1, fcReadHoldingRegisters, []byte{0x83, 0x0C}), errExceptionCode},
		{"short normal", frameFor(1, 1, fcReadHoldingRegisters, []byte{0x03}), errTruncatedFrame},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := validateResponse(1, 1, fcReadHoldingRegisters, 1, tc.frame)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func mutate(frame []byte, index int, value byte) []byte {
	out := append([]byte(nil), frame...)
	out[index] = value
	return out
}

func mutateU16(frame []byte, index int, value uint16) []byte {
	out := append([]byte(nil), frame...)
	binary.BigEndian.PutUint16(out[index:], value)
	return out
}

func TestExceptionText(t *testing.T) {
	cases := map[byte]string{
		exceptionIllegalFunction: "Illegal Function",
		exceptionIllegalAddress:  "Illegal Data Address",
		exceptionIllegalValue:    "Illegal Data Value",
		exceptionServerFailure:   "Server Device Failure",
		exceptionAcknowledge:     "Acknowledge",
		exceptionServerBusy:      "Server Device Busy",
		exceptionMemoryParity:    "Memory Parity Error",
		exceptionGatewayPath:     "Gateway Path Unavailable",
		exceptionGatewayTarget:   "Gateway Target Failed to Respond",
	}
	for code, want := range cases {
		if got := exceptionText(code); got != want {
			t.Errorf("exceptionText(%02X) = %q, want %q", code, got, want)
		}
	}
	if got := exceptionText(0x7F); got != "Exception 7F" {
		t.Errorf("unknown exception text = %q", got)
	}
}

func TestMaxQuantity(t *testing.T) {
	for _, fc := range []byte{fcReadCoils, fcReadDiscreteInputs} {
		if maxQuantity(fc) != maxBitsPerRead {
			t.Errorf("maxQuantity(%02X) = %d", fc, maxQuantity(fc))
		}
	}
	for _, fc := range []byte{fcReadHoldingRegisters, fcReadInputRegisters} {
		if maxQuantity(fc) != maxRegistersPerRead {
			t.Errorf("maxQuantity(%02X) = %d", fc, maxQuantity(fc))
		}
	}
	if maxQuantity(0x06) != 0 {
		t.Error("write function has a read limit")
	}
}

func TestGatewayException(t *testing.T) {
	if !isGatewayException(exceptionGatewayPath) || !isGatewayException(exceptionGatewayTarget) {
		t.Error("gateway codes not recognised")
	}
	if isGatewayException(exceptionIllegalAddress) {
		t.Error("illegal address treated as gateway")
	}
}
