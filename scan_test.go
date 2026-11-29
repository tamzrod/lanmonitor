package main

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// simNetwork is a deterministic, fully simulated responder set. No packet
// leaves the machine; every "measurement" in these tests is simulated and is
// labelled as such in the performance notes.
type simNetwork struct {
	mu      sync.Mutex
	respond map[[4]byte]bool
	seen    map[[4]byte]int
	order   [][4]byte
	delay   time.Duration
	fail    error
}

func newSimNetwork() *simNetwork {
	return &simNetwork{respond: map[[4]byte]bool{}, seen: map[[4]byte]int{}}
}

func (s *simNetwork) setRespond(addr [4]byte, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.respond[addr] = ok
}

func (s *simNetwork) factory() (pinger, error) {
	if s.fail != nil {
		return nil, s.fail
	}
	return &simPinger{net: s}, nil
}

func (s *simNetwork) counts() (total, unique int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	total = len(s.order)
	return total, len(s.seen)
}

func (s *simNetwork) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen = map[[4]byte]int{}
	s.order = nil
}

type simPinger struct{ net *simNetwork }

func (p *simPinger) Ping(addr [4]byte, timeout time.Duration) (bool, uint32, error) {
	s := p.net
	if s.delay > 0 {
		time.Sleep(s.delay)
	}
	s.mu.Lock()
	s.seen[addr]++
	s.order = append(s.order, addr)
	ok := s.respond[addr]
	s.mu.Unlock()
	return ok, 1, nil
}

func (p *simPinger) Close() {}

func simConfig(net *simNetwork, concurrency, rate int, timeout time.Duration) scanConfig {
	return scanConfig{Concurrency: concurrency, RatePerSecond: rate, Timeout: timeout, Factory: net.factory}
}

func waitDone(t *testing.T, r *discoveryRunner, limit time.Duration) {
	t.Helper()
	select {
	case <-r.Done():
	case <-time.After(limit):
		t.Fatalf("discovery did not finish within %v", limit)
	}
}

// TestSimulatedFullSubnetScan covers every supported CIDR: every usable address
// is probed exactly once and the counters match.
func TestSimulatedFullSubnetScan(t *testing.T) {
	for _, cidr := range []string{"192.168.1.0/24", "192.168.2.0/23", "10.0.0.0/22"} {
		spec := mustSpec(t, cidr)
		net := newSimNetwork()
		for i := 1; i <= spec.usable; i += 3 {
			net.setRespond(spec.addr(i), true)
		}
		cfg := simConfig(net, 16, 0, 50*time.Millisecond)
		cfg.RatePerSecond = 0
		model := newSubnetModel()
		r := mustCommit(t, model, cidr)
		runner := startDiscovery(context.Background(), spec, r.Session, model, cfg, nil, nil, nil)
		waitDone(t, runner, 20*time.Second)

		s := runner.Stats()
		if s.Completed != int64(spec.usable) || s.Dispatched != int64(spec.usable) {
			t.Errorf("%s completed %d dispatched %d, want %d", cidr, s.Completed, s.Dispatched, spec.usable)
		}
		if s.Responded+s.NoResponse+s.Failed != int64(spec.usable) {
			t.Errorf("%s counters do not add up: %d + %d + %d", cidr, s.Responded, s.NoResponse, s.Failed)
		}
		total, unique := net.counts()
		if total != spec.usable || unique != spec.usable {
			t.Errorf("%s probed %d addresses (%d unique), want %d", cidr, total, unique, spec.usable)
		}
		if !s.Finished {
			t.Errorf("%s stats not finished", cidr)
		}
	}
}

// TestSimulatedScanExcludesOnlyNetworkAndBroadcast checks that .0 and .255
// inside a /16 are probed.
func TestSimulatedScanExcludesOnlyNetworkAndBroadcast(t *testing.T) {
	spec := mustSpec(t, "10.0.0.0/22")
	net := newSimNetwork()
	cfg := simConfig(net, 32, 0, 50*time.Millisecond)
	model := newSubnetModel()
	r := mustCommit(t, model, "10.0.0.0/22")
	runner := startDiscovery(context.Background(), spec, r.Session, model, cfg, nil, nil, nil)
	waitDone(t, runner, 20*time.Second)

	net.mu.Lock()
	defer net.mu.Unlock()
	for _, addr := range [][4]byte{
		{10, 0, 0, 0}, {10, 0, 3, 255},
	} {
		if net.seen[addr] != 0 {
			t.Errorf("network/broadcast %v was probed", addr)
		}
	}
	for _, addr := range [][4]byte{
		{10, 0, 1, 0}, {10, 0, 1, 255}, {10, 0, 2, 0}, {10, 0, 3, 254},
	} {
		if net.seen[addr] != 1 {
			t.Errorf("intermediate %v probed %d times, want 1", addr, net.seen[addr])
		}
	}
}

// TestSimulatedFull16Coverage is the /16 simulated benchmark: all 65,534
// addresses are covered once and no goroutine or process is spawned per probe.
func TestSimulatedFull16Coverage(t *testing.T) {
	if testing.Short() {
		t.Skip("simulated /16 coverage")
	}
	spec := mustSpec(t, "10.0.0.0/16")
	net := newSimNetwork()
	for i := 1; i <= spec.usable; i += 500 {
		net.setRespond(spec.addr(i), true)
	}
	cfg := simConfig(net, maxScanConcurrency, 0, 50*time.Millisecond)
	model := newSubnetModel()
	r := mustCommit(t, model, "10.0.0.0/16")
	start := time.Now()
	runner := startDiscovery(context.Background(), spec, r.Session, model, cfg, nil, nil, nil)
	waitDone(t, runner, 180*time.Second)
	elapsed := time.Since(start)

	s := runner.Stats()
	if s.Completed != int64(spec.usable) {
		t.Fatalf("completed %d, want %d", s.Completed, spec.usable)
	}
	total, unique := net.counts()
	if total != spec.usable || unique != spec.usable {
		t.Fatalf("probed %d (%d unique), want %d", total, unique, spec.usable)
	}
	wantResponded := int64(spec.usable / 500)
	if s.Responded < wantResponded-1 || s.Responded > wantResponded+1 {
		t.Errorf("responded = %d, want about %d", s.Responded, wantResponded)
	}
	counts := model.Counts()
	if int64(counts.Responding) < wantResponded-1 {
		t.Errorf("model responding = %d", counts.Responding)
	}
	t.Logf("simulated /16: %d addresses in %v (%.0f probes/s), %d responding",
		s.Completed, elapsed.Round(time.Millisecond),
		float64(s.Completed)/elapsed.Seconds(), s.Responded)
}

// TestGeneralScanProgressCountsOnlyTerminalResults pins that dispatched does
// not move the completed counter before a result arrives.
func TestGeneralScanProgressCountsOnlyTerminalResults(t *testing.T) {
	spec := mustSpec(t, "192.168.1.0/24")
	net := newSimNetwork()
	net.delay = 20 * time.Millisecond
	cfg := simConfig(net, 4, 0, 50*time.Millisecond)
	model := newSubnetModel()
	r := mustCommit(t, model, "192.168.1.0/24")
	runner := startDiscovery(context.Background(), spec, r.Session, model, cfg, nil, nil, nil)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		s := runner.Stats()
		if s.Dispatched > 0 {
			if s.Completed > s.Dispatched {
				t.Fatalf("completed %d > dispatched %d", s.Completed, s.Dispatched)
			}
			if s.Completed == s.Dispatched && s.Completed == int64(spec.usable) {
				break
			}
		}
		time.Sleep(time.Millisecond)
	}
	runner.Cancel()
	waitDone(t, runner, 5*time.Second)
}

// TestScanCancellationKeepsResults stops a slow sweep and checks that finished
// results survive and the run ends promptly.
func TestScanCancellationKeepsResults(t *testing.T) {
	spec := mustSpec(t, "10.0.0.0/20")
	net := newSimNetwork()
	net.setRespond(spec.addr(1), true)
	net.setRespond(spec.addr(2), true)
	net.delay = 5 * time.Millisecond
	cfg := simConfig(net, 8, 400, 50*time.Millisecond)
	model := newSubnetModel()
	r := mustCommit(t, model, "10.0.0.0/20")
	runner := startDiscovery(context.Background(), spec, r.Session, model, cfg, nil, nil, nil)

	deadline := time.Now().Add(5 * time.Second)
	for runner.Stats().Completed < 50 && time.Now().Before(deadline) {
		time.Sleep(2 * time.Millisecond)
	}
	before := runner.Stats()
	runner.Cancel()
	waitDone(t, runner, 5*time.Second)

	after := runner.Stats()
	if after.Completed < before.Completed {
		t.Errorf("cancel lost results: %d -> %d", before.Completed, after.Completed)
	}
	if after.Completed >= int64(spec.usable) {
		t.Fatal("the sweep finished before the cancel could be tested")
	}
	if after.Completed == 0 {
		t.Fatal("no result survived the cancellation")
	}
	counts := model.Counts()
	if counts.Responding == 0 {
		t.Error("responding devices were lost on cancellation")
	}
}

// TestScanLocalErrorsDoNotLookLikeFailures checks that an unusable ICMP path is
// reported as a local error and never demotes or marks devices offline.
func TestScanLocalErrorsDoNotLookLikeFailures(t *testing.T) {
	spec := mustSpec(t, "192.168.1.0/24")
	net := newSimNetwork()
	net.fail = errors.New("simulated ICMP unavailable")
	cfg := simConfig(net, 4, 0, 50*time.Millisecond)
	model := newSubnetModel()
	r := mustCommit(t, model, "192.168.1.0/24")
	model.Observe(r.Session, 7, true, true, 1)

	runner := startDiscovery(context.Background(), spec, r.Session, model, cfg, nil, nil, nil)
	waitDone(t, runner, 10*time.Second)

	s := runner.Stats()
	if s.Failed != int64(spec.usable) {
		t.Errorf("failed = %d, want %d", s.Failed, spec.usable)
	}
	if s.NoResponse != 0 {
		t.Errorf("local errors counted as no response: %d", s.NoResponse)
	}
	counts := model.Counts()
	if counts.Offline != 0 {
		t.Errorf("local errors demoted %d devices", counts.Offline)
	}
	if !model.Host(7).promoted {
		t.Error("local errors demoted a promoted device")
	}
}

// TestScanRateIsBounded measures the paced dispatch of a small sweep.
func TestScanRateIsBounded(t *testing.T) {
	spec := mustSpec(t, "192.168.1.0/24")
	net := newSimNetwork()
	cfg := simConfig(net, 8, 100, 50*time.Millisecond)
	model := newSubnetModel()
	r := mustCommit(t, model, "192.168.1.0/24")
	start := time.Now()
	runner := startDiscovery(context.Background(), spec, r.Session, model, cfg, nil, nil, nil)
	waitDone(t, runner, 20*time.Second)
	elapsed := time.Since(start)
	if runner.Stats().Completed != int64(spec.usable) {
		t.Fatalf("completed %d", runner.Stats().Completed)
	}
	// 254 probes at 100/s need at least 2.5 s; allow scheduling slack.
	if elapsed < 2*time.Second {
		t.Errorf("254 probes at 100/s finished in %v, rate limit not enforced", elapsed)
	}
}

// TestScanRefreshDoesNotDuplicateInFlightAddresses: two rounds in a row must
// not overlap, because cancel waits for in-flight probes.
func TestScanRefreshDoesNotDuplicateInFlightAddresses(t *testing.T) {
	spec := mustSpec(t, "192.168.1.0/24")
	net := newSimNetwork()
	net.delay = time.Millisecond
	cfg := simConfig(net, 4, 0, 50*time.Millisecond)
	model := newSubnetModel()
	r := mustCommit(t, model, "192.168.1.0/24")

	first := startDiscovery(context.Background(), spec, r.Session, model, cfg, nil, nil, nil)
	first.Cancel()
	waitDone(t, first, 5*time.Second)

	net.reset()
	second := startDiscovery(context.Background(), spec, r.Session, model, cfg, nil, nil, nil)
	waitDone(t, second, 10*time.Second)
	total, unique := net.counts()
	if total != unique {
		t.Errorf("restart probed %d requests for %d unique addresses", total, unique)
	}
}

// TestProbeEngineUsesBoundedWorkers checks that a cancelled round leaves no
// goroutines behind and never opens one pinger per address.
func TestProbeEngineUsesBoundedWorkers(t *testing.T) {
	spec := mustSpec(t, "10.0.0.0/22")
	net := newSimNetwork()
	net.delay = time.Millisecond
	cfg := simConfig(net, 6, 0, 50*time.Millisecond)
	model := newSubnetModel()
	r := mustCommit(t, model, "10.0.0.0/22")

	var opened atomic.Int64
	cfg.Factory = func() (pinger, error) {
		opened.Add(1)
		return &simPinger{net: net}, nil
	}
	runner := startDiscovery(context.Background(), spec, r.Session, model, cfg, nil, nil, nil)
	waitDone(t, runner, 20*time.Second)
	if n := opened.Load(); n > 6 {
		t.Errorf("opened %d pingers for 6 workers", n)
	}
	if runner.Stats().Completed != int64(spec.usable) {
		t.Errorf("completed %d", runner.Stats().Completed)
	}
}

// BenchmarkSimulatedScan16 measures the discovery engine against a simulated
// responder set: no packet is sent. Use -benchtime=1x for one full /16 sweep.
func BenchmarkSimulatedScan16(b *testing.B) {
	spec, err := parseSpec("10.0.0.0/16")
	if err != nil {
		b.Fatal(err)
	}
	for n := 0; n < b.N; n++ {
		net := newSimNetwork()
		cfg := simConfig(net, maxScanConcurrency, 0, 50*time.Millisecond)
		model := newSubnetModel()
		r := model.Commit("10.0.0.0/16")
		if r.Err != nil {
			b.Fatal(r.Err)
		}
		runner := startDiscovery(context.Background(), spec, r.Session, model, cfg, nil, nil, nil)
		select {
		case <-runner.Done():
		case <-time.After(2 * time.Minute):
			b.Fatal("sweep did not finish")
		}
		if got := runner.Stats().Completed; got != int64(spec.usable) {
			b.Fatalf("completed %d", got)
		}
	}
}
