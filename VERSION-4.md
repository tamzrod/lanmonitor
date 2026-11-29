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
| Variable CIDR | `/16` to `/24`, exact network/broadcast exclusion, fixed square grid of `ceil(sqrt(addresses))` cells per side, `/24` unchanged |
| Scalable ping engine | Bounded worker pool, shared ICMP handles, rate limiter, cancellation, no per-address processes |
| Progressive viewport-first discovery | Bit-reversed interlaced order plus weighted viewport bursts (8 visible : 1 background) |
| Separate scan and monitoring behaviour | Independent scan and monitor lines, terminal-result counters, cancellation that keeps results |
| Integration, regression, performance testing | see sections 3 and 4 |
| Documentation and learning notebook | `README.md`, `CHANGELOG.md`, `ARCHITECTURE.md`, `ADAPTIVE.md`, `BUILD.md`, this report |
| V4 candidate build | `lanmonitor-v4.exe`, 2,520,576 bytes, SHA256 `b50f3b86…520d4d` |

## 3. Automated tests and checks

Run on the development host (Linux, Go 1.24). Commands are exactly as run.

| Check | Command | Result |
| --- | --- | --- |
| Host tests | `go test ./...` | pass, 140 tests and subtests, 10.3 s |
| Race detector | `go test -race ./...` | pass, 13.8 s |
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
| Portable executable | 2,379,264 bytes | 2,520,576 bytes (+5.9 %) |
| Build flags | `-trimpath -ldflags="-s -w -H windowsgui"` | same |
| SHA256 | `2524a2cb…46271b` | `b50f3b86…520d4d` (two builds of this source were identical) |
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

## 7. Field-test correction (after `44e6367`)

The first Windows field test found a rendering regression: a `/24` sweep
completed 254/254 in about one second with 11 responding devices, but every cell
was a black-and-white dithered checkerboard and no green cell appeared.

**Root cause.** `gdiBuffer.ensure` created the double buffer with
`CreateCompatibleBitmap(dc, w, h)` where `dc` came from
`CreateCompatibleDC(NULL)`. `CreateCompatibleBitmap` copies the format of the DC
it is given, and the default bitmap of a memory DC is 1x1 **1-bit monochrome**.
The back buffer was therefore monochrome, and GDI converted every solid brush
fill to a black-and-white halftone, which is the checkerboard that was observed.
The Version 3 renderer painted straight into the window DC and never hit this.

**Fix.** The bitmap is now created from a colour DC — the window DC, falling back
to the screen DC — and its depth is read back with `GetObjectW`. If the depth is
ever below 8 bits, painting falls back to the window DC instead of using the
buffer. The minimap and aggregated DIB paths were already 32-bit and are
unchanged except for the now-colour destination.

**Palette.** Unchanged and identical to Version 3: responding `#00459520`
(solid green), no response `#00606060` (dark grey), lost `#004040D0` (red),
suspect `#000099DD` (orange), not scanned `#00AAAAAA` (light grey). Version 4
adds in-progress (blue) and local-error (purple). A test pins the five Version 3
values so they cannot drift.

**Tests added.**
`TestStatePaletteMatchesVersion3` (exact V3 COLORREFs and palette ordering),
`TestDIBColorFromColorref` (COLORREF to 32-bit DIB encoding, Windows),
`TestBackBufferIsColour` (creates the buffer, asserts `depth >= 8`, fills green,
grey and unscanned and reads the pixels back with `GetPixel`, Windows),
`TestMinimapDIBIsColourDeep` (DIB section depth and pixel read-back, Windows),
`TestBackBufferBitmapComesFromColourDC` (source-level guard against creating the
buffer from a memory DC), and an ABI size check for the new `BITMAP` struct.

The scanning engine, discovery order, monitoring and subnet code were not
modified.

Candidate after the correction: `lanmonitor-v4.exe`, 2,515,968 bytes, SHA256
`23808715…0ca63d`. Automated checks: `gofmt`, host and Windows `go vet`, 135 host
tests, race detector, Windows test compile, cross-build and PE verification all
pass. A second Windows field test is still required to confirm the visual result;
this environment has no Windows runtime or Wine.

## 8. Square mapping and defragmenter style (after `0a20353`)

A second correction aligned the visual layout with the specification. The
rendering fix from `0a20353` is untouched.

**Square logical canvas.** `/23`, `/21`, `/19` and `/17` previously used the
nearest power-of-two rectangle (32x16, 64x32, 64x128, 128x256). Every supported
size now uses `gridSide = ceil(sqrt(totalAddressCount))`:

| CIDR | Slots | Grid | CIDR | Slots | Grid |
| --- | ---: | --- | --- | ---: | --- |
| /24 | 256 | 16x16 | /20 | 4,096 | 64x64 |
| /23 | 512 | 23x23 | /19 | 8,192 | 91x91 |
| /22 | 1,024 | 32x32 | /18 | 16,384 | 128x128 |
| /21 | 2,048 | 46x46 | /17 | 32,768 | 182x182 |
|  |  |  | /16 | 65,536 | 256x256 |

Hosts stay sequential: usable host `i` is slot `i-1`, filled left to right and
top to bottom, and only the configured subnet's network and broadcast addresses
are excluded. Slots past the last usable host are blank and reject hit tests, so
they cannot open the context menu.

**Defragmenter style.** The cell pitch is a square 28x28 logical units with a
26x26 fill, giving an even 2-unit gap on both axes at every zoom and DPI scale.
The Version 3 palette is unchanged; the V4 in-progress and local-error colours
remain. Labels appear only when the cell can hold them (24 px wide and the font
height plus 3 px tall).

**Square minimap.** The minimap is now square and is a direct scaled copy of the
canvas: `min(client side / 2, 168 px)` on each side, one square minimap pixel per
block, anchored bottom-right. It uses the same cell order and colours, and its
viewport frame is computed from the visible cell range. It hides when the whole
map is readable and never stretches.

**Fit and resize.** `fit` takes the smaller horizontal/vertical scale and centres
the map, so a square map inside a rectangular window is never stretched. Zoom,
pan, resize and DPI changes only move the camera.

**Incidental fix.** Row invalidation in `main_windows.go` used the raw row offset
rather than the camera transform, so a centred map repainted the wrong strip
during a sweep. It now uses `worldToDevice`.

**Tests added:** `TestSpecUsableCounts` (grid table), `TestSpecSequentialCellMapping`,
`TestCanvasCellsAreSquare`, `TestCanvasWorldIsSquare`,
`TestCanvasMappingStableAcrossResizeAndDPI`, `TestCanvasUnusedSlotsAreNotInteractive`,
`TestCanvasFitPreservesSquareAspect`, `TestMinimapIsSquare`,
`TestMinimapMatchesCanvasCells`, `TestMinimapViewportMatchesVisibleCells`. The
GDI colour-buffer, palette, scan-order, engine and monitoring tests are
unchanged and still pass.

Nothing in the ping engine, scheduling, monitoring cadence, promotion/demotion
or cancellation was modified.

Candidate after this correction: `lanmonitor-v4.exe`, 2,515,968 bytes, SHA256
`23808715…0ca63d`, 135 host tests. Windows runtime acceptance is still
outstanding.

## 9. Manual CIDR entry from the edit field (after `8b7bc34`)

The third Windows field test passed for rendering and for the /24 scan
(254/254, 7 responding, 247 no response, 1 s). It found one input defect:
typing a CIDR in the editable ComboBox and pressing Enter did nothing.

**Cause.** A `CBS_DROPDOWN` ComboBox gives the keyboard to its child edit
control, so the main window never sees the Enter key. The only Enter-driven
notification that reaches the parent is `CBN_SELENDOK`, and for typed text that
notification carries no list selection, so the old handler had nothing to commit
and restored the previous text.

**Correction.** The edit field's window procedure is subclassed with
`SetWindowLongPtrW(GWLP_WNDPROC)` and `CallWindowProcW`. Enter with the list
closed is posted as `wmComboSubmit` and the key is swallowed; Enter with the list
open keeps the native handling so the highlighted entry still commits through
`CBN_SELENDOK`. A `CBN_SELENDOK` with no list selection now posts
`wmComboSubmit` instead of restoring the old text, which covers the same case on
any Windows version that reports it that way.

`submitTypedSubnet` reuses the existing commit path: the edit text is resolved
against the detected-network labels, validated by `parseSpec`, normalised to its
network address and committed. A change rebuilds the logical grid through
`applySubnetChange`, which cancels the running scan and monitor round, drops the
last-scan summary, allocates a fresh host map for the new subnet and increments
the session, so results from the previous network are rejected. The address
counter is refreshed by `updateMetrics`. The new canvas is then fitted with
`fitView`, which also refreshes the minimap geometry and visibility.

Rejected text returns the parse error in the status line and leaves the
committed network, its map, the camera and the minimap untouched. Enter never
starts a scan or monitoring; the status line reads `Selected <cidr> - press
Scan`.

**Tests added:** `TestManualCIDREntryAppliesEveryPrefix` (typed /16 to /24 with
host bits and padding, normalisation, grid, fresh map, old-session rejection,
repeat Enter is a no-op), `TestManualCIDREntryRejectsWithoutLosingNetwork`
(invalid and unsupported text cannot destroy the network, session or map for any
prefix), `TestManualEntryFitsAndUpdatesMinimapForEveryPrefix` (the setSpec+fit
pipeline leaves the whole network visible and the minimap correct),
`TestComboEditRoutesEnterToTypedCommit` and
`TestManualSubmitDoesNotStartWork` (source-level guards for the subclass wiring
and for "Enter applies only"). Existing subnet, scan-order, engine, monitoring,
rendering and canvas tests are unchanged and still pass.

Nothing in the ping engine, discovery order, scheduling, monitoring cadence,
promotion/demotion or cancellation was modified.

Candidate after this correction: `lanmonitor-v4.exe`, 2,515,968 bytes, SHA256
`23808715…0ca63d`, 135 host tests. `gofmt`, host and Windows `go vet`, the race
detector, the Windows test compile, the cross-build and PE verification pass. A
Windows field test of Enter on every prefix is still required.

## 10. Enter crash after `5d57051` (minimap out of bounds)

The fourth Windows field test reported that changing the CIDR by hand and
pressing Enter made the application disappear at once. The Enter fix from
`5d57051` was the obvious suspect. It was not the cause.

**The Enter path is sound.** The edit subclass uses `syscall.NewCallback`, whose
`(hwnd, msg, wParam, lParam uintptr) uintptr` signature matches the uintptr-based
`call` helper used everywhere else, and the callback word is a package-level
variable, so it stays live for the life of the process. The previous procedure is
stored before any message can reach the subclass. The crash report, once the
build was run on a display, was a Go panic in painting, not a bad call.

**Reproduction.** The shipped GUI build was run under Wine 10 on a synthetic X
display (Xvfb plus openbox). Typing `10.0.0.0/16` into the edit field and pressing
Enter produced:

```
panic: runtime error: index out of range [70142] with length 28224
drawMinimap -> drawScene -> paintWindow -> windowProc
```

**Root cause.** `drawMinimap` fills the minimap's own `W x H` DIB. The fill loop
took its rectangle from `pixelRect`, which returns *client* coordinates: the
minimap origin `(mm.X, mm.Y)` plus the block offset. Indexing the bitmap buffer
with `(mm.Y+mr)*mm.W + mm.X+mc` therefore wrote far past the end of a buffer that
is only `mm.W*mm.H` words, and the first write panicked. Commit `5d57051` made
subnets larger than a `/24` reachable from the edit field; a `/24` hides the
minimap, so until then the branch had never run on a window that had one. Any
subnet from `/16` to `/19` in a normal-sized window would have crashed the moment
it was applied, by Enter, by the dropdown or by any later code path.

**Why the tests missed it.** The fill loop lived inside a Windows-only function,
so `go test` on Linux could not reach it, and the Windows-only minimap test
covered the DIB plumbing rather than the fill geometry. The cross-platform
geometry tests checked only that a *client* rectangle stays inside the canvas.

**Fix.**

* `pixelRectLocal` returns the minimap tile rectangle in bitmap coordinates,
  clamped to the bitmap, and `pixelRect` adds the origin for hit tests and the
  border.
* The fill moved into the cross-platform `fillMinimapPixels`, which whites the
  bitmap, rejects a buffer whose length does not match `W*H`, and refuses
  rectangles it cannot clamp. `dibColor` moved next to it for the same reason.
* `drawMinimap` calls that function; if it ever refuses, the overlay is not
  painted instead of the process ending.

**Regression evidence.** `TestFillMinimapPixelsStaysInsideTheBitmap` seeds a
`/16` with an offline host, fills the real minimap bitmap and asserts that the
offline pixel is inside it and that every tile covers the bitmap exactly once.
Restoring the client-coordinate indexing by hand makes it fail with the field
signature, `index out of range [70142] with length 28224`; the fix was restored
and the test passed. `TestMinimapBitmapTilesCoverTheBitmap` (tile coverage for
every supported size), `TestFillMinimapPixelsRejectsBadBuffers` (a short, a long
and a nil buffer are refused) and `TestSubnetChangeRendersEveryPrefix` (applying
each prefix paints a complete scene, fits the network and builds a valid minimap)
were added with it.

**Rejected text.** A rejected entry stays in the edit field so it can be
corrected in place; the status line carries the parse error, and the committed
network, its colours, the camera, the counters and the minimap are unchanged,
because **Scan** and the context menu use the committed subnet, not the box.

**Diagnostic tracing.** `LANMONITOR_DIAG=1` now writes a stderr trace of the
Enter key, the posted submit message, the typed and resolved text, the commit
result, the subnet change with grid and usable count, the fit, and the minimap
fill. A windowed executable has no console, but `lanmonitor-v4.exe 2> diag.txt`
gives it a real handle. The trace costs 4,608 bytes in the release build
(+0.18 %); `BUILD.md` documents it together with an unoptimised diagnostic build.

**Wine acceptance run.** Enter applied `/16`, `/23` and `/24`, invalid text was
rejected with the network kept, a `/16` sweep showed interlaced progress and was
stopped without losing its counters, a subnet change mid-sweep cleared the map
and cancelled the sweep, a resize during a sweep rescaled canvas and minimap, and
minimise/restore, F11 and the minimum window size all behaved. No panic occurred.
Wine has no working ICMP here (every probe is a local error), so this run says
nothing about responding devices, promotion or demotion; a real Windows field test
of Enter on every prefix is still required.

**Candidate.** `lanmonitor-v4.exe`, 2,520,576 bytes (2.40 MiB), SHA256
`b50f3b867e66822a984e492149a8c79c714cb4b64b116d69ffae3ad645520d4d`. The size and
checksum references in sections 8 and 9 describe the builds made before this
correction. 140 host tests pass in 10.3 s, the race detector passes in 13.8 s, the
Windows test compile, `gofmt`, host and Windows `go vet`, the cross-build and the
PE/icon verification pass, and two builds of the same source produce the same
checksum.

Nothing in the ping engine, discovery order, scheduling, monitoring cadence,
promotion/demotion or cancellation was modified.

## 11. Status

**AWAITING_HUMAN_APPROVAL**

* Candidate: `lanmonitor-v4.exe`, built from branch `v4`, 2,520,576 bytes,
  SHA256 `b50f3b867e66822a984e492149a8c79c714cb4b64b116d69ffae3ad645520d4d`.
* Not merged into `main`, no tag, no GitHub release, no `SHA256SUMS.txt`
  publication, no self-approval.
* Version 3 remains the published release and is unchanged.
