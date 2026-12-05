# LAN Monitor V6 roadmap

Status: planning only. Base: V5 tag and main at 30f2167610b340f00f54cb7c71bee7efd8cfe57d. No implementation or release authorized by this document.

## V6 edition architecture

Operator decision: ship two independent LAN Monitor executables, Light and Pro. Proposed filenames: lanmonitor-light.exe and lanmonitor-pro.exe. Light preserves the simple ICMP discovery/monitoring interface, without Pro controls or advanced scanning/preview code linked into its binary. Pro includes the Light functionality plus V5 TCP/UDP scanning and the V6 roadmap features, with advanced network activity manual and optional features off by default. Share common Go packages where practical; use separate entry points or build targets rather than duplicate implementations. Both editions remain portable and independently executable. Modbus Scanner V1 remains a separate optional companion, not one of the two LAN Monitor editions. Preserve existing context-menu shortcuts and companion integration where applicable. Build, test and report sizes and hashes for both editions; verify Light has no advanced controls or advanced network activity. No implementation authorized yet.

## Goals and constraints
Evolve LAN Monitor into a lightweight visual network inventory tool. Preserve V5 /24 ICMP view, manual scanning, single-port TCP/UDP full-subnet scan, independent Modbus Scanner V1 and portable native Go/Win32 architecture. All new network activity must be opt-in, Pro Mode only, bounded and cancellable. No startup scanning. Separate result models and reject stale results.

## Basic feature — host aliases (Light and Pro)

- [ ] TODO 00 — User-defined host alias naming, available in both editions without Pro Mode. Proposed design: right-click any usable IP cell (including offline hosts) to set, edit or clear a friendly name; show alias alongside IP in hover/status without replacing the actual address. Persist locally across restarts in an automatically generated plain-text aliases.ini file beside the executable (create on first alias save; no preexisting file required), shared by both editions when colocated. Scope aliases by network/interface context and IP to avoid accidental reuse across different LANs; document identity limitations for overlapping networks and DHCP. No DNS changes, network traffic or automatic naming. Validate input, handle missing/unwritable configuration gracefully and test persistence, isolation and concurrent edits. INI is the required storage format; exact section/key schema and UI placement subject to implementation review. No JSON, database or registry storage.

## Roadmap
- [ ] TODO 01 — MAC resolution: optional off by default; read Windows GetIpNetTable (or equivalent) for selected interface and current /24, only already-contacted hosts. No active ARP in this phase. Display MAC in hover/status; missing entries remain unknown.
- [ ] TODO 02 — Offline vendor identification: local embedded OUI lookup, document dataset source/license and update process; unknown or locally administered addresses handled honestly. No online API.
- [ ] TODO 03 — Common ports: separate manual Pro Mode action; snapshot ICMP-alive/responding/promoted hosts only; proposed TCP ports 22, 80, 443, 502, 3389, 445; final list subject to approval. Bounded workers, pacing, deadlines, Stop, progress and per-host service map. Preserve existing full-/24 single-port scan and ICMP state.
- [ ] TODO 04 — Web preview: optional off by default; hover only hosts with confirmed TCP 80/443 open; asynchronous short-timeout fetch of page title, optional favicon, bounded response size and session cache including failures. No JavaScript, credentials, external redirects or external resource fetching. Restrict to selected LAN target; cancel/invalidate on subnet changes or disabling preview. No repeated fetch per hover.
- [ ] TODO 05 — HTTPS handling: preview-only dedicated HTTP client with InsecureSkipVerify enabled for LAN self-signed/untrusted/mismatched certificates; never apply globally or to other clients. Optional nonblocking untrusted certificate note; no authentication or sensitive data. Document MITM limitation.
- [ ] TODO 06 — Right-click regression: context menu available on every usable host cell regardless of ICMP or port status; preserve companion launch and existing shortcuts.

## UI
Light has no Pro Mode checkbox or advanced controls. In the Pro edition, Pro Mode retains TCP/UDP selector, port and Port Scan; add Common Ports action and optional MAC/Vendor and Web Preview controls. Main ICMP layout remains unchanged in Light and when Pro Mode is off in Pro. Hover/status shows available MAC, vendor, open ports and cached web title. Keep controls compact.

## Execution and acceptance
Implement in separate approved Operation CWAL mandates, starting with MAC and vendor lookup. Test cache/interface filtering, offline lookup, alive-only target selection, state isolation, cancellation, hover cache, HTTP limits, TLS scope, right-click and existing V5 regressions. Run Go tests/race/vet, Windows cross-build and native Windows acceptance; report hashes and sizes. Update documentation and handoff after significant progress. Stop at AWAITING_HUMAN_APPROVAL for each mandate. No merge, tag or release without explicit approval.
