package main

import (
	"encoding/binary"
	"testing"
)

func aliasWords(text string) []uint16 {
	raw := make([]byte, regAliasCount*2)
	copy(raw, text)
	words := make([]uint16, regAliasCount)
	for i := 0; i < regAliasCount; i++ {
		words[i] = binary.BigEndian.Uint16(raw[i*2 : i*2+2])
	}
	return words
}

func TestParseDescriptionLabels(t *testing.T) {
	entry := parseDescription(deviceIDObject{
		ID:    firstDeviceObject,
		Value: []byte("1=SUN2000-5KTL;2=V100R001C00;3=Modbus;4=ESN12345;5=0;6=FF;9=extra;bad"),
	})
	if entry.Model != "SUN2000-5KTL" || entry.Software != "V100R001C00" || entry.Protocol != "Modbus" || entry.ESN != "ESN12345" {
		t.Fatalf("entry %+v", entry)
	}
	if entry.DeviceNumber == nil || *entry.DeviceNumber != 0 || !entry.DeviceNumberOK {
		t.Fatalf("device number %+v", entry.DeviceNumber)
	}
	if entry.Parallel != "FF" || entry.ParallelValid == nil || *entry.ParallelValid {
		t.Fatalf("parallel %q %+v", entry.Parallel, entry.ParallelValid)
	}
	if len(entry.UnknownLabels) != 1 || entry.UnknownLabels[0] != "9" {
		t.Fatalf("unknown labels %v", entry.UnknownLabels)
	}
	if len(entry.Malformed) != 1 || entry.Malformed[0] != "bad" {
		t.Fatalf("malformed %v", entry.Malformed)
	}
	if entry.Labels["1"] != "SUN2000-5KTL" {
		t.Fatalf("labels %v", entry.Labels)
	}
}

func TestParseDescriptionDuplicateAndBadNumber(t *testing.T) {
	entry := parseDescription(deviceIDObject{ID: 0x88, Value: []byte("1=A;1=B;5=not-a-number")})
	if entry.Model != "B" {
		t.Fatalf("model %q", entry.Model)
	}
	if entry.DeviceNumber != nil {
		t.Fatalf("bad device number was accepted: %v", *entry.DeviceNumber)
	}
	if len(entry.Notes) == 0 {
		t.Fatal("expected notes for duplicate and bad number")
	}
}

func TestParseDeviceListPageCountWidths(t *testing.T) {
	page := parseDeviceListPage(deviceIDResponse{Objects: []deviceIDObject{
		{ID: deviceCountObject, Value: []byte{2}},
		{ID: 0x88, Value: []byte("1=A;4=E1")},
		{ID: 0x8A, Value: []byte("1=B;4=E2")},
		{ID: 0x42, Value: []byte{1, 2}},
	}})
	if page.Count == nil || *page.Count != 2 || !page.CountUnverified {
		t.Fatalf("count %+v", page)
	}
	if len(page.Descriptions) != 2 || page.Descriptions[0].ObjectID != 0x88 || page.Descriptions[1].ObjectID != 0x8A {
		t.Fatalf("descriptions %+v", page.Descriptions)
	}
	if len(page.OtherObjects) != 1 || page.OtherObjects[0].ID != 0x42 {
		t.Fatalf("other objects %+v", page.OtherObjects)
	}

	page = parseDeviceListPage(deviceIDResponse{Objects: []deviceIDObject{
		{ID: deviceCountObject, Value: []byte{0x01, 0x2C}},
	}})
	if page.Count == nil || *page.Count != 300 {
		t.Fatalf("2-byte count %+v", page)
	}

	page = parseDeviceListPage(deviceIDResponse{Objects: []deviceIDObject{
		{ID: deviceCountObject, Value: []byte{1, 2, 3}},
	}})
	if page.Count != nil {
		t.Fatalf("ambiguous count was decoded: %v", *page.Count)
	}
	if len(page.Notes) == 0 {
		t.Fatal("expected ambiguity note")
	}
}

func TestSanitizeASCII(t *testing.T) {
	text, valid := sanitizeASCII([]byte{'A', 0x01, 'B', 0})
	if text != "A.B" || valid {
		t.Fatalf("text=%q valid=%v", text, valid)
	}
	text, valid = sanitizeASCII([]byte("SmartLogger"))
	if text != "SmartLogger" || !valid {
		t.Fatalf("text=%q valid=%v", text, valid)
	}
}

func TestStatusText(t *testing.T) {
	if statusText(0xB000) != "disconnected (B000)" {
		t.Fatalf("B000: %q", statusText(0xB000))
	}
	if statusText(0xB001) != "online (B001)" {
		t.Fatalf("B001: %q", statusText(0xB001))
	}
	if statusText(0xB002) != "unknown (0xB002)" {
		t.Fatalf("unknown: %q", statusText(0xB002))
	}
}

func TestDecodeAlias(t *testing.T) {
	text, valid := decodeAlias([]byte("INV-1\x00\x00"))
	if text != "INV-1" || !valid {
		t.Fatalf("text=%q valid=%v", text, valid)
	}
	text, valid = decodeAlias([]byte{'A', 0x01, 'B'})
	if valid || text != "A.B" {
		t.Fatalf("text=%q valid=%v", text, valid)
	}
}

func TestDecodeMetadata(t *testing.T) {
	sn := []uint16{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	blocks := map[int][]uint16{
		regExtendedPort:  {5},
		regDeviceSN:      sn,
		regEquipmentType: {2, 7, 502, 1},
		regAlias:         aliasWords("INV-1"),
		regStatus:        {0xB001},
	}
	md := decodeMetadata(blocks)
	if md.ExtendedPort == nil || *md.ExtendedPort != 5 {
		t.Fatalf("extended port %+v", md.ExtendedPort)
	}
	if len(md.SNRaw) != 10 || md.SNRaw[9] != 10 || len(md.SNRawBytes) != 20 {
		t.Fatalf("sn %v bytes % X", md.SNRaw, md.SNRawBytes)
	}
	if md.EquipmentType == nil || *md.EquipmentType != 2 ||
		md.ChangeSequence == nil || *md.ChangeSequence != 7 ||
		md.Port == nil || *md.Port != 502 ||
		md.PhysicalAddress == nil || *md.PhysicalAddress != 1 {
		t.Fatalf("metadata %+v", md)
	}
	if md.Alias != "INV-1" || !md.AliasValid {
		t.Fatalf("alias %q valid=%v", md.Alias, md.AliasValid)
	}
	if md.StatusCode == nil || *md.StatusCode != 0xB001 || md.StatusText != "online (B001)" {
		t.Fatalf("status %+v %q", md.StatusCode, md.StatusText)
	}
	if !md.complete() {
		t.Fatal("metadata should be complete")
	}
}

func TestAssignDuplicatesDoesNotMerge(t *testing.T) {
	pa := 1
	port := 502
	devices := []Device{
		{Key: "a", Source: SourceDescription, ESN: "ESN1"},
		{Key: "b", Source: SourceDescription, ESN: "ESN1"},
		{Key: "c", Source: SourceRoute, ESN: "ESN2", PhysicalAddress: &pa, Port: &port},
		{Key: "d", Source: SourceRoute, ESN: "ESN3", PhysicalAddress: &pa, Port: &port},
	}
	assignDuplicates(devices)
	if !devices[0].DuplicateESN || !devices[1].DuplicateESN {
		t.Fatal("duplicate ESN not flagged")
	}
	if !devices[2].DuplicateRoute || !devices[3].DuplicateRoute {
		t.Fatal("duplicate route not flagged")
	}
	if len(devices) != 4 {
		t.Fatal("rows were merged")
	}
}

func TestReconcileNotes(t *testing.T) {
	devices := []Device{
		{Source: SourceSmartLogger, LogicalID: intPtr(0)},
		{Source: SourceDescription, ESN: "E1"},
	}
	notes := reconcileNotes(devices, intPtr(2), true)
	if len(notes) < 3 {
		t.Fatalf("notes %v", notes)
	}
}

func TestIdentityText(t *testing.T) {
	d := Device{ESN: "ESN1", SNRaw: []uint16{0x1234, 0xABCD}}
	if got := d.IdentityText(); got != "ESN ESN1 | SN(raw) 1234 ABCD" {
		t.Fatalf("identity %q", got)
	}
	d = Device{}
	if got := d.IdentityText(); got != "unknown" {
		t.Fatalf("identity %q", got)
	}
}
