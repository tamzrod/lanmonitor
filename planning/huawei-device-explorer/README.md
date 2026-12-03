# Huawei Device Explorer — Version 1

Huawei Device Explorer (HDE) is a single-file Windows AMD64 engineering utility
for read-only discovery and inventory of a Huawei SmartLogger and the devices it
lists. It uses Go and native Win32/GDI, with no installer, external runtime,
service, registry dependency or telemetry. It is an independent module under
`planning/huawei-device-explorer/`; it does not modify LAN Monitor or Modbus
Scanner and has no LAN Monitor companion entry in V1.

> Status: Version 1 implemented and offline-verified, 2026-12-03. Native
> Windows GUI execution and testing against a real SmartLogger are pending. No
> live plant traffic was used. Synthetic fixtures do not prove real hardware
> compatibility.

[Architecture](ARCHITECTURE.md) · [Build](BUILD.md) · [Testing](TESTING.md) ·
[Audit](AUDIT.md) · [Changelog](CHANGELOG.md) · [Version 1](VERSION-1.md)

## Scope

V1 is discovery and inventory only:

* **Test TCP** checks that a TCP connection to the selected IPv4 address and
  editable port (default 502) can be established, and reports latency. TCP
  success alone is not identification.
* **Discover** performs read-only SmartLogger identification, the documented
  device list, and documented public device metadata. It is started only by the
  operator.
* **Scan IDs 1-247** optionally probes logical IDs 1–247 on the selected gateway
  with the basic device-identification request. It is separately initiated and
  never an automatic fallback. Reserved IDs 248–255 are excluded. Unit 0 is
  explicitly addressed as the local SmartLogger, not as a broadcast.
* **Stop** cancels the active operation, closes sockets and rejects late
  results.
* **Export CSV / Export JSON** writes the current inventory with schema version,
  endpoint, route, raw identity, quality and timestamps. There is no automatic
  Atlas-PPC import.

Allowed requests are only:

* FC03 Read Holding Registers, for the documented public metadata.
* FC2B / MEI 0E Read Device Identification, basic (read code 01) and device list
  (read code 03).

There is no write function, no broadcast, no full register scan, no polling, no
network-wide discovery and no startup traffic. Unknown is not treated as absent.

## Inventory

The window has:

* IPv4, port, Test TCP, Discover, Stop, Scan IDs 1-247, Export CSV, Export JSON.
* A compact tree: SmartLogger, device-list descriptions, verified routes,
  unidentified-ID count and discovery notes.
* A sortable inventory with alias, model, ESN/SN (raw when unverified), firmware,
  protocol version, logical ID, physical address, port, equipment type, status,
  quality, last seen and notes. Click a header to toggle ascending/descending.
* A read-only details pane with raw basic-ID objects, raw description, raw SN
  words, raw metadata words and metadata failures.
* A progress bar and status line. Network work is off the UI thread.

Duplicate ESNs and duplicate route physical-address/port pairs are flagged, not
merged. Unknown status codes are preserved. The documented status codes are
`B000` disconnected and `B001` online.

## Build and run

From `planning/huawei-device-explorer/`, the mandated release build is:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" \
  -o ../HuaweiDeviceExplorer.exe .
```

PowerShell equivalent:

```powershell
$env:GOOS="windows"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"
go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o ..\HuaweiDeviceExplorer.exe .
```

Run on Windows:

```powershell
.\HuaweiDeviceExplorer.exe --ip 192.0.2.10 --port 502
```

The arguments only prefill the controls. The program does not connect at
startup.

## Verification summary

On 2026-12-03, with Go 1.22.12 on Linux:

* `go test ./...` — pass, 71 tests.
* `go test -race ./...` — pass.
* `go vet ./...` — pass.
* `GOOS=windows GOARCH=amd64 go vet ./...` — pass.
* `GOOS=windows GOARCH=amd64 go test -c ...` — pass.
* GUI cross-build — 2,582,016 bytes, SHA-256
  `3ffe34f7c791d5975a943184108e0acd3adb341d4a5062df81f223f8fe5c941e`.
* PE check — PE32+ AMD64, subsystem 2 (Windows GUI).
* Diagnostic console cross-build — 2,582,016 bytes, SHA-256
  `d355ce7d002486512b008ca89756ffc6602efe3d8459eb6ae09808b5e61e56aa`,
  subsystem 3.

The GUI binary was cross-built, not executed. Native Windows GUI checks and
real-device checks remain pending. See [TESTING.md](TESTING.md) for the exact
commands and evidence boundaries.

## Limitations

* No live SmartLogger or plant traffic was used. Behaviour against real firmware
  is unverified.
* The original vendor PDF is not in the repository. The source is
  `SMARTLOGGER-MODBUS-DIGEST.md`, a digest, not verified firmware behaviour.
* The device-list count width, object sequence, device-number semantics and
  ESN/SN encoding are not documented unambiguously. They are preserved raw and
  flagged, not guessed.
* The device list is not assumed to cover the whole gateway. It is shown
  separately from verified routes.
* Descriptions are not merged with routes. There is no safe key in the digest.
* No telemetry polling, measurement profiles, full register scan, writes,
  control commands, network-wide discovery, Atlas-PPC import or LAN Monitor
  integration.
* No installer, service, registry dependency, admin requirement or external
  runtime.
* No file picker: export writes beside the executable when that directory is
  writable, otherwise to the user temporary directory, and reports the path.
* No custom icon or version resource; the window uses the system application
  icon and the version is shown in the title bar.
* Native Windows DPI, painting, splitter, sorting and event-dispatch checks are
  pending.

## Field checklist for SmartLogger WebUI comparison

Before trusting an inventory, compare these fields with the SmartLogger WebUI
and record the firmware version:

- [ ] SmartLogger IP, port, unit 0 identity: manufacturer, product code,
      software revision.
- [ ] Device-list count object 0x87 raw bytes and displayed count.
- [ ] Every description object ID and its `label=value` segments.
- [ ] Model (label 1), software version (label 2), protocol version (label 3),
      ESN (label 4), device number (label 5), parallel network (label 6).
- [ ] Verified route logical IDs and whether each appears in the device list.
- [ ] Alias, equipment type, port, physical address, extended port, change
      sequence and status from FC03.
- [ ] Raw SN words and whether the WebUI displays the same identity.
- [ ] Unknown status codes, unknown object IDs and any C1 exception responses.
- [ ] Whether the device list is partial, complete or gateway-wide.

## Licence

MIT, Copyright (c) 2026 tamzrod. See the repository root `LICENSE`.
