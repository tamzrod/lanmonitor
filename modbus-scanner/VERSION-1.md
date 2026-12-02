# Modbus Scanner — Version 1

Modbus Scanner V1 is an independent portable Windows AMD64 companion to LAN
Monitor. It is developed on branch `modbus-scanner-v1` and has its own source
folder, module and version. It is not part of the LAN Monitor release and is not
tagged or released by Operation CWAL.

## Identity

* Product: Modbus Scanner
* Version: 1 (integer, `V1`)
* Artifact: `modbus-scanner.exe`
* Platform: Windows 10/11, AMD64
* UI: native Win32/GDI, single window, no tabs
* Licence: MIT (repository root `LICENSE`)

## Scope

V1 discovers Modbus TCP endpoints and reads their data. It performs only
read-only function codes 01, 02, 03 and 04. It never writes, never polls
automatically, never scans a network range and never starts network activity at
startup.

In scope:

* TCP reachability test for an editable IPv4 address and port (default 502).
* User-initiated bounded TCP port scan, with Modbus confirmation only on open
  ports and 502 tried first when it is in range.
* Unit ID discovery for IDs 1–247 and 255, with conservative gateway load.
* Single logical read (Scan Test) with protocol boundary validation.
* Adaptive full 0–65535 register/bit discovery for the selected target, with
  bounded workers, independent connections, interleaved scheduling and
  illegal-address subdivision.
* Fixed 256×256 address map, zoom, pan, Fit, square minimap, hover details and
  per-monitor DPI.
* Optional LAN Monitor right-click launcher that resolves the companion beside
  the LAN Monitor executable.

Out of scope: writes, RTU serial, RTU over TCP, continuous polling, SCADA,
cloud, database, network-wide discovery, installers, services, telemetry,
registry changes, administrator rights and startup network activity.

## Acceptance state

V1 is a field candidate. Automated evidence on 2026-12-02: 75 test functions
pass on the Linux host, the race detector passes, the Windows test binary
compiles, `go vet` passes on both host and Windows, and both GUI and console
AMD64 PE32+ artifacts pass `cmd/verify-pe`. The GUI artifact is 2,574,848 bytes
with SHA256 `cb8c0e486b484415f72408421cb3c1da0d1f9d969378ac44eb6be92acc9c6bfa`.

Native Windows GUI, DPI, list-view, painting and real-device acceptance is
pending and must not be claimed until it is actually performed.

## Field-test TODO

- [ ] **TODO 01 — TCP Test cancellation.** Add a dedicated Stop button beside Test TCP. Cancel an in-flight TCP connectivity test immediately, close any associated socket, restore controls, show Cancelled status and reject late results. Keep Stop disabled when no TCP test is active. Verify on native Windows with a slow/unresponsive target. Do not change other scan controls.

- [ ] **TODO 02 — Resizable UI panels.** Add draggable horizontal splitters between Port Discovery, Unit ID Discovery/Scan Test, and Register Discovery sections. Add a draggable vertical splitter between Unit ID Discovery and Scan Test. Default Unit ID table height must show at least five data rows at normal DPI and sufficient window size. Allow resizing table columns. Enforce minimum pane sizes so controls remain usable; preserve square register-map geometry, minimap and correct hit testing. Verify native Windows dragging, resizing, DPI changes and active-scan responsiveness. Approved design.

- [ ] **TODO 03 — Sortable tables.** Make Port Discovery and Unit ID Discovery table column headers clickable for ascending/descending sorting. Show direction indicator; toggle direction on repeated click. Sort port/unit numerically, latency by actual duration (not formatted text), status/detail by meaningful text or status ordering. Preserve selected row by stable identity and active sort as new scan results arrive; avoid UI stalls and do not alter actual scan scheduling. Verify sorting during and after scanning on Windows.

Correction pass for TODO 01–03 is authorized. Native Windows launch and initial TCP/Modbus discovery were observed by the operator; full runtime acceptance remains pending.
