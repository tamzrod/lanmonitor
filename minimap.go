package main

// Minimap geometry and aggregation. All arithmetic is in device pixels and is
// independent of GDI so it can be tested on any platform.
const (
	minimapMargin = 10
	minimapMaxW   = 190
	minimapMaxH   = 140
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

// pixelRect returns the device rectangle of minimap pixel (mc, mr).
func (m minimap) pixelRect(mc, mr int) (x, y, w, h int) {
	x0 := m.X + mc*m.W/m.Cols
	x1 := m.X + (mc+1)*m.W/m.Cols
	y0 := m.Y + mr*m.H/m.Rows
	y1 := m.Y + (mr+1)*m.H/m.Rows
	if x1 <= x0 {
		x1 = x0 + 1
	}
	if y1 <= y0 {
		y1 = y0 + 1
	}
	return x0, y0, x1 - x0, y1 - y0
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
// it never obstructs a small or a fully zoomed-in map.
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

	worldW := float64(spec.cols)
	worldH := float64(spec.rows)
	maxW := minimapMaxW
	maxH := minimapMaxH
	if area.W < 2*maxW+3*minimapMargin {
		maxW = (area.W - 3*minimapMargin) / 2
	}
	if area.H < 2*maxH+3*minimapMargin {
		maxH = (area.H - 3*minimapMargin) / 2
	}
	if maxW < 40 || maxH < 40 {
		return minimap{}, false
	}

	w := maxW
	h := int(float64(w) * worldH / worldW)
	if h > maxH {
		h = maxH
		w = int(float64(h) * worldW / worldH)
	}
	if w < 20 || h < 20 {
		return minimap{}, false
	}

	m := minimap{
		X:    area.X + area.W - w - minimapMargin,
		Y:    area.Y + area.H - h - minimapMargin,
		W:    w,
		H:    h,
		Cols: w,
		Rows: h,
	}
	if m.Cols > spec.cols {
		m.Cols = spec.cols
	}
	if m.Rows > spec.rows {
		m.Rows = spec.rows
	}
	return m, true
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
