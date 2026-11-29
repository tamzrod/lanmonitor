package main

import (
	"context"
	"sync/atomic"
)

// monitoring describes the user-facing state of Monitoring Mode.
const (
	monitorOff = iota
	monitorOn
)

// monitorRunner is one active round over the promoted hosts. Monitoring never
// extends the subnet: it only re-probes hosts that discovery has promoted.
//
// A round is started by the 1 s timer and only when the previous round has
// finished, so pending monitoring work cannot accumulate. The round starts at a
// rotating offset so a subnet with more promoted hosts than one round can hold
// does not starve the tail of the list.
type monitorRunner struct {
	spec    netSpec
	session uint64
	model   *subnetModel
	targets []int
	engine  *probeEngine
	cfg     scanConfig

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}

	offset     int
	dispatched atomic.Int64
	onProgress func(index int32)
	onDone     func(*monitorRunner)
}

// startMonitorRound probes the promoted hosts once. rotate is the number of the
// round and selects the starting offset.
func startMonitorRound(parent context.Context, spec netSpec, session uint64, model *subnetModel, cfg scanConfig, rotate int, onProgress func(int32), onDone func(*monitorRunner)) *monitorRunner {
	cfg = clampScanConfig(cfg)
	cfg.RatePerSecond = 0 // monitoring is paced by its 1 s interval, not a rate
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	targets := model.Targets(false)
	r := &monitorRunner{
		spec:       spec,
		session:    session,
		model:      model,
		targets:    targets,
		engine:     newProbeEngine(cfg.Factory, cfg.Concurrency, cfg.Timeout),
		cfg:        cfg,
		ctx:        ctx,
		cancel:     cancel,
		done:       make(chan struct{}),
		onProgress: onProgress,
		onDone:     onDone,
	}
	if len(targets) > 0 {
		r.offset = ((rotate % len(targets)) + len(targets)) % len(targets)
	}
	go func() {
		r.engine.run(ctx, r.next, 0, r.handleResult)
		close(r.done)
		if r.onDone != nil {
			r.onDone(r)
		}
	}()
	return r
}

func (r *monitorRunner) next() (probeJob, bool) {
	if len(r.targets) == 0 {
		return probeJob{}, false
	}
	idx := int(r.dispatched.Load())
	if idx >= len(r.targets) {
		return probeJob{}, false
	}
	i := r.targets[(r.offset+idx)%len(r.targets)]
	r.dispatched.Add(1)
	return probeJob{index: int32(i), addr: r.spec.addr(i)}, true
}

func (r *monitorRunner) handleResult(res probeResult) {
	if res.err != nil {
		r.model.ObserveError(r.session, int(res.index))
	} else {
		r.model.Observe(r.session, int(res.index), false, res.responded, res.rttMS)
	}
	if r.onProgress != nil {
		r.onProgress(res.index)
	}
}

// Cancel stops the round. Results already received are kept.
func (r *monitorRunner) Cancel() { r.cancel() }

// Done is closed when the round has stopped.
func (r *monitorRunner) Done() <-chan struct{} { return r.done }

// formatMonitorLine renders the Monitoring Mode counters. The monitored, online
// and offline counts come from the host map; the interval is the configured
// monitoring interval, which does not depend on the viewport.
func formatMonitorLine(state int, counts hostCounts, intervalMS, total int) string {
	if state == monitorOff {
		return "Monitor: off - " + formatCount(int64(total)) + " addresses"
	}
	return "Monitor: " + formatCount(int64(counts.Monitored)) + " devices - " +
		formatCount(int64(counts.Online)) + " online, " +
		formatCount(int64(counts.Offline)) + " offline - every " +
		formatCount(int64(intervalMS)) + " ms"
}
