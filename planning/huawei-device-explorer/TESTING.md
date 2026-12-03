# Testing Huawei Device Explorer V1

## Evidence boundary

All automated tests use local synthetic TCP fixtures on loopback. No live plant
traffic, real SmartLogger or vendor hardware was used. A synthetic fixture can
prove framing, parsing, bounds, cancellation and UI-independent logic. It cannot
prove compatibility with a particular SmartLogger firmware.

The GUI binary was cross-built on Linux. It was not executed. Native Windows
window creation, painting, DPI, splitter dragging, sorting, notification
dispatch and message-loop behaviour are **pending**, not passed.

## Test harness

`testsupport_test.go` implements a loopback Modbus TCP server. It:

* Accepts multiple connections and records every request.
* Tracks the maximum number of concurrent connections.
* Echoes the request transaction ID in responses when the test asks it to.
* Can fragment a response into two-byte writes.
* Can delay, stay silent, close after a response or return multiple frames in
  one write.
* Can count requests and connections.

The tests use only `127.0.0.1` and ephemeral ports. No external network access is
needed.

## Covered cases (71 tests)

| Area | Tests |
| --- | --- |
| MBAP and FC03 encoding | `TestEncodeReadHoldingRegisters`, `TestReadRequestBounds`, `TestParseMBAPValidation` |
| FC03 responses | `TestDecodeReadResponseNormal`, `TestDecodeReadResponseException`, `TestDecodeReadResponseMismatches`, `TestReadRegistersNormalAndFragmented` |
| Transport framing | `TestMalformedMBAPLength`, `TestWrongTransactionID`, `TestWrongUnitID`, `TestWrongFunctionCode`, `TestTruncatedResponse`, `TestExtraFrameClosesConnection` |
| Timeouts, cancellation, budget | `TestTimeout`, `TestCancellationClosesRequest`, `TestRequestBudget`, `TestBoundedRetryOnDisconnect`, `TestOneOutstandingRequest` |
| TCP test | `TestTestTCP`, `TestTestTCPRefused`, `TestTestTCPCancellation`, `TestLateTCPResultRejected` |
| Device identification | `TestEncodeReadDeviceID`, `TestDecodeDeviceIDBasic`, `TestDecodeDeviceIDUnknownObjectPreserved`, `TestDecodeDeviceIDC1Exception`, `TestDecodeDeviceIDMalformed`, `TestDecodeDeviceIDExceptionPayload` |
| Description parsing | `TestParseDescriptionLabels`, `TestParseDescriptionDuplicateAndBadNumber`, `TestSanitizeASCII`, `TestDecodeAlias`, `TestStatusText` |
| Device list | `TestParseDeviceListPageCountWidths`, `TestDiscoverRepeatedContinuation`, `TestDiscoverDeviceListUnavailableStillScansIDs` |
| Metadata and inventory | `TestDecodeMetadata`, `TestAssignDuplicatesDoesNotMerge`, `TestReconcileNotes`, `TestIdentityText` |
| Discovery orchestration | `TestDiscoverFull`, `TestDiscoverPartialMetadata`, `TestDiscoverNoResponse`, `TestDiscoverCancellation`, `TestDiscoverBudget`, `TestDiscoverSmartLoggerException` |
| Export | `TestExportJSON`, `TestExportCSV`, `TestExportRawTextOrdering` |
| Sorting and layout | `TestSortLogicalIDNumericAndNil`, `TestSortTextQualityAndTime`, `TestNextSortStateAndHeader`, `TestDeviceSortInsertIndexAndIdentity`, `TestLayoutRectsInsideWindow`, `TestSplitterHitTesting`, `TestDragPanesClamps`, `TestLayoutDPIScaling` |
| Command/notification dispatch | `TestCommandDispatch`, `TestNotificationDispatch` |
| Validation and formatting | `TestParseIPv4`, `TestParsePort`, `TestParseCommandLine`, `TestCommandLinePrefillDoesNotDial`, `TestFormatHelpers`, `TestRawTextHelpers`, `TestSessionCurrent` |
| Read-only allowlist | `TestReadOnlyAllowlist`, `TestExceptionClassification` |
| Win32 structure ABI | `TestWin32StructLayout`, `TestWin32StructOffsets` |

The ABI tests run on the host because the structures are platform-independent.
They are also compiled into the Windows test binary.

## Exact commands and recorded results

Run from `planning/huawei-device-explorer/` on 2026-12-03 with Go 1.22.12 on
Linux AMD64:

```sh
gofmt -l .
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
GOOS=windows GOARCH=amd64 go vet ./...
GOOS=windows GOARCH=amd64 go test -c -o /tmp/hde.test.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" \
  -o /tmp/HuaweiDeviceExplorer.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -buildvcs=false -trimpath -ldflags="-s -w" \
  -o /tmp/HuaweiDeviceExplorer-console.exe .
go run ./cmd/verify-pe /tmp/HuaweiDeviceExplorer.exe
go run ./cmd/verify-pe -console /tmp/HuaweiDeviceExplorer-console.exe
sha256sum /tmp/HuaweiDeviceExplorer.exe /tmp/HuaweiDeviceExplorer-console.exe
```

Recorded results:

```text
gofmt -l .                         (no output)
go test -count=1 ./...             ok  (71 tests)
go test -race -count=1 ./...       ok
go vet ./...                       ok
GOOS=windows ... go vet ./...      ok
GOOS=windows ... go test -c ...    ok
GUI build                          ok
Console build                      ok
verify-pe GUI                      OK: PE32+ AMD64, subsystem 2 (Windows GUI)
verify-pe console                  OK: PE32+ AMD64, subsystem 3 (Windows console)
GUI SHA-256                        3ffe34f7c791d5975a943184108e0acd3adb341d4a5062df81f223f8fe5c941e
Console SHA-256                    d355ce7d002486512b008ca89756ffc6602efe3d8459eb6ae09808b5e61e56aa
GUI size                           2,582,016 bytes
Console size                       2,582,016 bytes
```

## What the tests establish

* Fragmented and coalesced responses are read exactly; extra buffered frames
  cause the connection to be closed rather than desynchronising the next
  request.
* Truncated, oversized, wrong-protocol, wrong-transaction, wrong-unit and
  wrong-function responses are rejected without hanging.
* Standard exceptions are classified, and the alternate FC2B `C1` exception is
  accepted and flagged as an ambiguity.
* Requests are serialised to one outstanding request per transport instance,
  paced, bounded by a deadline, retried only for transient network failures, and
  bounded by a request budget.
* Cancellation closes the socket and returns promptly.
* Discovery preserves unknown objects, raw SN words and raw metadata words,
  rejects repeated/non-progressing continuation, flags duplicate identities
  without merging, and reports no-response IDs as unknown rather than absent.
* An explicit logical-ID scan proceeds when the device list is unavailable, but
  only when the operator requested it.
* Export contains schema version, endpoint, route, raw identity, quality and
  timestamp in both JSON and CSV.
* Sorting is numeric for logical ID, meaningful for quality and time, and
  preserves selection by device key.
* Layout stays inside the window at 100%, 125%, 150% and 200% scaling, and
  splitter drags clamp to minimum pane sizes.
* Command and notification dispatch maps the expected Win32 IDs/codes to the
  expected actions.
* The Win32 structures match the windows/amd64 ABI.

## What the tests do not establish

* Real SmartLogger response bytes, firmware differences or undocumented object
  IDs.
* Whether the device list covers the whole gateway, whether device number is a
  logical address, or how the SN is encoded.
* Native Windows GUI creation, painting, DPI transitions, splitter dragging,
  sorting by mouse, notification delivery or message-loop behaviour.
* Performance on a large real inventory or a high-latency plant network.

## Native Windows checklist (pending)

Run on a Windows 10/11 AMD64 machine and record the result:

- [ ] Window opens at the default size; controls are readable and not clipped.
- [ ] Tab moves through IP, port and buttons; Enter activates the focused
      button.
- [ ] Resize to the minimum and to a large size; tree, inventory, details,
      progress and status remain inside the window.
- [ ] Drag both splitters; panes clamp and repaint without flicker.
- [ ] Click each inventory header twice; arrows toggle and numeric columns sort
      numerically.
- [ ] Change Windows scaling to 125%, 150% and 200%; fonts and layout scale.
- [ ] Start Test TCP against a known listener and against a closed port.
- [ ] Start Discover against a synthetic or authorised endpoint; Stop cancels
      and the UI stays responsive.
- [ ] Change the IP while a discovery is running; late results are rejected.
- [ ] Close the window during a discovery; the process exits and no socket
      remains.
- [ ] Export CSV and JSON; verify the reported path, schema version and rows.

Real SmartLogger acceptance remains separately authorised and is not part of
this test record. Use the field checklist in [README.md](README.md).
