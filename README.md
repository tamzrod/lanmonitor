# LAN Monitor — Portable Real-Time IPv4 Subnet Monitor for Windows

> **WARNING: V4 — UNSTABLE / NOT RECOMMENDED FOR DOWNLOAD.**
> V4 is an experimental development build pending Windows field acceptance. Known runtime issues may cause unexpected application closure. Do not use it for production monitoring. Use [stable Version 3](https://github.com/tamzrod/lanmonitor/releases/tag/v3) instead.

A single-file Windows GUI utility that shows which hosts in one IPv4 subnet
answer ICMP echo requests, then keeps watching the ones that do.

**A visual LAN ping monitor for IT, network administrators and industrial OT networks.** See every usable IP address of a `/16` to `/24` subnet in a colour-coded, zoomable map, spot devices that stop responding, and open their management interfaces directly. No installation, account, monitoring server or database required.

[Download Version 3](https://github.com/tamzrod/lanmonitor/releases/tag/v3) · [All releases](https://github.com/tamzrod/lanmonitor/releases)

## Why LAN Monitor?

Unlike a discovery-only IP scanner, LAN Monitor combines subnet discovery with continuous host reachability monitoring. Each IP address stays in the same grid position, making changes easy to spot at a glance. It is intended for quick local network troubleshooting and operational visibility rather than full network inventory or enterprise monitoring.

Typical uses include checking office and home LAN devices, industrial Ethernet and SCADA networks, PLCs, RTUs, meters, inverters, gateways, and remote LANs reachable through VPNs. ICMP reachability does not establish device health or protocol availability.

Version 4 keeps the Version 3 About dialog, right-click client menu and network
selector, and makes the map scale: the window is resizable, remembers where you
were, and renders a `/16` to `/24` subnet on a zoomable, pannable virtual canvas
with a game-style minimap. Every subnet is laid out on a square logical canvas
of solid square cells: `ceil(sqrt(address count))` cells per side, filled left to
right and top to bottom. Discovery runs over the whole subnet in an interlaced,
viewport-first order with bounded concurrency and a request-rate limit.
Version 2's adaptive monitoring is unchanged in behaviour: a full sweep every 15
seconds finds the hosts, and only the hosts that answered are probed every
second, so a live network is not flooded with probes.

* Portable Windows AMD64 executable (`lanmonitor-v4.exe`), MIT licensed.
* Resizable window with minimize, maximize, restore, per-monitor DPI awareness,
  F11 full screen and a minimum usable size. Resizing never interrupts a scan or
  a monitoring round.
* Virtual canvas with stable logical coordinates per address, mouse-wheel zoom
  around the pointer, click-and-drag panning and fit-to-window. The canvas is
  square with solid square cells on a fixed grid, so resizing, zooming and DPI
  changes never move an address. Only visible cells are painted, and no native
  control exists per address.
* Adaptive level of detail: full address, abbreviated address, colour only,
  heat and aggregated blocks as cells get smaller, so no unreadable text is
  drawn.
* Square minimap of the whole subnet that shows real device states and the
  viewport rectangle, is draggable, and hides itself when the whole map is
  readable.
* IPv4 subnets from `/24` (254 addresses, still the default) up to `/16`
  (65,534 addresses), with only the true network and broadcast addresses
  excluded.
* Native Win32 GUI drawn with GDI; only system DLLs are used.
* Embedded retro network icon for Explorer, the title bar, the taskbar, Alt+Tab
  and the About dialog. The executable needs no external image files.
* Editable network ComboBox with automatic `/24` detection, a refresh button and
  manual CIDR entry.
* Detects physical Ethernet, Wi-Fi and VPN adapters including WireGuard, OpenVPN
  and Tailscale. Docker, WSL, Hyper-V virtual switches, VMware, VirtualBox,
  loopback and similar virtual adapters are excluded by default.
* The network input stays editable during discovery and monitoring.
* No installer, no browser, no runtime to install, no external database.
* Nothing is scanned at startup, and monitoring is off by default.
* Manual **Scan** and **Stop** buttons. A scan reports completed attempts,
  progress, responders, non-responders and duration; a cancelled scan keeps the
  results it already collected.
* No traceroute, automatic port scanning, payment processing, tracking or
  automatic network requests. The About dialog contains static Maya and GCash
  donation QR images; they are not used for payment processing.

## Download

Version 3 (`lanmonitor-v3.exe`) is the current published release and is
unchanged. The Version 4 candidate (`lanmonitor-v4.exe`) is built from the `v4`
development branch and awaits human approval; no v4 release has been published.
Verify either file against its `SHA256SUMS.txt` before running it. Windows 10 or
11, 64-bit.

## Usage

1. Start the executable. The network ComboBox is prefilled with the best
   detected `/24` (Ethernet first, then Wi-Fi, VPN and other adapters), or left
   empty with a prompt to type one if there is none. Opening the dropdown lists
   the detected networks.
2. Choose a detected network, press **Refresh** after connecting a VPN, or type a
   CIDR manually (`192.168.1.0/24`, `10.0.0.0/24`, `10.0.0.0/16`, ...) and press
   **Enter** to apply it. Prefix lengths from `/16` to `/24` are accepted. Manual
   entry can target a network that is excluded from the list. Applying a typed
   CIDR normalises it to its network address, rebuilds the grid, clears the old
   results and fits the whole subnet, but never starts a scan. Invalid or
   unsupported text is reported in the status line and the current network is
   kept.
3. Press **Scan** for one sweep. A sweep sends one echo request to each usable
   address of the committed subnet and needs no monitoring.
4. Hover a cell to see the address, its state and the last round-trip time.
5. Zoom with the mouse wheel (around the pointer), pan by dragging, and press
   **Fit** (or double-click, or Home) to show the whole subnet. The map keeps its
   square shape and is centred in the window. Once it no longer fits clearly, a
   square minimap appears in the bottom-right corner; drag inside it to jump.
6. Tick **Monitor mode** to start adaptive monitoring. The first sweep starts
   immediately, then every 15 seconds; hosts that answered are probed every
   second.
7. Right-click any cell, whatever its colour, to open the client menu.
8. Use **Help > About** for the project URL, the release quote and optional
   Maya and GCash donation QR codes.

**Stop** ends monitoring, cancels probes in flight, discards a queued sweep and
unticks the box. The map keeps the last known state until the next scan.

Changing the subnet and scanning again clears the previous map. The selector
stays editable while monitoring: choosing a different network starts a sweep
immediately, while a manually typed CIDR takes effect on the next **Scan** or
the next 15-second sweep.

Selecting a dropdown entry commits that entry's CIDR immediately; pressing
**Enter** commits the CIDR typed in the field. The adapter label stays in the
list. Cancelling the dropdown restores the text that was in
the field before it opened, unless a selection was committed while the list was
open, in which case the selected CIDR stays. A selection never leaves the edit
field blank.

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
input: choosing an entry captures its CIDR from the list and commits it,
**Enter** commits the CIDR typed in the field, and **Scan**, **Monitor mode** and
a context-menu action commit the typed text first (a selected label maps back to
its CIDR). A subnet change cancels rounds in
flight, invalidates their session, clears the map and rewrites the field with the
canonical CIDR. The 15-second sweep commits a valid manually typed CIDR; invalid
or partial text is ignored. Committing the same subnet changes nothing.

## IP cell context menu

The menu is available on every valid host cell of the committed subnet, whether
the host is responding, suspect, lost or not yet scanned.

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
| 15 s | Discovery sweep: all usable addresses of the subnet are probed |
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

* Windows 10/11 AMD64. The layout is per-monitor DPI aware and tested at 100 %,
  125 %, 150 % and 200 % scaling.
* One subnet at a time, `/16` to `/24`. Defaults: 96 concurrent probes, 250
  requests per second, 500 ms timeout per probe. A `/24` sweep at the default
  rate takes about one second; a `/16` at the default rate is limited by the
  request rate to about 262 seconds. Raise the rate for a faster full sweep, and
  lower it on fragile links.
* One sweep at a time. A sweep requested while one is still running is queued
  once, not run in parallel.
* Network detection uses Windows adapter friendly names. Known virtual and
  container adapters are excluded; an unusually named adapter may appear as
  `Other` or require manual entry.
* The ICMP requests leave through the interface chosen by the OS routing table.
* SSH needs the Windows OpenSSH Client. Telnet needs the Windows Telnet Client
  feature. RDP uses Remote Desktop Connection. SMB uses Windows Explorer.
* No MAC or hostname discovery, no history, no IPv6, no export.
* A sweep is a burst of echo requests, 65,534 of them for a `/16`. Use the
  program only on networks you are allowed to probe, and never point a `/16`
  sweep at infrastructure you do not own.

## Build

Go 1.22 or newer, no C toolchain needed. The WebP decoder is compiled into the
executable from `golang.org/x/image`; it is not an external runtime. The icon
resource is committed as `rsrc_windows_amd64.syso`, so a normal build embeds it:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -H=windowsgui" -o lanmonitor-v4.exe .
```

If the icon changes, regenerate the resource object first:

```sh
go install github.com/akavel/rsrc@latest
rsrc -ico assets/lanmonitor.ico -o rsrc_windows_amd64.syso
```

See [BUILD.md](BUILD.md) for verification steps, the checksum procedure and the
acceptance checklist, [ARCHITECTURE.md](ARCHITECTURE.md) for the V4 design and
the learning notebook, [ADAPTIVE.md](ADAPTIVE.md) for the monitoring design, and
[AUDIT.md](AUDIT.md) for the source and Win32 audit.

## Tests

```sh
go test ./...                                          # unit tests on the host
go test -race ./...                                    # with the race detector
GOOS=windows GOARCH=amd64 go vet ./...                 # type-checks the Windows code
GOOS=windows GOARCH=amd64 go test -c -o /dev/null .    # windows-only ABI tests compile
```

Unit tests cover subnet parsing and validation, network and broadcast handling
for every supported prefix, network adapter classification and filtering, `/24`
derivation from adapter addresses, candidate ordering and de-duplication, the
address map and deterministic IP-to-canvas mapping, canvas zoom/pan/fit
arithmetic, level-of-detail thresholds, minimap geometry and aggregation, the
progressive discovery order (permutation, determinism, completeness and
interlacing), the discovery engine (bounded workers, rate limit, cancellation,
no duplicate in-flight requests, progress counters, local execution errors,
viewport hints and guaranteed background completion over a simulated `/16`),
the promotion/demotion state machine, monitoring rounds and their cancellation
semantics, the minimap bitmap fill (every tile inside the bitmap, full coverage,
an offline host that survives aggregation, and a rejected mismatched buffer),
the subnet-change render path for every prefix from `/16` to `/24`, target selection per round, the authoritative committed subnet state
(A-to-B-to-A switching, manual entry, **Scan** and **Monitor** commits,
**Refresh**, drop-down cancellation and late old-subnet results), the monitoring
cadence, progress-line formatting, IPv4 and port validation, client command
construction, the context menu contract, and the Win32 struct layout checks that
run on the Windows CI runner.

`go test -run XXX -bench BenchmarkSimulatedScan16 -benchtime=1x -benchmem .`
sweeps a simulated `/16` with no packets sent; see
[ARCHITECTURE.md](ARCHITECTURE.md) for the recorded number.

The asset tests pin the original WebP and ICO checksums, verify the ICO contains
16, 24, 32, 48, 64, 128 and 256 pixel images, check the QR crops keep a white
quiet zone, and decode both QR codes with a real QR decoder at 240, 300, 360 and
480 pixels. The native ComboBox notification ordering is still exercised by the
Windows acceptance checklist in [BUILD.md](BUILD.md), but the commit path no
longer depends on it: the selected CIDR is captured from the list and the
committed state is authoritative. CI builds the executable on `windows-latest`,
runs the tests on both Linux and Windows, checks the PE header and verifies the
embedded icon resource with `cmd/verify-pe`.

## Diagnostics

The program writes nothing to disk. If a window closes unexpectedly, or a
subnet does not apply the way you expect, run it once with the trace enabled and
keep the file:

```powershell
$env:LANMONITOR_DIAG="1"
.\lanmonitor-v4.exe 2> diag.txt
```

The trace records the Enter key in the CIDR box, the subnet that was applied,
the grid it produced and the minimap geometry. It is off unless the variable is
set; the trace adds 4.6 KB to the executable and nothing at runtime until it is
enabled. [BUILD.md](BUILD.md) has the full procedure, including an unoptimised
build that keeps line numbers in a panic.

## Search keywords

Portable LAN monitor, Windows network monitor, real-time IP address grid, visual subnet scanner, continuous ping monitor, IPv4 /24 network scanner, ICMP host availability, adaptive polling, network troubleshooting, industrial Ethernet, OT network monitoring, SCADA network diagnostics, VPN subnet monitoring, WireGuard LAN monitor, network device reachability, portable network utility, Go Win32.

## License

MIT, see [LICENSE](LICENSE).
