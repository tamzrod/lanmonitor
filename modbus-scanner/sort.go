package main

import (
	"sort"
	"strings"
	"time"
)

const noSortColumn = -1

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

func modbusStateRank(s modbusPortState) int {
	switch s {
	case portStateClosed:
		return 0
	case portStateFiltered:
		return 1
	case portStateUnconfirmed:
		return 2
	case portStateGateway:
		return 3
	case portStateConfirmed:
		return 4
	default:
		return 0
	}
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

func compareBool(a, b bool) int {
	switch {
	case !a && b:
		return -1
	case a && !b:
		return 1
	default:
		return 0
	}
}

func compareDuration(a, b time.Duration) int {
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

func comparePort(a, b portResult, column int) int {
	switch column {
	case 0:
		return compareInt(a.Port, b.Port)
	case 1:
		return compareBool(a.TCPOpen, b.TCPOpen)
	case 2:
		return compareInt(modbusStateRank(a.Modbus), modbusStateRank(b.Modbus))
	case 3:
		return compareDuration(a.Latency, b.Latency)
	case 4:
		return compareText(a.Detail, b.Detail)
	default:
		return 0
	}
}

func compareUnit(a, b unitResult, column int) int {
	switch column {
	case 0:
		return compareInt(int(a.Unit), int(b.Unit))
	case 1:
		if c := compareInt(int(a.Kind), int(b.Kind)); c != 0 {
			return c
		}
		return compareText(a.Kind.String(), b.Kind.String())
	case 2:
		return compareDuration(a.Latency, b.Latency)
	case 3:
		return compareText(a.Detail, b.Detail)
	default:
		return 0
	}
}

func portLess(a, b portResult, st sortState) bool {
	if st.Column == noSortColumn {
		return false
	}
	if c := comparePort(a, b, st.Column); c != 0 {
		if st.Asc {
			return c < 0
		}
		return c > 0
	}
	return a.Port < b.Port
}

func unitLess(a, b unitResult, st sortState) bool {
	if st.Column == noSortColumn {
		return false
	}
	if c := compareUnit(a, b, st.Column); c != 0 {
		if st.Asc {
			return c < 0
		}
		return c > 0
	}
	return a.Unit < b.Unit
}

func sortPortResults(rows []portResult, st sortState) {
	if st.Column == noSortColumn {
		return
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return portLess(rows[i], rows[j], st)
	})
}

func sortUnitResults(rows []unitResult, st sortState) {
	if st.Column == noSortColumn {
		return
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return unitLess(rows[i], rows[j], st)
	})
}

// portSortInsertIndex returns the position for r in an already sorted slice.
func portSortInsertIndex(rows []portResult, r portResult, st sortState) int {
	if st.Column == noSortColumn {
		return len(rows)
	}
	return sort.Search(len(rows), func(i int) bool {
		return !portLess(rows[i], r, st)
	})
}

func unitSortInsertIndex(rows []unitResult, r unitResult, st sortState) int {
	if st.Column == noSortColumn {
		return len(rows)
	}
	return sort.Search(len(rows), func(i int) bool {
		return !unitLess(rows[i], r, st)
	})
}

func portIdentityIndex(rows []portResult, port int) int {
	for i := range rows {
		if rows[i].Port == port {
			return i
		}
	}
	return -1
}

func unitIdentityIndex(rows []unitResult, unit byte) int {
	for i := range rows {
		if rows[i].Unit == unit {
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
