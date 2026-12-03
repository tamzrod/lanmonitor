package main

// Control identifiers and Win32 notification codes are kept in a
// platform-independent file so command dispatch can be tested offline.
const (
	idIPEdit     = 100
	idPortEdit   = 101
	idTestTCP    = 102
	idDiscover   = 103
	idStop       = 104
	idIDScan     = 105
	idExportCSV  = 106
	idExportJSON = 107
	idTree       = 120
	idInventory  = 121
	idDetails    = 122
	idProgress   = 130
	idProgressTx = 131
	idStatus     = 140
	idTCPStatus  = 141

	enChange = 0x0300

	lvnColumnClick = 0xFFFFFF94
	lvnItemChanged = 0xFFFFFF9B
	tvnSelChangedW = 0xFFFFFE3D
	tvnSelChangedA = 0xFFFFFE6E
)

type commandKind int

const (
	cmdNone commandKind = iota
	cmdEndpointChanged
	cmdTestTCP
	cmdDiscover
	cmdIDScan
	cmdStop
	cmdExportCSV
	cmdExportJSON
)

// commandFor maps a WM_COMMAND identifier and notification code to an action.
func commandFor(id, code int) commandKind {
	switch id {
	case idIPEdit, idPortEdit:
		if code == enChange {
			return cmdEndpointChanged
		}
	case idTestTCP:
		if code == 0 {
			return cmdTestTCP
		}
	case idDiscover:
		if code == 0 {
			return cmdDiscover
		}
	case idIDScan:
		if code == 0 {
			return cmdIDScan
		}
	case idStop:
		if code == 0 {
			return cmdStop
		}
	case idExportCSV:
		if code == 0 {
			return cmdExportCSV
		}
	case idExportJSON:
		if code == 0 {
			return cmdExportJSON
		}
	}
	return cmdNone
}

type notificationKind int

const (
	noteNone notificationKind = iota
	noteColumnClick
	noteItemChanged
	noteTreeSelection
)

func notificationFor(code uint32) notificationKind {
	switch code {
	case lvnColumnClick:
		return noteColumnClick
	case lvnItemChanged:
		return noteItemChanged
	case tvnSelChangedW, tvnSelChangedA:
		return noteTreeSelection
	default:
		return noteNone
	}
}
