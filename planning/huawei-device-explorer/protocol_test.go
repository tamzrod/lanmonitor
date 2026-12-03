package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

func deviceIDPDU(readCode, conformity, more, next byte, objects []deviceIDObject) []byte {
	pdu := []byte{fcReadDeviceIdentification, meiTypeReadDeviceID, readCode, conformity, more, next, byte(len(objects))}
	for _, obj := range objects {
		pdu = append(pdu, obj.ID, byte(len(obj.Value)))
		pdu = append(pdu, obj.Value...)
	}
	return pdu
}

func TestEncodeReadHoldingRegisters(t *testing.T) {
	pdu, err := encodeReadHoldingRegisters(65509, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0x03, 0xFF, 0xE5, 0x00, 0x01}
	if !bytes.Equal(pdu, want) {
		t.Fatalf("got % X want % X", pdu, want)
	}
}

func TestEncodeReadDeviceID(t *testing.T) {
	if got := encodeReadDeviceID(readDeviceIDBasic, objectVendorName); !bytes.Equal(got, []byte{0x2B, 0x0E, 0x01, 0x00}) {
		t.Fatalf("basic: % X", got)
	}
	if got := encodeReadDeviceID(readDeviceIDExtended, deviceListStartObject); !bytes.Equal(got, []byte{0x2B, 0x0E, 0x03, 0x87}) {
		t.Fatalf("device list: % X", got)
	}
}

func TestReadRequestBounds(t *testing.T) {
	if _, err := encodeReadHoldingRegisters(0, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := encodeReadHoldingRegisters(65535, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := encodeReadHoldingRegisters(65535, 2); !errors.Is(err, errAddressBoundary) {
		t.Fatalf("expected boundary error, got %v", err)
	}
	if _, err := encodeReadHoldingRegisters(-1, 1); !errors.Is(err, errInvalidAddress) {
		t.Fatalf("expected address error, got %v", err)
	}
	if _, err := encodeReadHoldingRegisters(0, 0); !errors.Is(err, errInvalidCount) {
		t.Fatalf("expected count error, got %v", err)
	}
	if _, err := encodeReadHoldingRegisters(0, maxRegistersPerRead+1); !errors.Is(err, errInvalidCount) {
		t.Fatalf("expected count error, got %v", err)
	}
}

func TestDecodeReadResponseNormal(t *testing.T) {
	pdu := []byte{fcReadHoldingRegisters, 4, 0x12, 0x34, 0xAB, 0xCD}
	res, err := decodeReadResponse(pdu, 2)
	if err != nil {
		t.Fatal(err)
	}
	if res.Exception != 0 {
		t.Fatalf("unexpected exception %02X", res.Exception)
	}
	if len(res.Values) != 2 || res.Values[0] != 0x1234 || res.Values[1] != 0xABCD {
		t.Fatalf("values % X", res.Values)
	}
}

func TestDecodeReadResponseException(t *testing.T) {
	res, err := decodeReadResponse([]byte{fcReadHoldingRegisters | exceptionFlag, exceptionIllegalAddress}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if res.Exception != exceptionIllegalAddress {
		t.Fatalf("exception %02X", res.Exception)
	}
	if _, err := decodeReadResponse([]byte{fcReadHoldingRegisters | exceptionFlag, 0}, 1); !errors.Is(err, errExceptionCode) {
		t.Fatalf("expected exception code error, got %v", err)
	}
	if _, err := decodeReadResponse([]byte{fcReadHoldingRegisters | exceptionFlag}, 1); !errors.Is(err, errExceptionPayload) {
		t.Fatalf("expected payload error, got %v", err)
	}
}

func TestDecodeReadResponseMismatches(t *testing.T) {
	if _, err := decodeReadResponse([]byte{0x04, 2, 0, 1}, 1); !errors.Is(err, errFunctionCode) {
		t.Fatalf("expected function error, got %v", err)
	}
	if _, err := decodeReadResponse([]byte{fcReadHoldingRegisters, 4, 0, 1}, 1); !errors.Is(err, errByteCount) {
		t.Fatalf("expected byte count error, got %v", err)
	}
	if _, err := decodeReadResponse([]byte{fcReadHoldingRegisters, 2, 0, 1, 2}, 1); !errors.Is(err, errMBAPLength) {
		t.Fatalf("expected length error, got %v", err)
	}
}

func TestParseMBAPValidation(t *testing.T) {
	good := mbap(7, 0, []byte{0x03, 0x02, 0x00, 0x01})
	if _, err := parseMBAP(good); err != nil {
		t.Fatal(err)
	}
	badProto := append([]byte(nil), good...)
	binary.BigEndian.PutUint16(badProto[2:4], 1)
	if _, err := parseMBAP(badProto); !errors.Is(err, errProtocolID) {
		t.Fatalf("expected protocol error, got %v", err)
	}
	badLen := append([]byte(nil), good...)
	binary.BigEndian.PutUint16(badLen[4:6], 0)
	if _, err := parseMBAP(badLen); !errors.Is(err, errMBAPLength) {
		t.Fatalf("expected length error, got %v", err)
	}
	if _, err := parseMBAP(good[:5]); !errors.Is(err, errTruncatedFrame) {
		t.Fatalf("expected truncated error, got %v", err)
	}
}

func TestDecodeDeviceIDBasic(t *testing.T) {
	pdu := deviceIDPDU(readDeviceIDBasic, 0x01, 0, 0, basicObjects("Huawei", "SmartLogger", "V300R023C10"))
	res, code, notes, err := decodeDeviceIDResponse(pdu, readDeviceIDBasic)
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Fatalf("unexpected exception %02X", code)
	}
	if res.Conformity != 0x01 || res.More != 0 || res.NextObjectID != 0 {
		t.Fatalf("header %+v", res)
	}
	if len(res.Objects) != 3 || string(res.Objects[0].Value) != "Huawei" {
		t.Fatalf("objects %+v", res.Objects)
	}
	if len(notes) != 0 {
		t.Fatalf("notes %v", notes)
	}
	id := parseBasicIdentity(res)
	if id.Manufacturer != "Huawei" || id.ProductCode != "SmartLogger" || id.SoftwareRevision != "V300R023C10" {
		t.Fatalf("identity %+v", id)
	}
}

func TestDecodeDeviceIDUnknownObjectPreserved(t *testing.T) {
	objects := append(basicObjects("Huawei", "SmartLogger", "V1"), deviceIDObject{ID: 0x42, Value: []byte{1, 2, 3}})
	res, _, _, err := decodeDeviceIDResponse(deviceIDPDU(readDeviceIDBasic, 1, 0, 0, objects), readDeviceIDBasic)
	if err != nil {
		t.Fatal(err)
	}
	id := parseBasicIdentity(res)
	if len(id.UnknownObjects) != 1 || id.UnknownObjects[0].ID != 0x42 {
		t.Fatalf("unknown objects %+v", id.UnknownObjects)
	}
	if !bytes.Equal(id.Objects[0x42], []byte{1, 2, 3}) {
		t.Fatalf("raw object not preserved: % X", id.Objects[0x42])
	}
}

func TestDecodeDeviceIDC1Exception(t *testing.T) {
	pdu := []byte{fc2bAlternateException, exceptionIllegalFunction}
	_, code, notes, err := decodeDeviceIDResponse(pdu, readDeviceIDBasic)
	if err != nil {
		t.Fatal(err)
	}
	if code != exceptionIllegalFunction {
		t.Fatalf("code %02X", code)
	}
	if len(notes) == 0 {
		t.Fatal("expected ambiguity note")
	}
}

func TestDecodeDeviceIDMalformed(t *testing.T) {
	// object length exceeds the PDU
	pdu := []byte{fcReadDeviceIdentification, meiTypeReadDeviceID, readDeviceIDBasic, 1, 0, 0, 1, 0x00, 0x05, 0x41}
	if _, _, _, err := decodeDeviceIDResponse(pdu, readDeviceIDBasic); !errors.Is(err, errObjectLength) {
		t.Fatalf("expected object length error, got %v", err)
	}
	// trailing bytes
	pdu = deviceIDPDU(readDeviceIDBasic, 1, 0, 0, basicObjects("H", "P", "R"))
	pdu = append(pdu, 0x00)
	if _, _, _, err := decodeDeviceIDResponse(pdu, readDeviceIDBasic); !errors.Is(err, errTrailingBytes) {
		t.Fatalf("expected trailing error, got %v", err)
	}
	// wrong MEI
	pdu = deviceIDPDU(readDeviceIDBasic, 1, 0, 0, basicObjects("H", "P", "R"))
	pdu[1] = 0x0D
	if _, _, _, err := decodeDeviceIDResponse(pdu, readDeviceIDBasic); !errors.Is(err, errMEIType) {
		t.Fatalf("expected MEI error, got %v", err)
	}
	// wrong read code
	pdu = deviceIDPDU(readDeviceIDBasic, 1, 0, 0, basicObjects("H", "P", "R"))
	pdu[2] = 0x03
	if _, _, _, err := decodeDeviceIDResponse(pdu, readDeviceIDBasic); !errors.Is(err, errReadDeviceCode) {
		t.Fatalf("expected read code error, got %v", err)
	}
	// too many objects
	pdu = []byte{fcReadDeviceIdentification, meiTypeReadDeviceID, readDeviceIDBasic, 1, 0, 0, maxObjectsPerPage + 1}
	if _, _, _, err := decodeDeviceIDResponse(pdu, readDeviceIDBasic); !errors.Is(err, errObjectCount) {
		t.Fatalf("expected object count error, got %v", err)
	}
}

func TestDecodeDeviceIDExceptionPayload(t *testing.T) {
	if _, _, _, err := decodeDeviceIDResponse([]byte{fcReadDeviceIdentification | exceptionFlag}, readDeviceIDBasic); !errors.Is(err, errExceptionPayload) {
		t.Fatalf("expected payload error, got %v", err)
	}
	if _, _, _, err := decodeDeviceIDResponse([]byte{fcReadDeviceIdentification | exceptionFlag, 0}, readDeviceIDBasic); !errors.Is(err, errExceptionCode) {
		t.Fatalf("expected code error, got %v", err)
	}
}

func TestReadOnlyAllowlist(t *testing.T) {
	if !isReadFunction(fcReadHoldingRegisters) || !isReadFunction(fcReadDeviceIdentification) {
		t.Fatal("read function codes must be allowed")
	}
	for _, fc := range []byte{0x01, 0x02, 0x04, 0x05, 0x06, 0x0F, 0x10, 0x16, 0x17} {
		if isReadFunction(fc) {
			t.Fatalf("write or unsupported function %02X must not be allowed", fc)
		}
	}
	// The only request constructors in the module produce FC03 or FC2B.
	pdu, _ := encodeReadHoldingRegisters(0, 1)
	if pdu[0] != fcReadHoldingRegisters {
		t.Fatalf("unexpected FC %02X", pdu[0])
	}
	if got := encodeReadDeviceID(readDeviceIDBasic, 0)[0]; got != fcReadDeviceIdentification {
		t.Fatalf("unexpected FC %02X", got)
	}
}

func TestExceptionClassification(t *testing.T) {
	cases := map[byte]outcomeKind{
		exceptionIllegalFunction: outcomeUnsupported,
		exceptionServerBusy:      outcomeBusy,
		exceptionGatewayPath:     outcomeGateway,
		exceptionGatewayTarget:   outcomeGateway,
		exceptionIllegalAddress:  outcomeException,
	}
	for code, want := range cases {
		if got := classifyException(code); got != want {
			t.Fatalf("code %02X: got %v want %v", code, got, want)
		}
	}
}
