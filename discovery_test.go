package main

import (
	"context"
	"testing"
	"time"
)

// TestViewportFirstDiscoveryRevealsVisibleCellsFirst checks that a hinted
// viewport is probed early while background discovery still makes progress.
func TestViewportFirstDiscoveryRevealsVisibleCellsFirst(t *testing.T) {
	spec := mustSpec(t, "10.0.0.0/18")
	net := newSimNetwork()
	net.delay = 2 * time.Millisecond
	cfg := simConfig(net, 4, 60, 50*time.Millisecond)
	model := newSubnetModel()
	r := mustCommit(t, model, "10.0.0.0/18")

	// Hint 40 addresses from the far end of the map.
	hint := make([]int32, 0, 40)
	for i := spec.usable - 39; i <= spec.usable; i++ {
		hint = append(hint, int32(i))
	}
	started := time.Now()
	runner := startDiscovery(context.Background(), spec, r.Session, model, cfg, hint, nil, nil)

	waitUntil := time.Now().Add(10 * time.Second)
	for runner.Stats().Dispatched < 40 && time.Now().Before(waitUntil) {
		time.Sleep(2 * time.Millisecond)
	}
	var visibleDone int
	for _, i := range hint {
		if st := model.Host(int(i)).state; st != stateUnscanned && st != stateInProgress {
			visibleDone++
		}
	}
	early := time.Since(started)
	if visibleDone < 30 {
		t.Errorf("only %d of 40 hinted cells were probed in the first %v", visibleDone, early)
	}
	runner.Cancel()
	waitDone(t, runner, 10*time.Second)
}

// TestDiscoveryContinuesOutsideViewportAndCompletes: moving the viewport
// mid-scan must not restart the cycle, must not duplicate probes and must still
// cover the whole subnet.
func TestDiscoveryContinuesOutsideViewportAndCompletes(t *testing.T) {
	spec := mustSpec(t, "10.0.0.0/22")
	net := newSimNetwork()
	net.delay = time.Millisecond
	cfg := simConfig(net, 4, 200, 50*time.Millisecond)
	model := newSubnetModel()
	r := mustCommit(t, model, "10.0.0.0/22")

	firstHint := make([]int32, 0, 100)
	for i := 1; i <= 100; i++ {
		firstHint = append(firstHint, int32(i))
	}
	runner := startDiscovery(context.Background(), spec, r.Session, model, cfg, firstHint, nil, nil)
	for runner.Stats().Dispatched < 100 {
		time.Sleep(time.Millisecond)
	}
	progress := runner.Stats().Completed

	secondHint := make([]int32, 0, 200)
	for i := 400; i < 600; i++ {
		secondHint = append(secondHint, int32(i))
	}
	runner.HintViewport(secondHint)
	if runner.Stats().Completed < progress {
		t.Error("the viewport move reset the progress counter")
	}

	waitDone(t, runner, 30*time.Second)
	s := runner.Stats()
	if s.Completed != int64(spec.usable) {
		t.Fatalf("completed %d, want %d", s.Completed, spec.usable)
	}
	total, unique := net.counts()
	if total != spec.usable || unique != spec.usable {
		t.Errorf("probed %d requests for %d unique addresses, want %d", total, unique, spec.usable)
	}
}

// TestViewportHintAfterCompletionIsIgnored makes sure a finished runner does
// not accept more hints.
func TestViewportHintAfterCompletionIsIgnored(t *testing.T) {
	spec := mustSpec(t, "192.168.1.0/24")
	cfg := simConfig(newSimNetwork(), 4, 0, 50*time.Millisecond)
	model := newSubnetModel()
	r := mustCommit(t, model, "192.168.1.0/24")
	runner := startDiscovery(context.Background(), spec, r.Session, model, cfg, nil, nil, nil)
	waitDone(t, runner, 10*time.Second)
	if added := runner.HintViewport([]int32{1, 2, 3}); added != 0 {
		t.Errorf("hint after completion added %d", added)
	}
}
