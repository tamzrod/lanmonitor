# Testing Modbus Scanner V1

## Test strategy

Development uses local simulated Modbus TCP servers only. No external device or
network service is required. The tests are ordinary Go tests in this module and
run on Linux, macOS or Windows.

Run:

```sh
go test ./...
go test -race ./...
GOOS=windows GOARCH=amd64 go vet ./...
GOOS=windows GOARCH=amd64 go test -c -o /dev/null .
```

## Simulated server

`testsupport_test.go` provides a local TCP server that can be configured per
test:

* normal FC01–04 responses with a register/bit map;
* Modbus exceptions;
* malformed MBAP protocol id, length, byte count and exception structure;
* mismatched transaction id, unit id and function code;
* fragmented responses written in pieces;
* coalesced or extra frames;
* truncated responses and abrupt disconnects;
* timeouts;
* busy and gateway exceptions;
* illegal-function fallback;
* sparse, contiguous and illegal address ranges.

The server records connections, requests and maximum concurrency so tests can
check reuse and worker bounds.

## Coverage

| Area | Tests |
| --- | --- |
| Protocol | request bytes, offset/count limits, MBAP length, protocol id, transaction/unit/FC validation, normal FC01–04 payloads, exceptions, gateway, malformed frames |
| Client | normal, exception, timeout, refusal, disconnect, fragmented, coalesced, truncated, busy, gateway, connection reuse, cancellation |
| Port scan | 502-first order, complete duplicate-free range, confirmed normal/exception/gateway, open non-Modbus, closed, filtered, cancellation |
| Unit scan | responding, ignored, exception-only, illegal-function fallback, gateway, concurrency bound |
| Register engine | contiguous, sparse, illegal isolation, no subdivision on timeout, busy retry, gateway, unsupported FC, budget, cancellation, terminal progress, interleaving |
| Mapping | index/offset inverse, 256×256 mapping, colours, fit, zoom anchor, pan clamp, hit tests, minimap viewport, colour buffer |
| UI helpers | IPv4/port/offset/count validation, command-line parsing, outcome formatting, companion argument construction |
| UI cancellation | TCP Test Stop, context cancellation, late-result rejection |
| UI layout | five default Unit ID rows, pane bounds, splitter hit testing, drag clamps, DPI scaling, square map/minimap |
| UI sorting | numeric port/unit, duration latency, status/detail order, direction toggle, selection identity, incoming result insertion |
| ABI | Win32 struct sizes and field offsets (Windows test compile) |

## Edge cases

* Standard port 502 and nonstandard ports.
* Non-Modbus TCP services.
* Normal, exception, malformed and mismatched responses.
* Fragmented, coalesced and truncated TCP.
* Timeout, refusal, disconnect, busy and gateway.
* Ignored unit IDs.
* Sparse and contiguous valid ranges.
* Address 0 and 65535 boundaries.
* Subdivision to single illegal addresses.
* Worker concurrency and connection reuse.
* Cancellation and stale-session rejection.
* TCP Test Stop during an in-flight dial, including a late dial result.
* Splitter dragging, minimum panes, five Unit ID rows, DPI scaling and map geometry.
* Sorting during and after scans, selection identity and incoming sorted insertion.
* Socket cleanup after a scan.
* Square mapping, DPI/resize, minimap, hit tests and Fit.
* Standalone and `--ip` launch.
* Companion absent/present and launch: path and argument construction are unit-tested on the host; the greyed menu item and actual launch are in the Windows acceptance checklist.
* No startup network traffic.

## Benchmarks

Simulated benchmarks measure throughput, duration, requests, connections,
memory, cancellation latency, UI responsiveness and binary size. They are
labelled simulated; they are not measurements of real devices.

## Field-test correction evidence (2026-12-02)

The TODO 01–03 correction pass added these host tests:

* `TestTestTCPCancellation` — a blocked injected dial returns `outcomeCancelled`
  promptly after context cancellation.
* `TestLateTCPResultRejected` — a result that arrives after cancellation is
  rejected; a normal result is accepted.
* `TestDefaultLayoutShowsFiveUnitRows` — 1.0, 1.25, 1.5 and 2.0 DPI scales.
* `TestLayoutRectsStayInsideWindow`, `TestNormalizePaneSizesMinimumsAndLimits`,
  `TestSplitterHitTesting`, `TestDragPanesClamps`,
  `TestLayoutMapGeometryRemainsSquare`.
* `TestSortPortNumeric`, `TestSortPortLatencyUsesDuration`,
  `TestSortPortStatusRank`, `TestSortPortTieBreaksByPort`,
  `TestSortUnitNumeric`, `TestSortUnitResultRank`, `TestNextSortState`,
  `TestSortInsertIndexAndIncomingOrder`, `TestPortAndUnitIdentityIndex`,
  `TestColumnHeaderIndicator`.

These tests verify host logic and Win32 message wiring compiles for Windows.
They do not replace native Windows interaction tests. Dragging splitters,
clicking headers, DPI changes and TCP Stop against a slow target are
operator-reported for V5; individual evidence was not independently recorded.

## Windows runtime evidence

The operator reports native Windows GUI and runtime acceptance for V5. The
Linux-host tests, Windows cross-compilation and PE inspection are automated.
Individual field evidence on a real Windows desktop and on real Modbus equipment
was not independently recorded.

## Automated evidence (2026-12-02)

Commands run from `modbus-scanner/` with Go 1.27.4:

```text
gofmt -l .                                         -> no output
go vet ./...                                       -> pass
GOOS=windows GOARCH=amd64 go vet ./...             -> pass
go test -count=1 ./...                             -> pass (93 test functions)
go test -race -count=1 ./...                       -> pass
GOOS=windows GOARCH=amd64 go test -c -o /dev/null . -> pass
```

The suite covers the protocol core, client framing and failure modes, TCP and
port discovery, unit discovery, the adaptive register engine, mapping and
minimap geometry, validation/formatting helpers, companion path/argument
construction in the root module, and Win32 structure layout.

## Simulated benchmarks

These are local loopback measurements against the in-process simulated server,
not real Modbus devices. Host: AMD EPYC 9B14, `GOMAXPROCS=4`, Go 1.27.4,
`-benchtime=1x -benchmem`.

| Benchmark | Time/op | Throughput | Requests | Connections | Memory/op | Allocs/op |
| --- | --- | --- | --- | --- | --- | --- |
| Full 0–65535 scan, 1 worker | 20.59 ms | 3.18 M addresses/s | 525 | 1 | 2.78 MB | 7,439 |
| Full 0–65535 scan, 4 workers | 7.31 ms | 8.96 M addresses/s | 525 | 4 | 2.81 MB | 7,579 |
| Full 0–65535 scan, 16 workers | 6.69 ms | 9.80 M addresses/s | 525 | 16 | 2.91 MB | 8,114 |
| 1,000-port scheduling, 32 workers | 1.221 ms | 0.82 M ports/s | — | — | 206 KB | 4,797 |
| 256×256 colour buffer | 0.287 ms | — | — | — | 0 | 0 |

The full-range scan is 525 blocks of 125 registers, one connection per worker.
Cancellation tests stop a 200 ms-delay server scan in under 700 ms; observed
runs were about 0.2 s. Port and unit cancellation tests also verify prompt
termination and socket cleanup.

Binary size: 2,662,912 bytes for both GUI and console builds. See [BUILD.md](BUILD.md)
for hashes and PE verification.

These figures are **simulated**. They do not predict latency on a slow PLC,
gateway or serial bridge. Native Windows GUI responsiveness and real-device
throughput must be measured during field acceptance.
