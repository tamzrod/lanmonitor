package main

import (
	"encoding/csv"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func sampleDevices() []Device {
	pa := 1
	port := 502
	eq := 2
	status := 0xB001
	last := time.Date(2026, 12, 3, 4, 5, 6, 0, time.UTC)
	return []Device{
		{
			Key: "route:192.0.2.1:502:0", Source: SourceSmartLogger, RouteVerified: true,
			LogicalID: intPtr(0), Unit: intPtr(0), Alias: "LOGGER", AliasValid: true,
			Manufacturer: "Huawei", ProductCode: "SmartLogger", Firmware: "V300R023C10",
			PhysicalAddress: &pa, Port: &port, EquipmentType: &eq, StatusCode: &status,
			StatusText: "online (B001)", LastSeen: last, Quality: QualityVerified,
			RawIdentity: []byte{0x2B, 0x0E, 0x01, 0x00},
			RawObjects:  map[byte][]byte{0x00: []byte("Huawei")},
			RawMetadata: map[int][]uint16{regStatus: {0xB001}},
			Notes:       []string{"test note"},
		},
		{
			Key: "description:192.0.2.1:502:88", Source: SourceDescription,
			Model: "SUN2000", ESN: "ESN-A", Firmware: "V100", ProtocolVersion: "Modbus",
			LastSeen: last, Quality: QualityDescription, RawIdentity: []byte("1=SUN2000"),
			RawDescription: "1=SUN2000;4=ESN-A", Notes: []string{"duplicate ESN in inventory (not merged)"},
			DuplicateESN: true,
		},
	}
}

func TestExportJSON(t *testing.T) {
	devices := sampleDevices()
	result := &DiscoveryResult{
		Endpoint: Endpoint{IP: "192.0.2.1", Port: 502},
		Started:  time.Date(2026, 12, 3, 4, 0, 0, 0, time.UTC),
		Finished: time.Date(2026, 12, 3, 4, 0, 1, 0, time.UTC),
		Requests: 9, DeviceCount: intPtr(2), CountUnverified: true,
		UnknownIDs:    []int{3, 4},
		UnknownCounts: map[outcomeKind]int{outcomeTimeout: 2},
	}
	doc := buildExportDocument(Endpoint{IP: "192.0.2.1", Port: 502}, devices, []string{"note"}, result, time.Date(2026, 12, 3, 4, 5, 6, 0, time.UTC))
	data, err := marshalInventoryJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["schemaVersion"].(float64) != 1 {
		t.Fatalf("schemaVersion %v", decoded["schemaVersion"])
	}
	if decoded["product"] != exportProduct {
		t.Fatalf("product %v", decoded["product"])
	}
	devicesJSON := decoded["devices"].([]any)
	if len(devicesJSON) != 2 {
		t.Fatalf("devices %d", len(devicesJSON))
	}
	first := devicesJSON[0].(map[string]any)
	if first["quality"] != "verified" {
		t.Fatalf("quality %v", first["quality"])
	}
	if first["rawIdentityHex"] != "2B0E0100" {
		t.Fatalf("rawIdentityHex %v", first["rawIdentityHex"])
	}
	endpoint := decoded["endpoint"].(map[string]any)
	if endpoint["ip"] != "192.0.2.1" || endpoint["port"].(float64) != 502 {
		t.Fatalf("endpoint %v", endpoint)
	}
	discovery := decoded["discovery"].(map[string]any)
	if discovery["requests"].(float64) != 9 || discovery["countUnverified"] != true {
		t.Fatalf("discovery %v", discovery)
	}
}

func TestExportCSV(t *testing.T) {
	doc := buildExportDocument(Endpoint{IP: "192.0.2.1", Port: 502}, sampleDevices(), []string{"note"}, nil, time.Date(2026, 12, 3, 4, 5, 6, 0, time.UTC))
	data, err := marshalInventoryCSV(doc)
	if err != nil {
		t.Fatal(err)
	}
	reader := csv.NewReader(strings.NewReader(string(data)))
	rows, err := reader.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("rows %d", len(rows))
	}
	if len(rows[0]) != len(inventoryCSVHeader) {
		t.Fatalf("header %v", rows[0])
	}
	if rows[0][0] != "schemaVersion" || rows[0][2] != "endpointIP" {
		t.Fatalf("header %v", rows[0])
	}
	if rows[1][2] != "192.0.2.1" || rows[1][4] != "route:192.0.2.1:502:0" {
		t.Fatalf("row %v", rows[1])
	}
	if rows[1][29] != "verified" {
		t.Fatalf("quality column %v", rows[1][29])
	}
}

func TestExportRawTextOrdering(t *testing.T) {
	objects := map[string]string{"02": "B", "01": "A"}
	if got := rawObjectsFromExport(objects); got != "01=A;02=B" {
		t.Fatalf("objects %q", got)
	}
	blocks := map[string][]uint16{"65534": {0xB001}, "65509": {5}}
	if got := rawMetadataFromExport(blocks); got != "65509=0005;65534=B001" {
		t.Fatalf("metadata %q", got)
	}
}
