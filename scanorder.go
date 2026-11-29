package main

import (
	"sort"
	"sync"
)

// Progressive discovery order.
//
// Slots are visited in bit-reversed Morton order. Consecutive probes therefore land in
// distant parts of the subnet, so the map fills in like an interlaced image
// instead of sweeping from the first address to the last. The permutation is
// deterministic: the same subnet always produces the same order, which makes
// tests and field comparisons reproducible.
func reverseBits(v uint32, bits uint) uint32 {
	var r uint32
	for i := uint(0); i < bits; i++ {
		r = (r << 1) | (v & 1)
		v >>= 1
	}
	return r
}

// interlacedSlots returns the canvas slots in a deterministic order that
// reveals the whole map early: the slot number is a Morton code and probes walk
// Morton codes in bit-reversed order, so consecutive probes jump across both
// axes instead of sweeping rows. The canvas is square but its side is only a
// power of two for /16, /18, /20, /22 and /24, so codes that land outside the
// grid are skipped. The mapping stays a bijection: every cell inside the grid
// is produced exactly once and no slot is repeated.
func interlacedSlots(cols, rows int) []int32 {
	colBits := bitsFor(cols)
	rowBits := bitsFor(rows)
	// Bit 2b of the Morton code carries row bit b, bit 2b+1 carries column bit b.
	// Reversing all colBits+rowBits bits visits the coarse quadrants first and
	// refines them, which spreads early probes over the whole map.
	total := colBits + rowBits
	out := make([]int32, 0, cols*rows)
	for k := 0; k < 1<<uint(total); k++ {
		m := reverseBits(uint32(k), uint(total))
		col, row := deinterleaveMorton(m, colBits, rowBits)
		if int(col) >= cols || int(row) >= rows {
			continue
		}
		out = append(out, int32(int(row)*cols+int(col)))
	}
	return out
}
func bitsFor(n int) int {
	bits := 0
	for 1<<bits < n {
		bits++
	}
	return bits
}

// deinterleaveMorton walks the code bits alternately: one row bit, one column
// bit while both axes still have bits left. Reversing the code therefore
// refines both axes from coarse to fine.
func deinterleaveMorton(m uint32, colBits, rowBits int) (col, row uint32) {
	pos := 0
	for b := 0; b < colBits || b < rowBits; b++ {
		if b < rowBits {
			if m&(1<<uint(pos)) != 0 {
				row |= 1 << uint(b)
			}
			pos++
		}
		if b < colBits {
			if m&(1<<uint(pos)) != 0 {
				col |= 1 << uint(b)
			}
			pos++
		}
	}
	return col, row
}

// scanOrder returns every usable host index in discovery order. The network and
// broadcast slots are excluded; every other address appears exactly once.
func scanOrder(spec netSpec) []int32 {
	out := make([]int32, 0, spec.usable)
	for _, slot := range interlacedSlots(spec.cols, spec.rows) {
		i := int(slot) + 1
		if i >= 1 && i <= spec.usable {
			out = append(out, int32(i))
		}
	}
	return out
}

// viewportBurst is the number of viewport-first probes dispatched between two
// background probes. The background stream is never paused, so viewport-first
// discovery cannot starve the rest of the subnet.
const viewportBurst = 8

// discoveryQueue decides the order in which the remaining addresses of one
// discovery cycle are dispatched. It never dispatches an address twice and it
// never revisits a finished address, so a viewport change only reorders the
// work that is still pending.
type discoveryQueue struct {
	spec netSpec

	order  []int32
	rank   []int32
	cursor int

	claimed []bool
	done    int

	pending   []int32
	inPending []bool

	quota        int
	burst        int
	claimedCount int

	// Hint runs on the UI thread while Next runs on the dispatcher goroutine.
	mu sync.Mutex
}

func newDiscoveryQueue(spec netSpec) *discoveryQueue {
	order := scanOrder(spec)
	rank := make([]int32, spec.usable+1)
	for pos, i := range order {
		rank[i] = int32(pos)
	}
	return &discoveryQueue{
		spec:      spec,
		order:     order,
		rank:      rank,
		claimed:   make([]bool, spec.usable+1),
		inPending: make([]bool, spec.usable+1),
		quota:     viewportBurst,
		burst:     viewportBurst,
	}
}

// Total is the number of usable addresses the cycle covers.
func (q *discoveryQueue) Total() int { return q.spec.usable }

// Remaining is the number of addresses not dispatched yet.
func (q *discoveryQueue) Remaining() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.spec.usable - q.claimedCount
}

// Hint adds the visible addresses to the viewport-first queue. Addresses that
// were dispatched already, or are queued already, are ignored, so a viewport
// move never duplicates a request and never restarts the cycle. The visible
// addresses are ordered by their interlaced rank, which keeps the progressive
// fill pattern inside the viewport.
func (q *discoveryQueue) Hint(indexes []int32) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	var added []int32
	for _, i := range indexes {
		if i < 1 || int(i) > q.spec.usable {
			continue
		}
		if q.claimed[i] || q.inPending[i] {
			continue
		}
		q.inPending[i] = true
		added = append(added, i)
	}
	sort.Slice(added, func(a, b int) bool { return q.rank[added[a]] < q.rank[added[b]] })
	q.pending = append(q.pending, added...)
	return len(added)
}

// Next returns the next address to dispatch. Viewport addresses are served in
// bursts of viewportBurst, interleaved with one background address, which is a
// fair weighted round-robin rather than a priority queue.
func (q *discoveryQueue) Next() (int32, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for {
		if q.quota > 0 && len(q.pending) > 0 {
			i := q.pending[0]
			q.pending = q.pending[1:]
			q.inPending[i] = false
			if q.claimed[i] {
				q.quota--
				continue
			}
			q.claimed[i] = true
			q.claimedCount++
			q.quota--
			return i, true
		}
		for q.cursor < len(q.order) {
			i := q.order[q.cursor]
			q.cursor++
			if q.claimed[i] {
				continue
			}
			q.claimed[i] = true
			q.claimedCount++
			q.quota = q.burst
			return i, true
		}
		if len(q.pending) == 0 {
			return 0, false
		}
		q.quota = q.burst
	}
}

// Complete reports whether every usable address of the cycle was dispatched.
func (q *discoveryQueue) Complete() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.claimedCount >= q.spec.usable
}
