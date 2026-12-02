# Changelog — Modbus Scanner

## V1 — released 2026-12-02

First independent version. Modbus Scanner is an optional companion released as
a separate executable with LAN Monitor V5. The operator reports the V5 candidate
tested and authorises release; individual native test evidence was not
independently recorded.

### Correction pass — field-test TODO 01–03

* Added a dedicated **Stop** beside **Test TCP**. It cancels the in-flight dial,
  closes the socket path, restores controls, shows `Cancelled`, rejects late
  results and stays disabled when no TCP test is active. Other scan controls are
  unchanged.
* Added draggable horizontal splitters between Port Discovery, Unit ID/Scan Test
  and Register Discovery, plus a vertical splitter between Unit ID and Scan Test.
  Pane sizes are clamped to minimums; the Unit ID list defaults to at least five
  data rows at normal DPI; ListView columns are resizable. The register map,
  minimap, hit testing and DPI layout remain square and stable.
* Added clickable sortable headers to both discovery tables, with ascending/
  descending arrows. Ports and units sort numerically, latency sorts by actual
  duration, and status/detail use explicit ordering. Selection is preserved by
  port/unit identity and incoming results are inserted into the active sort
  without changing scan scheduling.
* Added host regression tests for TCP cancellation and late-result rejection,
  pane layout and splitter bounds, sort comparators, direction toggles, incoming
  result insertion and selection identity.

### Added

* Single-window native Win32/GDI application with editable IPv4 address and port
  (default 502), **Test TCP** with latency and status.
* User-initiated bounded port scan of ports 1–65535 (or a narrower range), with
  502 tried first, open-port-only Modbus probing and a bounded fallback sequence.
* Port results table with port, TCP state, Modbus state, latency and detail.
  Double-click a confirmed port to select it.
* Unit ID discovery for IDs 1–247 and 255 with conservative load and
  illegal-function fallback.
* **Scan Test** for FC01, 02, 03 and 04 with offset/count validation, raw bytes,
  hexadecimal and decoded values, latency and exceptions.
* Adaptive full 0–65535 register/bit scan with 1, 2, 4, 8 or 16 workers,
  independent reusable connections, interleaved scheduling, illegal-address
  subdivision, bounded retries, request budget, Stop and accurate progress.
* Fixed 256×256 register map with defragmenter-style colours, zoom, drag pan,
  Fit, square minimap, hover details and per-monitor DPI layout.
* Optional LAN Monitor right-click **Modbus TCP Scanner** launcher, resolved
  beside the LAN Monitor executable, disabled when absent, started
  asynchronously with `--ip` and no shell.
* Documentation: README, architecture, build, testing, audit, changelog and
  version notes.
* PE verification tool for the AMD64 PE32+ GUI artifact.

### Security and safety

* Read-only function codes only.
* No writes, RTU serial, RTU over TCP, polling, subnet discovery, telemetry,
  installer, service, registry access or administrator requirement.
* No network activity at startup.
