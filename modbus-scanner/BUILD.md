# Building Modbus Scanner V1

## Requirements

* Go 1.22 or newer. No C compiler, Windows SDK or external runtime.
* Windows 10 or 11, AMD64, for running the artifact.
* The program imports only Windows system DLLs. `kernel32.dll` is resolved at
  load time; `user32.dll`, `gdi32.dll` and `comctl32.dll` are resolved at runtime.
* No network access is needed to build.

## Build from Linux or macOS (cross-compile)

Run from this directory:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o ../modbus-scanner.exe .
```

The output is written beside the LAN Monitor executable at the repository root.

## Build on Windows (PowerShell)

```powershell
$env:GOOS="windows"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"
go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o ..\modbus-scanner.exe .
```

`-buildvcs=false` keeps the binary reproducible without embedded VCS
revision/dirty state, `-trimpath` removes local paths, `-s -w` strips symbols and
DWARF, and `-H=windowsgui` marks the PE subsystem as GUI so Windows does not
open a console window.

PowerShell rebuild and check sequence from `modbus-scanner/`:

```powershell
$env:GOOS="windows"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"
go test ./...
go vet ./...
go test -c -o modbus-scanner.test.exe .
go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o ..\modbus-scanner.exe .
go build -buildvcs=false -trimpath -ldflags="-s -w" -o ..\modbus-scanner-console.exe .
go run ./cmd/verify-pe ..\modbus-scanner.exe
go run ./cmd/verify-pe -console ..\modbus-scanner-console.exe
Get-FileHash ..\modbus-scanner.exe -Algorithm SHA256
Get-FileHash ..\modbus-scanner-console.exe -Algorithm SHA256
```

`go test -race ./...` is run on Linux/CI, or on Windows with CGO enabled and a
C compiler; the portable artifact itself uses `CGO_ENABLED=0`.

## Console diagnostic build

Build the same code without `-H=windowsgui`. Windows then attaches a console and
the Go runtime can print diagnostics and panics to it:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -buildvcs=false -trimpath -ldflags="-s -w" -o ../modbus-scanner-console.exe .
```

The console build is for diagnosis only. It is not the release artifact.

## Verify the artifact

```sh
go run ./cmd/verify-pe ../modbus-scanner.exe
file ../modbus-scanner.exe
go version -m ../modbus-scanner.exe
objdump -p ../modbus-scanner.exe | grep "DLL Name"
ls -l ../modbus-scanner.exe
sha256sum ../modbus-scanner.exe
```

`cmd/verify-pe` checks:

* DOS and PE signatures;
* machine `0x8664` (AMD64);
* optional-header magic `0x20b` (PE32+);
* subsystem 2 (Windows GUI).

It intentionally does not require an icon resource; V1 does not ship one.

## Checks before a candidate

```sh
gofmt -l .
go vet ./...
go test ./...
go test -race ./...
GOOS=windows GOARCH=amd64 go vet ./...
GOOS=windows GOARCH=amd64 go test -c -o /dev/null .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o ../modbus-scanner.exe .
go run ./cmd/verify-pe ../modbus-scanner.exe
sha256sum ../modbus-scanner.exe
```

## Field checklist

Perform this on a Windows machine and record the result. Do not claim it from
the build host.

1. Run `modbus-scanner.exe` from a path containing spaces.
2. Confirm no console window and no network traffic before the first button
   press (for example with a packet capture or an isolated test network).
3. Enter an IPv4 address and port, press **Test TCP**, and check latency/status.
4. Press **Scan Ports** on a range containing a known simulated server; check
   that 502 is tried first, open non-Modbus ports are unconfirmed, and confirmed
   Modbus ports are listed. Double-click a confirmed port.
5. Press **Scan Unit ID** and check successful, exception-only and no-response
   units.
6. Press **Scan Test** for FC01, 02, 03 and 04, including boundary counts.
7. Press **Scan Registers** with each worker count; check the map, progress,
   Stop, Fit, zoom, pan, minimap and hover details.
8. Resize, minimise, maximise and move the window between monitors with
   different DPI; check layout and map aspect ratio.
9. Put `modbus-scanner.exe` beside LAN Monitor, right-click an IP cell, launch
   **Modbus TCP Scanner**, and check the IP is pre-filled. Remove the companion
   and confirm the item is disabled.
10. Start LAN Monitor from a different working directory and repeat step 9.
11. Test TCP against a slow or unresponsive target, press the dedicated **Stop**
    beside **Test TCP**, and confirm prompt `Cancelled`, no late result and
    restored controls. Confirm that Stop is disabled when idle.
12. Drag both horizontal splitters and the vertical splitter during and between
    scans; resize and move the window across DPI scales; confirm minimum panes,
    five Unit ID data rows at 100%, resizable columns, square map/minimap and
    correct hit testing.
13. Click both table headers during and after scans; confirm ascending/descending
    arrows, numeric port/unit order, duration latency order, status/detail order,
    selected-row identity and no UI stall.

## Verified build evidence

The following was performed on the development host on 2026-12-02 with Go
1.27.4, cross-compiling from Linux. The operator reports the V5 candidate tested
and authorises release; individual native Windows evidence was not independently
recorded.

```text
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o ../modbus-scanner.exe .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -buildvcs=false -trimpath -ldflags="-s -w" -o ../modbus-scanner-console.exe .
go run ./cmd/verify-pe ../modbus-scanner.exe
go run ./cmd/verify-pe -console ../modbus-scanner-console.exe
```

Observed results:

| Artifact | Subsystem | Size | SHA256 |
| --- | --- | --- | --- |
| `modbus-scanner.exe` | Windows GUI (2) | 2,662,912 bytes | `89d666e6dcd4b639449d81b69e25b72a2fd0a7f7b20c1789bbc994f6dd0b8f07` |
| `modbus-scanner-console.exe` | Windows console (3) | 2,662,912 bytes | `828165f641a8c5705aed68e13642c6bbcf45a7682b4a94b9b5476e1c17135f1d` |

Both artifacts report PE32+ AMD64, `CGO_ENABLED=0`, `-buildvcs=false`, `-trimpath=true`, and only
`kernel32.dll` in the PE import table. `user32.dll`, `gdi32.dll` and
`comctl32.dll` are resolved at runtime with `NewLazyDLL`.

The artifact hashes change whenever the source changes. Rebuild and re-hash
before publishing. The artifacts are release outputs and are not committed
(`.gitignore` excludes `*.exe`).
