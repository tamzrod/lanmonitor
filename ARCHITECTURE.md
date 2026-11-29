# LAN Monitor V4 architecture and learning notebook

This document describes how Version 4 is put together, why each decision was
taken, what was measured, and what is still unverified. It is the architecture
reference for reviewers; [ADAPTIVE.md](ADAPTIVE.md) covers the monitoring
behaviour in detail and [VERSION-4.md](VERSION-4.md) is the release-candidate
report.

## Layers

| File | Responsibility | Platform |
| --- | --- | --- |
| `netmap.go` | CIDR parsing, network/broadcast arithmetic, host index to address to canvas slot mapping | all |
| `subnet.go` | Model: host records, counts, commit and session handling, snapshots | all |
| `engine.go` | Bounded worker pool, request-rate limiter, cancellation, "at most one request per address" | all |
| `ping_windows.go` | Real probe: one reusable `IcmpCreateFile` handle per worker, `IcmpSendEcho` per address, IPv4 only | Windows |
| `ping_other.go` | Unsupported-platform probe so the model and engine stay testable | all |
| `scan.go` | Discovery cycle: stats, terminal results, viewport hints | all |
| `scanorder.go` | Bit-reversal interlaced order and the weighted viewport queue | all |
| `monitor.go` | Monitoring rounds over promoted hosts | all |
| `canvas.go` | Camera: zoom, pan, clamp, fit, visible-range and level-of-detail arithmetic | all |
| `minimap.go` | Minimap geometry, block aggregation, viewport rectangle | all |
| `render_windows.go` | GDI painting, double buffer, DIB fast paths, per-row repaint | Windows |
| `window_windows.go` | Window class, message loop, input, DPI and full-screen handling | Windows |
| `ui_windows.go` | Toolbar controls, combo box, config fields, status rows | Windows |
| `win32_windows.go` | Win32 bindings, constants, structs, dialogs, help text | Windows |

Everything except the Win32 bindings and the real probe is plain Go with no
build tags, so the interesting logic is unit-tested on Linux and Windows CI.

## Network input

The editable ComboBox is pending input; the committed subnet in `subnetModel` is
the only source of truth for the scan, the monitor rounds, the hover status and
the context menu. Two events commit the field:

* Selecting a list entry. `CBN_SELENDOK` captures the entry's CIDR from the list
  (not from the transient edit text) and the posted `wmComboCommit` applies it.
* Pressing Enter. A `CBS_DROPDOWN` ComboBox gives the keyboard to its child edit
  control, so the main window never receives the key. The edit control is
  subclassed and Enter with the list closed becomes a posted `wmComboSubmit`,
  which reads and commits the typed text. A `CBN_SELENDOK` without a list
  selection is treated as the same submit.

`submitTypedSubnet` reuses the normal commit path: resolve the text against the
detected-network labels, parse and normalise it to the network address, and
apply the result. A change cancels in-flight rounds, discards the last scan
summary, allocates a fresh host map, increments the session (so older results
can never write into the new map), refreshes the counters and fits the canvas.
Enter never starts a scan or monitoring. Invalid or unsupported text returns the
parse error to the status line and leaves the committed subnet, its map and the
camera untouched.

## Coordinate systems

Three spaces, one mapping:

1. **Host index** `1..usable`. Index `i` is the `i`-th address after the
   network address. Only the network and broadcast addresses of the committed
   subnet are excluded, so `10.0.1.0` is a normal host inside `10.0.0.0/16`.
2. **Canvas slot.** Slot `i-1`, laid out row-major on a fixed square grid of
   `ceil(sqrt(address count))` cells per side: 16x16 for `/24`, 23x23 for `/23`,
   32x32 for `/22`, 46x46 for `/21`, 64x64 for `/20`, 91x91 for `/19`, 128x128
   for `/18`, 182x182 for `/17` and 256x256 for `/16`. Cells past the last
   usable address are blank and reject hit tests. Row-major order is what makes
   a rectangular viewport map to one contiguous index range and lets the model
   copy it under a single lock.
3. **World units.** 96-DPI logical units, 28x28 per cell with a 26x26 fill, so
   the defragmenter grid keeps a square cell and an even gap on both axes. The
   grid is fixed: window size, DPI, zoom and pan only move the camera.

The camera holds `zoom`, `dpi`, `originX/Y` and the client `area`. Device pixels
are `(world - origin) * zoom * dpi + area.X`. `setArea` keeps the world point at
the viewport centre fixed, so resizing preserves the centre; `clamp` centres a
map that fits and edge-locks a map that does not, which is what makes fit and
zoom-at-cursor stable.

Level of detail is chosen from the cell size in device pixels
(`detailLevelFor`): full label at 24x(font+3), abbreviated at 16x9, colour at
3x3, heat at 1x1, and aggregated blocks below that. Text is only requested when
the cell is large enough for it, so no unreadable or clipped label is drawn.

`fit` takes the smaller of the horizontal and vertical scales and centres the
map, so a square map is never stretched inside a rectangular viewport. The
minimap is square too: it is the same logical grid scaled to `min(client side,
168 px)` with one square pixel per minimap cell, so it can only be a scaled copy
of the canvas, never an independently arranged grid.

## Painting

* One window, zero native controls on the canvas. Cells are GDI rectangles drawn
  inside the `BeginPaint` clip.
* A compatible-bitmap double buffer is blitted only for the clip rectangle. The
  bitmap is created from the window (or screen) DC, never from a memory DC: a
  memory DC's default bitmap is 1-bit, so the buffer would be monochrome and
  every solid fill would be dithered black and white. The depth is checked with
  `GetObjectW`, and below 8 bits painting goes straight to the window DC.
* Subpixel and minimap views are 32-bit top-down DIB sections filled through
  `unsafe.Slice` and copied with a single `BitBlt`, which is far cheaper than
  tens of thousands of `FillRect` calls.
* Probe results only mark a canvas row dirty. The 100 ms UI timer flushes the
  dirty rows, so a 250 result/s sweep paints ten times a second instead of 250
  times, and a fast local network cannot drive an unbounded repaint loop.
* Painting is skipped while the window is minimised; the timers keep running and
  the counters catch up on restore.

## Discovery

Order: slots are visited in bit-reversed Morton order over the square grid, then
mapped back to host indexes. Consecutive probes therefore land in distant corners
of the subnet and the map fills in like an interlaced image. Only /16, /18, /20,
/22 and /24 have a power-of-two side, so Morton codes that fall outside the grid
are skipped; the filtered sequence is still a bijection over the real cells,
which keeps the scan order deterministic, complete and duplicate-free for every
supported prefix (tests check `/16`..`/24`).

Scheduling: `discoveryQueue` holds the interlaced order plus a small viewport
queue. `Hint` adds visible addresses that are neither claimed nor already
pending, ordered by their interlaced rank. `Next` serves at most
`viewportBurst` (8) pending addresses before one background address, then
reloads the burst. This is weighted round-robin, not a priority queue: the visible area
ahead of the cursor fills first, the rest of the subnet keeps moving, and nothing
can starve. A moved viewport only adds pending work; it never restarts the cycle
or resets the counters.

Engine: `probeEngine` owns a fixed set of `pinger`s (one per worker), a
rate limiter and a `sync.Map` of in-flight addresses. Workers are created once
per cycle, are bounded by `cfg.Concurrency`, and exit when the queue is drained,
the context is cancelled, or a probe fails to start. Results are delivered as
they complete; the completed counter is incremented only at a terminal result
(reply, no answer, or local error), never at dispatch.

Errors: a local ICMP or handle error is reported as `stateError` and is not
treated as a miss or a reply. It cannot promote or demote a device and cannot
end a discovery cycle.

## Monitoring

Unchanged from Version 2 apart from the engine underneath: only promoted hosts
are probed, at `activeIntervalMS`, with bounded concurrency and at most one
request per device. Rounds are skipped, never queued, if the previous round is
still running, so pending work cannot accumulate. Viewport, zoom and window size
have no influence on which hosts are probed or how often.

## Measurements

All numbers below were produced on the development machine
(AMD EPYC 9B14 container, 4 vCPU, Linux, Go 1.24) unless stated otherwise. They
are **simulated** engine measurements, not measurements of a real Windows GUI or
of a real network.

| Measurement | Value | How |
| --- | --- | --- |
| Portable executable, V4 | 2,520,576 bytes (2.40 MiB) | `GOOS=windows go build -trimpath -ldflags="-s -w -H windowsgui"` |
| Portable executable, V3 | 2,379,264 bytes (2.27 MiB) | same flags, `main` at `de488aa` |
| Executable growth | +141,312 bytes (+5.9 %) | comparison of the two builds |
| V4 SHA256 | see [VERSION-4.md](VERSION-4.md); rebuilds are not bit-identical across toolchains | `sha256sum` |
| Host test suite | 140 tests and subtests pass in 10.3 s | `go test ./...` |
| Race detector | pass, 13.8 s | `go test -race ./...` |
| Simulated `/16` sweep, unlimited rate, 512 workers, 50 ms simulated RTT | 54.6 ms, 8.8 MB allocated, 5,226 allocations | `go test -run XXX -bench BenchmarkSimulatedScan16 -benchtime=1x -benchmem .` |
| Request-rate limiter | 254 probes at 100 req/s took at least 2.0 s | `TestScanRateIsBounded` |
| `/16` at the default 250 req/s | about 262 s, dispatch-bound (65,534 / 250) | arithmetic, not measured end to end |
| `/24` at the default 250 req/s | about 1.0 s | arithmetic; the same limiter test bounds it |
| Model memory for `/16` | about 1 MB of host records (16 bytes each) | `TestHostRecordStaysSmall` |
| Discovery order | 65,534 unique addresses per `/16` cycle | `TestScanOrderIsPermutation`, `TestDiscoveryCoversFullSubnet` |

Not measured: Windows GUI CPU and memory, real-network sweep duration and
request rate, behaviour behind a firewall that rate-limits ICMP, and DPI
behaviour on real multi-monitor hardware. Those require an authorised network
and a Windows host; see the outstanding field tests in
[VERSION-4.md](VERSION-4.md).

## Learning notebook

Notes collected while building V4, in the order they mattered.

1. **Do not build a control per address.** Version 3 got away with 256 static
   hit-test rectangles because a `/24` always fits. A `/16` is 65,536 cells;
   reflecting that into 65,536 child windows would cost memory, message routing
   and layout time. One window plus an inverse transform is both faster and
   simpler.
2. **Row-major indexing is a feature.** It makes the visible rectangle one
   contiguous host range, so a repaint takes a single `RLock` and one copy. Any
   other layout would need per-cell locking or a chunked snapshot.
3. **Interlacing wants a square grid.** Bit-reversal over `cols * rows` only
   stays interlaced when both dimensions are powers of two. Deriving a square
   grid from the prefix (16, 32, 64, 128, 256) keeps the property for every
   supported CIDR, and the tests pin it.
4. **Viewport hints are a queue, not a priority.** A strict priority queue would
   let continuous panning starve the background sweep. A burst quota (eight
   visible, one background) gives the visible area a real advantage while
   guaranteeing progress elsewhere.
5. **Count at completion, not at dispatch.** The first counter implementation
   counted dispatched probes and produced a progress line that was ahead of the
   results. Moving the increment to the terminal result also made cancellation
   and error accounting honest.
6. **Coalesce paints, do not deduplicate results.** Marking rows dirty and
   letting the timer flush is a handful of lines; per-cell invalidation was
   thousands of `InvalidateRect` calls per second on a `/16`.
7. **A local error is not a network answer.** Treating "could not create ICMP
   handle" as a miss demoted healthy devices when the process hit a resource
   limit. Errors are now a separate state that changes nothing.
8. **Optimise the representation before the algorithm.** Shrinking
   `hostRecord` from 32 to 16 bytes halved the `/16` map to about 1 MB, which
   matters more for the "lightweight" promise than any scan micro-optimisation.
9. **A memory DC's default bitmap is monochrome.** `CreateCompatibleBitmap`
   copies the format of the DC it is handed, and `CreateCompatibleDC(NULL)`
   starts with a 1x1 1-bit bitmap. Creating the back buffer from it turned every
   solid brush fill into a black-and-white halftone, which is exactly the
   checkerboard the first Windows field test reported. The bitmap must come from
   a colour DC, and the depth is now asserted at runtime and in a test.
10. **Test with the race detector early.** The viewport hint arrives on the UI
   thread while the engine dispatches from its own goroutine; the queue needed a
   mutex, and the tests found it before a user could.
11. **"Square-ish" is not square.** Deriving the grid from the prefix with
   `rows = 1 << (hostBits/2)` produced 32x16 for `/23` and 64x32 for `/21`; cells
   were not square, and the minimap had to be stretched to fit. `ceil(sqrt(slots))`
   was the simple fix, but it costs two things: unused slots in the last row, and
   a Morton order that no longer covers a power-of-two square. The first is
   handled by rejecting hit tests on blank slots; the second by filtering codes
   that land outside the grid, which keeps the order a bijection.
12. **Verify the invalidation transform, not just the paint transform.** The
   row-dirty logic used `row * cellHeight` and assumed the map started at the
   canvas origin. Once the map is centred the origin is negative, and the wrong
   strip was repainted. A repaint bug can look like "results do not appear" even
   when every result arrives; derive the dirty rectangle from the same
   `worldToDevice` used to draw.
13. **A ComboBox keeps the keyboard from its parent.** A `CBS_DROPDOWN` ComboBox
   gives key messages to its child edit control, so dispatching `WM_KEYDOWN` in
   the main window never sees Enter. Subclassing the edit with
   `SetWindowLongPtrW(GWLP_WNDPROC)` and forwarding through `CallWindowProcW`
   is the small, dependency-free fix; the commit itself is posted, so the edit
   control finishes its own key handling first.
14. **Enter should apply, not start work.** Applying a typed subnet is a state
   change, not an action. The handler commits, rebuilds the grid, clears the old
   results and fits the canvas, then leaves the scan button to the user. That
   mirrors the rule that the program never scans on startup.
15. **A bitmap has its own coordinate space.** The minimap is a `W x H` DIB
   blitted at `(X, Y)`. Its tiles must be computed in bitmap coordinates
   (`pixelRectLocal`, origin 0,0, clamped to the bitmap) before filling;
   `pixelRect` adds `(X, Y)` only for hit tests and the border. Indexing the
   buffer with client coordinates wrote `(Y+mr)*W + X+mc` and panicked on the
   first paint of any subnet that shows a minimap - the crash that looked like
   an Enter regression after `5d57051`. Because the fill loop lived in a
   Windows-only function, no host test could reach it; it is now the
   cross-platform `fillMinimapPixels`, so the geometry is tested off Windows.
16. **Blame the newest code last, but a UI gesture is not a code path.** The
   field report named Enter; the panic was in the paint that Enter made
   reachable. Reproducing the shipped GUI build on a synthetic display (Wine 10
   plus Xvfb) turned a vague "closes immediately" into a stack trace in
   minutes, and `LANMONITOR_DIAG=1` now leaves the same trace behind on a real
   Windows machine.

## Known limitations

* The aggregated (subpixel) view rebuilds its device-sized bitmap on each
  coalesced repaint. At ten paints per second this is bounded but not
  incremental; a `/16` in aggregate view is the heaviest paint path.
* The canvas draws with GDI, so a very large window on a 200 % display means a
  larger compatible bitmap; memory grows with client area, not with address
  count.
* IPv4 only, ICMP only, no ARP or MAC discovery, no history, no export.
* Minimap aggregation is per pixel: a single offline host inside a block is
  preserved, but two different non-healthy states in one pixel collapse to the
  higher-priority one.
* The minimap bitmap is refreshed at most every 300 ms, and on demand when the
  subnet, the geometry or the viewport changes. It is a full `W x H` rewrite,
  not an incremental one; the cost is bounded by 168x168 words for a `/16`.
* Unicode is not used for anything but the existing UI text; host labels are
  numeric.
