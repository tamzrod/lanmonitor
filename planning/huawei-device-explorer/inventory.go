package main

import (
	"fmt"
	"strings"
	"time"
)

type DeviceSource int

const (
	SourceSmartLogger DeviceSource = iota
	SourceDescription
	SourceRoute
)

func (s DeviceSource) String() string {
	switch s {
	case SourceSmartLogger:
		return "SmartLogger"
	case SourceDescription:
		return "description"
	case SourceRoute:
		return "route"
	default:
		return "unknown"
	}
}

type Quality int

const (
	QualityUnknown Quality = iota
	QualityDescription
	QualityIdentityOnly
	QualityPartial
	QualityVerified
)

func (q Quality) String() string {
	switch q {
	case QualityVerified:
		return "verified"
	case QualityPartial:
		return "partial"
	case QualityIdentityOnly:
		return "identity-only"
	case QualityDescription:
		return "description"
	default:
		return "unknown"
	}
}

func (q Quality) Rank() int { return int(q) }

// Device is one inventory row. Raw identity and raw metadata are preserved.
type Device struct {
	Key           string
	Source        DeviceSource
	RouteVerified bool
	LogicalID     *int
	Unit          *int

	Alias        string
	AliasValid   bool
	Model        string
	Manufacturer string
	ProductCode  string
	ESN          string
	SNRaw        []uint16
	SNRawBytes   []byte

	Firmware        string
	ProtocolVersion string

	PhysicalAddress *int
	Port            *int
	ExtendedPort    *int
	EquipmentType   *int
	ChangeSequence  *int
	StatusCode      *int
	StatusText      string

	DeviceNumber    *int
	DeviceNumberOK  bool
	ParallelNetwork string
	ParallelValid   *bool

	LastSeen time.Time
	Quality  Quality
	Notes    []string

	RawIdentity      []byte
	RawObjects       map[byte][]byte
	RawDescription   string
	RawMetadata      map[int][]uint16
	MetadataFailures []metadataFailure
	Basic            *basicIdentity
	Description      *DescriptionEntry

	DuplicateESN   bool
	DuplicateRoute bool
}

// IdentityText is the ESN/SN column. SN is always shown as raw words because
// the digest does not define a text encoding for the 10-word SN.
func (d Device) IdentityText() string {
	var parts []string
	if d.ESN != "" {
		parts = append(parts, "ESN "+d.ESN)
	}
	if len(d.SNRaw) > 0 {
		parts = append(parts, "SN(raw) "+snHex(d.SNRaw))
	}
	if len(parts) == 0 {
		return "unknown"
	}
	return strings.Join(parts, " | ")
}

func (d Device) LogicalIDText() string {
	if d.LogicalID == nil {
		return "unknown"
	}
	return fmt.Sprintf("%d", *d.LogicalID)
}

func (d Device) PhysicalAddressText() string {
	if d.PhysicalAddress == nil {
		return "unknown"
	}
	return fmt.Sprintf("%d", *d.PhysicalAddress)
}

func (d Device) PortText() string {
	if d.Port == nil {
		return "unknown"
	}
	return fmt.Sprintf("%d", *d.Port)
}

func (d Device) EquipmentTypeText() string {
	if d.EquipmentType == nil {
		return "unknown"
	}
	return fmt.Sprintf("%d (0x%04X)", *d.EquipmentType, *d.EquipmentType)
}

func (d Device) StatusTextValue() string {
	if d.StatusCode == nil {
		return "unknown"
	}
	if d.StatusText == "" {
		return fmt.Sprintf("unknown (0x%04X)", *d.StatusCode)
	}
	return d.StatusText
}

func (d Device) AliasText() string {
	if d.Alias == "" {
		if d.AliasValid {
			return "empty"
		}
		return "unknown"
	}
	return d.Alias
}

func (d Device) LastSeenText() string {
	if d.LastSeen.IsZero() {
		return "unknown"
	}
	return d.LastSeen.Format("2006-01-02 15:04:05")
}

// qualityFor combines identity and metadata availability into a visible
// quality value.
func qualityFor(identityOK bool, md DeviceMetadata) Quality {
	switch {
	case identityOK && md.complete():
		return QualityVerified
	case len(md.Blocks) > 0:
		return QualityPartial
	default:
		return QualityIdentityOnly
	}
}

// assignDuplicates flags duplicate ESNs and duplicate route
// physical-address/port pairs. It never merges rows.
func assignDuplicates(devices []Device) {
	esnCount := make(map[string]int)
	routeCount := make(map[string]int)
	for _, d := range devices {
		if d.ESN != "" {
			esnCount[d.ESN]++
		}
		if d.Source == SourceRoute && d.PhysicalAddress != nil && d.Port != nil {
			routeCount[fmt.Sprintf("%d/%d", *d.PhysicalAddress, *d.Port)]++
		}
	}
	for i := range devices {
		d := &devices[i]
		if d.ESN != "" && esnCount[d.ESN] > 1 {
			d.DuplicateESN = true
			d.Notes = append(d.Notes, "duplicate ESN in inventory (not merged)")
		}
		if d.Source == SourceRoute && d.PhysicalAddress != nil && d.Port != nil {
			key := fmt.Sprintf("%d/%d", *d.PhysicalAddress, *d.Port)
			if routeCount[key] > 1 {
				d.DuplicateRoute = true
				d.Notes = append(d.Notes, "duplicate physical address/port across routes (not merged)")
			}
		}
	}
}

// reconcileNotes records the deliberate non-merging of descriptions and routes
// and the count ambiguity.
func reconcileNotes(devices []Device, deviceCount *int, countUnverified bool) []string {
	var notes []string
	descriptions := 0
	routes := 0
	for _, d := range devices {
		switch d.Source {
		case SourceDescription:
			descriptions++
		case SourceRoute:
			if d.LogicalID != nil && *d.LogicalID != 0 {
				routes++
			}
		}
	}
	if descriptions > 0 && routes == 0 {
		notes = append(notes, "device-list descriptions are not mapped to logical IDs; run the explicit ID scan to verify routes")
	}
	if descriptions > 0 && routes > 0 {
		notes = append(notes, "descriptions and verified routes are not merged: no documented safe key (device number is not a logical ID and SN encoding is unverified)")
	}
	if deviceCount != nil && *deviceCount != descriptions {
		notes = append(notes, fmt.Sprintf("device count object 87 reports %d but %d descriptions were parsed; the count encoding and sequence are ambiguous", *deviceCount, descriptions))
	}
	if countUnverified {
		notes = append(notes, "device count encoding is not documented in the digest")
	}
	return notes
}
