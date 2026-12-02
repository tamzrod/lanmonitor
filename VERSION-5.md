# LAN Monitor — Version 5

LAN Monitor V5 is a portable Windows AMD64 release of the real-time IPv4 `/24`
monitor, with the optional Pro Mode single-port TCP/UDP view and the independent
**Modbus Scanner V1** companion.

## Release identity

* Product: LAN Monitor
* Version: 5 (integer, `V5`)
* Tag: `v5`
* Window title: `LAN Monitor — Version 5`
* LAN Monitor artifact: `lanmonitor.exe`
* Companion artifact: `modbus-scanner.exe` (Modbus Scanner V1)
* Platform: Windows 10/11, AMD64
* Licence: MIT

The operator explicitly reports the V5 candidate tested on Windows and
authorises release. Individual native Windows test evidence was not
independently recorded. Automated host evidence and artifact verification are
listed in [BUILD.md](BUILD.md) and [AUDIT.md](AUDIT.md).

## Release contents

* Existing Version 3 LAN Monitor behaviour: manual ICMP scan, adaptive
  monitoring, editable `/24` selector, right-click client actions, About dialog,
  embedded icon and QR assets.
* Optional **Pro Mode**: manual single-port TCP or UDP scan of the committed
  `/24`, off at startup.
* Optional **Modbus Scanner V1** companion beside `lanmonitor.exe`.
* Release assets:
  * `lanmonitor.exe`
  * `modbus-scanner.exe`
  * `lanmonitor-v5-windows-amd64.zip` containing both executables side by side
  * `SHA256SUMS.txt`

## Pro Mode limitations

* One port and one protocol at a time. No multi-port scan, service
  identification, Modbus probing, polling, writes or startup traffic.
* TCP Open means only that a TCP connection succeeded.
* UDP Open requires a received datagram. UDP Open/Filtered means silence after
  the deadline; it is not proof that the port is open or closed.
* Windows may suppress or delay ICMP port-unreachable errors. Unattributed
  silence remains Open/Filtered rather than being guessed closed.
* The scan uses up to 32 workers, a 750 ms deadline and an 8 ms start pacing
  interval. The address space remains the usable hosts of one IPv4 `/24`.

## Companion limitations

Modbus Scanner V1 is independent and optional. It is read-only and manual,
supports Modbus TCP function codes 01–04 only, and has no writes, RTU serial,
RTU-over-TCP, polling, automatic network-wide discovery or startup traffic. Its
register map and device results do not prove that unreported addresses or unit
IDs are absent. See [modbus-scanner/VERSION-1.md](modbus-scanner/VERSION-1.md).

The LAN Monitor right-click **Modbus TCP Scanner** item is enabled only when
`modbus-scanner.exe` is beside `lanmonitor.exe`. It resolves the companion from
the LAN Monitor executable directory, starts it asynchronously with
`--ip <selected IPv4>` as separate arguments and no shell, and does not wait.

## Artifacts

| Asset | Size | SHA256 |
| --- | ---: | --- |
| `lanmonitor.exe` | 3,197,952 bytes | `2be4f182a3977b2090ed55609510aaf00bf491908d60d663f2ed06d36b569d12` |
| `modbus-scanner.exe` | 2,662,912 bytes | `89d666e6dcd4b639449d81b69e25b72a2fd0a7f7b20c1789bbc994f6dd0b8f07` |
| `lanmonitor-v5-windows-amd64.zip` | 2,586,130 bytes | `2510a9c11b525029dc25eb7678c934243f0b103bbf24e9a7df336f5dff8be118` |

`lanmonitor.exe` is PE32+ AMD64 GUI with icon resource 1 containing seven
images. `modbus-scanner.exe` is PE32+ AMD64 GUI. Both import only
`kernel32.dll` at load time; other system DLLs are resolved at runtime.

## Build and launch

From the repository root on Windows:

```powershell
$env:GOOS="windows"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"
go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o lanmonitor.exe .
Push-Location modbus-scanner
go build -buildvcs=false -trimpath -ldflags="-s -w -H=windowsgui" -o ..\modbus-scanner.exe .
Pop-Location
```

Launch `lanmonitor.exe`. Keep `modbus-scanner.exe` in the same directory to
enable the right-click companion; LAN Monitor still runs when it is absent.
Full verification and packaging commands are in [BUILD.md](BUILD.md).

## Preservation

The existing `v0.1.0`, `v2` and `v3` tags and releases are preserved. No force
push or tag move is used. `main` and `v4` history is preserved; V5 is integrated
through a normal merge.
