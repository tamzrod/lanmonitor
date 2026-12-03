package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

// Read-only Modbus function codes used by HDE. No write function code is
// defined in this module.
const (
	fcReadHoldingRegisters     byte = 0x03
	fcReadDeviceIdentification byte = 0x2B

	meiTypeReadDeviceID byte = 0x0E

	readDeviceIDBasic    byte = 0x01
	readDeviceIDRegular  byte = 0x02
	readDeviceIDExtended byte = 0x03
	readDeviceIDSpecific byte = 0x04

	objectVendorName         byte = 0x00
	objectProductCode        byte = 0x01
	objectMajorMinorRevision byte = 0x02

	deviceCountObject     byte = 0x87
	deviceListStartObject byte = 0x87
	firstDeviceObject     byte = 0x88

	exceptionFlag          byte = 0x80
	fc2bAlternateException byte = 0xC1

	mbapHeaderLen = 7
	minMBAPLength = 2
	maxMBAPLength = 254
	maxADU        = 6 + maxMBAPLength

	maxRegistersPerRead = 125
	maxObjectsPerPage   = 128
	maxObjectLength     = 255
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
	errInvalidFunction  = errors.New("function code must be 03 or 2B")
	errInvalidAddress   = errors.New("register address must be between 0 and 65535")
	errInvalidCount     = errors.New("register count is outside the protocol limit")
	errAddressBoundary  = errors.New("address plus count exceeds 65535")
	errTruncatedFrame   = errors.New("truncated Modbus frame")
	errProtocolID       = errors.New("MBAP protocol id is not zero")
	errMBAPLength       = errors.New("invalid MBAP length")
	errTransactionID    = errors.New("transaction id mismatch")
	errUnitID           = errors.New("unit id mismatch")
	errFunctionCode     = errors.New("function code mismatch")
	errByteCount        = errors.New("read response byte count mismatch")
	errExceptionPayload = errors.New("invalid exception response structure")
	errExceptionCode    = errors.New("exception code outside 1-11")
	errMEIType          = errors.New("unexpected MEI type")
	errReadDeviceCode   = errors.New("read device id code mismatch")
	errObjectStructure  = errors.New("invalid device identification object structure")
	errObjectCount      = errors.New("too many device identification objects")
	errObjectLength     = errors.New("device identification object exceeds the PDU")
	errTrailingBytes    = errors.New("trailing bytes after device identification objects")
)

// mbapFrame is a validated MBAP frame. PDU is the response PDU after the unit
// field; Raw is the complete frame.
type mbapFrame struct {
	TID   uint16
	Unit  byte
	PDU   []byte
	Raw   []byte
	Total int
}

// deviceIDObject is one length-delimited Read Device Identification object.
type deviceIDObject struct {
	ID    byte
	Value []byte
}

// deviceIDResponse is a validated FC2B / MEI 0E response.
type deviceIDResponse struct {
	ReadCode     byte
	Conformity   byte
	More         byte
	NextObjectID byte
	Objects      []deviceIDObject
	Raw          []byte
	RawPDU       []byte
	Latency      time.Duration
	Timestamp    time.Time
}

// readResult is a validated FC03 response.
type readResult struct {
	Values    []uint16
	Exception byte
	Raw       []byte
	Latency   time.Duration
	Timestamp time.Time
}

func maxQuantity(fc byte) int {
	if fc == fcReadHoldingRegisters {
		return maxRegistersPerRead
	}
	return 0
}

// encodeMBAP builds a complete MBAP frame.
func encodeMBAP(tid uint16, unit byte, pdu []byte) []byte {
	frame := make([]byte, 6+1+len(pdu))
	binary.BigEndian.PutUint16(frame[0:2], tid)
	binary.BigEndian.PutUint16(frame[2:4], 0)
	binary.BigEndian.PutUint16(frame[4:6], uint16(1+len(pdu)))
	frame[6] = unit
	copy(frame[7:], pdu)
	return frame
}

// parseMBAP validates the header fields that do not depend on the request and
// returns the response PDU. The length field must exactly match the bytes that
// follow it.
func parseMBAP(frame []byte) (mbapFrame, error) {
	var m mbapFrame
	if len(frame) < mbapHeaderLen {
		return m, errTruncatedFrame
	}
	if binary.BigEndian.Uint16(frame[2:4]) != 0 {
		return m, errProtocolID
	}
	length := int(binary.BigEndian.Uint16(frame[4:6]))
	if length < minMBAPLength || length > maxMBAPLength {
		return m, errMBAPLength
	}
	if len(frame) != 6+length {
		return m, errMBAPLength
	}
	m.TID = binary.BigEndian.Uint16(frame[0:2])
	m.Unit = frame[6]
	m.PDU = frame[7:]
	m.Raw = frame
	m.Total = len(frame)
	return m, nil
}

// validateExchange validates the MBAP header and the transaction/unit fields
// against the request that produced it.
func validateExchange(frame []byte, reqTID uint16, unit byte) (mbapFrame, error) {
	m, err := parseMBAP(frame)
	if err != nil {
		return m, err
	}
	if m.TID != reqTID {
		return m, errTransactionID
	}
	if m.Unit != unit {
		return m, errUnitID
	}
	return m, nil
}

// encodeReadHoldingRegisters builds an FC03 request PDU.
func encodeReadHoldingRegisters(address, count int) ([]byte, error) {
	if address < 0 || address > 65535 {
		return nil, errInvalidAddress
	}
	if count < 1 || count > maxRegistersPerRead {
		return nil, errInvalidCount
	}
	if address+count-1 > 65535 {
		return nil, errAddressBoundary
	}
	pdu := make([]byte, 5)
	pdu[0] = fcReadHoldingRegisters
	binary.BigEndian.PutUint16(pdu[1:3], uint16(address))
	binary.BigEndian.PutUint16(pdu[3:5], uint16(count))
	return pdu, nil
}

// decodeReadResponse validates an FC03 response PDU. A normal response returns
// values and a zero exception; an exception returns the exception code.
func decodeReadResponse(pdu []byte, count int) (readResult, error) {
	var out readResult
	if len(pdu) < 1 {
		return out, errTruncatedFrame
	}
	fc := pdu[0]
	if fc == fcReadHoldingRegisters|exceptionFlag {
		if len(pdu) != 2 {
			return out, errExceptionPayload
		}
		code := pdu[1]
		if code < 1 || code > 11 {
			return out, errExceptionCode
		}
		out.Exception = code
		return out, nil
	}
	if fc != fcReadHoldingRegisters {
		return out, errFunctionCode
	}
	if len(pdu) < 2 {
		return out, errTruncatedFrame
	}
	byteCount := int(pdu[1])
	if byteCount != count*2 {
		return out, errByteCount
	}
	if len(pdu) != 2+byteCount {
		return out, errMBAPLength
	}
	out.Values = make([]uint16, count)
	for i := 0; i < count; i++ {
		out.Values[i] = binary.BigEndian.Uint16(pdu[2+i*2 : 4+i*2])
	}
	return out, nil
}

// encodeReadDeviceID builds an FC2B / MEI 0E request PDU.
func encodeReadDeviceID(readCode, objectID byte) []byte {
	return []byte{fcReadDeviceIdentification, meiTypeReadDeviceID, readCode, objectID}
}

// decodeDeviceIDResponse validates an FC2B / MEI 0E response PDU. A normal
// response returns the parsed objects; an exception returns the exception code.
// The digest records an alternative exception function code (C1) in some
// vendor tables, so both AB and C1 are accepted and the ambiguity is noted.
func decodeDeviceIDResponse(pdu []byte, readCode byte) (deviceIDResponse, byte, []string, error) {
	var out deviceIDResponse
	var notes []string
	if len(pdu) < 1 {
		return out, 0, notes, errTruncatedFrame
	}
	fc := pdu[0]
	if fc == fcReadDeviceIdentification|exceptionFlag || fc == fc2bAlternateException {
		if len(pdu) != 2 {
			return out, 0, notes, errExceptionPayload
		}
		code := pdu[1]
		if code < 1 || code > 11 {
			return out, 0, notes, errExceptionCode
		}
		if fc == fc2bAlternateException {
			notes = append(notes, "FC2B exception uses the vendor C1 function code; framing is ambiguous")
		}
		return out, code, notes, nil
	}
	if fc != fcReadDeviceIdentification {
		return out, 0, notes, errFunctionCode
	}
	if len(pdu) < 7 {
		return out, 0, notes, errObjectStructure
	}
	if pdu[1] != meiTypeReadDeviceID {
		return out, 0, notes, errMEIType
	}
	if pdu[2] != readCode {
		return out, 0, notes, errReadDeviceCode
	}
	out.ReadCode = pdu[2]
	out.Conformity = pdu[3]
	out.More = pdu[4]
	out.NextObjectID = pdu[5]
	count := int(pdu[6])
	if count > maxObjectsPerPage {
		return out, 0, notes, errObjectCount
	}
	offset := 7
	out.Objects = make([]deviceIDObject, 0, count)
	for i := 0; i < count; i++ {
		if offset+2 > len(pdu) {
			return out, 0, notes, errObjectStructure
		}
		id := pdu[offset]
		length := int(pdu[offset+1])
		offset += 2
		if length > maxObjectLength {
			return out, 0, notes, errObjectLength
		}
		if offset+length > len(pdu) {
			return out, 0, notes, errObjectLength
		}
		value := append([]byte(nil), pdu[offset:offset+length]...)
		offset += length
		out.Objects = append(out.Objects, deviceIDObject{ID: id, Value: value})
	}
	if offset != len(pdu) {
		return out, 0, notes, errTrailingBytes
	}
	return out, 0, notes, nil
}

// classifyException maps an exception code to an outcome kind.
func classifyException(code byte) outcomeKind {
	switch code {
	case exceptionIllegalFunction:
		return outcomeUnsupported
	case exceptionServerBusy:
		return outcomeBusy
	case exceptionGatewayPath, exceptionGatewayTarget:
		return outcomeGateway
	default:
		return outcomeException
	}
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

// classifyProtocolError distinguishes a stream/header problem from a
// transaction/unit mismatch.
func classifyProtocolError(err error) outcomeKind {
	switch {
	case errors.Is(err, errTransactionID), errors.Is(err, errUnitID):
		return outcomeMismatch
	default:
		return outcomeMalformed
	}
}

func isReadFunction(fc byte) bool {
	return fc == fcReadHoldingRegisters || fc == fcReadDeviceIdentification
}
