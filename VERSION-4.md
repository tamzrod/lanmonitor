# LANMONITOR-004 — Version 4 candidate report

Operation CWAL, branch `v4`. This is the verification report for the Version 4
candidate. It is written for human review. Nothing here has been merged,
released or self-approved, and no release was published from this branch.

## 1. Baseline and repository

* Branch `main` at `de488aa` (*Improve README discoverability for portable LAN
  and OT monitoring*) is the Version 3 release source; it still builds and its
  test suite passes (verified by building it in a separate worktree).
* Version 3 features are preserved: About dialog with icon, quote and donation
  QR codes, the right-click client menu with HTTP/HTTPS/SSH/Telnet/RDP/SMB/Custom
  port/Continuous ping/Copy IP, the editable network ComboBox with auto-detected
  `/24` networks, `Refresh`, and adaptive monitoring (promotion on discovery
  reply, demotion after two consecutive discovery misses, active polls that never
  demote).
* Work happens on `v4`. No automatic scan at startup, monitoring off by
  default, and no new external runtime dependency.
* Versioning is the integer 4 (window title `LAN Monitor — Version 4`, artifact
  `lanmonitor-v4.exe`).

## 2. What changed

Stages were implemented and verified in the requested order.

| Stage | Result |
| --- | --- |
| Baseline inspection and regression tests | V3 built and tested from `main`; V3 behaviours pinned by existing and new tests |
| Resizable window and native controls | WS_OVERLAPPEDWINDOW with sizing, minimise/maximise/restore, `WM_GETMINMAXINFO` minimum size, F11 full screen |
| DPI-aware responsive rendering | Per-monitor v2 awareness, `WM_DPICHANGED` handling, layout in 96-DPI units, canvas camera in world units |
| Virtual canvas, zoom and pan | `canvas.go`: stable world coordinates, wheel zoom at the pointer, drag panning, fit, centre/zoom preserved across resize |
| Adaptive LOD and minimap | Five detail levels from the device cell size; minimap with viewport frame, drag navigation and auto-hide |
| Variable CIDR | `/16` to `/24`, exact network/broadcast exclusion, square grid derived from the prefix, `/24` unchanged |
| Scalable ping engine | Bounded worker pool, shared ICMP handles, rate limiter, cancellation, no per-address processes |
| Progressive viewport-first discovery | Bit-reversed interlaced order plus weighted viewport bursts (8 visible : 1 background) |
| Separate scan and monitoring behaviour | Independent scan and monitor lines, terminal-result counters, cancellation that keeps results |
| Integration, regression, performance testing | see sections 3 and 4 |
| Documentation and learning notebook | `README.md`, `CHANGELOG.md`, `ARCHITECTURE.md`, `ADAPTIVE.md`, `BUILD.md`, this report |
| V4 candidate build | `lanmonitor-v4.exe`, 2,511,872 bytes |

## 3. Automated tests and checks

Run on the development host (Linux, Go 1.24). Commands are exactly as run.

| Check | Command | Result |
| --- | --- | --- |
| Host tests | `go test ./...` | pass, 119 tests and subtests, 10.3 s |
| Race detector | `go test -race ./...` | pass, 13.7 s |
| Host vet | `go vet ./...` | pass |
| Windows vet | `GOOS=windows GOARCH=amd64 go vet ./...` | pass |
| Windows test compile | `GOOS=windows GOARCH=amd64 go test -c -o /dev/null .` | pass |
| Windows build | `GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H windowsgui" -o lanmonitor-v4.exe .` | pass |
| Formatting | `gofmt -l *.go` | no output |

Coverage of the requested test list:

* **Window and rendering** — camera arithmetic (zoom at cursor, pan, clamps,
  fit, centre preserved across area changes), level-of-detail thresholds,
  visible-cell and contiguous index ranges, minimap geometry, aggregation
  priority and auto-hide, address-to-slot mapping for every supported prefix.
  Window messages, DPI changes and real multi-monitor behaviour cannot be driven
  from the Linux host; they are on the Windows acceptance checklist.
* **Discovery** — every supported CIDR size, network/broadcast exclusion
  (`10.0.1.0` and `10.0.1.255` inside a `/16`), complete coverage, no duplicate
  dispatch, accurate progress counters (completed only at a terminal result),
  viewport movement during a sweep, background completion, cancellation,
  restart, local ping errors and unresponsive hosts, all against a simulated
  network.
* **Monitoring** — promotion, demotion after two discovery misses, active-miss
  behaviour, cancellation that preserves state, round scheduling and the monitor
  line format.
* **Race conditions** — the discovery queue is exercised concurrently by the UI
  thread (viewport hints) and the engine goroutine; the race detector is clean.

## 4. Performance and size

Simulated measurements only. No packet was sent and no Windows GUI was run in
this environment.

| Measurement | V3 | V4 |
| --- | --- | --- |
| Portable executable | 2,379,264 bytes | 2,511,872 bytes (+5.6 %) |
| Build flags | `-trimpath -ldflags="-s -w -H windowsgui"` | same |
| SHA256 | `2524a2cb…46271b` | `aa9daea8…66e5ac7` (rebuilds are not bit-identical across toolchains) |
| Simulated `/16` sweep | not supported | 54.6 ms, 8.8 MB allocated, 5,226 allocations, 512 workers, unlimited rate |
| Rate limiter | n/a | 254 probes at 100 req/s took ≥ 2.0 s |
| `/16` at default 250 req/s | n/a | ≈ 262 s (arithmetic, dispatch-bound) |
| Model memory `/16` | n/a | ≈ 1 MB host records, 16 bytes per record |

Repainting during a sweep is driven by a 100 ms timer that flushes dirty canvas
rows: a `/16` cannot issue a repaint per result, and no painting happens while
the window is minimised. Network work continues while minimised.

## 5. Known limitations

* The aggregated (subpixel) view rebuilds a device-sized bitmap on each
  coalesced repaint. It is bounded at ten paints per second but not incremental.
* GDI painting means the compatible bitmap grows with client area, so a
  maximised window on a 200 % display uses more memory than the default window.
* IPv4 and ICMP only; no ARP/MAC, hostname, history, export or IPv6.
* Aggregated minimap pixels keep the highest-priority state, so two different
  non-healthy states in one pixel collapse to one colour.
* The request-rate defaults (250 req/s, 96 workers, 500 ms timeout) were chosen
  from the simulated runs and the rate limiter design, not from a real network
  benchmark. They are user-editable.

## 6. Outstanding field testing (requires Windows and an authorised network)

1. Minimise, maximise, restore, resize during an active scan and during
   monitoring; confirm the scan and monitor counters keep advancing and no
   device state resets.
2. 100 %, 125 %, 150 % and 200 % scaling, and dragging the window between
   monitors with different scaling; confirm the layout, cell text and minimap
   stay usable and the canvas centre is preserved.
3. F11 full screen and back, with the toolbar and status rows still reachable.
4. Wheel zoom at the pointer, drag pan, Fit, Home and double-click; confirm the
   IP under the pointer does not jump.
5. Minimap: drag navigation, auto-hide at `/24` and when fully zoomed out,
   offline devices still visible.
6. A real `/24` sweep and a real `/24` monitoring session: interval accuracy,
   promotion and demotion timing, hover and context menu on every state.
7. An authorised `/16` or `/19` sweep (or a lab VLAN) with Task Manager open:
   measured duration, CPU, working set, and GUI responsiveness.
8. Long-running monitoring (several hours): working set growth and clean
   shutdown with Stop and with the window closed mid-round.

Do not run `/16` or `/19` sweeps against production infrastructure. Prefer an
isolated lab or a simulated responder set.

## 7. Status

**AWAITING_HUMAN_APPROVAL**

* Candidate: `lanmonitor-v4.exe`, built from branch `v4`, 2,511,872 bytes.
* Not merged into `main`, no tag, no GitHub release, no `SHA256SUMS.txt`
  publication, no self-approval.
* Version 3 remains the published release and is unchanged.
