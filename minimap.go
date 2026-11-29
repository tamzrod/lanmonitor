package main

// Minimap geometry and aggregation. All arithmetic is in device pixels and is
// independent of GDI so it can be tested on any platform.
//
// The logical canvas is square, so the minimap is square too: it is an exact
// scaled copy of the map and is never stretched on one axis.
const (
	minimapMargin  = 10
	minimapMaxSide = 168
	minimapMinSide = 48
)

// minimap is the on-screen overview of the whole subnet. cols and rows are the
// number of aggregated minimap pixels; each covers a block of canvas cells.
type minimap struct {
	X, Y, W, H int
	Cols, Rows int
}

func (m minimap) empty() bool { return m.W <= 0 || m.H <= 0 || m.Cols <= 0 || m.Rows <= 0 }

// block returns the canvas cell range covered by minimap pixel (mc, mr).
func (m minimap) block(spec netSpec, mc, mr int) (c0, r0, c1, r1 int) {
	c0 = mc * spec.cols / m.Cols
	r0 = mr * spec.rows / m.Rows
	c1 = (mc+1)*spec.cols/m.Cols - 1
	r1 = (mr+1)*spec.rows/m.Rows - 1
	if c1 < c0 {
		c1 = c0
	}
	if r1 < r0 {
		r1 = r0
	}
	return
}

// pixelRectLocal returns the rectangle of minimap pixel (mc, mr) inside the
// minimap's own bitmap, whose top-left corner is the origin. The renderer
// indexes that bitmap with these coordinates, so they are clamped to its size.
func (m minimap) pixelRectLocal(mc, mr int) (x, y, w, h int) {
	x0 := mc * m.W / m.Cols
	x1 := (mc + 1) * m.W / m.Cols
	y0 := mr * m.H / m.Rows
	y1 := (mr + 1) * m.H / m.Rows
	if x1 <= x0 {
		x1 = x0 + 1
	}
	if y1 <= y0 {
		y1 = y0 + 1
	}
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > m.W {
		x1 = m.W
	}
	if y1 > m.H {
		y1 = m.H
	}
	return x0, y0, x1 - x0, y1 - y0
}

// pixelRect returns the client rectangle of minimap pixel (mc, mr).
func (m minimap) pixelRect(mc, mr int) (x, y, w, h int) {
	x, y, w, h = m.pixelRectLocal(mc, mr)
	return x + m.X, y + m.Y, w, h
}

// fillMinimapPixels paints the aggregated states into the minimap's own
// device-sized pixel buffer, one BGRA word per pixel with the top-left corner
// at index 0. It reports false when the geometry and the buffers disagree, so a
// stale size can never write outside the bitmap.
func fillMinimapPixels(px []uint32, m minimap, states []hostState) bool {
	if m.empty() || len(px) < m.W*m.H || len(states) < m.Cols*m.Rows {
		return false
	}
	for i := 0; i < m.W*m.H; i++ {
		px[i] = 0xFFFFFFFF
	}
	for mr := 0; mr < m.Rows; mr++ {
		for mc := 0; mc < m.Cols; mc++ {
			x, y, w, h := m.pixelRectLocal(mc, mr)
			c := dibColor(stateColor(states[mr*m.Cols+mc]))
			for yy := y; yy < y+h; yy++ {
				rowOff := yy * m.W
				for xx := x; xx < x+w; xx++ {
					px[rowOff+xx] = c
				}
			}
		}
	}
	return true
}

// contains reports whether a client point is inside the minimap.
func (m minimap) contains(x, y int) bool {
	return x >= m.X && y >= m.Y && x < m.X+m.W && y < m.Y+m.H
}

// pixelAt maps a client point to the minimap pixel under it.
func (m minimap) pixelAt(x, y int) (int, int, bool) {
	if !m.contains(x, y) {
		return 0, 0, false
	}
	mc := (x - m.X) * m.Cols / m.W
	mr := (y - m.Y) * m.Rows / m.H
	if mc >= m.Cols {
		mc = m.Cols - 1
	}
	if mr >= m.Rows {
		mr = m.Rows - 1
	}
	return mc, mr, true
}

// viewportRect returns the rectangle of the minimap that represents the part of
// the subnet currently visible in the canvas.
func (m minimap) viewportRect(spec netSpec, v *canvasView) (x, y, w, h int) {
	c0, r0, c1, r1 := v.visibleCells()
	if c1 < c0 || r1 < r0 {
		return 0, 0, 0, 0
	}
	x0 := m.X + c0*m.W/spec.cols
	x1 := m.X + (c1+1)*m.W/spec.cols
	y0 := m.Y + r0*m.H/spec.rows
	y1 := m.Y + (r1+1)*m.H/spec.rows
	if x1 <= x0 {
		x1 = x0 + 1
	}
	if y1 <= y0 {
		y1 = y0 + 1
	}
	return x0, y0, x1 - x0, y1 - y0
}

// worldAt maps a client point on the minimap to the centre of the canvas cell
// under it.
func (m minimap) worldAt(spec netSpec, x, y int) (float64, float64, bool) {
	mc, mr, ok := m.pixelAt(x, y)
	if !ok {
		return 0, 0, false
	}
	c0, r0, c1, r1 := m.block(spec, mc, mr)
	cx := (float64(c0) + float64(c1) + 1) / 2 * cellW
	cy := (float64(r0) + float64(r1) + 1) / 2 * cellH
	return cx, cy, true
}

// minimapFor returns the minimap placement and whether it should be shown. It
// is hidden once the entire subnet is visible with clearly readable cells, so
// it never obstructs a small or a fully zoomed-in map. The minimap is square and
// scales with the available client area; it is never stretched on one axis.
func minimapFor(spec netSpec, v *canvasView, fontPx int) (minimap, bool) {
	area := v.area
	if spec.cols == 0 || area.W < 160 || area.H < 120 {
		return minimap{}, false
	}
	cw, ch := v.cellSize()
	wholeMapVisible := float64(spec.cols)*cw <= float64(area.W)+1 &&
		float64(spec.rows)*ch <= float64(area.H)+1
	if wholeMapVisible && cw >= 6 && ch >= 5 {
		return minimap{}, false
	}

	side := minimapMaxSide
	// Never take more than half of either dimension, so the canvas behind the
	// minimap stays usable.
	if maxW := (area.W - 3*minimapMargin) / 2; maxW < side {
		side = maxW
	}
	if maxH := (area.H - 3*minimapMargin) / 2; maxH < side {
		side = maxH
	}
	if side < minimapMinSide {
		return minimap{}, false
	}

	return minimap{
		X:    area.X + area.W - side - minimapMargin,
		Y:    area.Y + area.H - side - minimapMargin,
		W:    side,
		H:    side,
		Cols: side,
		Rows: side,
	}, true
}

// aggregateState reduces the states of one minimap block to a single state.
func aggregateState(states []hostState) hostState {
	best := stateUnscanned
	bestPriority := -1
	for _, s := range states {
		if p := statePriority(s); p > bestPriority {
			best = s
			bestPriority = p
		}
	}
	return best
}
