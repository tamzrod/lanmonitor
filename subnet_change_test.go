package main

import "testing"

// TestSubnetChangeRendersEveryPrefix walks the pipeline an applied CIDR runs:
// commit from a scanned /24, rebuild the logical grid, fit the canvas, then
// paint it. Every supported prefix must render without an out-of-range index,
// with or without a minimap. The field crash after pressing Enter was a panic in
// this pipeline, so the arithmetic is pinned here for every size.
func TestSubnetChangeRendersEveryPrefix(t *testing.T) {
	for ones := minPrefix; ones <= maxPrefix; ones++ {
		c := newSubnetController()
		before := c.Select("192.168.1.0/24")
		if before.Err != nil {
			t.Fatal(before.Err)
		}
		for i := 1; i <= before.Spec.usable; i += 3 {
			c.Model().Observe(before.Session, i, true, i%2 == 0, uint32(i))
		}

		c.SetText("10.0.0.9/" + itoaTest(ones))
		r := c.CommitPending()
		if r.Err != nil || !r.Changed {
			t.Fatalf("/%d: commit changed=%v err=%v", ones, r.Changed, r.Err)
		}

		v := newCanvasView(1)
		v.setArea(clientRect{X: 12, Y: 126, W: 756, H: 466})
		v.setSpec(r.Spec)
		v.fit()

		lo, hi, ok := v.visibleIndexRange()
		if !ok {
			t.Fatalf("/%d: nothing visible after fit", ones)
		}
		buf := c.Model().SnapshotRange(lo, hi+1, nil)
		if len(buf) != hi-lo+1 {
			t.Fatalf("/%d: snapshot has %d records for %d hosts", ones, len(buf), hi-lo+1)
		}
		level := v.level(17)
		for i := lo; i <= hi; i++ {
			_ = buf[i-lo].state
			_ = cellLabel(i)
			x, y, w, h := v.cellDeviceRect(i)
			if w <= 0 || h <= 0 {
				t.Fatalf("/%d: host %d has an empty device rect at %v", ones, i, level)
			}
			_ = x + y
		}

		if mm, shown := minimapFor(v.spec, v, 17); shown {
			states := c.Model().MinimapStates(v.spec, mm)
			px := make([]uint32, mm.W*mm.H)
			if !fillMinimapPixels(px, mm, states) {
				t.Fatalf("/%d: minimap fill refused %dx%d", ones, mm.W, mm.H)
			}
			vx, vy, vw, vh := mm.viewportRect(v.spec, v)
			if vw > 0 && vh > 0 {
				if vx < mm.X || vy < mm.Y || vx+vw > mm.X+mm.W || vy+vh > mm.Y+mm.H {
					t.Fatalf("/%d: viewport frame %d,%d %dx%d leaves the minimap", ones, vx, vy, vw, vh)
				}
			}
		}

		// A progress message from the replaced sweep must not touch the new map.
		for _, i := range []int{1, 2, 254, r.Spec.usable} {
			if c.Model().MarkPending(before.Session, i) {
				t.Fatalf("/%d: old session marked host %d pending", ones, i)
			}
			if c.Model().Observe(before.Session, i, true, true, 1) {
				t.Fatalf("/%d: old session updated host %d", ones, i)
			}
		}
	}
}

func itoaTest(n int) string {
	if n == 0 {
		return "0"
	}
	var b [4]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
