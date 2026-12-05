# LAN Monitor V6 roadmap

Status: planning only. Base: V5 tag and main at 30f2167610b340f00f54cb7c71bee7efd8cfe57d. No implementation or release authorized by this document.

## Goals and constraints
Evolve LAN Monitor into a lightweight visual network inventory tool. Preserve V5 /24 ICMP view, manual scanning, single-port TCP/UDP full-subnet scan, independent Modbus Scanner V1 and portable native Go/Win32 architecture. All new network activity must be opt-in, Pro Mode only, bounded and cancellable. No startup scanning. Separate result models and reject stale results.

## Roadmap
- [ ] TODO 01 — MAC resolution: optional off by default; read Windows GetIpNetTable (or equivalent) for selected interface and current /24, only already-contacted hosts. No active ARP in this phase. Display MAC in hover/status; missing entries remain unknown.
- [ ] TODO 02 — Offline vendor identification: local embedded OUI lookup, document dataset source/license and update process; unknown or locally administered addresses handled honestly. No online API.
- [ ] TODO 03 — Common ports: separate manual Pro Mode action; snapshot ICMP-alive/responding/promoted hosts only; proposed TCP ports 22, 80, 443, 502, 3389, 445; final list subject to approval. Bounded workers, pacing, deadlines, Stop, progress and per-host service map. Preserve existing full-/24 single-port scan and ICMP state.
- [ ] TODO 04 — Web preview: optional off by default; hover only hosts with confirmed TCP 80/443 open; asynchronous short-timeout fetch of page title, optional favicon, bounded response size and session cache including failures. No JavaScript, credentials, external redirects or external resource fetching. Restrict to selected LAN target; cancel/invalidate on subnet changes or disabling preview. No repeated fetch per hover.
- [ ] TODO 05 — HTTPS handling: preview-only dedicated HTTP client with InsecureSkipVerify enabled for LAN self-signed/untrusted/mismatched certificates; never apply globally or to other clients. Optional nonblocking untrusted certificate note; no authentication or sensitive data. Document MITM limitation.
- [ ] TODO 06 — Right-click regression: context menu available on every usable host cell regardless of ICMP or port status; preserve companion launch and existing shortcuts.

## UI
Pro Mode retains TCP/UDP selector, port and Port Scan; add Common Ports action and optional MAC/Vendor and Web Preview controls. Main ICMP layout remains unchanged when Pro Mode is off. Hover/status shows available MAC, vendor, open ports and cached web title. Keep controls compact.

## Execution and acceptance
Implement in separate approved Operation CWAL mandates, starting with MAC and vendor lookup. Test cache/interface filtering, offline lookup, alive-only target selection, state isolation, cancellation, hover cache, HTTP limits, TLS scope, right-click and existing V5 regressions. Run Go tests/race/vet, Windows cross-build and native Windows acceptance; report hashes and sizes. Update documentation and handoff after significant progress. Stop at AWAITING_HUMAN_APPROVAL for each mandate. No merge, tag or release without explicit approval.
