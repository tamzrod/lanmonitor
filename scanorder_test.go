package main

import (
	"math"
	"strconv"
	"testing"
)

func TestReverseBits(t *testing.T) {
	cases := []struct {
		v    uint32
		bits uint
		want uint32
	}{
		{0, 4, 0},
		{1, 4, 8},
		{2, 4, 4},
		{3, 4, 12},
		{8, 4, 1},
		{15, 4, 15},
		{1, 8, 128},
		{0x55, 8, 0xAA},
	}
	for _, tc := range cases {
		if got := reverseBits(tc.v, tc.bits); got != tc.want {
			t.Errorf("reverseBits(%d, %d) = %d, want %d", tc.v, tc.bits, got, tc.want)
		}
	}
}

func TestInterlacedSlotsIsAPermutation(t *testing.T) {
	for _, g := range [][2]int{{16, 16}, {32, 16}, {32, 32}, {64, 32}, {256, 256}} {
		cols, rows := g[0], g[1]
		order := interlacedSlots(cols, rows)
		slots := cols * rows
		if len(order) != slots {
			t.Fatalf("%dx%d: %d entries, want %d", cols, rows, len(order), slots)
		}
		seen := make([]bool, slots)
		for _, s := range order {
			if s < 0 || int(s) >= slots || seen[s] {
				t.Fatalf("%d slots: bad or duplicate slot %d", slots, s)
			}
			seen[s] = true
		}
	}
}

// TestScanOrderIsDeterministicAndComplete covers every supported subnet.
func TestScanOrderIsDeterministicAndComplete(t *testing.T) {
	for ones := minPrefix; ones <= maxPrefix; ones++ {
		spec, err := parseSpec(cidrForPrefix(ones))
		if err != nil {
			t.Fatal(err)
		}
		order := scanOrder(spec)
		if len(order) != spec.usable {
			t.Fatalf("/%d order has %d entries, want %d", ones, len(order), spec.usable)
		}
		seen := make([]bool, spec.usable+1)
		for _, i := range order {
			if i < 1 || int(i) > spec.usable {
				t.Fatalf("/%d order contains out-of-range host %d", ones, i)
			}
			if seen[i] {
				t.Fatalf("/%d order repeats host %d", ones, i)
			}
			seen[i] = true
		}
		again := scanOrder(spec)
		for k := range order {
			if order[k] != again[k] {
				t.Fatalf("/%d order is not deterministic at %d", ones, k)
			}
		}
	}
}

// TestScanOrderIsInterlaced checks that consecutive probes are spatially far
// apart rather than a sequential sweep. The mean distance between consecutive
// slots must be a large fraction of the subsampled map width.
func TestScanOrderIsInterlaced(t *testing.T) {
	spec, err := parseSpec("10.0.0.0/16")
	if err != nil {
		t.Fatal(err)
	}
	order := scanOrder(spec)
	total, n := 0.0, 0
	for k := 1; k < len(order) && n < 2000; k++ {
		c0, r0 := spec.slotXY(spec.slotOf(int(order[k-1])))
		c1, r1 := spec.slotXY(spec.slotOf(int(order[k])))
		d := math.Hypot(float64(c1-c0), float64(r1-r0))
		total += d
		n++
	}
	mean := total / float64(n)
	// A sequential sweep has a mean distance of 1 cell.
	if mean < 20 {
		t.Errorf("mean slot distance between consecutive probes = %.1f cells, want >= 20", mean)
	}

	// The first 16 probes must not be one row or one column.
	rows := map[int]bool{}
	cols := map[int]bool{}
	for k := 0; k < 16; k++ {
		c, r := spec.slotXY(spec.slotOf(int(order[k])))
		rows[r] = true
		cols[c] = true
	}
	if len(rows) < 4 || len(cols) < 4 {
		t.Errorf("first 16 probes occupy %d rows and %d columns", len(rows), len(cols))
	}
}

func cidrForPrefix(ones int) string {
	return "10.0.0.0/" + strconv.Itoa(ones)
}

func TestQueueHintGetsPriorityWithoutStarvingBackground(t *testing.T) {
	spec, err := parseSpec("10.0.0.0/20")
	if err != nil {
		t.Fatal(err)
	}
	q := newDiscoveryQueue(spec)
	// Hint the last 200 addresses; without hints they would be dispatched last.
	hint := make([]int32, 0, 200)
	for i := spec.usable - 199; i <= spec.usable; i++ {
		hint = append(hint, int32(i))
	}
	if added := q.Hint(hint); added != len(hint) {
		t.Fatalf("Hint added %d, want %d", added, len(hint))
	}

	first := make([]int32, 0, 40)
	for k := 0; k < 40; k++ {
		i, ok := q.Next()
		if !ok {
			t.Fatal("queue ran dry")
		}
		first = append(first, i)
	}
	inHint := map[int32]bool{}
	for _, i := range hint {
		inHint[i] = true
	}
	viewportSeen := 0
	backgroundSeen := 0
	for _, i := range first {
		if inHint[i] {
			viewportSeen++
		} else {
			backgroundSeen++
		}
	}
	if viewportSeen < 20 {
		t.Errorf("only %d of the first 40 probes came from the viewport", viewportSeen)
	}
	if backgroundSeen == 0 {
		t.Error("background discovery was starved by the viewport queue")
	}
}

func TestQueueNeverDuplicatesAndCompletes(t *testing.T) {
	for _, cidr := range []string{"192.168.1.0/24", "10.0.0.0/20", "10.0.0.0/16"} {
		spec, err := parseSpec(cidr)
		if err != nil {
			t.Fatal(err)
		}
		q := newDiscoveryQueue(spec)
		q.Hint([]int32{1, 2, 3, 4, 5, 5000, 30000})
		seen := make(map[int32]bool, spec.usable)
		count := 0
		for {
			i, ok := q.Next()
			if !ok {
				break
			}
			if seen[i] {
				t.Fatalf("%s dispatched host %d twice", cidr, i)
			}
			seen[i] = true
			count++
		}
		if count != spec.usable {
			t.Errorf("%s dispatched %d hosts, want %d", cidr, count, spec.usable)
		}
		if !q.Complete() || q.Remaining() != 0 {
			t.Errorf("%s queue reports remaining %d", cidr, q.Remaining())
		}
	}
}

// TestQueueViewportMoveDoesNotResetProgress models a viewport move during a
// scan: the counters keep their values and no address is re-dispatched.
func TestQueueViewportMoveDoesNotResetProgress(t *testing.T) {
	spec, err := parseSpec("10.0.0.0/16")
	if err != nil {
		t.Fatal(err)
	}
	q := newDiscoveryQueue(spec)
	first := map[int32]bool{}
	var order []int32
	for k := 0; k < 5000; k++ {
		i, ok := q.Next()
		if !ok {
			t.Fatal("queue ran dry")
		}
		first[i] = true
		order = append(order, i)
	}
	if q.Remaining() != spec.usable-5000 {
		t.Fatalf("remaining after 5000 = %d", q.Remaining())
	}

	moved := make([]int32, 0, 3000)
	for i := int32(1); i <= 3000; i++ {
		moved = append(moved, i)
	}
	q.Hint(moved)

	for {
		i, ok := q.Next()
		if !ok {
			break
		}
		if first[i] {
			t.Fatalf("host %d dispatched again after the viewport move", i)
		}
		first[i] = true
	}
	if len(first) != spec.usable {
		t.Errorf("coverage after viewport move = %d, want %d", len(first), spec.usable)
	}
}

func TestQueueHintIgnoresClaimedAndDuplicateHints(t *testing.T) {
	spec, err := parseSpec("192.168.1.0/24")
	if err != nil {
		t.Fatal(err)
	}
	q := newDiscoveryQueue(spec)
	claimed, _ := q.Next()
	if added := q.Hint([]int32{claimed}); added != 0 {
		t.Errorf("hint added an already dispatched host")
	}
	if added := q.Hint([]int32{10, 11, 12}); added != 3 {
		t.Errorf("first hint added %d", added)
	}
	if added := q.Hint([]int32{10, 11, 12}); added != 0 {
		t.Errorf("repeated hint added %d duplicates", added)
	}
}
