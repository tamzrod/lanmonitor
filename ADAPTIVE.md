# Adaptive monitoring

This document describes how LAN Monitor decides what to probe and when. It is
the reference for the acceptance checklist in [BUILD.md](BUILD.md).

## Two kinds of round

| Round | Started by | Targets | Period |
| --- | --- | --- | --- |
| Discovery | **Scan**, **Monitor mode**, or the discovery timer | every usable address of the committed subnet (254 for `/24`, 65,534 for `/16`) | 15 s while monitoring |
| Active | the active timer | promoted hosts only | 1 s while monitoring |

Monitoring is off at startup and stays off until **Monitor mode** is ticked. A
manual **Scan** runs a discovery round without enabling monitoring.

Enabling monitoring starts a discovery round immediately, then arms two Win32
timers: 15000 ms for discovery and 1000 ms for active rounds. Disabling
monitoring kills both timers.

## Promotion and demotion

Each address holds a small record: state, last round-trip time, whether it has
ever answered, whether it is promoted, and a count of consecutive discovery
misses.

```
discovery reply   -> promoted, misses = 0, state = Responding
discovery miss    -> misses++  (only while promoted)
                     misses >= 2  -> demoted, misses = 0, state = Lost response
                     misses == 1  -> state = Suspect
active reply      -> state = Responding, round-trip time updated
active miss       -> state = Suspect (promoted) or Lost response (seen before)
```

Consequences:

* Active misses never demote. A single dropped echo on a busy link must not stop
  the one-second polling that exists to detect exactly that kind of blip.
* Demotion is driven by discovery only, so a host needs two full sweeps (about
  30 seconds) to be dropped.
* A demoted host stays in every discovery sweep, so recovery needs no user
  action: the next sweep that reaches it promotes it again.
* A manual **Scan** promotes whatever answers, because it is a discovery round.

## Discovery order and viewport focus

Version 4 no longer walks the subnet in address order.

* Slots are visited in bit-reversed order over the square canvas grid. Each
  probe therefore lands in a distant part of the subnet, so the map fills in like
  an interlaced image instead of octet by octet. The order is a deterministic
  permutation and every usable address is covered exactly once per cycle.
* The visible part of the canvas is fed ahead of the background order: the UI
  posts its visible addresses as a *hint*, and the queue serves eight of them,
  then one background address, then reloads. This is weighted round-robin, not a
  priority queue. A moving viewport can only add pending work; it cannot starve
  the background sweep, restart the cycle or reset the counters.
* Addresses that are already claimed or already pending are ignored, so moving
  the viewport never duplicates a request.
* Results are applied and displayed as they complete; the scan line never waits
  for the whole cycle.

## Concurrency and rate

* A bounded worker pool, not one goroutine per address. Each worker owns one
  ICMP handle for the whole cycle, so a `/16` opens `Concurrency` handles, not
  65,534.
* `Concurrency` (default 96) bounds how many probes can be in flight.
  `RatePerSecond` (default 250) bounds how fast requests are dispatched; `0`
  means unlimited. `TimeoutMS` (default 500) bounds each wait.
* At most one request per address is in flight, enforced by a concurrent
  in-flight set (`sync.Map`), so a discovery round and a monitoring round can overlap without
  probing the same device twice.
* Only one discovery round runs at a time. If a sweep is requested while one is
  still draining, one additional sweep is queued and started when the running
  round finishes; further requests are folded into that single queued sweep.
* Active rounds are independent of discovery rounds and of each other: a slow
  probe does not hold up the one-second schedule beyond skipping a tick.
  Monitoring intervals do not depend on the viewport or the window size.
* The IP map is protected by one mutex; the UI reads a contiguous snapshot while
  painting.

## Scan versus monitoring display

The window has one line per operation, so the two are never conflated.

Scan line while running:

```
Scanning: 25,034 / 65,534 (38%) - 214 responding, 24,820 no response
```

Scan line when finished or cancelled:

```
Scan complete: 65,534 / 65,534 (100%) - 511 responding, 65,023 no response - 262.1 s
Scan stopped: 25,034 / 65,534 (38%) - 214 responding, 24,820 no response - 41.2 s - 40,500 left
```

The completed counter advances only when a probe reaches a terminal result: a
reply, a no-response timeout, or a local execution error. Dispatch is not
counted. A cancelled scan keeps every result it already collected.

Monitor line:

```
Monitor: off - 65,534 addresses
Monitor: 511 devices - 496 online, 15 offline - every 1000 ms
```

A local ICMP or handle error is shown as a local error, never as a device that
went offline, and never changes promotion or demotion.

## Cancellation

Every round captures the cancellation token that is current when it starts.

* **Stop**, unticking **Monitor mode** and closing the window close the current
  token, which cancels every round that is still draining.
* A cancelled round stops launching probes. Probes already inside
  `IcmpSendEcho` finish within their 500 ms timeout, so cancellation is bounded.
* The next round started afterwards receives a fresh token, which is why a round
  that is still draining cannot be resumed by a newer one.
* A cancelled round reports itself as cancelled, so the status line keeps
  "Stopped" instead of switching to "Scan complete".

## Stale results

Rounds carry two identifiers:

* a per-kind sequence number, so a completion message from a superseded round
  cannot clear the busy flag of the round that replaced it;
* the scan session from the authoritative subnet model. The session increases on
  every canonical subnet change, including A to B and back to A. A result from a
  round started before a change is discarded, even after the user returns to the
  same subnet.

When the canonical subnet changes, `applySubnetChange` closes the cancellation
token, invalidates both sequence numbers and clears the busy and queued flags.
The model clears the host map at the same time. A sweep already in flight stops
launching probes; probes already inside `IcmpSendEcho` finish within their
500 ms timeout and their results are dropped by the session check. The promoted
flag is re-checked under the model lock before a result is applied, so an address
that was demoted during the round is not updated by it.

## Status line

| Text | Meaning |
| --- | --- |
| `Scan: idle` | Startup state, nothing has been probed |
| `Scanning <subnet> ...` | A sweep is running |
| `Scan running - one more cycle queued` | **Scan** pressed during a sweep |
| `Scan complete: <n> / <total> ...` | Sweep finished |
| `Scan stopped: <n> / <total> ...` | Sweep cancelled; collected results kept |
| `Choose a subnet between /16 and /24 first` | Invalid or empty CIDR |
| `Monitoring - discovery complete, next sweep in 15 s` | Sweep finished, monitoring on |
| `Monitoring off` | **Monitor mode** unticked |
| `Stopped` | **Stop** pressed |
| `Network list refreshed - <n> network(s)` | **Refresh** rebuilt the adapter list |
| `No IPv4 networks detected - type a /16 to /24 manually` | No eligible adapter network was found |
| `Selected <subnet> - press Scan` | A dropdown entry was chosen while monitoring was off |
| `<subnet> \| Host <ip> \| <state> \| <rtt> \| Promoted` | Hover over a cell |

Hover text is only a report; it does not change monitoring state.

## Subnet changes

The committed subnet is the only value used by **Scan**, the discovery and
active timers, the hover status line and the context menu. The editable ComboBox
is input: its text is pending until an explicit action commits it. The committed
state lives in `subnet.go` and is independent of the transient ComboBox text.

Commit points:

* choosing a drop-down entry: the CIDR is captured from the list at
  `CBN_SELENDOK` and committed by a posted message; the edit text is never
  parsed for this path;
* **Scan**, **Monitor mode** and any context-menu command: the edit text, or a
  ComboBox label that maps back to its CIDR, is parsed and committed first;
* the 15 s discovery timer: a valid manually typed CIDR is committed before the
  sweep; invalid or partial text is ignored so monitoring continues on the
  committed subnet.

A successful commit of a different canonical subnet:

* increments the scan session;
* clears the host map;
* cancels rounds in flight and invalidates their completions and any queued
  sweep;
* rewrites the edit field with the canonical CIDR.

Committing the same canonical subnet is a no-op: the map, session and rounds are
kept. Selecting a network while monitoring starts a sweep immediately; selecting
one while monitoring is off only commits it and asks for **Scan**.

Cancelling the drop-down restores the pre-drop text unless a selection was
committed while the list was open. In that case the committed CIDR wins, so
cancelling can never restore the previous subnet. **Refresh** rebuilds the
adapter list without changing the committed subnet, the session or the host map;
it preserves pending text and maps a selected label back to its CIDR. **Stop** is
not required to change networks.

## Known behaviour worth knowing during acceptance

* A sweep is a burst of echo requests: 254 for a `/24`, 65,534 for a `/16`. The
  request rate is capped (250/s by default) and is user-editable, so the burst
  can be slowed on a fragile network. A `/16` at the default rate takes about
  262 seconds.
* Windows may suppress replies to a host that is in sleep, and firewalls may drop
  echo requests, so a demoted host is not necessarily offline.
* The first sweep after enabling monitoring starts immediately; the second starts
  15 seconds later, measured from the moment the timer was armed.
* No history, packet-loss statistics, MAC or hostname discovery, IPv6 or export.
