# Modbus Scanner V1 — Source and Win32 Audit

## Scope

This audit covers the independent `modbus-scanner/` module on branch
`modbus-scanner-v1`: protocol, client, port scan, unit scan, register engine,
mapping, Win32 UI, companion integration in LAN Monitor, tests, build artifacts
and documentation. The operator reports the V5 candidate tested and authorises
release; individual native Windows runtime evidence was not independently
recorded.

## Independence

* The scanner has its own `go.mod` and version.
* It does not import LAN Monitor packages and does not modify the LAN discovery
  engine.
* LAN Monitor changes are limited to the optional right-click companion entry,
  its executable-relative path resolution, its disabled state and its
  asynchronous launch.
* `main`, `v4` and all release tags are untouched. No merge, tag or release is
  performed.

## Read-only guarantee

The only Modbus function codes encoded are 01, 02, 03 and 04. There is no write
function code, no serial or RTU-over-TCP path, no continuous polling and no
network-range discovery. All network activity starts from a user action; startup
only parses `--ip` and fills a text field.

## Win32 API inventory

| DLL | Entry points | Purpose |
| --- | --- | --- |
| `kernel32.dll` | `GetModuleHandleW` | module instance |
| `user32.dll` | window class, window/control creation, message loop, painting, mouse, mouse capture, cursor, timer, DPI, menu and list-view notifications | GUI, splitter dragging, sortable headers |
| `gdi32.dll` | fonts, brushes, pens, memory DC, compatible bitmap, `SetDIBits`, `StretchBlt`, `BitBlt`, text | map and double-buffered painting |
| `comctl32.dll` | `InitCommonControlsEx` | ListView and progress bar classes; column-text, item-state and ensure-visible messages |

All are Windows system DLLs. No third-party runtime is loaded. No registry,
service, scheduled task or installer API is used.

## unsafe.Pointer review

* Structs passed to Win32 by pointer are ABI-tested on the Windows test build:
  `rect`, `point`, `msg`, `wndClass`, `paintStruct`, `nmhdr`,
  `nmlistView`, `initCommonControlsEx`, `lvColumn`, `lvItem`,
  `bitmapInfoHeader`, `bitmapInfo`.
* Strings become NUL-terminated UTF-16 buffers in the `call` helper and are kept
  alive until the call returns.
* `WM_NOTIFY` pointers are used only while the message is handled.
* The 256×256 pixel buffer is owned by Go. It is copied into a Windows colour
  bitmap with `SetDIBits`; Windows never stores a Go pointer.
* GDI objects are deleted on `WM_DESTROY` or when replaced.
* No pointer arithmetic is performed on an untrusted length.

## Command construction and injection review

* LAN Monitor resolves the companion path with
  `filepath.Join(filepath.Dir(executablePath), "modbus-scanner.exe")`.
* The path is passed to `exec.Command` as the executable and `--ip` plus the
  validated IPv4 address as separate arguments.
* No `cmd.exe`, shell, `ShellExecute`, string concatenation or interpolation is
  used.
* The process is started with `Start` and reaped in a goroutine; LAN Monitor does
  not wait.
* A missing companion greys out the menu item and a late check refuses the
  launch.

## Network safety review

* Dial, read and write deadlines are set on every connection.
* Worker counts are bounded (port scan 32, unit scan 4, register scan 1–16).
* One outstanding request per connection.
* Request pacing and a request budget bound the register scan.
* Illegal-address subdivision is the only subdivision; timeouts, busy,
  unsupported function and gateway errors are not subdivided.
* Cancellation sets socket deadlines, closes connections and stops workers.
* Reused connections are closed after malformed frames or extra bytes to avoid
  desynchronisation.

## Dependency review

* Go standard library only.
* No third-party module in the scanner's `go.mod`.
* No embedded binary assets, no external image files, no database.

## Correction pass 01–03 review

* **TCP Stop:** a dedicated button is enabled only for `opTCP`. It calls the
  existing context cancellation path, disables itself, shows `Cancelled`, and
  the worker stores a dial result only when `acceptTCPResult` accepts it. No
  scan scheduling or protocol code changed. Host tests cover cancellation and
  late-result rejection.
* **Splitters:** the layout is computed by a pure `computeLayout` function with
  clamped logical pane sizes. Mouse capture is released on button-up and on
  `WM_CAPTURECHANGED`; minimums are enforced; the map view is recomputed through
  the existing transform. No scan state is touched. Host tests cover pane
  bounds, five Unit ID rows, splitter hit testing, drag clamps and square map
  geometry.
* **Sorting:** comparators are pure functions. Ports and units use numeric
  order, latency uses `time.Duration`, and status/detail use explicit rank/text
  order. Header clicks only reorder the in-memory rows and ListView; live
  results are inserted by binary search. Selection is restored by port/unit
  identity. No scan scheduling, request pacing or read-only code changed.

## Evidence

Performed on 2026-12-02 with Go 1.27.4:

* `gofmt -l .` produced no output.
* `go vet ./...` and `GOOS=windows GOARCH=amd64 go vet ./...` passed.
* `go test -count=1 ./...` passed 93 test functions; `go test -race -count=1 ./...`
  passed.
* `GOOS=windows GOARCH=amd64 go test -c -o /dev/null .` compiled the Windows
  test binary, including the ABI checks.
* GUI and console artifacts were cross-built with `-buildvcs=false`, `-trimpath`,
  `CGO_ENABLED=0` and `-s -w`; the GUI build also used `-H=windowsgui`.
* `cmd/verify-pe` confirmed PE32+ AMD64, subsystem 2 for the GUI build and
  subsystem 3 for the console build.
* The PE import table contains only `kernel32.dll`; the other system DLLs are
  loaded lazily at runtime.
* GUI artifact: 2,662,912 bytes, SHA256
  `89d666e6dcd4b639449d81b69e25b72a2fd0a7f7b20c1789bbc994f6dd0b8f07`.
* Console artifact: 2,662,912 bytes, SHA256
  `828165f641a8c5705aed68e13642c6bbcf45a7682b4a94b9b5476e1c17135f1d`.

Native Windows GUI, DPI, list-view, painting and real-device acceptance is
operator-reported for V5; individual evidence was not independently recorded.
