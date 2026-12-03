package main

import (
	"sort"
	"strings"
	"time"
)

const noSortColumn = -1

const (
	invColAlias = iota
	invColModel
	invColIdentity
	invColFirmware
	invColProtocol
	invColLogicalID
	invColPhysical
	invColPort
	invColEquipment
	invColStatus
	invColQuality
	invColLastSeen
	invColNotes
	invColCount
)

var inventoryColumnTitles = []string{
	"Alias",
	"Model",
	"ESN / SN",
	"Firmware",
	"Proto",
	"Logical ID",
	"Phys Addr",
	"Port",
	"Equip Type",
	"Status",
	"Quality",
	"Last Seen",
	"Notes",
}

type sortState struct {
	Column int
	Asc    bool
}

func nextSortState(cur sortState, column int) sortState {
	if cur.Column == column {
		return sortState{Column: column, Asc: !cur.Asc}
	}
	return sortState{Column: column, Asc: true}
}

func compareInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func compareText(a, b string) int {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	if c := strings.Compare(la, lb); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

func compareTime(a, b time.Time) int {
	switch {
	case a.Before(b):
		return -1
	case a.After(b):
		return 1
	default:
		return 0
	}
}

// nullableInt maps a nil numeric value to -1 so unknown sorts before known in
// ascending order and after known in descending order.
func nullableInt(v *int) int {
	if v == nil {
		return -1
	}
	return *v
}

func compareDevice(a, b Device, column int) int {
	switch column {
	case invColAlias:
		return compareText(a.AliasText(), b.AliasText())
	case invColModel:
		return compareText(a.Model, b.Model)
	case invColIdentity:
		if c := compareText(a.ESN, b.ESN); c != 0 {
			return c
		}
		return compareText(snHex(a.SNRaw), snHex(b.SNRaw))
	case invColFirmware:
		return compareText(a.Firmware, b.Firmware)
	case invColProtocol:
		return compareText(a.ProtocolVersion, b.ProtocolVersion)
	case invColLogicalID:
		return compareInt(nullableInt(a.LogicalID), nullableInt(b.LogicalID))
	case invColPhysical:
		return compareInt(nullableInt(a.PhysicalAddress), nullableInt(b.PhysicalAddress))
	case invColPort:
		return compareInt(nullableInt(a.Port), nullableInt(b.Port))
	case invColEquipment:
		return compareInt(nullableInt(a.EquipmentType), nullableInt(b.EquipmentType))
	case invColStatus:
		if c := compareInt(nullableInt(a.StatusCode), nullableInt(b.StatusCode)); c != 0 {
			return c
		}
		return compareText(a.StatusTextValue(), b.StatusTextValue())
	case invColQuality:
		return compareInt(a.Quality.Rank(), b.Quality.Rank())
	case invColLastSeen:
		return compareTime(a.LastSeen, b.LastSeen)
	case invColNotes:
		return compareText(joinNotes(a.Notes), joinNotes(b.Notes))
	default:
		return 0
	}
}

func deviceLess(a, b Device, st sortState) bool {
	if st.Column == noSortColumn {
		return false
	}
	if c := compareDevice(a, b, st.Column); c != 0 {
		if st.Asc {
			return c < 0
		}
		return c > 0
	}
	return a.Key < b.Key
}

func sortDevices(rows []Device, st sortState) {
	if st.Column == noSortColumn {
		return
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return deviceLess(rows[i], rows[j], st)
	})
}

// deviceSortInsertIndex returns the position for d in an already sorted slice.
func deviceSortInsertIndex(rows []Device, d Device, st sortState) int {
	if st.Column == noSortColumn {
		return len(rows)
	}
	return sort.Search(len(rows), func(i int) bool {
		return !deviceLess(rows[i], d, st)
	})
}

func deviceIdentityIndex(rows []Device, key string) int {
	for i := range rows {
		if rows[i].Key == key {
			return i
		}
	}
	return -1
}

func columnHeader(base string, st sortState, column int) string {
	if st.Column != column {
		return base
	}
	if st.Asc {
		return base + " ▲"
	}
	return base + " ▼"
}
