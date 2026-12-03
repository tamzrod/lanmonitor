# Changelog — Huawei Device Explorer

## Version 1 — 2026-12-03

Initial implementation under Operation CWAL HDE-001. Discovery and inventory
only. No telemetry, polling, writes, control commands, network-wide discovery,
LAN Monitor integration or Atlas-PPC import.

### Added

* Independent Go module with its own version and no third-party dependencies.
* Read-only Modbus TCP transport with MBAP validation, exact stream reads,
  bounded deadlines, one outstanding request, conservative pacing, bounded
  retries and a global request budget.
* FC03 Read Holding Registers for documented public metadata.
* FC2B / MEI 0E Read Device Identification, basic (read code 01) and device list
  (read code 03).
* Basic identity parsing: manufacturer, product code, software revision, raw
  objects and unknown attributes.
* Device-list parsing by length-delimited objects, `label=value` descriptions,
  count object raw preservation, unknown object IDs and bounded continuation
  with repeated/non-progressing page rejection.
* Public metadata reads: extended port 65509, raw SN 65510 (10 words),
  equipment type/change sequence/port/physical address 65520-65523, alias
  65524 (10 words) and status 65534.
* Inventory model with SmartLogger, description and verified-route rows,
  quality, duplicate flags, raw identity, raw metadata and notes.
* Explicit optional logical-ID scan 1-247, unicast, cancellable and never an
  automatic fallback. Reserved IDs 248-255 excluded. Unit 0 treated as the
  local SmartLogger, not a broadcast.
* Native Win32/GDI resizable window with IP, port, Test TCP, Discover, Stop,
  Scan IDs 1-247, Export CSV and Export JSON.
* Compact SmartLogger/device tree, sortable inventory, read-only details pane,
  progress bar and status line.
* Network work off the UI thread; session-based stale-result rejection;
  cancellation on Stop, endpoint change and window close.
* CSV/JSON export with schema version 1, endpoint, route, raw identity, quality
  and timestamp.
* Offline synthetic-fixture tests for framing, exceptions, continuation,
  duplicates, partial metadata, timeouts, cancellation, budget, allowlist,
  sorting, layout, DPI and dispatch.
* Documentation: README, ARCHITECTURE, BUILD, TESTING, AUDIT, CHANGELOG and
  VERSION-1.

### Verification

* 71 host tests pass.
* Race tests pass.
* Host and Windows vet pass.
* Windows test binary compiles.
* Windows AMD64 GUI and console cross-builds pass PE verification.
* GUI artifact: 2,582,016 bytes,
  SHA-256 `3ffe34f7c791d5975a943184108e0acd3adb341d4a5062df81f223f8fe5c941e`.
* Console artifact: 2,582,016 bytes,
  SHA-256 `d355ce7d002486512b008ca89756ffc6602efe3d8459eb6ae09808b5e61e56aa`.

### Not included

* Live polling or telemetry.
* Inverter, meter or weather measurement profiles.
* Full register scans.
* Network-wide discovery.
* LAN Monitor companion integration.
* Writes or control commands.
* Atlas-PPC import.
* Installer, service, registry dependency or admin requirement.
* Merge, tag or release.

### Known limitations

* No live SmartLogger or plant traffic was used; real firmware behaviour is
  unverified.
* The vendor PDF is absent; the digest is the only technical source.
* Device-list count width, object sequence, device-number semantics and SN
  encoding are preserved raw and flagged, not guessed.
* Descriptions are not merged with routes.
* Native Windows GUI execution and real-device acceptance are pending.
