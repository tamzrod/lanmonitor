package main

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

// basicIdentity is the decoded FC2B basic identification (read code 01).
type basicIdentity struct {
	Manufacturer     string
	ProductCode      string
	SoftwareRevision string
	Objects          map[byte][]byte
	UnknownObjects   []deviceIDObject
	Notes            []string
}

// descriptionLabels maps the documented description labels to their meaning.
var descriptionLabels = map[string]string{
	"1": "model",
	"2": "software version",
	"3": "communications protocol version",
	"4": "ESN",
	"5": "device number assigned by NE",
	"6": "parallel network number",
}

// DescriptionEntry is one device-list description object. Raw is preserved and
// unknown labels are kept rather than discarded.
type DescriptionEntry struct {
	ObjectID       byte
	Raw            []byte
	Text           string
	Labels         map[string]string
	UnknownLabels  []string
	Malformed      []string
	Model          string
	Software       string
	Protocol       string
	ESN            string
	DeviceNumber   *int
	DeviceNumberOK bool
	Parallel       string
	ParallelValid  *bool
	Notes          []string
}

// deviceListPage is one parsed device-list response page.
type deviceListPage struct {
	Count           *int
	CountRaw        []byte
	CountUnverified bool
	Descriptions    []DescriptionEntry
	OtherObjects    []deviceIDObject
	Notes           []string
}

// sanitizeASCII returns a display string and whether every byte was printable
// ASCII. The raw bytes remain available separately.
func sanitizeASCII(value []byte) (string, bool) {
	value = trimNUL(value)
	valid := true
	var b strings.Builder
	for _, c := range value {
		if c >= 0x20 && c <= 0x7E {
			b.WriteByte(c)
			continue
		}
		valid = false
		b.WriteByte('.')
	}
	return b.String(), valid
}

func trimNUL(value []byte) []byte {
	for len(value) > 0 && value[len(value)-1] == 0 {
		value = value[:len(value)-1]
	}
	return value
}

// parseBasicIdentity decodes the documented basic objects and preserves the
// rest.
func parseBasicIdentity(resp deviceIDResponse) basicIdentity {
	id := basicIdentity{Objects: make(map[byte][]byte)}
	for _, obj := range resp.Objects {
		id.Objects[obj.ID] = append([]byte(nil), obj.Value...)
		switch obj.ID {
		case objectVendorName:
			id.Manufacturer, _ = sanitizeASCII(obj.Value)
		case objectProductCode:
			id.ProductCode, _ = sanitizeASCII(obj.Value)
		case objectMajorMinorRevision:
			id.SoftwareRevision, _ = sanitizeASCII(obj.Value)
		default:
			id.UnknownObjects = append(id.UnknownObjects, deviceIDObject{
				ID:    obj.ID,
				Value: append([]byte(nil), obj.Value...),
			})
		}
	}
	if _, ok := id.Objects[objectVendorName]; !ok {
		id.Notes = append(id.Notes, "basic identification did not include object 00 (manufacturer)")
	}
	if _, ok := id.Objects[objectProductCode]; !ok {
		id.Notes = append(id.Notes, "basic identification did not include object 01 (product code)")
	}
	if _, ok := id.Objects[objectMajorMinorRevision]; !ok {
		id.Notes = append(id.Notes, "basic identification did not include object 02 (software revision)")
	}
	if resp.Conformity != 0 && resp.Conformity != 0x01 {
		id.Notes = append(id.Notes, fmt.Sprintf("basic identification conformity level 0x%02X", resp.Conformity))
	}
	return id
}

// parseDescription parses the documented semicolon-delimited label=value text.
func parseDescription(obj deviceIDObject) DescriptionEntry {
	entry := DescriptionEntry{
		ObjectID: obj.ID,
		Raw:      append([]byte(nil), obj.Value...),
		Labels:   make(map[string]string),
	}
	entry.Text, _ = sanitizeASCII(obj.Value)
	for _, segment := range strings.Split(entry.Text, ";") {
		if strings.TrimSpace(segment) == "" {
			continue
		}
		eq := strings.IndexByte(segment, '=')
		if eq < 0 {
			entry.Malformed = append(entry.Malformed, segment)
			continue
		}
		label := strings.TrimSpace(segment[:eq])
		value := strings.TrimSpace(segment[eq+1:])
		if label == "" {
			entry.Malformed = append(entry.Malformed, segment)
			continue
		}
		if _, exists := entry.Labels[label]; exists {
			entry.Notes = append(entry.Notes, "duplicate description label "+label)
		}
		entry.Labels[label] = value
		if _, known := descriptionLabels[label]; !known {
			entry.UnknownLabels = append(entry.UnknownLabels, label)
		}
		switch label {
		case "1":
			entry.Model = value
		case "2":
			entry.Software = value
		case "3":
			entry.Protocol = value
		case "4":
			entry.ESN = value
		case "5":
			n, err := strconv.Atoi(value)
			if err != nil {
				entry.Notes = append(entry.Notes, "device number is not an integer: "+value)
				continue
			}
			entry.DeviceNumber = &n
			entry.DeviceNumberOK = true
		case "6":
			entry.Parallel = value
			valid := !strings.EqualFold(value, "FF")
			entry.ParallelValid = &valid
			if !valid {
				entry.Notes = append(entry.Notes, "parallel network number is FF (documented invalid)")
			}
		}
	}
	if entry.ESN == "" {
		entry.Notes = append(entry.Notes, "description has no ESN")
	}
	return entry
}

// parseDeviceListPage parses one device-list response page. Object 87 is the
// count; every object at or above 0x88 is a description. The count width is not
// documented, so a value is only offered for 1-2 byte encodings and is always
// marked unverified.
func parseDeviceListPage(resp deviceIDResponse) deviceListPage {
	var page deviceListPage
	for _, obj := range resp.Objects {
		switch {
		case obj.ID == deviceCountObject:
			page.CountRaw = append([]byte(nil), obj.Value...)
			page.CountUnverified = true
			switch len(obj.Value) {
			case 1:
				n := int(obj.Value[0])
				page.Count = &n
			case 2:
				n := int(binary.BigEndian.Uint16(obj.Value))
				page.Count = &n
			default:
				page.Notes = append(page.Notes, fmt.Sprintf("device count object 87 has %d bytes; integer width is not documented", len(obj.Value)))
			}
		case obj.ID >= firstDeviceObject:
			page.Descriptions = append(page.Descriptions, parseDescription(obj))
		default:
			page.OtherObjects = append(page.OtherObjects, deviceIDObject{
				ID:    obj.ID,
				Value: append([]byte(nil), obj.Value...),
			})
		}
	}
	if page.Count == nil {
		page.Notes = append(page.Notes, "device list did not include a usable count object 87")
	} else {
		page.Notes = append(page.Notes, "device count encoding is not documented; value shown from raw bytes and marked unverified")
	}
	return page
}
