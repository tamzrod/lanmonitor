# Modbus Scanner V1 — Architecture

## 1. Scope and boundaries

The scanner is a portable Windows AMD64 Win32/GDI program written in Go. It has
its own Go module (`github.com/tamzrod/lanmonitor/modbus-scanner`), its own
source folder and its own integer version. It does not import the LAN Monitor
package and does not share its discovery engine.

The program is read-only. It sends function codes 01, 02, 03 and 04 only. It
never writes a coil or register, never uses RTU serial or RTU over TCP, never
polls on a timer, never scans a subnet range and never touches the network at
startup. There is no installer, service, registry access, telemetry, cloud
dependency or external runtime.

## 2. Process and thread model

* The process is a single window with one UI thread locked to the Win32 message
  loop.
* Every network task runs on a Go goroutine, never on the UI thread.
* One operation may be active at a time: TCP test, port scan, unit scan, single
  read or register scan. The UI refuses a second operation until the first
  finishes or is stopped.
* The UI timer polls operation state every 100 ms while an operation is active.
  It applies results, updates progress and repaints the map. No Go pointer is
  sent through a Win32 message.
* Changing the IP address, port, unit ID or function code cancels the active
  operation and increments a UI session number. A late result is applied only
  when its captured session still equals the current session.
* Cancellation is cooperative (`context.Context`). Workers check the context
  between requests; an in-flight request is interrupted by setting the socket
  deadline. Sockets are closed when the worker exits.

## 3. Source layout

| File | Responsibility |
| --- | --- |
| `protocol.go` | MBAP framing, request encoding, response validation, limits, exception decoding |
| `client.go` | TCP dial, one-request-at-a-time reusable Modbus client, outcome classification |
| `portscan.go` | Bounded TCP port scan and open-port Modbus confirmation |
| `unit.go` | Unit ID discovery and conservative fallback |
| `registers.go` | Adaptive full-range register/bit scan engine |
| `mapping.go` | 256×256 mapping, view transform, colours, minimap geometry |
| `sort.go` | Table sort comparators, direction toggle and identity lookup |
| `layout.go` | Pane sizes, splitter rectangles, drag clamps and control layout |
| `win32_windows.go` | Win32/GDI bindings and helpers |
| `ui_windows.go` | Window, controls, operations, painting, hover, DPI |
| `main_windows.go` | Entry point, command-line `--ip`, UI startup |
| `main_other.go` | Non-Windows compile stub |
| `cmd/verify-pe` | PE32+ AMD64 subsystem verification tool |
| `*_test.go` | Unit, simulated-server and ABI tests |

## 4. Modbus TCP protocol core

### 4.1 MBAP frame

```
transaction id (2) | protocol id (2) | length (2) | unit id (1) | PDU
```

`length` counts the unit id plus the PDU. The response reader requires a complete
seven-byte header, then reads exactly `length-1` further bytes. A frame is
rejected as malformed when:

* the protocol id is not zero;
* `length` is less than 2 or greater than 254;
* the PDU is shorter than the function code or a normal/exception response
  structure requires;
* an exception response is not exactly two PDU bytes;
* a normal read response has the wrong byte count.

### 4.2 Request validation

* Function codes 01 and 02: quantity 1–2000 bits.
* Function codes 03 and 04: quantity 1–125 registers.
* Offset 0–65535 and `offset + count - 1 <= 65535`.
* Unit ID 0–255 for a request; discovery uses 1–247 and 255.

### 4.3 Response validation

A response is accepted only when all of these hold:

* transaction id equals the request transaction id;
* protocol id is zero;
* unit id equals the request unit id;
* function code equals the request function code, or `function | 0x80`;
* an exception PDU is exactly `[function|0x80, exception]` and the exception
  code is in 1–11;
* a normal read PDU has the expected byte count:
  * FC01/02: `ceil(count/8)` bytes;
  * FC03/04: `2*count` bytes.

Outcome classes:

| Class | Meaning |
| --- | --- |
| OK | normal read with the expected payload |
| Exception | valid exception other than gateway codes |
| Gateway | exception 0x0A or 0x0B: gateway path unavailable / target failed to respond |
| Busy | exception 0x06: server busy |
| Unsupported | exception 0x01: illegal function |
| Malformed | framing, protocol, byte-count or exception-structure violation |
| Mismatch | transaction, unit or function code mismatch |
| Timeout | no complete frame before the deadline |
| Refused | TCP connection refused |
| Disconnected | connection reset or truncated before a complete frame |
| Cancelled | operation cancelled |

A valid exception proves that a Modbus server is present. A gateway exception
proves a gateway response, not a downstream slave. A TCP connection that opens
but never returns a valid Modbus frame is **unconfirmed**, not absent.

### 4.4 Framing edge cases

* Fragmented frames are handled by `io.ReadFull` with a deadline.
* A truncated frame is a disconnect, not a short valid frame.
* If a reused connection has unread bytes after a response, the connection is
  closed so a coalesced or stale frame cannot desynchronise the next request.
* Each client has at most one outstanding request. Transaction IDs increment per
  request and wrap modulo 65536.

## 5. TCP test and port discovery

### 5.1 Test TCP

`net.Dialer` opens one TCP connection with a bounded timeout. Success reports the
connection latency and explicitly says that Modbus is not yet proven. The
connection is closed immediately.

### 5.2 Port scan

* Range is validated as 1–65535. Defaults are 1–65535.
* Port 502 is moved to the front when it is in range.
* Every remaining port appears once, in ascending order.
* A bounded worker pool (32 workers by default) dials with a short timeout and a
  small per-worker pacing delay. The UI can stop the scan.
* Closed/refused ports are counted but not probed for Modbus.
* Each open port is probed with this bounded sequence, stopping at the first
  confirmation:
  1. FC03, offset 0, count 1, unit 1;
  2. FC04, offset 0, count 1, unit 1;
  3. FC01, offset 0, count 1, unit 1;
  4. FC02, offset 0, count 1, unit 1;
  5. FC03, offset 0, count 1, unit 255.
* No exhaustive unit scan is performed per port.
* A normal read, any valid exception, or a gateway exception confirms a Modbus
  endpoint. The result distinguishes `Modbus confirmed`, `Modbus gateway` and
  `TCP open, Modbus unconfirmed`.
* Timeout/filtered, refused/closed and unrelated-protocol cases are reported
  separately in the result and in the status summary.

## 6. Unit ID discovery

Unit IDs 1–247 and 255 are probed with FC03, offset 0, count 1.

* Concurrency defaults to four workers with a pacing delay, to keep gateway load
  conservative.
* FC03 is the primary probe.
* The fallback sequence FC04, FC01, FC02 is used only when FC03 returns
  **illegal function** (exception 0x01), which shows that the device is a Modbus
  server that does not implement holding registers. Timeouts are not multiplied
  into four requests per unit.
* Results distinguish successful read, exception-only, gateway, no response,
  timeout and malformed response.
* A responding unit ID is a protocol address, not proof of a distinct physical
  device. Several IDs may reach the same device through a gateway.

## 7. Adaptive register scan engine

### 7.1 Coverage and block sizes

The engine covers offsets 0–65535 for the selected IP, port, unit and function
code. The Scan Test offset/count fields do not restrict this range.

* FC01/02: up to 2000 bits per block.
* FC03/04: up to 125 registers per block.

Initial blocks are generated sequentially and then permuted with a stride that is
coprime with the block count. This gives non-sequential, interleaved scheduling
while covering every address exactly once. Child blocks from subdivision are
appended to the queue, so later blocks interleave with earlier subdivisions.

### 7.2 Worker pool and connections

* Worker count is 1, 2, 4, 8 or 16; default 1.
* Each worker owns one TCP connection and one outstanding request at a time.
* Connections are reused across blocks and closed on error or worker exit.
* A per-worker pacing delay limits request rate.
* The request queue is bounded by the initial block count plus subdivision
  children and bounded retries. No unbounded goroutine or queue is created.
* A request budget stops pathological scans and leaves the remaining addresses
  unresolved.

### 7.3 Result handling

| Result | Action |
| --- | --- |
| OK | mark every address in the block valid with its value |
| Exception 0x02 (illegal data address) | if one address, mark illegal; otherwise split into two halves |
| Exception 0x01 (illegal function) | mark block unsupported, stop the scan, mark pending work unsupported |
| Exception 0x06 (server busy) | bounded retry with backoff, then unresolved |
| Gateway 0x0A/0x0B | bounded retry, then unresolved |
| Timeout | bounded retry, then mark timeout; never subdivide |
| Malformed / mismatch / disconnect / refused | bounded retry, then unresolved |
| Other exception | unresolved |
| Cancelled | leave unscanned or in-progress addresses unresolved |

### 7.4 State model

```
unscanned -> in progress -> valid
                        -> illegal
                        -> timeout
                        -> error (unresolved, busy, gateway, malformed, ...)
                        -> unsupported
```

Terminal states are valid, illegal, timeout, error and unsupported. The progress
counter increments once per address when it first reaches a terminal state; it
never counts requests or subdivision nodes. A snapshot reports terminal address
coverage, request count, cancellation and unsupported-function state.

### 7.5 Cancellation and stale results

The UI owns a session number and a cancel function. A target change cancels the
operation and increments the session. The engine can still finish a request, but
the UI discards a snapshot whose session is no longer current. **Stop** cancels
without incrementing the session, so the partial snapshot is applied and the
remaining addresses stay unscanned or unresolved.

## 8. Visualisation

* Fixed mapping: `column = offset % 256`, `row = offset / 256`; offset
  `row*256 + column`. Scan order never changes the mapping.
* 256×256 solid square cells in the classic defragmenter style.
* Colours: valid `#459520`, illegal `#606060`, unscanned `#AAAAAA`, in progress
  `#4088DD`, timeout `#D4A017`, other errors `#7A3DB8` (purple).
* The map is rendered into a 256×256 colour bitmap created from the **window
  DC**, then stretched with `COLORONCOLOR` into a double-buffered memory DC.
  No monochrome memory DC is used.
* The view preserves a 1:1 aspect ratio. **Fit** centres the map; the mouse wheel
  zooms about the cursor; dragging pans. The transform is clamped so the map
  cannot be lost off-screen.
* A square minimap shows the whole map and an accurate viewport rectangle.
* Hover reports offset, function code, unit ID, state, decoded value, raw hex,
  timestamp and error text.
* Layout uses 96-DPI units scaled by the monitor DPI. `WM_DPICHANGED` updates the
  scale, fonts, control positions and painting.

### 8.1 Resizable panes, sorting and TCP Stop

The window is divided into three vertical panes above the map: Port Discovery,
Unit ID/Scan Test, and Register Discovery. Two horizontal splitters resize the
first two panes; a vertical splitter divides Unit ID from Scan Test. Pane sizes
are kept in 96-DPI logical units and clamped by `normalizePaneSizes`, so the map
keeps a minimum height and each pane keeps usable controls. Dragging uses
`SetCapture`/`ReleaseCapture`; `WM_CAPTURECHANGED` clears a lost drag. The
default Unit ID list height is at least five data rows at normal DPI. ListView
columns are resizable because the header is no longer marked no-sort.

Both discovery tables keep a `sortState` (`column`, `ascending`). Clicking a
header toggles direction and updates the header with `▲`/`▼`. Comparators are
pure: port and unit are numeric, latency uses `time.Duration`, and status/detail
use explicit rank or case-insensitive text. New results are inserted by binary
search when a sort is active; the selected row is restored by port/unit
identity. Sorting never changes scan scheduling.

The dedicated **Stop** beside **Test TCP** is enabled only while `opTCP` is
active. It cancels the same context used by the dial, disables itself, and the
result is accepted only if the operation was not cancelled. The final status is
`Cancelled`, not a late success or failure.

## 9. UI mockup

```
+-----------------------------------------------------------------------------------------+
| IP [192.168.1.10] Port [502] [Test TCP] [Stop] Status: TCP connected, 1.8 ms             |
| Ports [1] to [65535] [Scan Ports]  open 2  filtered 0  closed 65533                     |
| +-------------------------------------------------------------------------------------+ |
| | Port ▲ | TCP | Modbus             | Latency | Detail                                | |
| | 502    | yes | confirmed FC03     | 1.8 ms  | unit 1, 1 register                    | |
| +-------------------------------------------------------------------------------------+ |
| ================================ draggable splitter ================================== |
| Unit ID [1] [Scan Unit ID]       || FC [03 v] Offset [0] Count [1] [Scan Test]        |
| +------------------------------+ || +-------------------------------------------------+ |
| | Unit | Result | Latency      | || | raw / hex / values / error                      | |
| | 1    | OK     | 2.1 ms       | || |                                                 | |
| | 2    | OK     | 2.4 ms       | || |                                                 | |
| +------------------------------+ || +-------------------------------------------------+ |
| ================================ draggable splitter ================================== |
| Workers [1 v] [Scan Registers] [Stop] [Fit] Progress [############........] 12345/65536 |
| +-------------------------------------------------------------------------------------+ |
| | register map                                                        +-------------+ | |
| |                                                                     |   minimap   | | |
| |                                                                     +-------------+ | |
| +-------------------------------------------------------------------------------------+ |
| Status: offset 12345 | FC03 | unit 1 | valid | 0x1234 (4660) | 2026-12-02 04:10:00      |
+-----------------------------------------------------------------------------------------+
```

The `||` and `====` lines are draggable splitters, not fixed borders. Header
arrows show the active sort; clicking the same header toggles direction.

## 10. LAN Monitor companion integration

LAN Monitor resolves `modbus-scanner.exe` from the directory of its own
executable, not the current working directory. The right-click item **Modbus TCP
Scanner** is always present and is greyed out when the file is absent. When
chosen, LAN Monitor starts the companion asynchronously with two separate
arguments, `--ip` and the selected IPv4 address. No shell, `cmd.exe` or string
interpolation is used, and LAN Monitor does not wait for the process. The
companion only pre-fills the IP field; it does not scan at startup.

## 11. Operational limitations

* Modbus TCP over IPv4 only; no RTU serial or RTU-over-TCP.
* No broadcast discovery: the user supplies the address.
* A unit or address that does not answer may still exist; timeouts are reported,
  not interpreted as absence.
* Full-range scans on slow devices can take minutes. The request budget bounds
  the work and unresolved addresses remain visible as purple.
* The map shows a protocol address space, not physical device memory.
* No authentication, encryption or write safety: this is a diagnostic read-only
  tool for authorised networks.

## 12. Learning notebook

* Validate the MBAP length field before trusting any payload. A plausible PDU
  behind a bad length is still malformed.
* Treat a valid Modbus exception as proof of a Modbus endpoint; treat a gateway
  exception as proof of a gateway, not of a downstream device.
* Never infer absence from a timeout. Keep unconfirmed and unresolved states
  visible.
* Subdivide only illegal-data-address responses. Subdividing timeouts turns a
  slow device into a request storm.
* Count terminal address coverage, not requests. Progress must not jump or
  double-count after subdivision.
* A reused connection must be resynchronised after a malformed frame or extra
  bytes; otherwise one bad response corrupts the next request.
* Use a colour bitmap created from the window DC and a double-buffered paint;
  monochrome memory DCs lose colour and flicker.
* A dedicated Stop needs its own enabled state. Reusing a global Stop button
  leaves it live when idle and makes cancellation ambiguous.
* Reject a cancelled operation's result at the point where it is stored, not
  only when it is displayed. A late dial can otherwise overwrite `Cancelled`.
* Keep pane geometry in a pure function. It can be tested for five rows,
  minimums, splitter hits and DPI scaling without a Windows desktop.
* Sort by typed values (`int`, `time.Duration`), not formatted strings, and
  insert live results by binary search so an active sort does not rebuild the
  whole table on every result.
