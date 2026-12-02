# LAN Monitor Pro Mode — Single-Port Subnet Scanner

Status: development candidate on `modbus-scanner-v1`. Not released, not merged
and not tagged. The corrected Modbus Scanner V1 module is preserved unchanged.

Implementation status: core model, bounded scanner, Pro Mode controls, legend,
progress, hover and mutual exclusion are implemented. A Windows field test found
that checking Pro Mode revealed nothing; the missing dispatch was corrected on
2026-12-02. Host tests pass. Native Windows GUI, DPI, packet-capture and
real-network acceptance remain pending.

## Scope

Pro Mode adds one optional, user-initiated TCP connect scan of the committed
`/24` subnet for one selected TCP port. It is an advanced view inside the
existing LAN Monitor window: no second executable, no second window and no
automatic network activity.

It does not send an application payload, does not probe Modbus or any other
protocol, does not scan multiple ports, does not poll, does not write and does
not expand subnet support beyond the existing IPv4 `/24` model.

An open result means only that a TCP connection was established. It is not proof
of Modbus, HTTP, SSH or any other service.

## UI

The **Pro Mode** check box is visible at all times and is **off at startup**.
When off, the original compact 720×560 layout is unchanged: the original hint,
ping **Scan**, **Monitor mode**, **Stop**, grid and status line behave as before.

When Pro Mode is on:

* ping/monitor activity is stopped first; monitoring is not resumed;
* the original hint is hidden;
* **TCP port** (default `502`, range 1–65535) and **Port Scan** are shown;
* **Scan** and **Monitor mode** are disabled so ping and TCP work cannot overlap;
* the window grows by 30 logical pixels to show a port legend and progress strip;
* the grid shows TCP state instead of ICMP state;
* **Stop** cancels the active port scan;
* turning Pro Mode off cancels the port scan, hides the advanced controls,
  restores the original height and shows the preserved ICMP view again.

No network activity happens merely by toggling Pro Mode.

```
OFF (original compact layout)
+--------------------------------------------------------------------------+
| [Network combo................] [Refresh] [Scan] [Stop]                  |
| [Monitor mode]  Select or type a /24 | 15 s / 1 s        [Pro Mode]     |
| Status: Ready - monitoring off                                           |
| +---------------------- 16 x 16 ICMP grid ----------------------------+  |
+--------------------------------------------------------------------------+

ON (TCP view)
+--------------------------------------------------------------------------+
| [Network combo................] [Refresh] [Scan] [Stop]                  |
| [Monitor mode] [TCP port] [502] [Port Scan] TCP only      [x] Pro Mode  |
| Status: Port scan 192.168.1.0/24 TCP 502 - 123 / 254                     |
| +---------------------- 16 x 16 TCP grid -----------------------------+  |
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
the TCP runner is now linked.

The minimal correction adds:

* `case idProMode` → `setProMode`;
* `case idPortScan` → `startPortScan`;
* `case idProPort` → reset the TCP target on valid `EN_CHANGE`;
* `case wmPortScanProgress` and `case wmPortScanDone` → progress/completion;
* a port-scan branch for **Stop**;
* a `proMode` guard for ping timers.

`setProMode` now applies a pure `proModeViewFor` transition, so on/off visibility,
ping enablement and window height are regression-tested independently of Win32.
`TestProModeWindowDispatchWiring` guards the exact `WM_COMMAND`/custom-message
wiring that the field test exposed. These are host/source tests; actual Win32
click-to-visibility evidence still requires the native Windows checklist.

## TCP result model

TCP results live in a separate model from `subnetModel`. The ICMP host map,
promotion flags, demotion counters and monitoring timers are never modified by a
TCP scan.

| State | Colour | Meaning |
| --- | --- | --- |
| Not scanned | light grey `#AAAAAA` | No TCP attempt has completed |
| Scanning | blue `#4088DD` | A connect attempt is in progress |
| Open | green `#459520` | TCP connection succeeded; protocol not checked |
| Refused | orange `#D4A017` | The peer actively refused the connection |
| Timeout/unreachable | dark grey `#606060` | Deadline expired or host/network unreachable |
| Cancelled | purple `#7A3DB8` | The scan was stopped before this address completed |
| Error | red `#D04040` | Another connect error |

A timeout is never labelled “closed”. Progress counts each usable address once
when it reaches a terminal state. The model keeps a session number; results from
an older session are rejected.

## Algorithm

* Target: the committed IPv4 `/24`, usable addresses `.1`–`.254`, one port.
* Commit the typed CIDR before starting, using the existing subnet commit path.
* Validate the port with the existing 1–65535 parser.
* Reset the TCP model and start a new session.
* Use a bounded worker pool (32 workers), one connect attempt per address.
* Each attempt uses a context-aware `net.Dialer` with a 750 ms deadline.
* Pace connection starts at 8 ms to bound the request rate.
* Close every successful socket immediately; no bytes are read or written.
* Cancellation closes the context, stops new starts and lets in-flight dials
  return promptly. In-flight and unstarted addresses become Cancelled.
* A completion message carries a sequence number; a stale completion cannot
  clear the state of a newer scan.

## Mutual exclusion

* Starting Pro Mode stops ping/monitor activity first. Monitoring is not resumed.
* **Scan** and **Monitor mode** are disabled while Pro Mode is on.
* **Port Scan** is disabled while a port scan is running.
* The port edit is disabled while a port scan is running.
* Changing the committed subnet cancels the port scan and resets the TCP view.
* **Stop** cancels the port scan.
* Turning Pro Mode off cancels the port scan.
* Closing the window cancels the port scan.

## Status, legend and hover

* The bottom strip shows the port-specific legend and `done / 254` progress.
* During a scan the status line shows subnet, port and progress.
* After a scan it shows counts for open, refused, timeout, cancelled and
  unscanned.
* Hover shows `subnet | Host .n | TCP port | state | latency`.
* The status line never mixes ICMP and TCP states.

## Tests before coding is complete

- [x] Port validation and default 502.
- [x] Target coverage `.1`–`.254`, including hosts that do not answer ICMP.
- [x] Local TCP listener produces Open.
- [x] Refused local port produces Refused.
- [x] Timeout/unreachable classification produces Timeout.
- [x] Cancellation stops the scan promptly and marks non-terminal addresses
      Cancelled.
- [x] Stale sessions cannot update a newer scan.
- [x] Concurrency never exceeds the worker bound.
- [x] Progress counts each address once.
- [x] TCP state is isolated from ICMP state and promotion.
- [x] Pro Mode defaults off and advanced controls are hidden when off.
- [x] Existing ping, monitor, subnet, context-menu and companion tests still
      pass.
- [x] DPI and window-height logic is tested on the host; native Windows DPI and
      interaction checks remain pending.
- [x] Pro Mode on/off view transition is covered by `proModeViewFor` tests.
- [x] `WM_COMMAND` and custom-message dispatch are guarded by a source-level
      regression test.
- [ ] Native Windows: checking Pro Mode immediately reveals TCP port `502` and
      **Port Scan**; unchecking hides them and restores the ping layout.

## Automated evidence

Run on the Linux build host with Go 1.27.4:

```text
go test ./...                 PASS
go test -race ./...           PASS
go vet ./...                  PASS
GOOS=windows GOARCH=amd64 go vet ./...        PASS
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go test -c ... PASS
```

The root tests include local loopback listener/refusal checks. Timeout,
concurrency, cancellation, stale-session and progress behaviour use injected
dial functions so they are deterministic and do not depend on an external host.
`TestProModeViewTransition` covers the on/off layout state and
`TestProModeWindowDispatchWiring` guards the command/message cases that the
Windows field build lacked.

The Modbus Scanner V1 module's own tests, race, vet and Windows build remain
unchanged and pass.

The corrected artifact is recorded in [BUILD.md](BUILD.md), including its size
and SHA256. Native Windows runtime evidence is still pending.

## Limitations

* TCP connect results depend on routing, firewall policy, SYN cookies and
  middleboxes. A timeout is not proof that a port is closed.
* The scan is one port only and does not identify the service.
* The /24 limit and the 254-address map are unchanged.
* Native Windows GUI, DPI and real-network acceptance remain pending.
