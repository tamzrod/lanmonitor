# Huawei Device Explorer (HDE)

Status: proposal only, 2026-12-03. No implementation or live plant testing authorized by this document.

## Goal
A standalone portable Windows engineering utility for Huawei SmartLogger device inventory, identification and read-only telemetry. Use the same Go + native Win32/GDI approach as LAN Monitor and its optional Modbus Scanner, not Wails, Electron or .NET. Windows AMD64, CGO_ENABLED=0, single HuaweiDeviceExplorer.exe, no installer or external runtime. Independent module proposed under huawei-device-explorer/ if approved. Unofficial utility; no Huawei affiliation implied.

## Existing reference
LAN Monitor main README.md and go.mod (Go 1.22); modbus-scanner/README.md describes manual TCP tests, unit ID and register scans, sortable tables, resizable panes, cancellation and independent executable. Audit actual source and license before reuse; no reuse verified yet. Existing scanner supports FC01–04 only; HDE needs a bounded Huawei FC2B/MEI0E extension. Do not inherit full-range scanning or aggressive parallelism as defaults.

## User experience
- Connection: explicit SmartLogger IPv4 and port (502 default), Test TCP, Discover, Stop. TCP success alone is not device identification.
- Left tree: SmartLogger and downstream devices. Main sortable inventory: alias, model, ESN/SN, firmware, protocol version, logical ID, physical address, port, status, last seen. Show unknown and duplicate identities explicitly.
- Detail tabs: identity, supported data points, manual register read, live telemetry, communication log. Show raw and scaled values, units, quality and timestamps.
- Export CSV/JSON with schema version, endpoint, route, identity, profile version and data quality; future Atlas-PPC import is a separate proposal, not automatic configuration.
- Optional LAN Monitor context-menu companion using --ip, prefill only, no startup traffic. No changes to LAN Monitor required for initial standalone build.

## Architecture
Native GUI -> cancellable operation controller -> Huawei discovery/identity and profile decoder -> reusable Modbus TCP transport -> SmartLogger. Keep UI thread free of network I/O; marshal updates and reject late results after cancellation or endpoint changes. Per-gateway queue with one outstanding request initially; bounded concurrency across independent gateways, explicit pacing, deadlines and retry budget. No automatic traffic at startup. Polling opt-in, only selected known points, no full-range scan by default.

Discovery: validate MBAP and response, try documented device-list request on an explicitly selected logical ID, follow bounded continuation, reconcile with public registers. Do not assume a single request returns every downstream device or that device number equals logical ID. Optional operator-authorized bounded logical ID scan 1–247 if needed; local ID 0 separate; reserved IDs excluded. No-response means unknown, not absent. Cross-check logical address against SmartLogger WebUI. See [manual digest](SMARTLOGGER-MODBUS-DIGEST.md).

Identity: internal UUID; manufacturer + validated ESN/SN as candidate hardware key, not model/alias/IP. Preserve raw SN and ESN, flag mismatches or duplicates, do not merge automatically. Endpoint + logical ID is routing, physical address and port are topology, alias is display. Profiles keyed by verified model and applicable firmware/protocol revision, not guessed from alias.

## Safety boundary
Read-only transport allowlist FC03 and documented FC2B requests for initial scope. Never send writes, broadcasts, start/stop, power setpoints, ESD or restart. RW metadata may be read if explicitly supported, never written. No plant control, automatic discovery across networks, production deployment or persisted command replay. Use only authorized equipment. Stale/invalid/exception/timeout values must not appear as valid zero.

## Proposed milestones (not active work)
1. Inspect existing scanner source and define transport reuse boundary; offline fixtures for MBAP, exceptions, partial reads and cancellation.
2. Implement/test Huawei device-list parsing, continuation guards, identity and alias reads against synthetic fixtures.
3. Native Windows inventory and connection UI; export; no live traffic on startup.
4. Verified model-specific read profiles, scaling, quality and optional paced polling.
5. Authorized lab validation against known SmartLogger firmware and WebUI inventory, then Windows packaging and acceptance. No claim of live compatibility before evidence.

Acceptance: deterministic offline tests for malformed lengths, wrong transaction/unit, duplicate IDs, unknown attributes, repeated continuation, cancellation, stale results, invalid values, read-only allowlist and no startup traffic. Windows build and native UI acceptance separately. Verify actual equipment and obtain the separate SUN2000 model protocol before claiming complete inverter mapping.

Source basis: uploaded Huawei SmartLogger V300R023C10 ModBus Interface Definitions, Issue 46 (2024-10-10); LAN Monitor main documentation. Original vendor PDF is not redistributed in this public repository.
