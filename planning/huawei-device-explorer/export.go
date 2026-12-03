package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"sort"
	"strconv"
	"time"
)

const (
	inventorySchemaVersion = 1
	exportProduct          = "HuaweiDeviceExplorer"
)

type exportEndpoint struct {
	IP   string `json:"ip"`
	Port int    `json:"port"`
}

type exportDiscovery struct {
	Started         string         `json:"started,omitempty"`
	Finished        string         `json:"finished,omitempty"`
	Requests        int            `json:"requests"`
	Cancelled       bool           `json:"cancelled"`
	BudgetExhausted bool           `json:"budgetExhausted"`
	DeviceCount     *int           `json:"deviceCount"`
	CountUnverified bool           `json:"countUnverified"`
	UnknownIDs      []int          `json:"unknownIds,omitempty"`
	UnknownCounts   map[string]int `json:"unknownCounts,omitempty"`
}

type exportFailure struct {
	Address int    `json:"address"`
	Count   int    `json:"count"`
	Kind    string `json:"kind"`
	Detail  string `json:"detail"`
}

type exportDevice struct {
	Key             string              `json:"key"`
	Source          string              `json:"source"`
	RouteVerified   bool                `json:"routeVerified"`
	LogicalID       *int                `json:"logicalId"`
	Unit            *int                `json:"unit"`
	Alias           string              `json:"alias"`
	AliasValid      bool                `json:"aliasValid"`
	Model           string              `json:"model"`
	Manufacturer    string              `json:"manufacturer"`
	ProductCode     string              `json:"productCode"`
	ESN             string              `json:"esn"`
	SNRaw           []uint16            `json:"snRaw,omitempty"`
	SNRawHex        string              `json:"snRawHex,omitempty"`
	Firmware        string              `json:"firmware"`
	ProtocolVersion string              `json:"protocolVersion"`
	PhysicalAddress *int                `json:"physicalAddress"`
	Port            *int                `json:"port"`
	ExtendedPort    *int                `json:"extendedPort"`
	EquipmentType   *int                `json:"equipmentType"`
	ChangeSequence  *int                `json:"changeSequence"`
	StatusCode      *int                `json:"statusCode"`
	StatusText      string              `json:"statusText"`
	DeviceNumber    *int                `json:"deviceNumber"`
	ParallelNetwork string              `json:"parallelNetwork,omitempty"`
	LastSeen        string              `json:"lastSeen,omitempty"`
	Quality         string              `json:"quality"`
	DuplicateESN    bool                `json:"duplicateEsn"`
	DuplicateRoute  bool                `json:"duplicateRoute"`
	Notes           []string            `json:"notes,omitempty"`
	RawIdentityHex  string              `json:"rawIdentityHex,omitempty"`
	RawDescription  string              `json:"rawDescription,omitempty"`
	RawObjects      map[string]string   `json:"rawObjects,omitempty"`
	RawMetadata     map[string][]uint16 `json:"rawMetadata,omitempty"`
	Failures        []exportFailure     `json:"metadataFailures,omitempty"`
}

type exportDocument struct {
	SchemaVersion int             `json:"schemaVersion"`
	Product       string          `json:"product"`
	ExportedAt    string          `json:"exportedAt"`
	Endpoint      exportEndpoint  `json:"endpoint"`
	Discovery     exportDiscovery `json:"discovery"`
	Devices       []exportDevice  `json:"devices"`
	Notes         []string        `json:"notes"`
}

func discoverySummary(result *DiscoveryResult) exportDiscovery {
	if result == nil {
		return exportDiscovery{}
	}
	counts := make(map[string]int, len(result.UnknownCounts))
	for kind, count := range result.UnknownCounts {
		counts[kind.String()] = count
	}
	return exportDiscovery{
		Started:         formatTimestamp(result.Started),
		Finished:        formatTimestamp(result.Finished),
		Requests:        result.Requests,
		Cancelled:       result.Cancelled,
		BudgetExhausted: result.BudgetExhausted,
		DeviceCount:     result.DeviceCount,
		CountUnverified: result.CountUnverified,
		UnknownIDs:      append([]int(nil), result.UnknownIDs...),
		UnknownCounts:   counts,
	}
}

func toExportDevice(d Device) exportDevice {
	out := exportDevice{
		Key:             d.Key,
		Source:          d.Source.String(),
		RouteVerified:   d.RouteVerified,
		LogicalID:       d.LogicalID,
		Unit:            d.Unit,
		Alias:           d.Alias,
		AliasValid:      d.AliasValid,
		Model:           d.Model,
		Manufacturer:    d.Manufacturer,
		ProductCode:     d.ProductCode,
		ESN:             d.ESN,
		SNRaw:           append([]uint16(nil), d.SNRaw...),
		SNRawHex:        hexCompact(d.SNRawBytes),
		Firmware:        d.Firmware,
		ProtocolVersion: d.ProtocolVersion,
		PhysicalAddress: d.PhysicalAddress,
		Port:            d.Port,
		ExtendedPort:    d.ExtendedPort,
		EquipmentType:   d.EquipmentType,
		ChangeSequence:  d.ChangeSequence,
		StatusCode:      d.StatusCode,
		StatusText:      d.StatusTextValue(),
		DeviceNumber:    d.DeviceNumber,
		ParallelNetwork: d.ParallelNetwork,
		LastSeen:        d.LastSeen.Format(time.RFC3339),
		Quality:         d.Quality.String(),
		DuplicateESN:    d.DuplicateESN,
		DuplicateRoute:  d.DuplicateRoute,
		Notes:           append([]string(nil), d.Notes...),
		RawIdentityHex:  hexCompact(d.RawIdentity),
		RawDescription:  d.RawDescription,
	}
	if d.LastSeen.IsZero() {
		out.LastSeen = ""
	}
	if len(d.RawObjects) > 0 {
		out.RawObjects = make(map[string]string, len(d.RawObjects))
		for id, value := range d.RawObjects {
			out.RawObjects[strconv.Itoa(int(id))] = hexCompact(value)
		}
	}
	if len(d.RawMetadata) > 0 {
		out.RawMetadata = make(map[string][]uint16, len(d.RawMetadata))
		for address, words := range d.RawMetadata {
			out.RawMetadata[strconv.Itoa(address)] = append([]uint16(nil), words...)
		}
	}
	for _, failure := range d.MetadataFailures {
		out.Failures = append(out.Failures, exportFailure{
			Address: failure.Address,
			Count:   failure.Count,
			Kind:    failure.Kind.String(),
			Detail:  failure.Detail,
		})
	}
	return out
}

func buildExportDocument(ep Endpoint, devices []Device, notes []string, result *DiscoveryResult, exportedAt time.Time) exportDocument {
	doc := exportDocument{
		SchemaVersion: inventorySchemaVersion,
		Product:       exportProduct,
		ExportedAt:    exportedAt.Format(time.RFC3339),
		Endpoint:      exportEndpoint{IP: ep.IP, Port: ep.Port},
		Discovery:     discoverySummary(result),
		Notes:         append([]string(nil), notes...),
	}
	for _, d := range devices {
		doc.Devices = append(doc.Devices, toExportDevice(d))
	}
	if doc.Devices == nil {
		doc.Devices = []exportDevice{}
	}
	return doc
}

func marshalInventoryJSON(doc exportDocument) ([]byte, error) {
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

var inventoryCSVHeader = []string{
	"schemaVersion",
	"exportedAt",
	"endpointIP",
	"endpointPort",
	"key",
	"source",
	"routeVerified",
	"logicalId",
	"unit",
	"alias",
	"aliasValid",
	"model",
	"manufacturer",
	"productCode",
	"esn",
	"snRaw",
	"snRawHex",
	"firmware",
	"protocolVersion",
	"physicalAddress",
	"port",
	"extendedPort",
	"equipmentType",
	"changeSequence",
	"statusCode",
	"statusText",
	"deviceNumber",
	"parallelNetwork",
	"lastSeen",
	"quality",
	"duplicateEsn",
	"duplicateRoute",
	"notes",
	"rawIdentityHex",
	"rawDescription",
	"rawObjects",
	"rawMetadata",
}

func marshalInventoryCSV(doc exportDocument) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	if err := writer.Write(inventoryCSVHeader); err != nil {
		return nil, err
	}
	for _, d := range doc.Devices {
		row := []string{
			strconv.Itoa(doc.SchemaVersion),
			doc.ExportedAt,
			doc.Endpoint.IP,
			strconv.Itoa(doc.Endpoint.Port),
			d.Key,
			d.Source,
			boolText(d.RouteVerified),
			intPtrText(d.LogicalID),
			intPtrText(d.Unit),
			d.Alias,
			boolText(d.AliasValid),
			d.Model,
			d.Manufacturer,
			d.ProductCode,
			d.ESN,
			snHex(d.SNRaw),
			d.SNRawHex,
			d.Firmware,
			d.ProtocolVersion,
			intPtrText(d.PhysicalAddress),
			intPtrText(d.Port),
			intPtrText(d.ExtendedPort),
			intPtrText(d.EquipmentType),
			intPtrText(d.ChangeSequence),
			intPtrText(d.StatusCode),
			d.StatusText,
			intPtrText(d.DeviceNumber),
			d.ParallelNetwork,
			d.LastSeen,
			d.Quality,
			boolText(d.DuplicateESN),
			boolText(d.DuplicateRoute),
			joinNotes(d.Notes),
			d.RawIdentityHex,
			d.RawDescription,
			rawObjectsFromExport(d.RawObjects),
			rawMetadataFromExport(d.RawMetadata),
		}
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func rawObjectsFromExport(objects map[string]string) string {
	if len(objects) == 0 {
		return ""
	}
	keys := make([]string, 0, len(objects))
	for id := range objects {
		keys = append(keys, id)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, id := range keys {
		parts = append(parts, id+"="+objects[id])
	}
	return joinStrings(parts, ";")
}

func rawMetadataFromExport(blocks map[string][]uint16) string {
	if len(blocks) == 0 {
		return ""
	}
	keys := make([]string, 0, len(blocks))
	for address := range blocks {
		keys = append(keys, address)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, address := range keys {
		parts = append(parts, address+"="+snHex(blocks[address]))
	}
	return joinStrings(parts, ";")
}
