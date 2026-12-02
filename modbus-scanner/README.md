# Modbus Scanner — Portable Modbus TCP Scanner for Windows

Modbus Scanner is a single-file Windows AMD64 utility for checking Modbus TCP
endpoints and mapping their address space. It is an optional companion to
[LAN Monitor](../README.md), released as a separate executable in LAN Monitor
V5 while keeping its own version 1.

> Status: Version 1, released 2026-12-02. Automated tests and Windows
> cross-build checks are complete. The operator reports the V5 candidate tested
> and authorises release; individual native Windows evidence was not
> independently recorded.

[Design](ARCHITECTURE.md) · [Build](BUILD.md) · [Testing](TESTING.md) ·
[Audit](AUDIT.md) · [Changelog](CHANGELOG.md) · [Version 1](VERSION-1.md)

## What it does

* **Test TCP** checks that a TCP connection to the selected IPv4 address and port
  can be established, and reports latency. It does not prove that Modbus is
  present. A dedicated **Stop** beside it cancels an in-flight dial and shows
  `Cancelled`; it is disabled when no TCP test is running.
* **Scan Ports** performs a user-initiated, bounded scan of ports 1–65535 (or a
  narrower range). Port 502 is tried first when it is in range. Only open ports
  are probed for Modbus with read-only function code 03 and a bounded fallback
  of 04, 01 and 02, then unit ID 255. A normal read or a valid Modbus exception
  confirms a Modbus endpoint; a gateway exception confirms a gateway rather than
  a downstream slave. An open port with no valid Modbus response is reported as
  unconfirmed, never as absent.
* **Scan Unit ID** probes unit IDs 1–247 and 255 with a minimal read. It
  distinguishes a successful read, an exception-only device, a gateway response
  and no response. It does not infer that each responding ID is a separate
  physical device.
* **Scan Test** sends one logical read for function code 01, 02, 03 or 04 and
  shows raw bytes, hexadecimal values, decoded values, latency and any Modbus
  exception. Offsets and counts are validated against the protocol limits and
  the 65535 address boundary.
* **Scan Registers** maps the full 0–65535 address space for the selected IP,
  port, unit ID and function code. It uses 1, 2, 4, 8 or 16 workers, independent
  reusable TCP connections and non-sequential interleaved blocks. Illegal data
  address responses subdivide a block until valid ranges or single illegal
  addresses are isolated. Timeouts, unsupported functions, busy responses and
  gateway errors are not treated as illegal addresses. The scan is read-only.
* **Register map** draws a fixed 256×256 grid: column = offset % 256, row =
  offset / 256. Green = valid, grey = illegal, light grey = unscanned, blue =
  in progress, yellow = timeout, purple = other errors. Zoom with the mouse
  wheel, drag to pan, use **Fit**, and read details by hovering. A square
  minimap shows the current viewport.
* **Resizable panes and sortable tables.** Drag the horizontal splitters between
  Port Discovery, Unit ID/Scan Test and Register Discovery, and the vertical
  splitter between Unit ID and Scan Test. The Unit ID list defaults to at least
  five rows. Click either discovery table's headers to sort ascending or
  descending; arrows show the direction. Port and unit sort numerically, latency
  by actual duration, and status/detail meaningfully. The selected row and active
  sort survive incoming results.

Nothing is scanned at startup. There is no polling, no write function, no RTU
serial support, no RTU-over-TCP, no network-range discovery, no telemetry and no
external runtime.

## Download and build

The scanner has its own Go module. From `modbus-scanner/`:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o ../modbus-scanner.exe .
```

A console diagnostic build omits `-H=windowsgui`:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -buildvcs=false -trimpath -ldflags="-s -w" -o ../modbus-scanner-console.exe .
```

See [BUILD.md](BUILD.md) for verification, checksums and the diagnostic build.

## Use

1. Start `modbus-scanner.exe`. The window opens with port 502 and no network
   activity.
2. Type or accept an IPv4 address. `--ip 192.168.1.10` pre-fills the field when
   the program is started by LAN Monitor.
3. Press **Test TCP** to check reachability, or **Scan Ports** to look for Modbus
   endpoints. **Stop** beside **Test TCP** cancels a dial that is still running.
   Double-click a confirmed port to select it.
4. Set the unit ID and press **Scan Unit ID** to see which IDs answer.
5. Choose a function code, offset and count and press **Scan Test** for one read.
6. Choose the worker count and press **Scan Registers** to map the full address
   space. **Stop** cancels the operation. **Fit** restores the map view. Drag the
   splitters to resize panes; click table headers to sort.

Only one operation runs at a time. Changing the IP address, port, unit ID or
function code cancels the current operation and rejects its late results.

## LAN Monitor companion

LAN Monitor shows **Modbus TCP Scanner** in the right-click menu of an IP cell
when `modbus-scanner.exe` is in the same directory as the LAN Monitor executable.
The item is disabled when the companion is absent. LAN Monitor starts the
companion asynchronously with `--ip <selected IPv4>` as separate arguments, with
no shell, and does not wait for it. The companion is optional and is released
as `modbus-scanner.exe` alongside LAN Monitor V5.

## Limitations

* Modbus TCP only, IPv4 only, Windows AMD64 only.
* The scanner cannot know whether an address exists beyond what the server
  reports. A device may ignore some unit IDs; a timeout is not proof that a unit
  or address does not exist.
* Full-range scans can take a long time on slow devices. The request budget and
  retry limits bound the work; unresolved addresses are reported as such.
* The 256×256 map is a fixed sequential layout, not a physical memory map.
* Use the scanner only on equipment and networks you are authorised to test.

## License

MIT, see [../LICENSE](../LICENSE).
