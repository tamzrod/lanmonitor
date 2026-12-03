# Huawei Device Explorer V1 — Audit

## Scope

This audit covers the independent module
`planning/huawei-device-explorer/` on branch
`planning/huawei-device-explorer`: protocol, transport, identity and device-list
parsing, metadata reconciliation, inventory model, discovery controller, export,
sorting, layout, Win32 UI, tests and documentation.

Evidence date: 2026-12-03. Automated tests are synthetic and offline. Native
Windows GUI execution and real SmartLogger testing are pending. No live plant
traffic was used.

## Independence

* The module has its own `go.mod` and its own version.
* It does not import LAN Monitor or Modbus Scanner packages.
* LAN Monitor and Modbus Scanner source files are unchanged.
* There is no LAN Monitor companion entry, merge, tag or release in this pass.
* The module reuses the MIT licence text and the general Win32 pattern from
  Modbus Scanner as an independent copy, not as a shared package.

## Read-only guarantee

The only encoded request function codes are:

* `0x03` Read Holding Registers.
* `0x2B` / MEI `0x0E` Read Device Identification, read codes `0x01` and `0x03`.

There is no write function code, no coil or register write, no broadcast, no
device start/stop, no setpoint, no restart and no control command. Unit `0` is
explicitly addressed as the local SmartLogger, not as a broadcast. The logical-ID
scan uses unicast requests only.

`TestReadOnlyAllowlist` asserts that FC01, FC02, FC04, FC05, FC06, FC0F, FC10,
FC16 and FC17 are not accepted by the read-function allowlist and that the only
request constructors emit FC03 or FC2B.

## Protocol validation

Each response is checked for:

* MBAP transaction ID equal to the request.
* Protocol ID zero.
* Length field inside `2..254` and equal to the bytes actually read.
* Unit ID equal to the request.
* Function code equal to the request, or the exception form of it.
* Exact byte count and payload length.
* Exception code in the standard range; exception semantics are not invented.
* FC2B MEI type `0x0E`, read code, object count, each object length and the end
  of the PDU. Trailing bytes are rejected.

Reads use `io.ReadFull` on a buffered stream. The transport never assumes one
TCP segment equals one frame. A response with extra buffered frames closes the
connection so the next request cannot read a stale frame.

## Discovery safety

* Basic identification is sent to unit 0 only.
* The device list uses `2B 0E 03 87` on unit 0 and follows continuation with
  page, object and byte bounds.
* A repeated page start, non-progressing next object ID, zero next object ID,
  repeated description object, or a page with no new objects stops the
  continuation.
* The device-list count object is preserved raw. An integer is displayed only
  for 1- or 2-byte values and is flagged unverified.
* Object IDs are preserved as received. The code does not invent a contiguous
  0x88, 0x89, 0x8A sequence.
* The device list is not assumed to cover the whole gateway. It is shown as
  descriptions, separately from verified routes.
* Descriptions are not merged with routes. Duplicate ESNs and duplicate route
  physical-address/port pairs are flagged, not merged.
* The optional logical-ID scan is 1-247, unicast, explicitly initiated and never
  an automatic fallback. Reserved IDs 248-255 are excluded.
* No response means unknown. Unidentified IDs are counted and shown; they are
  not rendered as absent devices.
* Metadata reads use only the documented public addresses 65509, 65510,
  65520-65523, 65524-65533 and 65534.
* Status `B000` is disconnected and `B001` is online. Other codes are preserved
  as unknown.
* The raw SN is preserved as 10 words and 20 bytes. Its text encoding is not
  guessed.

## Threading and stale results

* All network work runs on a worker goroutine.
* A 100 ms UI timer applies incremental devices, progress and notes.
* One operation is active at a time.
* Stop cancels the context, which sets socket deadlines and closes the socket.
* Endpoint edits increment the session and cancel the active operation.
* Window close cancels the operation and stops the timer.
* The UI compares the operation session with the current session and discards
  stale live and final results.
* `TestLateTCPResultRejected` and `TestSessionCurrent` cover the stale-result
  decision.

## Export

* CSV and JSON include schema version 1, product name, export timestamp,
  endpoint, discovery summary, route, raw identity, raw objects, raw description,
  raw metadata, quality and last-seen timestamp.
* JSON is deterministic: object and metadata keys are emitted in sorted order.
* CSV has a fixed header and one row per device.
* The export file is written beside the executable when that directory is
  writable, otherwise to the user temporary directory. The full path and byte
  count are reported.
* There is no automatic Atlas-PPC import and no file picker in V1.

## Win32 API inventory

| DLL | Entry points used | Purpose |
| --- | --- | --- |
| `kernel32.dll` | `GetModuleHandleW` | module instance |
| `user32.dll` | `SetProcessDpiAwarenessContext`, `SetProcessDPIAware`, `GetDpiForWindow`, `GetDC`, `ReleaseDC`, `LoadIconW`, `LoadCursorW`, `RegisterClassW`, `CreateWindowExW`, `AdjustWindowRectEx`, `GetClientRect`, `SetWindowPos`, `ShowWindow`, `UpdateWindow`, `SetFocus`, `GetMessageW`, `IsDialogMessageW`, `TranslateMessage`, `DispatchMessageW`, `DefWindowProcW`, `SendMessageW`, `MoveWindow`, `EnableWindow`, `SetWindowTextW`, `GetWindowTextW`, `MessageBoxW`, `SetTimer`, `KillTimer`, `InvalidateRect`, `BeginPaint`, `EndPaint`, `FillRect`, `SetCapture`, `ReleaseCapture`, `GetCursorPos`, `ScreenToClient`, `SetCursor`, `PostQuitMessage`, `DestroyWindow` | window, controls, message loop, painting, splitters, DPI, notifications |
| `gdi32.dll` | `CreateFontW`, `GetStockObject`, `CreateSolidBrush`, `DeleteObject`, `SetBkMode`, `SetTextColor`, `SetBkColor`, `GetDeviceCaps` | fonts, brushes, colours, DPI fallback |
| `comctl32.dll` | `InitCommonControlsEx` | TreeView, ListView and progress-bar classes |

All are Windows system DLLs. No third-party runtime is loaded. No registry,
service, scheduled task, installer, telemetry or network API is used outside the
explicit Modbus TCP transport.

## Dependencies and licence

* Go standard library only.
* No third-party module, generated asset or embedded binary.
* MIT licence, Copyright (c) 2026 tamzrod. See the repository root `LICENSE`.
* The vendor PDF is not redistributed. The repository contains the digest
  `SMARTLOGGER-MODBUS-DIGEST.md` only.

## Source ambiguities and exact limitations

| Ambiguity or limitation | Handling |
| --- | --- |
| Original vendor PDF absent | The digest is the only source; behaviour is not claimed as verified firmware behaviour |
| Device-list count width | Raw bytes preserved; integer only for 1-2 bytes, flagged unverified |
| Device-list object sequence | Object IDs preserved; no invented sequence or missing IDs |
| Device number vs logical ID | Stored separately; device number never used as routing |
| Device-list scope | Not assumed to cover the gateway; descriptions and verified routes are separate |
| SN encoding | Raw words/bytes preserved; no text decoding or matching |
| ESN to SN reconciliation | Not attempted; duplicates flagged only |
| FC2B exception framing `AB` vs `C1` | Either accepted and flagged; neither treated as authoritative |
| Unit 0 in TCP | Explicit local SmartLogger address, not broadcast |
| Remapped telemetry, U32 counts, profiles | Out of V1 scope |
| No live hardware | All tests are synthetic; real-device acceptance is pending |
| No native Windows run | GUI is cross-built only; native checks are pending |
| No file picker | Export path is exe directory or temp, reported to the operator |
| No custom icon/version resource | System icon; version in the title bar |
| No LAN Monitor integration | Deliberately deferred |

## Security review

* No write or control function is reachable.
* No broadcast is sent.
* No automatic traffic starts at process launch.
* No credentials, tokens or secrets are stored or transmitted.
* No telemetry, analytics or cloud endpoint is used.
* No registry, service, scheduled task or admin privilege is required.
* Request rate, deadline, retries and total request budget are bounded.
* The logical-ID scan is explicit and cancellable.
* Export writes only inventory data to a local file and reports the path.

## Verification evidence

Recorded on 2026-12-03 with Go 1.22.12 on Linux AMD64:

* `gofmt -l .` — no output.
* `go test -count=1 ./...` — pass, 71 tests.
* `go test -race -count=1 ./...` — pass.
* `go vet ./...` — pass.
* `GOOS=windows GOARCH=amd64 go vet ./...` — pass.
* `GOOS=windows GOARCH=amd64 go test -c ...` — pass.
* GUI cross-build — PE32+ AMD64, subsystem 2, 2,582,016 bytes, SHA-256
  `3ffe34f7c791d5975a943184108e0acd3adb341d4a5062df81f223f8fe5c941e`.
* Console cross-build — PE32+ AMD64, subsystem 3, 2,582,016 bytes, SHA-256
  `d355ce7d002486512b008ca89756ffc6602efe3d8459eb6ae09808b5e61e56aa`.

Existing modules were regression-checked without source changes:

* `modbus-scanner`: `go test ./...`, `go vet ./...`, Windows vet and Windows
  test compile — pass.
* Repository root: `go test ./...`, `go vet ./...`, Windows vet — pass.

## Pending

* Native Windows GUI execution and interaction checks.
* Real SmartLogger/firmware comparison using the README field checklist.
* Any decision on telemetry, profiles, full register scans, LAN Monitor
  integration, Atlas-PPC import, merge, tag or release. These are outside
  HDE-001.
