# Huawei Device Explorer — Version 1

## Status

Version 1 is implemented on branch `planning/huawei-device-explorer` under
Operation CWAL HDE-001. Offline synthetic verification is complete. Native
Windows GUI execution and real SmartLogger acceptance are pending.

Approval state: **AWAITING_HUMAN_APPROVAL**. No merge, tag or release.

## Version identity

* Product: Huawei Device Explorer.
* Version: 1.
* Module: `planning/huawei-device-explorer/`.
* Executable: `HuaweiDeviceExplorer.exe`.
* Platform: Windows AMD64.
* Runtime: none; Go standard library and Windows system DLLs only.
* Licence: MIT, Copyright (c) 2026 tamzrod.

## Scope

V1 is read-only discovery and inventory of one explicitly selected SmartLogger
endpoint. It is an engineering utility, not a SCADA, control or monitoring
product. It has no Huawei affiliation.

## Functional checklist

| Requirement | Status | Evidence |
| --- | --- | --- |
| Explicit IPv4 and editable port, default 502 | Implemented | UI code, `TestParseIPv4`, `TestParsePort` |
| Cancellable TCP test | Implemented | `TestTestTCP`, `TestTestTCPCancellation` |
| TCP success is not identification | Implemented | Separate status text; Discover performs Modbus |
| MBAP transaction/protocol/length/unit/FC validation | Implemented | `TestMalformedMBAPLength`, `TestWrongTransactionID`, `TestWrongUnitID`, `TestWrongFunctionCode` |
| Exact stream reads | Implemented | `TestReadRegistersNormalAndFragmented` |
| FC03 read-only metadata | Implemented | `TestDecodeMetadata`, `TestDiscoverFull` |
| FC2B/MEI0E basic ID and device list | Implemented | `TestEncodeReadDeviceID`, `TestDecodeDeviceIDBasic`, `TestDiscoverFull` |
| Unit 0 explicit, not broadcast | Implemented | Discovery code and architecture |
| One outstanding request, pacing, deadline, retry, budget | Implemented | `TestOneOutstandingRequest`, `TestTimeout`, `TestRequestBudget`, `TestBoundedRetryOnDisconnect` |
| Device-list length-delimited objects | Implemented | `TestParseDeviceListPageCountWidths`, `TestDecodeDeviceIDMalformed` |
| Label=value descriptions, raw/unknown preserved | Implemented | `TestParseDescriptionLabels`, `TestDecodeDeviceIDUnknownObjectPreserved` |
| Bounded continuation, repeated/non-progressing rejection | Implemented | `TestDiscoverRepeatedContinuation` |
| Count encoding not invented | Implemented | Raw bytes preserved; `TestParseDeviceListPageCountWidths` |
| Device number not logical ID | Implemented | Separate fields; `TestParseDescriptionLabels` |
| Device list not assumed gateway-wide | Implemented | Separate description and route rows; `TestDiscoverFull` |
| Metadata reconciliation only on verified routes | Implemented | `TestDiscoverFull`, `TestDiscoverPartialMetadata` |
| B000/B001 status; unknown codes preserved | Implemented | `TestStatusText`, `TestDecodeMetadata` |
| Optional bounded ID scan 1-247, explicit | Implemented | `TestDiscoverFull`, `TestDiscoverDeviceListUnavailableStillScansIDs` |
| No response means unknown, not absent | Implemented | `TestDiscoverNoResponse`, unknown-ID tree/notes |
| Reserved IDs excluded | Implemented | ID scan loop 1-247 |
| Resizable native Win32/GDI UI | Implemented, native run pending | Windows cross-build, `TestLayoutRectsInsideWindow`, `TestSplitterHitTesting` |
| SmartLogger/device tree | Implemented, native run pending | UI code |
| Sortable inventory | Implemented | `TestSortLogicalIDNumericAndNil`, `TestSortTextQualityAndTime`, `TestNextSortStateAndHeader` |
| Unknown/duplicate identities visible | Implemented | Quality column, duplicate suffix, notes |
| Progress and concise errors | Implemented | Progress bar, status line, message boxes |
| Network off UI thread | Implemented | Worker goroutine and UI timer |
| Cancellation/endpoint change/close reject stale updates | Implemented | Session comparison, `TestSessionCurrent`, `TestLateTCPResultRejected` |
| No startup traffic | Implemented | `TestCommandLinePrefillDoesNotDial` |
| CSV/JSON export with schema/version/raw/quality/time | Implemented | `TestExportJSON`, `TestExportCSV` |
| No automatic Atlas-PPC import | Implemented | No such code path |

## Protocol summary

Requests:

* `03` Read Holding Registers, addresses 65509, 65510, 65520-65523, 65524-65533,
  65534.
* `2B 0E 01 00` basic identification.
* `2B 0E 03 87` device list, with bounded continuation.

No other function code is encoded. No write, broadcast or control command is
reachable.

## UI summary

One resizable window:

* Top: IP, port, Test TCP, Discover, Stop, Scan IDs 1-247, Export CSV, Export
  JSON, TCP status.
* Left: tree of SmartLogger, descriptions, verified routes, unidentified IDs and
  notes.
* Right: sortable inventory and read-only details.
* Bottom: progress bar and status line.

The window starts with no network traffic. `--ip` and `--port` only prefill the
controls.

## Verification summary

Recorded 2026-12-03 with Go 1.22.12 on Linux AMD64:

* `gofmt -l .` — no output.
* `go test -count=1 ./...` — pass, 71 tests.
* `go test -race -count=1 ./...` — pass.
* `go vet ./...` — pass.
* `GOOS=windows GOARCH=amd64 go vet ./...` — pass.
* `GOOS=windows GOARCH=amd64 go test -c ...` — pass.
* GUI cross-build — 2,582,016 bytes, SHA-256
  `3ffe34f7c791d5975a943184108e0acd3adb341d4a5062df81f223f8fe5c941e`,
  PE32+ AMD64, subsystem 2.
* Console cross-build — 2,582,016 bytes, SHA-256
  `d355ce7d002486512b008ca89756ffc6602efe3d8459eb6ae09808b5e61e56aa`,
  PE32+ AMD64, subsystem 3.

The GUI binary was not executed. Native Windows acceptance is pending.

## Limitations

* No live hardware evidence.
* No vendor PDF; digest only.
* Device-list count width, object sequence, device-number semantics and SN
  encoding are ambiguous and preserved raw.
* Descriptions and routes are not merged.
* No telemetry, polling, profiles, full register scan, writes, network-wide
  discovery, LAN Monitor integration or Atlas-PPC import.
* No file picker, custom icon or version resource.
* Native Windows DPI, painting, splitter, sorting and notification checks are
  pending.

## Pending before release

1. Native Windows GUI execution and interaction checks.
2. Authorised SmartLogger comparison using the README field checklist.
3. Human approval of the V1 scope and evidence.

## Handoff

Changed files are confined to `planning/huawei-device-explorer/`. Branch:
`planning/huawei-device-explorer`. No merge, tag or release. Stop at
**AWAITING_HUMAN_APPROVAL**.
