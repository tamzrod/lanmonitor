# Huawei Device Explorer V1 — Architecture

Status: implemented on branch `planning/huawei-device-explorer` under Operation
CWAL HDE-001. This document was written before the implementation and is kept
current with it. It describes the reuse boundary, the protocol scope, the
discovery algorithm and the known ambiguities.

## 1. Reuse boundary

The existing LAN Monitor (repository root) and the Modbus Scanner
(`modbus-scanner/`) are **not modified**. HDE is a separate Go module with its
own `go.mod` and version.

What is reused:

* The MIT licence text (repository root `LICENSE`) applies unchanged.
* The generic Win32 plumbing pattern from `modbus-scanner/` is copied into this
  module as an independent copy: DLL loading and `call` helper, control
  creation helpers, list-view helpers, DPI handling, font/brush lifetime,
  message-loop shape and the operation/session/timer pattern. No Go package is
  imported from `modbus-scanner`; nothing in `modbus-scanner` changes.
* The MBAP framing and exact-stream-read technique is reimplemented for this
  module with a stricter Huawei scope. The scanner's FC01–04 register engine,
  port scan, unit scan, full-range mapping and minimap are **not** reused.

What is deliberately not reused:

* FC01/02/04 read paths, full 0–65535 register discovery, port scanning,
  worker pools, RTU/serial code, the 256×256 map, the minimap and the LAN
  Monitor right-click companion. HDE V1 has no LAN Monitor integration.
* The scanner's unit scan (IDs 1–247 and 255). HDE only offers an explicit,
  separately initiated bounded logical-ID probe on the selected gateway and
  excludes reserved IDs 248–255.

Minimal dependencies: Go standard library only. No third-party module, no
embedded binary asset, no installer, no service, no registry, no telemetry.

## 2. Module layout

```text
planning/huawei-device-explorer/
  go.mod
  protocol.go        MBAP, FC03 and FC2B/MEI 0E encoding and validation
  client.go          cancellable read-only transport, pacing, retries, budget
  identity.go        basic-ID and device-list object parsing, descriptions
  metadata.go        documented FC03 public device metadata decoding
  inventory.go       device model, quality, duplicate flags, notes
  discover.go        discovery controller (unit 0, device list, optional ID scan)
  export.go          CSV/JSON inventory export with schema version
  sort.go            inventory sort comparators
  format.go          validation and display helpers
  layout.go          pure UI layout and splitter geometry
  commands.go        platform-independent control IDs and dispatch
  cmd/verify-pe/     PE header verification build tool
  main_windows.go    Win32 entry point
  ui_windows.go      native window, controls, message dispatch
  win32_windows.go   Win32 DLL/entry-point helpers
  win32types.go      Win32 struct layouts for windows/amd64
  main_other.go      non-Windows stub
  *_test.go          offline synthetic-fixture tests
  README.md ARCHITECTURE.md BUILD.md TESTING.md AUDIT.md CHANGELOG.md VERSION-1.md
  SMARTLOGGER-MODBUS-DIGEST.md  (source digest, unchanged)
```

## 3. Protocol scope

Transport: Modbus TCP over Ethernet, explicit unicast IPv4 and editable port
(default 502). The MBAP header is validated field by field: transaction ID,
protocol ID (must be zero), length (must equal the following byte count and stay
inside the bounded maximum), unit ID and response function code. Reads use
`io.ReadFull` on a buffered stream, never one `recv` per frame.

Allowed requests only:

* **FC03** Read Holding Registers, for the documented public device metadata.
* **FC2B / MEI 0E** Read Device Identification, basic (read code 01) and device
  list (read code 03).

No write function code is encoded anywhere. There is no broadcast. Unit 0 is
explicitly addressed as the local SmartLogger, not as a broadcast. No automatic
network-wide discovery.

One outstanding request per gateway. The transport serialises every exchange,
paces requests (default 80 ms), sets a bounded per-request deadline (default
2 s), allows at most one retry on a transient network failure and enforces a
global request budget (default 4096). Cancellation sets socket deadlines and
closes the connection.

## 4. Discovery algorithm

1. **Basic identification on unit 0** — `2B 0E 01 00`. Objects 00 manufacturer,
   01 product code, 02 software revision. A valid exception response still
   produces a SmartLogger row with lower quality and a note; malformed or
   mismatched framing stops discovery because the gateway is not speaking the
   expected protocol.
2. **Device list on unit 0** — `2B 0E 03 87`, following continuation. Each page
   is parsed by object length. Unknown objects are preserved. Continuation is
   bounded by page count, object count and byte count, and a repeated or
   non-progressing next object ID is rejected. Object 87 is the device count;
   its integer width is not documented, so raw bytes are preserved and an
   integer is only shown when the length is 1 or 2 (flagged unverified).
   Object IDs other than 87 are descriptions and are not assumed to be a
   contiguous 88, 89, 8A… sequence. If the device list is unavailable (valid
   exception, malformed or mismatched response), the list stops and the reason
   is recorded. An explicitly requested logical-ID scan still proceeds. A
   network timeout or refusal ends discovery because the gateway is not
   responding.
3. **Public metadata on unit 0** — FC03 reads of 65509, 65510 (10 words),
   65520–65523, 65524 (10 words) and 65534. Documented fields only.
4. **Optional logical-ID scan (explicit operator action only)** — probe IDs
   1–247 with the basic-ID request. A valid response or a valid exception means
   the route responds; a timeout or refusal means **unknown, not absent** and is
   counted, not hidden. Reserved IDs 248–255 are excluded. For each responding
   route, the same documented FC03 metadata blocks are read.
5. **Inventory assembly** — SmartLogger row, device-list description rows and
   verified route rows. Descriptions are never merged into routes: the digest
   does not establish a safe key (device number is not a logical ID, SN
   encoding is unverified). Duplicate ESNs and duplicate route
   physical-address/port pairs are flagged but not merged.

Device-list descriptions use the documented `label=value;…` syntax:

| Label | Meaning | Use |
| --- | --- | --- |
| 1 | model | Model column |
| 2 | software version | Firmware column |
| 3 | communications protocol version | Protocol column |
| 4 | ESN | ESN column |
| 5 | device number assigned by NE | Stored separately; **never** used as logical ID |
| 6 | parallel network number (`FF` invalid, may be omitted) | Stored raw |

Unknown labels and malformed segments are preserved and shown in the details
pane and export.

## 5. Identity and quality

Each row has an internal stable key (`route:<ip>:<port>:<unit>` or
`description:<ip>:<port>:<object>`), a source, a route-verified flag, an optional
logical ID and a quality:

* `verified` — route responded to basic ID and all metadata blocks read.
* `partial` — route responded, but some identity or metadata field failed.
* `identity-only` — route responded, no metadata available.
* `description` — device-list description only, no verified route.
* `unknown` — no response (counted separately; not shown as an absent device).

Raw identity is always preserved: basic-ID objects, description bytes, raw SN
words and raw metadata words. SN is shown as raw words/bytes; encoding is not
guessed. Status is decoded only for the documented `B000` disconnected and
`B001` online codes; every other code is retained as unknown.

## 6. UI

Native Win32/GDI, one resizable window, no tabs. Top bar: IPv4, port (default
502), **Test TCP**, **Discover**, **Stop**, **Scan IDs 1-247**, **Export CSV**,
**Export JSON**. Left: compact SmartLogger/device tree. Right: sortable
inventory and a read-only details pane. Bottom: progress bar and status line.

All network work runs on a worker goroutine. A 100 ms UI timer applies
incremental devices and progress. Cancellation, endpoint edits and window close
increment the session, cancel the context, close sockets and reject late
results. There is no network activity at startup: the process only parses
`--ip`/`--port` prefill arguments and paints the window.

Export writes a timestamped CSV or JSON file with schema version, endpoint,
route, raw identity, quality and timestamp. There is no file picker in V1 (see
limitations) and no automatic Atlas-PPC import.

## 7. Documented ambiguities and how they are handled

| Ambiguity | Handling |
| --- | --- |
| Device-list count width (object 87) | Preserve raw bytes; show integer only for 1–2 byte values, flagged unverified |
| Object sequence 88, 8A … FF | Do not invent IDs or order; preserve each object ID as received |
| Device number vs logical ID | Store separately; never use device number as routing |
| Device list scope (RS485 address vs gateway) | Do not assume it covers the gateway; expose counts and verified routes separately |
| FC2B exception framing (`AB` vs `C1`) | Accept and preserve either, mark the ambiguity, do not treat either as authoritative |
| SN encoding (10×U16, not STR) | Preserve raw words/bytes; never render or match as text |
| ESN ↔ SN reconciliation | Not attempted; both preserved, duplicates flagged only |
| Remap formula and U32 counts | Out of V1 scope; no remapped telemetry |
| Reserved IDs 248–255 | Excluded from the ID scan |
| Unit 0 semantics in TCP | Treated as explicitly addressed local SmartLogger, not broadcast |

## 8. Explicitly out of scope for V1

Telemetry polling, measurement profiles, full register scans, network-wide
discovery, writes/control commands, Atlas-PPC import, LAN Monitor companion
integration, installers, services, telemetry, registry changes, admin rights,
production deployment, merge, tags and releases.

## 9. Verification strategy

Offline synthetic TCP fixtures only. No live plant or vendor-hardware traffic is
authorised. Tests cover fragmented, truncated and malformed MBAP; wrong
transaction, unit and function code; standard and `C1` exceptions; unknown
attributes; ambiguous counts; repeated continuation; duplicate identities;
partial metadata; unsupported reads; timeout; cancellation; stale results;
bounded requests; the read-only allowlist; no startup traffic; sorting; layout
and DPI. Native Windows GUI execution is a separate, explicitly pending check.

## 10. Implementation status

Implemented on branch `planning/huawei-device-explorer`, 2026-12-03, with Go
1.22.12. The module has 71 passing host tests, passing race tests, passing host
and Windows vet, a compiling Windows test binary, and Windows AMD64 GUI and
console cross-builds that pass PE verification. The GUI artifact is 2,582,016
bytes with SHA-256
`3ffe34f7c791d5975a943184108e0acd3adb341d4a5062df81f223f8fe5c941e`. The GUI
binary was not executed; native Windows interaction and real SmartLogger
acceptance are pending.

## 11. Exact limitations

* No live hardware evidence; synthetic fixtures cannot prove firmware
  compatibility.
* The vendor PDF is absent; the digest is the only source.
* The device-list count width, object sequence, device-number semantics and SN
  encoding are preserved raw and flagged.
* Descriptions and routes are not merged.
* No telemetry, polling, profiles, full register scan, writes, network-wide
  discovery, LAN Monitor integration or Atlas-PPC import.
* Export has no file picker; it writes beside the executable when writable,
  otherwise to the temporary directory, and reports the path.
* No custom icon or version resource.
* Native Windows DPI, painting, splitter, sorting and notification checks are
  pending.
