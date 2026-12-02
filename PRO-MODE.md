# LAN Monitor Pro Mode — Single-Port TCP/UDP Subnet Scanner

Status: included in **LAN Monitor V5**, released 2026-12-02. The optional
Modbus Scanner V1 companion is released separately and remains version 1.

Implementation status: transport model, bounded TCP and UDP probes, Pro Mode
controls, protocol selector, legend, progress, hover and mutual exclusion are
implemented. A Windows field test found that checking Pro Mode revealed nothing;
the missing dispatch was corrected before release. Host tests pass. The operator
explicitly reports the V5 candidate tested and authorises release. Individual
native GUI, DPI, packet-capture, real-network and Winsock ICMP evidence was not
independently recorded.

## Scope

Pro Mode adds one optional, user-initiated TCP or UDP probe of the committed
`/24` subnet for one selected port. It is an advanced view inside the existing
LAN Monitor window: no second executable, no second window and no automatic
network activity.

It does not send an application payload, does not probe Modbus or any other
protocol, does not scan multiple ports, does not poll, does not write and does
not expand subnet support beyond the existing IPv4 `/24` model.

TCP Open means only that a connection was established. UDP Open requires a
received datagram. Neither result proves that Modbus, HTTP, SSH or any other
service is present.

## UI

The **Pro Mode** check box is visible at all times and is **off at startup**.
When off, the original compact 720×560 layout is unchanged: the original hint,
ping **Scan**, **Monitor mode**, **Stop**, grid and status line behave as before.

When Pro Mode is on:

* ping/monitor activity is stopped first; monitoring is not resumed;
* the original hint is hidden;
* **Port** (default `502`, range 1–65535), a compact **TCP/UDP** selector
  (default TCP) and **Port Scan** are shown;
* **Scan** and **Monitor mode** are disabled so ping and Pro Mode work cannot
  overlap;
* the window grows by 30 logical pixels to show a protocol-specific legend and
  progress strip;
* the grid shows transport state instead of ICMP state;
* **Stop** cancels the active port scan;
* changing the protocol cancels an active scan and clears the previous results;
* turning Pro Mode off cancels the port scan, hides the advanced controls,
  restores the original height and shows the preserved ICMP view again.

No network activity happens merely by toggling Pro Mode or changing the
protocol selector.

```
OFF (original compact layout)
+--------------------------------------------------------------------------+
| [Network combo................] [Refresh] [Scan] [Stop]                  |
| [Monitor mode]  Select or type a /24 | 15 s / 1 s        [Pro Mode]     |
| Status: Ready - monitoring off                                           |
| +---------------------- 16 x 16 ICMP grid ----------------------------+  |
+--------------------------------------------------------------------------+

ON (transport view)
+--------------------------------------------------------------------------+
| [Network combo................] [Refresh] [Scan] [Stop]                  |
| [Monitor mode] [Port] [502] [Port Scan] [TCP v]          [x] Pro Mode   |
| Status: Port scan 192.168.1.0/24 TCP 502 - 123 / 254                     |
| +---------------------- 16 x 16 transport grid ------------------------+  |
| Open  Refused  Timeout  Unscanned  Scanning  Cancelled  Error  123/254  |
+--------------------------------------------------------------------------+
```

## Field-test correction: controls did not appear

The first Windows field candidate (`lanmonitor.exe`, 2,731,008 bytes, SHA256
`f9e4e5d9…`) created the Pro Mode check box and hidden advanced controls, but
checking the box did nothing.

Root cause: `main_windows.go` had `setProMode`, `startPortScan` and
`handlePortScanDone`, but `windowProc` had no `WM_COMMAND` cases for
`idProMode`, `idPortScan` or `idProPort`, and no cases for
`wmPortScanProgress`/`wmPortScanDone`. The checkbox therefore changed its own
native state without invoking any Pro Mode handler. The uncalled runner was also
dead-code-eliminated from that build; the corrected artifact is larger because
the runner is now linked.

The minimal correction adds:

* `case idProMode` → `setProMode`;
* `case idPortScan` → `startPortScan`;
* `case idProPort` → reset the transport target on valid `EN_CHANGE`;
* `case wmPortScanProgress` and `case wmPortScanDone` → progress/completion;
* a port-scan branch for **Stop**;
* a `proMode` guard for ping timers.

`setProMode` applies a pure `proModeViewFor` transition, so on/off visibility,
ping enablement and window height are regression-tested independently of Win32.
`TestProModeWindowDispatchWiring` guards the exact `WM_COMMAND`/custom-message
wiring that the field test exposed. These are host/source tests; actual Win32
click-to-visibility evidence still requires the native Windows checklist.

## Transport result model

Transport results live in a separate model from `subnetModel`. The ICMP host
map, promotion flags, demotion counters and monitoring timers are never modified
by a Pro Mode scan. The model target includes canonical subnet, port and
protocol; changing any of them starts a new session and clears the old results.

| State | Colour | TCP meaning | UDP meaning |
| --- | --- | --- | --- |
| Not scanned | light grey `#AAAAAA` | No attempt has completed | No attempt has completed |
| Scanning | blue `#4088DD` | A connect is in progress | A datagram/read is in progress |
| Open | green `#459520` | TCP connection succeeded | A datagram was received from the target |
| Refused | orange `#DD9900` | Peer refused the connection | Attributable ICMP port-unreachable or explicit refusal |
| Open/Filtered | yellow `#D4A017` | Not used | Silence after the deadline; ambiguous |
| Timeout/unreachable | dark grey `#606060` | Deadline expired or unreachable | Dial/write deadline or unreachable error |
| Cancelled | purple `#7A3DB8` | Scan stopped before completion | Scan stopped before completion |
| Error | red `#D04040` | Another connect error | Another unreachable/error |

A timeout is never labelled “closed”. Progress counts each usable address once
when it reaches a terminal state. The model keeps a session number; results from
an older session are rejected.

## TCP algorithm

* Target: the committed IPv4 `/24`, usable addresses `.1`–`.254`, one port.
* Commit the typed CIDR before starting, using the existing subnet commit path.
* Validate the port with the existing 1–65535 parser.
* Reset the model with the selected protocol and start a new session.
* Use a bounded worker pool (32 workers), one connect attempt per address.
* Each attempt uses a context-aware `net.Dialer` with a 750 ms deadline.
* Pace starts at 8 ms to bound the request rate.
* Close every successful socket immediately; no bytes are read or written.
* Cancellation closes the context, stops new starts and lets in-flight dials
  return promptly. In-flight and unstarted addresses become Cancelled.
* A completion message carries a sequence number; a stale completion cannot
  clear the state of a newer scan.

## UDP algorithm

* Same target, port validation, worker bound, pacing and cancellation as TCP.
* For each address, dial one connected UDP socket and send exactly one generic
  empty datagram. No protocol-specific bytes and no retries.
* Wait for a reply until the 750 ms deadline. Any received datagram from the
  connected peer is Open, including a zero-length reply.
* A successful dial or send is never treated as proof of Open.
* An attributable ICMP port-unreachable or explicit connection refusal is
  Refused. The implementation accepts portable `ECONNREFUSED`/`ECONNRESET` and
  Windows `WSAECONNREFUSED`/`WSAECONNRESET`.
* Silence after the deadline is Open/Filtered, not closed and not open.
* Other unreachable/error results are Error, kept distinct from Open, Refused
  and Open/Filtered.
* A watcher closes the socket when the context is cancelled, so a blocked read
  does not wait for the full deadline after **Stop** or a protocol change.

Windows may suppress or delay ICMP delivery. If the error is not attributable,
the result stays Open/Filtered rather than claiming Closed. This remains a
documented limitation even though the operator reports the candidate tested.

## Protocol switching and stale results

* The TCP/UDP selector is visible only in Pro Mode and defaults to TCP.
* Changing the protocol while a scan is active cancels it, then resets the
  target and clears the grid.
* Changing the protocol while idle resets the grid immediately.
* Port and subnet changes also reset the target.
* The model session includes the protocol; late results from an older protocol
  are rejected by `Begin`/`Finish`.

## Mutual exclusion

* Starting Pro Mode stops ping/monitor activity first. Monitoring is not resumed.
* **Scan** and **Monitor mode** are disabled while Pro Mode is on.
* **Port Scan** is disabled while a port scan is running.
* The port edit is disabled while a port scan is running.
* The protocol selector remains usable while scanning so a change can cancel
  and reset the scan.
* Changing the committed subnet cancels the port scan and resets the view.
* **Stop** cancels the port scan.
* Turning Pro Mode off cancels the port scan.
* Closing the window cancels the port scan.

## Status, legend and hover

* The bottom strip shows the protocol-specific legend and `done / 254` progress.
* During a scan the status line shows subnet, protocol, port and progress.
* After a scan it shows protocol-specific counts, including Open/Filtered for
  UDP.
* Hover shows `subnet | Host .n | protocol port | state | latency`.
* The status line never mixes ICMP and Pro Mode states.

## Tests before coding is complete

- [x] Port validation and default 502.
- [x] Target coverage `.1`–`.254`, including hosts that do not answer ICMP.
- [x] Local TCP listener produces Open; refused local TCP port produces Refused.
- [x] TCP timeout/unreachable classification produces Timeout.
- [x] Local UDP responder produces Open.
- [x] Silent local UDP listener produces Open/Filtered.
- [x] Unused local UDP port is not Open; result is Refused or Open/Filtered
      according to platform ICMP delivery.
- [x] UDP cancellation closes a blocked read promptly and marks non-terminal
      addresses Cancelled.
- [x] UDP refusal, timeout, other-error and silence classification tests.
- [x] Protocol switching resets the model and invalidates stale results.
- [x] Cancellation stops the scan promptly and marks non-terminal addresses
      Cancelled.
- [x] Stale sessions cannot update a newer scan.
- [x] Concurrency never exceeds the worker bound.
- [x] Progress counts each address once.
- [x] Transport state is isolated from ICMP state and promotion.
- [x] Pro Mode defaults off and advanced controls are hidden when off.
- [x] Existing ping, monitor, subnet, context-menu and companion tests still
      pass.
- [x] DPI and window-height logic is tested on the host; native Windows DPI and
      interaction checks are operator-reported, not independently recorded.
- [x] Pro Mode on/off view transition is covered by `proModeViewFor` tests.
- [x] `WM_COMMAND` and custom-message dispatch are guarded by a source-level
      regression test.
- [ ] Native Windows: checking Pro Mode immediately reveals port `502`, the
      TCP/UDP selector and **Port Scan**; unchecking hides them and restores the
      ping layout. Operator-reported only; individual evidence not recorded.
- [ ] Native Windows: Winsock ICMP delivery for UDP and packet-capture proof of
      one empty datagram per address. Operator-reported only; individual
      evidence not recorded.

## Automated evidence

Run on the Linux build host with Go 1.27.4:

```text
go test ./...                 PASS
go test -race ./...           PASS
go vet ./...                  PASS
GOOS=windows GOARCH=amd64 go vet ./...        PASS
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c ... PASS
```

The root tests include local TCP listener/refusal checks, local UDP
responder/silent-listener checks, platform-dependent unused-port checks and UDP
cancellation. Timeout, concurrency, stale-session and progress behaviour use
injected dial functions or local sockets so they are deterministic and do not
depend on an external host. `TestProModeViewTransition` covers the on/off layout
state and `TestProModeWindowDispatchWiring` guards the command/message cases
that the Windows field build lacked.

The Modbus Scanner V1 module's own tests, race, vet and Windows build remain
unchanged and pass.

The V5 release artifact is recorded in [BUILD.md](BUILD.md) and
[VERSION-5.md](VERSION-5.md), including its size and SHA256. Native Windows
runtime evidence is operator-reported; individual test evidence was not
independently recorded.

## Limitations

* TCP connect results depend on routing, firewall policy, SYN cookies and
  middleboxes. A timeout is not proof that a port is closed.
* UDP silence is inherently ambiguous. Open/Filtered means only that no reply
  and no attributable refusal arrived before the deadline.
* Windows may not deliver ICMP port-unreachable errors to a connected UDP
  socket. Such a port remains Open/Filtered instead of being guessed closed.
* The scan is one port and one protocol only and does not identify the service.
* The /24 limit and the 254-address map are unchanged.
* Native Windows GUI, DPI, Winsock ICMP and real-network acceptance is
  operator-reported; individual evidence was not independently recorded.
