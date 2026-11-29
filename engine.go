package main

import (
	"context"
	"sync"
	"time"
)

// Probe settings. The defaults are the ones measured in
// docs/PERFORMANCE.md: they keep the socket and goroutine count bounded while
// leaving enough requests in flight to sweep a /16 in a few minutes.
const (
	defaultScanConcurrency    = 96
	defaultScanRate           = 250 // echo requests per second
	defaultMonitorConcurrency = 24
	minScanConcurrency        = 1
	maxScanConcurrency        = 512
	minScanRate               = 1
	maxScanRate               = 5000
	minPingTimeoutMS          = 50
	maxPingTimeoutMS          = 10000
)

// pinger is one ICMP endpoint. A worker owns one pinger for its whole lifetime,
// so a sweep does not create a handle per address.
type pinger interface {
	Ping(addr [4]byte, timeout time.Duration) (responded bool, rttMS uint32, err error)
	Close()
}

type pingerFactory func() (pinger, error)

type probeJob struct {
	index int32
	addr  [4]byte
}

type probeResult struct {
	index     int32
	responded bool
	rttMS     uint32
	err       error
}

// probeEngine is a bounded worker pool. Each worker owns one pinger and lives
// for the whole round, so neither goroutines nor ICMP handles grow with the
// number of addresses.
type probeEngine struct {
	factory pingerFactory
	workers int
	timeout time.Duration
	jobs    chan probeJob
	wg      sync.WaitGroup
}

func newProbeEngine(factory pingerFactory, workers int, timeout time.Duration) *probeEngine {
	if workers < minScanConcurrency {
		workers = minScanConcurrency
	}
	if workers > maxScanConcurrency {
		workers = maxScanConcurrency
	}
	return &probeEngine{
		factory: factory,
		workers: workers,
		timeout: timeout,
		jobs:    make(chan probeJob, workers*2),
	}
}

func (e *probeEngine) start(ctx context.Context, onResult func(probeResult)) {
	for w := 0; w < e.workers; w++ {
		e.wg.Add(1)
		go func() {
			defer e.wg.Done()
			p, err := e.factory()
			if err != nil {
				for {
					select {
					case <-ctx.Done():
						return
					case job, ok := <-e.jobs:
						if !ok {
							return
						}
						onResult(probeResult{index: job.index, err: err})
					}
				}
			}
			for {
				select {
				case <-ctx.Done():
					p.Close()
					return
				case job, ok := <-e.jobs:
					if !ok {
						p.Close()
						return
					}
					resp, rtt, perr := p.Ping(job.addr, e.timeout)
					onResult(probeResult{index: job.index, responded: resp, rttMS: rtt, err: perr})
				}
			}
		}()
	}
}

func (e *probeEngine) wait() { e.wg.Wait() }

// runProbes dispatches jobs from next with a bounded worker pool and a paced
// request rate. onResult is called from the workers. It returns when the
// dispatch function has no more work or ctx is cancelled; probes already inside
// IcmpSendEcho finish within the timeout.
func (e *probeEngine) run(ctx context.Context, next func() (probeJob, bool), ratePerSecond int, onResult func(probeResult)) {
	e.start(ctx, onResult)
	defer func() {
		close(e.jobs)
		e.wait()
	}()

	var interval time.Duration
	if ratePerSecond > 0 {
		interval = time.Second / time.Duration(ratePerSecond)
	}
	nextAt := time.Now()
	for {
		if ctx.Err() != nil {
			return
		}
		job, ok := next()
		if !ok {
			return
		}
		if interval > 0 {
			if d := time.Until(nextAt); d > 0 {
				t := time.NewTimer(d)
				select {
				case <-ctx.Done():
					t.Stop()
					return
				case <-t.C:
				}
			}
			nextAt = nextAt.Add(interval)
			if now := time.Now(); nextAt.Before(now) {
				nextAt = now
			}
		}
		select {
		case <-ctx.Done():
			return
		case e.jobs <- job:
		}
	}
}
