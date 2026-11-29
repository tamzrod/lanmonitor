package main

import (
	"context"
	"strconv"
	"sync/atomic"
	"time"
)

// scanConfig is the bounded concurrency configuration of one round. The UI
// keeps the user-chosen timeout and rate; the tests substitute a simulated
// pinger factory.
type scanConfig struct {
	Concurrency   int
	RatePerSecond int
	Timeout       time.Duration
	Factory       pingerFactory
}

func defaultScanConfig() scanConfig {
	return scanConfig{
		Concurrency:   defaultScanConcurrency,
		RatePerSecond: defaultScanRate,
		Timeout:       defaultPingTimeoutMS * time.Millisecond,
		Factory:       newPlatformPinger,
	}
}

// clampScanConfig keeps user input inside the supported envelope.
func clampScanConfig(cfg scanConfig) scanConfig {
	if cfg.Concurrency < minScanConcurrency {
		cfg.Concurrency = minScanConcurrency
	}
	if cfg.Concurrency > maxScanConcurrency {
		cfg.Concurrency = maxScanConcurrency
	}
	// Zero means "as fast as the concurrency limit allows"; the simulated
	// benchmark uses it, the UI never does.
	if cfg.RatePerSecond != 0 && cfg.RatePerSecond < minScanRate {
		cfg.RatePerSecond = minScanRate
	}
	if cfg.RatePerSecond > maxScanRate {
		cfg.RatePerSecond = maxScanRate
	}
	ms := cfg.Timeout.Milliseconds()
	if ms < minPingTimeoutMS {
		ms = minPingTimeoutMS
	}
	if ms > maxPingTimeoutMS {
		ms = maxPingTimeoutMS
	}
	cfg.Timeout = time.Duration(ms) * time.Millisecond
	return cfg
}

// scanStats counts one discovery cycle. completed only advances when an
// attempt reaches a terminal result: a reply, a timeout or a local error.
type scanStats struct {
	total      int
	dispatched atomic.Int64
	completed  atomic.Int64
	responded  atomic.Int64
	noResponse atomic.Int64
	failed     atomic.Int64
	startNano  atomic.Int64
	endNano    atomic.Int64
	finished   atomic.Bool
}

func newScanStats(total int) *scanStats {
	s := &scanStats{total: total}
	s.startNano.Store(time.Now().UnixNano())
	return s
}

func (s *scanStats) finish() {
	if s.finished.CompareAndSwap(false, true) {
		s.endNano.Store(time.Now().UnixNano())
	}
}

type scanSnapshot struct {
	Total      int
	Dispatched int64
	Completed  int64
	Responded  int64
	NoResponse int64
	Failed     int64
	Elapsed    time.Duration
	Finished   bool
}

func (s *scanStats) snapshot() scanSnapshot {
	start := time.Unix(0, s.startNano.Load())
	end := time.Now()
	if s.finished.Load() {
		end = time.Unix(0, s.endNano.Load())
	}
	return scanSnapshot{
		Total:      s.total,
		Dispatched: s.dispatched.Load(),
		Completed:  s.completed.Load(),
		Responded:  s.responded.Load(),
		NoResponse: s.noResponse.Load(),
		Failed:     s.failed.Load(),
		Elapsed:    end.Sub(start),
		Finished:   s.finished.Load(),
	}
}

// discoveryRunner drives one discovery cycle over the whole subnet. The queue
// is viewport-aware; the engine is bounded; the host map keeps every result
// that completed before a cancellation.
type discoveryRunner struct {
	spec    netSpec
	session uint64
	model   *subnetModel
	queue   *discoveryQueue
	stats   *scanStats
	engine  *probeEngine
	cfg     scanConfig

	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}

	onProgress func(index int32)
	onDone     func(*discoveryRunner)
}

// startDiscovery begins a cycle. viewport is the initial set of visible host
// indexes; it is a hint, never a requirement, and the cycle always covers the
// whole subnet.
func startDiscovery(parent context.Context, spec netSpec, session uint64, model *subnetModel, cfg scanConfig, viewport []int32, onProgress func(int32), onDone func(*discoveryRunner)) *discoveryRunner {
	cfg = clampScanConfig(cfg)
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	r := &discoveryRunner{
		spec:       spec,
		session:    session,
		model:      model,
		queue:      newDiscoveryQueue(spec),
		stats:      newScanStats(spec.usable),
		engine:     newProbeEngine(cfg.Factory, cfg.Concurrency, cfg.Timeout),
		cfg:        cfg,
		ctx:        ctx,
		cancel:     cancel,
		done:       make(chan struct{}),
		onProgress: onProgress,
		onDone:     onDone,
	}
	r.queue.Hint(viewport)

	go func() {
		r.engine.run(ctx, r.next, cfg.RatePerSecond, r.handleResult)
		r.stats.finish()
		close(r.done)
		if r.onDone != nil {
			r.onDone(r)
		}
	}()
	return r
}

func (r *discoveryRunner) next() (probeJob, bool) {
	i, ok := r.queue.Next()
	if !ok {
		return probeJob{}, false
	}
	r.stats.dispatched.Add(1)
	r.model.MarkPending(r.session, int(i))
	return probeJob{index: i, addr: r.spec.addr(int(i))}, true
}

func (r *discoveryRunner) handleResult(res probeResult) {
	r.stats.completed.Add(1)
	if res.err != nil {
		r.stats.failed.Add(1)
		r.model.ObserveError(r.session, int(res.index))
	} else {
		if res.responded {
			r.stats.responded.Add(1)
		} else {
			r.stats.noResponse.Add(1)
		}
		r.model.Observe(r.session, int(res.index), true, res.responded, res.rttMS)
	}
	if r.onProgress != nil {
		r.onProgress(res.index)
	}
}

// HintViewport reorders the remaining work towards the visible cells. It never
// restarts the cycle and never changes the progress counters.
func (r *discoveryRunner) HintViewport(indexes []int32) int {
	if r.done == nil {
		return 0
	}
	select {
	case <-r.done:
		return 0
	default:
	}
	return r.queue.Hint(indexes)
}

// Cancel stops dispatching new probes. Probes already in flight finish within
// the ping timeout and their results are kept.
func (r *discoveryRunner) Cancel() { r.cancel() }

// Done is closed when the runner has stopped.
func (r *discoveryRunner) Done() <-chan struct{} { return r.done }

// Stats returns a consistent snapshot for the status line.
func (r *discoveryRunner) Stats() scanSnapshot { return r.stats.snapshot() }

// formatCount renders 65534 as 65,534.
func formatCount(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	var out []byte
	pre := len(s) % 3
	if pre > 0 {
		out = append(out, s[:pre]...)
		if len(s) > pre {
			out = append(out, ',')
		}
	}
	for i := pre; i < len(s); i += 3 {
		out = append(out, s[i:i+3]...)
		if i+3 < len(s) {
			out = append(out, ',')
		}
	}
	return string(out)
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	secs := int64((d + time.Second/2) / time.Second)
	if secs < 60 {
		return strconv.FormatInt(secs, 10) + " s"
	}
	mins := secs / 60
	secs %= 60
	if mins < 60 {
		return strconv.FormatInt(mins, 10) + "m " + strconv.FormatInt(secs, 10) + "s"
	}
	hours := mins / 60
	mins %= 60
	return strconv.FormatInt(hours, 10) + "h " + strconv.FormatInt(mins, 10) + "m"
}

// Line renders the general-scan progress line. It reports completed attempts,
// not dispatched requests, plus the responding, no-response and remaining
// counts and the duration.
func (s scanSnapshot) Line(cancelled bool) string {
	pct := 0
	if s.Total > 0 {
		pct = int(s.Completed * 100 / int64(s.Total))
	}
	remaining := int64(s.Total) - s.Completed
	if remaining < 0 {
		remaining = 0
	}
	head := "Scan: "
	switch {
	case cancelled:
		head = "Scan stopped: "
	case s.Finished:
		head = "Scan complete: "
	}
	out := head + formatCount(s.Completed) + " / " + formatCount(int64(s.Total)) + " (" +
		strconv.Itoa(pct) + "%) - " + formatCount(s.Responded) + " responding, " +
		formatCount(s.NoResponse) + " no response"
	if s.Failed > 0 {
		out += ", " + formatCount(s.Failed) + " local errors"
	}
	if !s.Finished || cancelled {
		out += ", " + formatCount(remaining) + " left"
	}
	out += " - " + formatDuration(s.Elapsed)
	return out
}
