package main

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"time"
)

const (
	maxDeviceListPages   = 8
	maxDeviceListObjects = 512
	maxDeviceListBytes   = 8192
	logicalIDFirst       = 1
	logicalIDLast        = 247
)

// Endpoint is an explicit unicast SmartLogger address.
type Endpoint struct {
	IP   string
	Port int
}

func (e Endpoint) String() string {
	return net.JoinHostPort(e.IP, strconv.Itoa(e.Port))
}

type DiscoverOptions struct {
	Endpoint             Endpoint
	IncludeLogicalIDScan bool
	RequestTimeout       time.Duration
	Pacing               time.Duration
	MaxAttempts          int
	RequestBudget        int
}

type Progress struct {
	Done    int
	Total   int
	Message string
}

type DiscoveryUpdate struct {
	Device   *Device
	Progress *Progress
	Note     string
}

type DiscoveryResult struct {
	Endpoint        Endpoint
	Started         time.Time
	Finished        time.Time
	Devices         []Device
	Notes           []string
	UnknownIDs      []int
	UnknownCounts   map[outcomeKind]int
	Requests        int
	Cancelled       bool
	BudgetExhausted bool
	DeviceCount     *int
	CountUnverified bool
}

func hasFailureKind(failures []metadataFailure, kind outcomeKind) bool {
	for _, f := range failures {
		if f.Kind == kind {
			return true
		}
	}
	return false
}

func descriptionDevice(ep Endpoint, entry DescriptionEntry, lastSeen time.Time) Device {
	d := Device{
		Key:             fmt.Sprintf("description:%s:%d:%02X", ep.IP, ep.Port, entry.ObjectID),
		Source:          SourceDescription,
		RouteVerified:   false,
		Model:           entry.Model,
		ESN:             entry.ESN,
		Firmware:        entry.Software,
		ProtocolVersion: entry.Protocol,
		DeviceNumber:    entry.DeviceNumber,
		DeviceNumberOK:  entry.DeviceNumberOK,
		ParallelNetwork: entry.Parallel,
		ParallelValid:   entry.ParallelValid,
		LastSeen:        lastSeen,
		Quality:         QualityDescription,
		RawIdentity:     append([]byte(nil), entry.Raw...),
		RawObjects:      map[byte][]byte{entry.ObjectID: append([]byte(nil), entry.Raw...)},
		RawDescription:  entry.Text,
		Description:     &entry,
	}
	d.Notes = append(d.Notes, entry.Notes...)
	if len(entry.UnknownLabels) > 0 {
		d.Notes = append(d.Notes, "unknown description labels: "+joinStrings(entry.UnknownLabels, ", "))
	}
	if len(entry.Malformed) > 0 {
		d.Notes = append(d.Notes, "malformed description segments preserved")
	}
	return d
}

func routeDevice(ep Endpoint, id byte, identity basicIdentity, identityOK bool, md DeviceMetadata, lastSeen time.Time, notes []string) Device {
	logical := int(id)
	unit := int(id)
	d := Device{
		Key:              fmt.Sprintf("route:%s:%d:%d", ep.IP, ep.Port, id),
		Source:           SourceRoute,
		RouteVerified:    true,
		LogicalID:        &logical,
		Unit:             &unit,
		Manufacturer:     identity.Manufacturer,
		ProductCode:      identity.ProductCode,
		Firmware:         identity.SoftwareRevision,
		Alias:            md.Alias,
		AliasValid:       md.AliasValid,
		SNRaw:            md.SNRaw,
		SNRawBytes:       md.SNRawBytes,
		PhysicalAddress:  md.PhysicalAddress,
		Port:             md.Port,
		ExtendedPort:     md.ExtendedPort,
		EquipmentType:    md.EquipmentType,
		ChangeSequence:   md.ChangeSequence,
		StatusCode:       md.StatusCode,
		StatusText:       md.StatusText,
		LastSeen:         lastSeen,
		Quality:          qualityFor(identityOK, md),
		RawObjects:       identity.Objects,
		RawMetadata:      md.Blocks,
		MetadataFailures: md.Failures,
		Basic:            &identity,
	}
	d.Notes = append(d.Notes, notes...)
	d.Notes = append(d.Notes, md.Notes...)
	if !identityOK {
		d.Notes = append(d.Notes, "basic identification did not return a usable identity")
	}
	return d
}

func smartLoggerDevice(ep Endpoint, identity basicIdentity, identityOK bool, md DeviceMetadata, lastSeen time.Time, notes []string) Device {
	logical := 0
	unit := 0
	d := Device{
		Key:              fmt.Sprintf("route:%s:%d:0", ep.IP, ep.Port),
		Source:           SourceSmartLogger,
		RouteVerified:    true,
		LogicalID:        &logical,
		Unit:             &unit,
		Manufacturer:     identity.Manufacturer,
		ProductCode:      identity.ProductCode,
		Firmware:         identity.SoftwareRevision,
		Alias:            md.Alias,
		AliasValid:       md.AliasValid,
		SNRaw:            md.SNRaw,
		SNRawBytes:       md.SNRawBytes,
		PhysicalAddress:  md.PhysicalAddress,
		Port:             md.Port,
		ExtendedPort:     md.ExtendedPort,
		EquipmentType:    md.EquipmentType,
		ChangeSequence:   md.ChangeSequence,
		StatusCode:       md.StatusCode,
		StatusText:       md.StatusText,
		LastSeen:         lastSeen,
		Quality:          qualityFor(identityOK, md),
		RawObjects:       identity.Objects,
		RawMetadata:      md.Blocks,
		MetadataFailures: md.Failures,
		Basic:            &identity,
	}
	d.Notes = append(d.Notes, notes...)
	d.Notes = append(d.Notes, md.Notes...)
	if !identityOK {
		d.Notes = append(d.Notes, "basic identification did not return a usable identity")
	}
	return d
}

// discover runs the read-only discovery workflow. It performs no writes, no
// broadcasts and no network-wide discovery. The logical-ID scan is only run when
// the operator explicitly requests it.
func discover(ctx context.Context, opts DiscoverOptions, cb func(DiscoveryUpdate)) DiscoveryResult {
	res := DiscoveryResult{
		Endpoint:      opts.Endpoint,
		Started:       time.Now(),
		UnknownCounts: make(map[outcomeKind]int),
	}
	emit := func(u DiscoveryUpdate) {
		if cb != nil {
			cb(u)
		}
	}
	addDevice := func(d Device) {
		res.Devices = append(res.Devices, d)
		copied := d
		emit(DiscoveryUpdate{Device: &copied})
	}
	addNote := func(text string) {
		res.Notes = append(res.Notes, text)
		emit(DiscoveryUpdate{Note: text})
	}
	progress := func(done, total int, message string) {
		p := Progress{Done: done, Total: total, Message: message}
		emit(DiscoveryUpdate{Progress: &p})
	}

	t := newTransport(opts.Endpoint.IP, opts.Endpoint.Port, transportOptions{
		Timeout:     opts.RequestTimeout,
		Pacing:      opts.Pacing,
		MaxAttempts: opts.MaxAttempts,
		Budget:      opts.RequestBudget,
	})
	defer t.close()

	finish := func() DiscoveryResult {
		assignDuplicates(res.Devices)
		res.Requests = t.requests()
		res.Finished = time.Now()
		if ctx.Err() != nil {
			res.Cancelled = true
		}
		for _, note := range reconcileNotes(res.Devices, res.DeviceCount, res.CountUnverified) {
			res.Notes = append(res.Notes, note)
		}
		if len(res.UnknownIDs) > 0 {
			res.Notes = append(res.Notes, fmt.Sprintf("%d logical IDs were not identified and are unknown, not absent", len(res.UnknownIDs)))
		}
		if res.BudgetExhausted {
			res.Notes = append(res.Notes, "request budget exhausted; discovery stopped before completing")
		}
		return res
	}

	progress(0, 0, "basic identification on unit 0")
	basic := t.readDeviceID(ctx, 0, readDeviceIDBasic, objectVendorName)
	switch basic.Kind {
	case outcomeCancelled:
		res.Cancelled = true
		addNote("discovery cancelled during SmartLogger identification")
		return finish()
	case outcomeBudget:
		res.BudgetExhausted = true
		addNote("request budget exhausted during SmartLogger identification")
		return finish()
	case outcomeTimeout, outcomeRefused, outcomeDisconnected, outcomeError:
		addNote("SmartLogger did not respond: " + basic.Kind.String() + " (unknown, not absent)")
		return finish()
	case outcomeMalformed, outcomeMismatch:
		addNote("SmartLogger identification failed: " + basic.Kind.String())
		if basic.Err != nil {
			addNote(basic.Err.Error())
		}
		return finish()
	}

	identityOK := basic.Kind == outcomeOK
	identity := basicIdentity{}
	if identityOK {
		identity = parseBasicIdentity(basic.Response)
		res.Notes = append(res.Notes, identity.Notes...)
	} else {
		addNote("SmartLogger basic identification returned " + basic.Kind.String())
		if basic.Exception != 0 {
			addNote("exception " + exceptionText(basic.Exception))
		}
	}
	for _, note := range basic.Notes {
		addNote(note)
	}

	md := readDeviceMetadata(ctx, t, 0)
	if hasFailureKind(md.Failures, outcomeBudget) {
		res.BudgetExhausted = true
	}
	sl := smartLoggerDevice(opts.Endpoint, identity, identityOK, md, basic.Timestamp, nil)
	sl.RawIdentity = append([]byte(nil), basic.Raw...)
	addDevice(sl)
	progress(0, 0, "SmartLogger identified; reading device list")

	if res.BudgetExhausted || ctx.Err() != nil {
		return finish()
	}

	// Device list on the explicitly selected route (unit 0).
	start := deviceListStartObject
	visited := map[byte]bool{}
	totalObjects := 0
	totalBytes := 0
	descriptions := 0
deviceListLoop:
	for page := 1; ; page++ {
		if page > maxDeviceListPages {
			addNote(fmt.Sprintf("device list stopped after %d pages (bounded continuation)", maxDeviceListPages))
			break
		}
		progress(0, 0, fmt.Sprintf("device list page %d", page))
		read := t.readDeviceID(ctx, 0, readDeviceIDExtended, start)
		switch {
		case read.Kind == outcomeCancelled:
			res.Cancelled = true
			addNote("device list cancelled")
			return finish()
		case read.Kind == outcomeBudget:
			res.BudgetExhausted = true
			addNote("request budget exhausted during the device list")
			return finish()
		case read.Kind == outcomeTimeout, read.Kind == outcomeRefused, read.Kind == outcomeDisconnected, read.Kind == outcomeError:
			addNote("device list did not respond: " + read.Kind.String() + " (unknown, not absent)")
			return finish()
		case read.Kind == outcomeMalformed, read.Kind == outcomeMismatch:
			addNote("device list failed: " + read.Kind.String())
			break deviceListLoop
		case read.Kind != outcomeOK:
			addNote("device list returned " + read.Kind.String() + " (device list unavailable)")
			break deviceListLoop
		}
		for _, note := range read.Notes {
			addNote(note)
		}
		totalObjects += len(read.Response.Objects)
		totalBytes += len(read.Response.Raw)
		if totalObjects > maxDeviceListObjects || totalBytes > maxDeviceListBytes {
			addNote("device list exceeded the bounded object/byte limit")
			break
		}
		parsed := parseDeviceListPage(read.Response)
		if page == 1 {
			res.DeviceCount = parsed.Count
			res.CountUnverified = parsed.CountUnverified
		}
		for _, note := range parsed.Notes {
			addNote(note)
		}
		newObjects := 0
		for _, entry := range parsed.Descriptions {
			if visited[entry.ObjectID] {
				addNote(fmt.Sprintf("device list repeated object %02X; duplicate not merged", entry.ObjectID))
				continue
			}
			visited[entry.ObjectID] = true
			newObjects++
			descriptions++
			addDevice(descriptionDevice(opts.Endpoint, entry, read.Timestamp))
		}
		if read.Response.More == 0 {
			break
		}
		next := read.Response.NextObjectID
		if next == 0 {
			addNote("device list requested continuation with next object 0; stopped")
			break
		}
		if next <= start {
			addNote("device list continuation did not progress; stopped")
			break
		}
		if visited[next] {
			addNote("device list repeated a page start; stopped")
			break
		}
		if newObjects == 0 {
			addNote("device list page returned no new objects; stopped")
			break
		}
		start = next
	}
	if descriptions == 0 {
		addNote("device list returned no device descriptions")
	}

	if res.BudgetExhausted || ctx.Err() != nil {
		return finish()
	}

	// Optional explicit logical-ID scan. Never automatic.
	if opts.IncludeLogicalIDScan {
		for id := logicalIDFirst; id <= logicalIDLast; id++ {
			if ctx.Err() != nil {
				res.Cancelled = true
				addNote("logical ID scan cancelled")
				break
			}
			progress(id-1, logicalIDLast, fmt.Sprintf("logical ID %d", id))
			// A probe is a single request: retrying a silent ID doubles the
			// scan time without adding evidence.
			r := t.readDeviceIDAttempts(ctx, byte(id), readDeviceIDBasic, objectVendorName, 1)
			if r.Kind == outcomeBudget {
				res.BudgetExhausted = true
				addNote("request budget exhausted during the logical ID scan")
				break
			}
			if r.Kind == outcomeCancelled {
				res.Cancelled = true
				addNote("logical ID scan cancelled")
				break
			}
			if !r.Kind.responding() {
				res.UnknownIDs = append(res.UnknownIDs, id)
				res.UnknownCounts[r.Kind]++
				continue
			}
			idOK := r.Kind == outcomeOK
			idIdentity := basicIdentity{}
			var notes []string
			if idOK {
				idIdentity = parseBasicIdentity(r.Response)
			} else {
				notes = append(notes, "basic identification returned "+r.Kind.String())
				if r.Exception != 0 {
					notes = append(notes, "exception "+exceptionText(r.Exception))
				}
			}
			mdRoute := readDeviceMetadata(ctx, t, byte(id))
			if hasFailureKind(mdRoute.Failures, outcomeBudget) {
				res.BudgetExhausted = true
			}
			route := routeDevice(opts.Endpoint, byte(id), idIdentity, idOK, mdRoute, r.Timestamp, notes)
			route.RawIdentity = append([]byte(nil), r.Raw...)
			addDevice(route)
			if res.BudgetExhausted {
				addNote("request budget exhausted during the logical ID scan")
				break
			}
		}
		progress(logicalIDLast, logicalIDLast, "logical ID scan complete")
	}

	finish()
	return res
}

func joinStrings(values []string, sep string) string {
	out := ""
	for i, v := range values {
		if i > 0 {
			out += sep
		}
		out += v
	}
	return out
}
