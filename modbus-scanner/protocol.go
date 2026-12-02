package main

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Modbus TCP function codes and protocol limits. Only read function codes are
// implemented; the scanner never encodes a write request.
const (
	fcReadCoils            byte = 0x01
	fcReadDiscreteInputs   byte = 0x02
	fcReadHoldingRegisters byte = 0x03
	fcReadInputRegisters   byte = 0x04

	exceptionFlag byte = 0x80

	maxBitsPerRead      = 2000
	maxRegistersPerRead = 125

	addressCount = 65536

	mbapHeaderLen = 7
	minMBAPLength = 2
	maxMBAPLength = 254

	minUnitID       byte = 1
	maxUnitID       byte = 247
	fallbackUnitID  byte = 255
	firstModbusPort      = 502
)

const (
	exceptionIllegalFunction byte = 0x01
	exceptionIllegalAddress  byte = 0x02
	exceptionIllegalValue    byte = 0x03
	exceptionServerFailure   byte = 0x04
	exceptionAcknowledge     byte = 0x05
	exceptionServerBusy      byte = 0x06
	exceptionMemoryParity    byte = 0x08
	exceptionGatewayPath     byte = 0x0A
	exceptionGatewayTarget   byte = 0x0B
)

var (
	errInvalidFunction  = errors.New("function code must be 01, 02, 03 or 04")
	errInvalidCount     = errors.New("count is outside the function code limit")
	errInvalidOffset    = errors.New("offset must be between 0 and 65535")
	errAddressBoundary  = errors.New("offset plus count exceeds address 65535")
	errTruncatedFrame   = errors.New("truncated Modbus frame")
	errProtocolID       = errors.New("MBAP protocol id is not zero")
	errMBAPLength       = errors.New("invalid MBAP length")
	errTransactionID    = errors.New("transaction id mismatch")
	errUnitID           = errors.New("unit id mismatch")
	errFunctionCode     = errors.New("function code mismatch")
	errByteCount        = errors.New("read response byte count mismatch")
	errExceptionPayload = errors.New("invalid exception response structure")
	errExceptionCode    = errors.New("exception code outside 1-11")
)

// modbusResponse is a validated response PDU. Raw is the complete MBAP frame.
type modbusResponse struct {
	TID       uint16
	Unit      byte
	FC        byte
	Exception byte
	Values    []uint16
	Bits      []bool
	Raw       []byte
}

// maxQuantity returns the protocol limit for a read function code.
func maxQuantity(fc byte) int {
	switch fc {
	case fcReadCoils, fcReadDiscreteInputs:
		return maxBitsPerRead
	case fcReadHoldingRegisters, fcReadInputRegisters:
		return maxRegistersPerRead
	default:
		return 0
	}
}

// validateReadRequest enforces the function-code limit and the 65535 boundary.
func validateReadRequest(fc byte, offset, count int) error {
	limit := maxQuantity(fc)
	if limit == 0 {
		return errInvalidFunction
	}
	if offset < 0 || offset > 65535 {
		return errInvalidOffset
	}
	if count < 1 || count > limit {
		return errInvalidCount
	}
	if offset+count-1 > 65535 {
		return errAddressBoundary
	}
	return nil
}

// encodeReadRequest builds a complete MBAP read request.
func encodeReadRequest(tid uint16, unit, fc byte, offset, count int) []byte {
	frame := make([]byte, 12)
	binary.BigEndian.PutUint16(frame[0:2], tid)
	binary.BigEndian.PutUint16(frame[2:4], 0)
	binary.BigEndian.PutUint16(frame[4:6], 6) // unit id + five PDU bytes
	frame[6] = unit
	frame[7] = fc
	binary.BigEndian.PutUint16(frame[8:10], uint16(offset))
	binary.BigEndian.PutUint16(frame[10:12], uint16(count))
	return frame
}

// validateResponse checks every field of a complete response frame against the
// request that produced it. It returns a typed error for malformed or
// mismatched frames and a validated response for normal and exception PDUs.
func validateResponse(reqTID uint16, unit, fc byte, count int, frame []byte) (modbusResponse, error) {
	var resp modbusResponse
	if len(frame) < mbapHeaderLen {
		return resp, errTruncatedFrame
	}
	if binary.BigEndian.Uint16(frame[2:4]) != 0 {
		return resp, errProtocolID
	}
	length := int(binary.BigEndian.Uint16(frame[4:6]))
	if length < minMBAPLength || length > maxMBAPLength {
		return resp, errMBAPLength
	}
	if len(frame) != 6+length {
		return resp, errMBAPLength
	}
	resp.TID = binary.BigEndian.Uint16(frame[0:2])
	if resp.TID != reqTID {
		return resp, errTransactionID
	}
	resp.Unit = frame[6]
	if resp.Unit != unit {
		return resp, errUnitID
	}
	pdu := frame[7:]
	if len(pdu) < 1 {
		return resp, errTruncatedFrame
	}
	resp.FC = pdu[0]
	if resp.FC == fc|exceptionFlag {
		if len(pdu) != 2 {
			return resp, errExceptionPayload
		}
		code := pdu[1]
		if code < 1 || code > 11 {
			return resp, errExceptionCode
		}
		resp.Exception = code
		resp.Raw = append([]byte(nil), frame...)
		return resp, nil
	}
	if resp.FC != fc {
		return resp, errFunctionCode
	}
	if len(pdu) < 2 {
		return resp, errTruncatedFrame
	}
	byteCount := int(pdu[1])
	expected := 0
	switch fc {
	case fcReadCoils, fcReadDiscreteInputs:
		expected = (count + 7) / 8
	case fcReadHoldingRegisters, fcReadInputRegisters:
		expected = count * 2
	default:
		return resp, errInvalidFunction
	}
	if byteCount != expected {
		return resp, errByteCount
	}
	if len(pdu) != 2+byteCount {
		return resp, errMBAPLength
	}
	resp.Raw = append([]byte(nil), frame...)
	switch fc {
	case fcReadHoldingRegisters, fcReadInputRegisters:
		resp.Values = make([]uint16, count)
		for i := 0; i < count; i++ {
			resp.Values[i] = binary.BigEndian.Uint16(pdu[2+i*2 : 4+i*2])
		}
	case fcReadCoils, fcReadDiscreteInputs:
		resp.Bits = make([]bool, count)
		for i := 0; i < count; i++ {
			resp.Bits[i] = pdu[2+i/8]&(1<<uint(i%8)) != 0
		}
	}
	return resp, nil
}

// exceptionText returns the standard name of a Modbus exception code.
func exceptionText(code byte) string {
	switch code {
	case exceptionIllegalFunction:
		return "Illegal Function"
	case exceptionIllegalAddress:
		return "Illegal Data Address"
	case exceptionIllegalValue:
		return "Illegal Data Value"
	case exceptionServerFailure:
		return "Server Device Failure"
	case exceptionAcknowledge:
		return "Acknowledge"
	case exceptionServerBusy:
		return "Server Device Busy"
	case exceptionMemoryParity:
		return "Memory Parity Error"
	case exceptionGatewayPath:
		return "Gateway Path Unavailable"
	case exceptionGatewayTarget:
		return "Gateway Target Failed to Respond"
	default:
		return fmt.Sprintf("Exception %02X", code)
	}
}

func isGatewayException(code byte) bool {
	return code == exceptionGatewayPath || code == exceptionGatewayTarget
}

func isReadFunction(fc byte) bool {
	return maxQuantity(fc) != 0
}
