package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func promotedModel(t *testing.T, cidr string, hosts ...int) (*subnetModel, netSpec, uint64) {
	t.Helper()
	m := newSubnetModel()
	r := mustCommit(t, m, cidr)
	spec := m.Spec()
	for _, i := range hosts {
		if !m.Observe(r.Session, i, true, true, 2) {
			t.Fatalf("Observe(%d) rejected", i)
		}
	}
	return m, spec, r.Session
}

// TestDiscoveryPromotesOnlyResponders covers promotion: only addresses that
// answered a discovery sweep are monitored.
func TestDiscoveryPromotesOnlyResponders(t *testing.T) {
	m, _, session := promotedModel(t, "192.168.1.0/24", 5, 9, 200)
	m.Observe(session, 6, true, false, 0)

	monitored := m.Targets(false)
	if len(monitored) != 3 {
		t.Fatalf("monitored targets = %v, want 3 promoted hosts", monitored)
	}
	for _, i := range monitored {
		if i == 6 {
			t.Error("a non-responder was monitored")
		}
	}
	discovery := m.Targets(true)
	if len(discovery) != 254 {
		t.Errorf("discovery targets = %d, want 254", len(discovery))
	}
}

// TestMonitorRoundCoversEveryTargetOnce checks fair scheduling: one round
// probes each monitored host exactly once.
func TestMonitorRoundCoversEveryTargetOnce(t *testing.T) {
	m, spec, session := promotedModel(t, "10.0.0.0/20", 1, 2, 3, 500, 4000)
	net := newSimNetwork()
	net.setRespond(spec.addr(1), true)
	net.setRespond(spec.addr(4000), false)
	cfg := simConfig(net, 3, 0, 50*time.Millisecond)

	runner := startMonitorRound(context.Background(), spec, session, m, cfg, 0, nil, nil)
	waitMonitor(t, runner, 5*time.Second)

	total, unique := net.counts()
	if total != 5 || unique != 5 {
		t.Errorf("round probed %d requests for %d hosts, want 5 each", total, unique)
	}
	if c := m.Counts(); c.Monitored != 5 || c.Online != 1 || c.Offline != 4 {
		t.Errorf("counts after round = %+v", c)
	}
}

// TestMonitorRoundsRotateStart covers the rotating offset that keeps every
// promoted host polled once a round.
func TestMonitorRoundsRotateStart(t *testing.T) {
	m, spec, session := promotedModel(t, "10.0.0.0/24", 10, 20, 30, 40)
	cfg := simConfig(newSimNetwork(), 1, 0, 50*time.Millisecond)

	firsts := make(map[int32]bool)
	for round := 0; round < 4; round++ {
		net := newSimNetwork()
		cfg.Factory = net.factory
		r := startMonitorRound(context.Background(), spec, session, m, cfg, round, nil, nil)
		waitMonitor(t, r, 5*time.Second)
		net.mu.Lock()
		first := net.order[0]
		net.mu.Unlock()
		i, ok := m.Spec().indexOf(first)
		if !ok {
			t.Fatalf("%v is not in the subnet", first)
		}
		firsts[int32(i)] = true
	}
	if len(firsts) < 3 {
		t.Errorf("rotation started on %d distinct hosts over 4 rounds", len(firsts))
	}
}

func TestMonitorMissMarksSuspectThenDiscoveryDemotes(t *testing.T) {
	m, _, session := promotedModel(t, "192.168.1.0/24", 42)
	m.Observe(session, 42, false, false, 0)
	if got := m.Host(42).state; got != stateSuspect {
		t.Fatalf("after one monitoring miss = %v, want suspect", got)
	}
	if !m.Host(42).promoted {
		t.Fatal("one monitoring miss demoted the device")
	}
	m.Observe(session, 42, true, false, 0)
	m.Observe(session, 42, true, false, 0)
	if m.Host(42).promoted {
		t.Fatal("two discovery misses did not demote the device")
	}
	if got := m.Host(42).state; got != stateLost {
		t.Errorf("demoted state = %v, want lost", got)
	}
}

func TestMonitorErrorKeepsOnlineState(t *testing.T) {
	m, spec, session := promotedModel(t, "192.168.1.0/24", 42)
	cfg := simConfig(newSimNetwork(), 1, 0, 50*time.Millisecond)
	cfg.Factory = func() (pinger, error) { return nil, errors.New("simulated ICMP failure") }
	r := startMonitorRound(context.Background(), spec, session, m, cfg, 0, nil, nil)
	waitMonitor(t, r, 5*time.Second)

	c := m.Counts()
	if c.Online != 1 || c.Offline != 0 {
		t.Errorf("counts after a failed ICMP round = %+v", c)
	}
	if got := m.Host(42).state; got != stateResponding {
		t.Errorf("promoted host state after ICMP failure = %v", got)
	}
}

// TestMonitorRoundCancelKeepsState: cancelling a round mid-flight must not
// mark untouched devices offline.
func TestMonitorRoundCancelKeepsState(t *testing.T) {
	m, spec, session := promotedModel(t, "10.0.0.0/22", 1, 2, 3, 4, 5, 6)
	net := newSimNetwork()
	for _, i := range []int{1, 2, 3, 4, 5, 6} {
		net.setRespond(spec.addr(i), true)
	}
	net.delay = 20 * time.Millisecond
	cfg := simConfig(net, 1, 0, 50*time.Millisecond)
	r := startMonitorRound(context.Background(), spec, session, m, cfg, 0, nil, nil)
	time.Sleep(10 * time.Millisecond)
	r.Cancel()
	waitMonitor(t, r, 5*time.Second)

	for _, i := range []int{1, 2, 3, 4, 5, 6} {
		if got := m.Host(i).state; got != stateResponding {
			t.Errorf("host %d state after cancel = %v", i, got)
		}
	}
}

func TestFormatMonitorLine(t *testing.T) {
	c := hostCounts{Monitored: 12, Online: 10, Offline: 2}
	line := formatMonitorLine(monitorOn, c, 1000, 65534)
	for _, want := range []string{"12 devices", "10 online", "2 offline", "1,000 ms"} {
		if !strings.Contains(line, want) {
			t.Errorf("monitor line %q missing %q", line, want)
		}
	}
	if off := formatMonitorLine(monitorOff, c, 1000, 65534); !strings.Contains(off, "off") {
		t.Errorf("off line = %q", off)
	}
}

func waitMonitor(t *testing.T, r *monitorRunner, limit time.Duration) {
	t.Helper()
	select {
	case <-r.Done():
	case <-time.After(limit):
		t.Fatalf("monitoring round did not finish within %v", limit)
	}
}
