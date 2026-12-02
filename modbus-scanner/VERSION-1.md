# Modbus Scanner — Version 1

Modbus Scanner V1 is an independent portable Windows AMD64 companion to LAN
Monitor. It is developed on branch `modbus-scanner-v1` and has its own source
folder, module and version. It is released as an optional `modbus-scanner.exe`
asset in LAN Monitor V5; it is not part of the LAN Monitor executable or version
number.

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

* TCP reachability test for an editable IPv4 address and port (default 502),
  with a dedicated Stop for an in-flight dial.
* User-initiated bounded TCP port scan, with Modbus confirmation only on open
  ports and 502 tried first when it is in range.
* Unit ID discovery for IDs 1–247 and 255, with conservative gateway load.
* Single logical read (Scan Test) with protocol boundary validation.
* Adaptive full 0–65535 register/bit discovery for the selected target, with
  bounded workers, independent connections, interleaved scheduling and
  illegal-address subdivision.
* Fixed 256×256 address map, zoom, pan, Fit, square minimap, hover details and
  per-monitor DPI.
* Resizable discovery panes with three splitters and sortable Port/Unit tables.
* Optional LAN Monitor right-click launcher that resolves the companion beside
  the LAN Monitor executable.

Out of scope: writes, RTU serial, RTU over TCP, continuous polling, SCADA,
cloud, database, network-wide discovery, installers, services, telemetry,
registry changes, administrator rights and startup network activity.

## Acceptance state

V1 was released on 2026-12-02 as an optional companion in LAN Monitor V5.
Automated evidence on 2026-12-02: 93 test functions pass on the Linux host, the
race detector passes, the Windows test binary compiles, `go vet` passes on both
host and Windows, and both GUI and console AMD64 PE32+ artifacts pass
`cmd/verify-pe`. The GUI artifact is 2,662,912 bytes with SHA256
`89d666e6dcd4b639449d81b69e25b72a2fd0a7f7b20c1789bbc994f6dd0b8f07`.

The operator explicitly reports the V5 candidate tested and authorises release.
Individual native Windows GUI, DPI, splitter dragging, list-view sorting,
painting and real-device evidence was not independently recorded.

## Field-test correction pass 01–03

The operator authorised three corrections after the first field test. All three
are implemented and host-tested. The operator reports the V5 candidate tested;
individual native field evidence was not independently recorded.

* **TODO 01 — TCP Test cancellation: implemented.** A dedicated **Stop** button
  sits beside **Test TCP**. It is disabled when no TCP test is active, cancels
  the in-flight context (including the dial), closes the socket path, restores
  controls, displays `Cancelled`, and rejects a late result. Covered by
  `TestTestTCPCancellation` and `TestLateTCPResultRejected`.
* **TODO 02 — Resizable UI panels: implemented.** Two horizontal splitters
  separate Port Discovery, Unit ID/Scan Test, and Register Discovery. A vertical
  splitter separates Unit ID Discovery from Scan Test. Pane sizes are clamped to
  minimums; the default Unit ID list shows at least five data rows at normal DPI;
  columns are resizable; the square map, minimap and hit testing are preserved.
  Covered by layout, splitter-hit, drag-clamp and map-geometry tests.
* **TODO 03 — Sortable tables: implemented.** Port and Unit table headers toggle
  ascending/descending and show an arrow. Port and unit sort numerically, latency
  sorts by `time.Duration`, and status/detail use explicit ordering. Selection
  is preserved by port/unit identity, and new results are inserted into the
  active sort. Covered by comparator, toggle, insert-order and identity tests.

Native Windows field checks still required:

* Slow/unresponsive TCP target: press **Stop** during the dial; confirm prompt
  cancellation, `Cancelled`, no late status, and controls restored.
* Drag all three splitters during and between scans; resize the window and move
  it between DPI scales; confirm minimum panes, five Unit ID rows at 100%, map
  squareness, minimap viewport and hit testing.
* Sort both tables during and after scanning; confirm direction arrows, numeric
  port/unit order, duration latency order, status/detail order, selected-row
  identity and no UI stall.
