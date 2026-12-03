# SmartLogger Modbus technical digest for HDE

Source: Huawei SmartLogger V300R023C10 ModBus Interface Definitions, Issue 46, 2024-10-10, 94 PDF pages. References below use printed page numbers. This is an engineering digest, not a replacement for the vendor manual. No live validation. Original PDF not redistributed.

## Manual navigation
- Chapter 1: terms and system requirements.
- §2.1 pp3–31: SmartLogger registers; §2.2 pp32–47: alarms.
- §2.3 p48: environmental monitor; §2.4 pp49–52: power meter.
- §2.5 p52: SUN2000 direct access, separate inverter protocol required.
- §2.6 pp52–53: common device metadata; §2.7 pp53–55: remapped inverter points.
- Chapter 3 pp56–65: array power adjustment and aggregate measurements; control writes outside HDE.
- Chapter 4 pp66–82: addressing, framing, encoding, exceptions and function codes; §4.3.6 device identification.

## Transport (§4.1–4.3)
Ethernet TCP 502. Logical unit ID 0 = local SmartLogger; 1–247 = downstream devices; 248–255 reserved. WebUI exposes logical addresses. MBAP: transaction ID (2), protocol ID (2, zero), length (2, following bytes), unit ID (1). Validate transaction, protocol, unit, length and response function. Manual states maximum frame 256 bytes and unicast timeout 5 s; verify interpretation and enforce bounded reads. Big-endian address/data encoding. TCP stream requires exact-length reads, not one recv per frame. FC03 reads registers; FC06/10 writes (prohibited); FC2B reads identifiers. No broadcasts. Keep exceptions distinct from timeouts and valid zero. Use printed register addresses as candidate wire offsets; confirm with documented examples and fixtures, no automatic subtract-one.

## Identification (§4.3.6, tables 4-4 through 4-12)
Basic identification PDU: 2B 0E 01 00 (start object 00). Basic objects 00 manufacturer, 01 product code, 02 software revision. Device-list PDU: 2B 0E 03 87; start object range 87–FF. Response fields after FC/MEI/read code: consistency level, More, Next Object ID, number of objects, then repeated object ID, byte length and value. Device-list consistency level 03. Parse by length; bound pages, total bytes and object count; detect repeated/non-progressing continuation. Preserve unknown attributes.
Object 87 is device count (integer; encoding width not specified in table); 88 first device description. Manual lists 8A as second device and FF as 120th, an apparent sequence ambiguity; do not invent missing object IDs. It describes count as devices connected to the RS485 address, not explicitly a whole-gateway inventory. Test scope and unit ID against known equipment. Do not assume count or list order gives routing ID.
Description syntax: semicolon-delimited label=value. Labels: 1 model, 2 software version, 3 communications protocol version, 4 ESN, 5 device number assigned by NE (0 master), 6 parallel network number (FF invalid, may be omitted). Device number is NOT documented as logical address. ESN candidate identity; verify uniqueness and reconcile with SN. Basic-ID response table includes slave address; in TCP use MBAP unit field, verify actual framing. Tables 4-8/4-13 show exception FC C1, inconsistent with conventional AB for FC2B; preserve raw response and validate actual firmware before treating either as authoritative.

## Public device registers (§2.6 table 2-6)
Read via FC03 on verified device route. All listed as supplied by SmartLogger across connected device types. RW fields are read-only in HDE.

| Address | Count | Type | Access in manual | Meaning |
|---|---:|---|---|---|
| 65509 | 1 | U16 | RO | Extended port |
| 65510 | 10 | U16 | RO | Device SN |
| 65520 | 1 | U16 | RO | Equipment type |
| 65521 | 1 | U16 | RO | Device-list change sequence |
| 65522 | 1 | U16 | RO | Port |
| 65523 | 1 | U16 | RO | Physical address |
| 65524 | 10 | STR | RW | Alias |
| 65534 | 1 | U16 | RO | Connection status |

Alias maximum 20 bytes excluding terminator, printable ASCII 20–7E excluding single quote, double quote and backslash. Status B000 disconnected, B001 online; unknown codes retained. SN is labelled U16 with quantity 10, not STR; preserve raw words and verify encoding before displaying or using as identity. Additional public fields: replacement SN 65490 (RW, not actual SN), active/historical alarm sequence 65500/65502, location 65504 (RW). Do not use replacement SN as identity.

## Telemetry and profiles
Direct SUN2000 (§2.5): manual says unit ID is inverter RS485 address; reconcile with §4.2 logical addressing and WebUI. Complete register mapping explicitly delegated to SUN2000VXXXRXXXCXX MODBUS Protocol, not included. Obtain exact model/revision manual before building complete inverter profiles. Do not guess phase voltage, power, temperature or DC string offsets.

Remapped (§2.7 table 2-7): access using SmartLogger address; default 25 registers per device, translation based on initial register, offset and physical address. No unambiguous formula in this section; verify configuration before generating addresses. Published offsets (not final translated addresses):
| Offset | Signal | Type | Gain | Count printed |
|---|---|---|---:|---:|
| 38000 | Annual energy kWh | U32 | 100 | 2 |
| 38002 | Monthly energy kWh | U32 | 100 | 2 |
| 38004 | Daily energy kWh | U32 | 100 | 1 |
| 38006 | Hourly energy kWh | U32 | 100 | 2 |
| 38008/10/12/14 | Corresponding statistical times (s) | U32 | 1 | 1 each |
| 38100 | Total DC current A | I16 | 100 | 1 |
| 38101/03/05 | Major/minor/warning alarm | U32 | N/A | 2 each |

U32 with printed count 1 is inconsistent; quarantine these rows until verified, do not silently correct. Alarm high 16 bits ID, low 16 bits cause. Table also mentions B000 disconnected and C000 loading; verify which values/fields use these markers.

Power meter (§2.4 table 2-5): phase voltages 32260/62/64 and line voltages 32266/68/70 U32 gain100, count2; phase currents 32272/74/76 I32 gain10 count2; active power 32278 I32 kW gain1000 count2; reactive 32280 I32 kvar gain1000 count2; PF 32284 I16 gain1000 count1; apparent 32287 I32 kVA gain1000 count2. Positive meter power is export to grid, negative import. Reserved energy fields not default telemetry. Environmental monitor profile from §2.3 and SmartLogger aggregate profile from §2.1 remain to be transcribed/validated. Chapter 3 identifies aggregate readbacks 40388/90 PV P/Q, 40392/94 ESS P/Q, 40396 PV rated and 40398 ESS rated; these are not individual inverter measurements. All adjustment commands excluded.

Profile schema proposal: source section/revision, model/firmware applicability, target route, address, count, type, byte order, gain, unit, enum/invalid rules, access, verification state. Decode signedness before scaling, engineering value raw/gain for numeric gains; verify each profile and invalid markers. Preserve raw bytes, quality, timestamp; unknown/stale not zero.

## Open verification checklist
- Actual SmartLogger model/firmware and Modbus TCP access settings; known WebUI inventory.
- FC2B scope, count encoding, continuation, object sequence and exception framing.
- Logical versus physical address and port mapping, duplicate addresses across ports, ESN/SN encoding.
- Remap configuration/formula and inconsistent U32 counts.
- Separate SUN2000 protocol, exact profile applicability and sentinel values.
- Existing scanner source reuse, safe gateway pacing and cancellation, offline tests then authorized lab tests.
- No live writes, startup scan or deployment. No tests executed as part of this digest.
