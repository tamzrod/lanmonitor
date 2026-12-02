# LAN Monitor — Portable Real-Time IPv4 Subnet Monitor for Windows

A single-file Windows GUI utility that shows which hosts in one IPv4 `/24`
subnet answer ICMP echo requests, then keeps watching the ones that do.

**A visual LAN ping monitor for IT, network administrators and industrial OT networks.** See all 254 usable IP addresses in a fixed, colour-coded grid, spot devices that stop responding, and open their management interfaces directly. No installation, account, monitoring server or database required.

[Download Version 5](https://github.com/tamzrod/lanmonitor/releases/tag/v5) · [All releases](https://github.com/tamzrod/lanmonitor/releases)

## Why LAN Monitor?

Unlike a discovery-only IP scanner, LAN Monitor combines subnet discovery with continuous host reachability monitoring. Each IP address stays in the same grid position, making changes easy to spot at a glance. It is intended for quick local network troubleshooting and operational visibility rather than full network inventory or enterprise monitoring.

Typical uses include checking office and home LAN devices, industrial Ethernet and SCADA networks, PLCs, RTUs, meters, inverters, gateways, and remote LANs reachable through VPNs. ICMP reachability does not establish device health or protocol availability.

Version 5 adds optional **Pro Mode**, a manual single-port TCP/UDP scan of the
selected `/24`, and releases the optional **Modbus Scanner V1** companion beside
LAN Monitor. Version 3's native **Help > About** dialog, right-click client menu
and editable network selector are preserved. A discovered host can be opened in
HTTP, HTTPS, SSH, Telnet, RDP, SMB, a custom port, a continuous ping, or copied to
the clipboard. The selector auto-detects IPv4 `/24` networks on active Ethernet,
Wi-Fi and VPN adapters, can be refreshed, and accepts a manually typed CIDR.
Version 2's adaptive monitoring is unchanged: a full sweep every 15 seconds finds
the hosts, and only the hosts that answered are probed every second, so a live
network is not flooded with 254 probes per second.

* Portable Windows AMD64 executable (`lanmonitor.exe`), MIT licensed.
* Optional **Modbus Scanner V1** companion (`modbus-scanner.exe`), released
  separately and kept at version 1.
* Native Win32 GUI drawn with GDI; only system DLLs are used.
* Embedded retro network icon for Explorer, the title bar, the taskbar, Alt+Tab
  and the About dialog. The executable needs no external image files.
* Editable network ComboBox with automatic `/24` detection, a refresh button and
  manual CIDR entry.
* Detects physical Ethernet, Wi-Fi and VPN adapters including WireGuard, OpenVPN
  and Tailscale. Docker, WSL, Hyper-V virtual switches, VMware, VirtualBox,
  loopback and similar virtual adapters are excluded by default.
* The network input stays editable during discovery and monitoring.
* No installer, no browser, no runtime to install, no external database. Pro
  Mode uses the Windows TCP/UDP stack (Winsock) through the Go standard library; no
  runtime is bundled.
* Nothing is scanned at startup, and monitoring is off by default.
* Manual **Scan** and **Stop** buttons.
* Optional **Pro Mode**: a manual, single-port TCP or UDP probe of the selected
  `/24`. It is off at startup, sends no application payload and performs no
  protocol probing, polling or writes. TCP Open means only that a connection
  succeeded; UDP Open requires a received reply.
* No traceroute, automatic port scanning, payment processing, tracking or
  automatic network requests. Pro Mode is manual and off by default. The About
  dialog contains static Maya and GCash donation QR images; they are not used
  for payment processing.

## Download

Grab `lanmonitor.exe` from the [V5 release](https://github.com/tamzrod/lanmonitor/releases/tag/v5).
The same release carries the optional `modbus-scanner.exe` and a ZIP with both
programs side by side. Verify every download against `SHA256SUMS.txt`, then run
`lanmonitor.exe`. Windows 10 or 11, 64-bit. See [VERSION-5.md](VERSION-5.md)
for release contents, artifact checksums and limitations.

## Usage

1. Start the executable. The network ComboBox is prefilled with the best
   detected `/24` (Ethernet first, then Wi-Fi, VPN and other adapters), or left
   empty with a prompt to type one if there is none. Opening the dropdown lists
   the detected networks.
2. Choose a detected network, press **Refresh** after connecting a VPN, or type a
   CIDR manually (`192.168.1.0/24`, `10.0.0.0/24`, ...). Only `/24` networks are
   accepted. Manual entry can target a network that is excluded from the list.
   The map always covers `.1`–`.254`.
3. Press **Scan** for one sweep. A sweep sends one echo request to each of the
   254 usable addresses and needs no monitoring.
4. Hover a cell to see the address, its state and the last round-trip time.
5. Tick **Monitor mode** to start adaptive monitoring. The first sweep starts
   immediately, then every 15 seconds; hosts that answered are probed every
   second.
6. Right-click any cell, whatever its colour, to open the client menu.
7. Use **Help > About** for the project URL, the release quote and optional
   Maya and GCash donation QR codes.
8. Optionally tick **Pro Mode** to switch the grid to a manual TCP or UDP port
   view. Pro Mode is included in Version 5 and is still manual and off by
   default.

**Stop** ends monitoring, cancels probes in flight, discards a queued sweep and
unticks the box. The map keeps the last known state until the next scan.

Changing the subnet and scanning again clears the previous map. The selector
stays editable while monitoring: choosing a different network starts a sweep
immediately, while a manually typed CIDR takes effect on the next **Scan** or
the next 15-second sweep.

Selecting a dropdown entry commits that entry's CIDR immediately; the adapter
label stays in the list. Cancelling the dropdown restores the text that was in
the field before it opened, unless a selection was committed while the list was
open, in which case the selected CIDR stays. A selection never leaves the edit
field blank.

## Pro Mode — single-port TCP/UDP scan

**Pro Mode** is an optional advanced view included in Version 5. It is **off at
startup** and does not run any network operation when it is toggled.

When Pro Mode is on:

* any running ping/monitor round is stopped and monitoring is left off;
* **Scan** and **Monitor mode** are disabled so ping and Pro Mode work cannot
  overlap;
* **Port** (default `502`, range 1–65535), a compact **TCP/UDP** selector
  (default TCP) and **Port Scan** are shown;
* the grid switches to transport results and the window shows a protocol-specific
  legend and progress strip;
* **Stop** cancels the port scan;
* changing the protocol cancels an active scan and clears the previous results;
* unchecking **Pro Mode** cancels the scan and restores the ping grid.

The scan targets the committed `/24` only: usable addresses `.1`–`.254` on one
selected port. It does not depend on ICMP, so a host that ignores ping can still
show a TCP Open result or a UDP reply.

### TCP mode

TCP mode performs one connect attempt per address. Open means the TCP connection
succeeded; no protocol was checked. Refused, Timeout/unreachable, Cancelled,
Scanning and Not scanned are separate states. A TCP timeout is not labelled
closed.

### UDP mode

UDP mode sends one generic empty datagram per usable address, with no
protocol-specific payload and no retries. A successful UDP dial or send is **not**
proof that a service is open. Results are deliberately conservative:

| UDP result | Meaning |
| --- | --- |
| Open | A datagram was received from the target |
| Refused | An attributable ICMP port-unreachable or explicit connection refusal was reported |
| Open/Filtered | Silence after the deadline; the port may be open or filtered |
| Timeout | A dial/write deadline expired before a datagram could be sent |
| Error | Another unreachable/error, kept distinct from Open and Refused |
| Cancelled | The scan was stopped before this address completed |

Silence is never labelled closed. Windows may suppress or delay ICMP delivery;
the implementation accepts both `WSAECONNRESET` and `WSAECONNREFUSED`, and
otherwise reports Open/Filtered rather than guessing.

| Pro Mode colour | State | Meaning |
| --- | --- | --- |
| Light grey | Not scanned | No attempt has completed |
| Blue | Scanning | A probe is in progress |
| Green | Open | TCP connected, or a UDP reply was received |
| Orange | Refused | The peer/ICMP explicitly refused the port |
| Yellow | Open/Filtered | UDP silence after the deadline; ambiguous |
| Dark grey | Timeout/unreachable | Deadline expired or host/network unreachable |
| Purple | Cancelled | The scan was stopped before this address completed |
| Red | Error | Another transport error |

Hover a cell for the address, protocol, port, state and latency. The legend and
progress count each usable address once.

Limits:

* one port and one protocol at a time, no multi-port scan, no payload and no
  Modbus or other protocol probe;
* 32 bounded workers, a 750 ms deadline and an 8 ms start pacing interval;
* no automatic polling, no startup scan and no scan while ping/monitor is
  active;
* changing the committed subnet, port or protocol cancels the scan and clears
  the old view;
* TCP Open is not evidence of a service; UDP Open requires a reply, and UDP
  Open/Filtered is not proof that a port is open or closed.

See [PRO-MODE.md](PRO-MODE.md) for the design and test notes.

## Network selector

The network input is an editable ComboBox, not a locked text box. At startup it
enumerates the active IPv4 adapters and lists one entry per `/24`. The `/24` is
the one that contains the adapter address, so a VPN `/32` still yields a usable
`/24`. Duplicate networks are removed, and the list is sorted Ethernet, Wi-Fi,
VPN, then other adapters. The first entry is filled into the edit field
automatically.

Included by default:

* Physical Ethernet adapters.
* Wi-Fi adapters.
* VPN adapters, including WireGuard, OpenVPN, Tailscale, ZeroTier and Cloudflare
  WARP.

Excluded by default:

* Loopback and pseudo interfaces.
* Docker and container bridges (`docker0`, `veth`, `br-`, `virbr`, Podman, CNI,
  Flannel and Calico).
* WSL and Hyper-V virtual switches (`vEthernet`, `Default Switch`).
* VMware (`VMnet`) and VirtualBox host-only adapters.
* Wi-Fi Direct and hosted-network virtual adapters, Bluetooth, Teredo, ISATAP and
  Npcap loopback adapters.

**Refresh** rebuilds the list from the current adapters. It keeps a manually
typed CIDR and sends no ICMP. Manual entry is always available, so an excluded
virtual network can still be scanned when that is deliberate.

The committed subnet, not the ComboBox text, is what **Scan**, **Monitor mode**,
the timers, the hover status and the context menu use. The text is pending
input: choosing an entry captures its CIDR from the list and commits it, while
**Scan**, **Monitor mode** and a context-menu action commit the typed text first
(a selected label maps back to its CIDR). A subnet change cancels rounds in
flight, invalidates their session, clears the map and rewrites the field with the
canonical CIDR. The 15-second sweep commits a valid manually typed CIDR; invalid
or partial text is ignored. Committing the same subnet changes nothing.

## IP cell context menu

The menu is available on every valid host cell (`.1`–`.254`), whether the host
is responding, suspect, lost or not yet scanned.

| Item | Action |
| --- | --- |
| **HTTP** | Opens `http://<ip>/` with the default browser |
| **HTTPS** | Opens `https://<ip>/` with the default browser |
| **SSH** | Starts `ssh.exe <ip>` in a new console |
| **Telnet** | Starts `telnet.exe <ip>` in a new console |
| **RDP** | Starts `mstsc.exe /v:<ip>` |
| **SMB** | Opens `explorer.exe \\<ip>` |
| **Custom Port** | Prompts for HTTP, HTTPS or SSH and a port from 1 to 65535 |
| **Continuous Ping** | Starts `ping.exe -t <ip>` in a new console |
| **Copy IP Address** | Copies the validated address to the clipboard |

Every action validates the IPv4 address first and passes each argument directly
to the client executable. No command shell, `cmd.exe` or string interpolation is
used. If a client is not installed, LAN Monitor shows a message instead of
failing silently.

Custom Port accepts only HTTP, HTTPS and SSH. HTTP and HTTPS build a URL on the
chosen port; SSH uses `-p <port>`.

## About dialog

**Help > About** shows the application icon, the release title, the MIT
licence, a clickable [project URL](https://github.com/tamzrod/lanmonitor) and
this exact quote:

> Gwapong Pilipino Taas Noo Kahit Kanino!

The **Support Development** section says:

> This software is completely free. If you find it useful, consider supporting its development.

Below that message, the Maya and GCash donation QR images are shown side by
side. The dialog displays the full QR code plus its white quiet zone, scaled
with the system DPI, so the code stays square and scannable. The original
portrait card images remain unchanged in `assets/`; the About dialog does not
regenerate the QR codes. Bitcoin support is deferred. There is no payment
processing, tracking or automatic network request.

The same icon is embedded in the executable and used by the title bar, taskbar
and Alt+Tab.

## Adaptive monitoring

| Interval | What happens |
| --- | --- |
| 15 s | Discovery sweep: all 254 addresses are probed in parallel |
| 1 s | Active round: only the promoted hosts (those that answered a sweep) are probed |

Promotion and demotion:

* An address that answers a discovery sweep is promoted and probed every second.
* Two consecutive discovery sweeps without an answer demote the host. It is no
  longer probed every second but stays in every sweep, so it comes back
  automatically when it answers again.
* A missed active probe only changes the displayed state. One lost echo on a
  busy link is not evidence that a device has gone away, so active misses never
  demote.

## Cell colours

| Colour | State | Meaning |
| --- | --- | --- |
| Light grey | Not scanned | No sweep has covered this address yet |
| Green | Responding | Answered the most recent probe |
| Orange | Suspect | Promoted host that missed the most recent probe; still probed every second |
| Red | Lost response | Answered before, silent now, including demoted hosts |
| Dark grey | No response | Never answered |

A silent probe is not proof that a device is offline: firewalls, ICMP rate limits
and sleep states all suppress replies.

## Requirements and limits

* Windows 10/11 AMD64. The window layout scales with the system DPI.
* One `/24` at a time, up to 32 concurrent ICMP probes, 500 ms timeout per
  probe. A sweep of unreachable addresses takes about 4 seconds.
* Pro Mode uses up to 32 concurrent TCP/UDP probes, a 750 ms deadline and an
  8 ms start pacing interval. A full scan of silent addresses is bounded but can
  take several seconds.
* One sweep at a time. A sweep requested while one is still running is queued
  once, not run in parallel.
* Network detection uses Windows adapter friendly names. Known virtual and
  container adapters are excluded; an unusually named adapter may appear as
  `Other` or require manual entry.
* The ICMP requests leave through the interface chosen by the OS routing table.
* SSH needs the Windows OpenSSH Client. Telnet needs the Windows Telnet Client
  feature. RDP uses Remote Desktop Connection. SMB uses Windows Explorer.
* No MAC or hostname discovery, no history, no IPv6, no export.
* A sweep is a burst of 254 echo requests. Use the program only on networks you
  are allowed to probe.

## Optional companion — Modbus Scanner V1

`modbus-scanner/` contains **Modbus Scanner V1**, an independent optional
companion for checking Modbus TCP endpoints and mapping their address space. It
is released as a separate executable in the Version 5 release, keeps its own
version 1 and is not part of the LAN Monitor executable or version number.

If `modbus-scanner.exe` is placed beside `lanmonitor.exe`, the IP-cell
right-click menu shows **Modbus TCP Scanner**. The item is disabled when the
file is absent. LAN Monitor resolves the companion from its own executable
directory, not the current working directory, starts it asynchronously with
`--ip <selected IPv4>` as separate arguments and no shell, and does not wait for
it. The companion only pre-fills the address; it does not scan at startup.

Modbus Scanner is read-only and manual: function codes 01–04 only, no writes,
no RTU serial or RTU-over-TCP, no polling, no automatic network-wide discovery
and no startup traffic. Its register map and device results are not proof that
unreported addresses or unit IDs are absent. The operator reports the V5
candidate tested and authorises release; individual native test evidence is not
independently recorded. See [modbus-scanner/README.md](modbus-scanner/README.md)
and [VERSION-5.md](VERSION-5.md).

## Build

Go 1.22 or newer, no C toolchain needed. The WebP decoder is compiled into the
executable from `golang.org/x/image`; it is not an external runtime. The icon
resource is committed as `rsrc_windows_amd64.syso`, so a normal build embeds it:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H=windowsgui" -o lanmonitor.exe .
```

If the icon changes, regenerate the resource object first:

```sh
go install github.com/akavel/rsrc@latest
rsrc -ico assets/lanmonitor.ico -o rsrc_windows_amd64.syso
```

See [BUILD.md](BUILD.md) for verification steps, the checksum procedure and the
acceptance checklist, [ADAPTIVE.md](ADAPTIVE.md) for the monitoring design, and
[AUDIT.md](AUDIT.md) for the source and Win32 audit.

## Tests

```sh
go test ./...                                          # unit tests on the host
go test -race ./...                                    # with the race detector
GOOS=windows GOARCH=amd64 go vet ./...                 # type-checks the Windows code
GOOS=windows GOARCH=amd64 go test -c -o /dev/null .    # windows-only ABI tests compile
```

The optional companion has its own module:

```sh
cd modbus-scanner
go test ./...
go test -race ./...
go vet ./...
```

Unit tests cover subnet parsing, network adapter classification and filtering,
`/24` derivation from adapter addresses, candidate ordering and de-duplication,
the address map, grid geometry and hit testing, the promotion/demotion state
machine, target selection per round, the authoritative committed subnet state
(A-to-B-to-A switching, manual entry, **Scan** and **Monitor** commits,
**Refresh**, drop-down cancellation and late old-subnet results), the monitoring
cadence, IPv4 and port validation, client command construction, the context menu
contract, and the Win32 struct layout checks that run on the Windows CI runner.
The asset tests pin the original WebP and ICO checksums, verify the ICO contains
16, 24, 32, 48, 64, 128 and 256 pixel images, check the QR crops keep a white
quiet zone, and decode both QR codes with a real QR decoder at 240, 300, 360 and
480 pixels. The native ComboBox notification ordering is still exercised by the
Windows acceptance checklist in [BUILD.md](BUILD.md), but the commit path no
longer depends on it: the selected CIDR is captured from the list and the
committed state is authoritative. CI builds the executable on `windows-latest`,
runs the tests on both Linux and Windows, checks the PE header and verifies the
embedded icon resource with `cmd/verify-pe`.

## Search keywords

Portable LAN monitor, Windows network monitor, real-time IP address grid, visual subnet scanner, continuous ping monitor, IPv4 /24 network scanner, TCP port scanner, UDP port probe, Modbus TCP scanner, ICMP host availability, adaptive polling, network troubleshooting, industrial Ethernet, OT network monitoring, SCADA network diagnostics, VPN subnet monitoring, WireGuard LAN monitor, network device reachability, portable network utility, Go Win32.

## License

MIT, see [LICENSE](LICENSE).
