# Building Huawei Device Explorer V1

## Requirements

* Go 1.22 or newer. The module was verified with `go1.22.12 linux/amd64`.
* Windows 10 or 11, AMD64, for running the artifact.
* No C compiler, Windows SDK, installer builder or external runtime.
* The program imports only Windows system DLLs. `kernel32.dll` is resolved at
  load time; `user32.dll`, `gdi32.dll` and `comctl32.dll` are resolved at
  runtime.
* No network access is needed to build.

## Build from the module (mandated command)

From `planning/huawei-device-explorer/`:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" \
  -o ../HuaweiDeviceExplorer.exe .
```

This writes `planning/HuaweiDeviceExplorer.exe`, one directory above the
module, as specified by the HDE-001 build command.

`-buildvcs=false` keeps the binary reproducible without embedded VCS
revision/dirty state, `-trimpath` removes local paths, `-s -w` strips symbols
and DWARF, and `-H=windowsgui` marks the PE subsystem as GUI so Windows does not
open a console window.

## Build on Windows (PowerShell)

```powershell
Set-Location planning\huawei-device-explorer
$env:GOOS="windows"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"
go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o ..\HuaweiDeviceExplorer.exe .
```

## Full rebuild and check sequence (PowerShell)

```powershell
Set-Location planning\huawei-device-explorer
$env:GOOS="windows"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"

go test ./...
go test -race ./...
go vet ./...
go test -c -o hde.test.exe .

go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o ..\HuaweiDeviceExplorer.exe .
go build -buildvcs=false -trimpath -ldflags="-s -w" -o ..\HuaweiDeviceExplorer-console.exe .

go run ./cmd/verify-pe ..\HuaweiDeviceExplorer.exe
go run ./cmd/verify-pe -console ..\HuaweiDeviceExplorer-console.exe

Get-FileHash ..\HuaweiDeviceExplorer.exe -Algorithm SHA256
Get-FileHash ..\HuaweiDeviceExplorer-console.exe -Algorithm SHA256
```

`go test -race ./...` requires CGO and a C compiler on Windows; it is normally
run on Linux/CI. The portable artifact itself is built with `CGO_ENABLED=0`.

## Diagnostic console build

The GUI build hides the console. For local diagnostics, build without
`-H=windowsgui`:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
  go build -buildvcs=false -trimpath -ldflags="-s -w" \
  -o ../HuaweiDeviceExplorer-console.exe .
```

The console build uses the same code and GUI window. It does not add a text
diagnostic mode; it only keeps a console attached.

## PE verification

`cmd/verify-pe` is a build tool in this module. It checks the DOS/PE signature,
AMD64 machine type (`0x8664`), PE32+ optional-header magic (`0x20b`) and the
expected subsystem.

```sh
go run ./cmd/verify-pe ../HuaweiDeviceExplorer.exe
go run ./cmd/verify-pe -console ../HuaweiDeviceExplorer-console.exe
```

Expected output:

```text
OK: PE32+ AMD64, subsystem 2 (Windows GUI)
OK: PE32+ AMD64, subsystem 3 (Windows console)
```

## Recorded build evidence

Build date 2026-12-03, Go 1.22.12, Linux cross-build:

| Artifact | Bytes | SHA-256 | Subsystem |
| --- | ---: | --- | --- |
| `HuaweiDeviceExplorer.exe` | 2,582,016 | `3ffe34f7c791d5975a943184108e0acd3adb341d4a5062df81f223f8fe5c941e` | GUI (2) |
| `HuaweiDeviceExplorer-console.exe` | 2,582,016 | `d355ce7d002486512b008ca89756ffc6602efe3d8459eb6ae09808b5e61e56aa` | Console (3) |

The GUI and console binaries have the same size because only the PE subsystem
field and header details differ.

## Reproducibility notes

* Standard library only; no module downloads are required for this module.
* `-buildvcs=false` avoids embedding VCS state, which changes between checkouts.
* `-trimpath` removes the build directory from the binary.
* The exact hash depends on the Go toolchain version and target. Record the
  toolchain used when comparing hashes.

## Native Windows checks still pending

The artifact above was cross-built on Linux. It was not executed. Native Windows
checks for window creation, DPI, painting, splitter dragging, sorting,
notifications and the message loop are pending and must be recorded separately.
