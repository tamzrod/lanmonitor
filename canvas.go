package main

import (
	"math"
	"strconv"
)

// Canvas layout in 96-DPI logical units. The canvas is square and so is the
// cell: Version 4 draws a classic defragmenter grid of solid square cells with
// an even gap on both axes. A /24 is 16x16 cells of 28x28 logical units.
const (
	cellW     = 28.0
	cellH     = 28.0
	cellFillW = 26.0
	cellFillH = 26.0

	// canvasLeft/canvasTop/canvasBottom keep the Version 3 header and status
	// rows where they were.
	canvasLeft  = 12
	canvasTop   = 126
	canvasRight = 12
	canvasFoot  = 28

	minZoom = 0.01
	maxZoom = 8.0
)

// clientRect is a device-pixel rectangle of the canvas area.
type clientRect struct {
	X, Y, W, H int
}

func (r clientRect) empty() bool { return r.W <= 0 || r.H <= 0 }

// detailLevel is the amount of information a cell can show at the current zoom.
type detailLevel int

const (
	detailAggregate detailLevel = iota // subpixel cells: one blocked bitmap
	detailHeat                         // very small: colour only, no gaps
	detailColor                        // small: colour with a gap between cells
	detailAbbrev                       // medium: abbreviated address and colour
	detailFull                         // large: address label and colour
)

func (d detailLevel) String() string {
	switch d {
	case detailFull:
		return "full"
	case detailAbbrev:
		return "abbrev"
	case detailColor:
		return "color"
	case detailHeat:
		return "heat"
	default:
		return "aggregate"
	}
}

// detailLevelFor picks the level of detail for a cell of the given device size.
// fontPx is the height of the full-detail font in device pixels. Text is only
// requested when the cell really has room for it.
func detailLevelFor(w, h float64, fontPx int) detailLevel {
	switch {
	case w >= 24 && h >= float64(fontPx)+3:
		return detailFull
	case w >= 16 && h >= 9:
		return detailAbbrev
	case w >= 3 && h >= 3:
		return detailColor
	case w >= 1 && h >= 1:
		return detailHeat
	default:
		return detailAggregate
	}
}

// labelForText returns the short label drawn inside a cell. The final octet is
// enough to identify a host inside the cell; hover and the context menu show
// the full address.
func cellLabel(i int) string {
	return strconv.Itoa(i & 0xff)
}

// canvasView is the resolution-independent viewport. World coordinates are in
// 96-DPI logical units, device coordinates are client pixels. zoom=1 means one
// natural cell, dpi is device pixels per logical unit.
type canvasView struct {
	spec    netSpec
	zoom    float64
	dpi     float64
	originX float64 // world coordinate shown at the canvas area's left edge
	originY float64 // world coordinate shown at the canvas area's top edge
	area    clientRect
}

func newCanvasView(dpi float64) *canvasView {
	if dpi <= 0 {
		dpi = 1
	}
	return &canvasView{zoom: 1, dpi: dpi}
}

// scale is the number of device pixels per world unit.
func (v *canvasView) scale() float64 { return v.zoom * v.dpi }

func (v *canvasView) worldSize() (w, h float64) {
	return float64(v.spec.cols) * cellW, float64(v.spec.rows) * cellH
}

// setSpec resets the camera when the committed subnet changes. A /24 opens at
// its natural size (zoom 1) and is centred only when the window is larger than
// the map, so the original compact appearance is preserved.
func (v *canvasView) setSpec(spec netSpec) {
	v.spec = spec
	v.zoom = 1
	v.originX = 0
	v.originY = 0
	v.clamp()
}

func (v *canvasView) setDPI(dpi float64) {
	if dpi <= 0 {
		return
	}
	v.dpi = dpi
	v.clamp()
}

// setArea updates the canvas area without moving the world point at its centre.
// An empty rectangle, which is what a minimised window reports, is ignored so
// minimising cannot move the camera.
func (v *canvasView) setArea(r clientRect) {
	if r.empty() {
		return
	}
	cx, cy := v.centreWorld()
	v.area = r
	v.centreOn(cx, cy)
}

func (v *canvasView) centreWorld() (float64, float64) {
	return v.originX + float64(v.area.W)/2/v.scale(),
		v.originY + float64(v.area.H)/2/v.scale()
}

func (v *canvasView) centreOn(wx, wy float64) {
	v.originX = wx - float64(v.area.W)/2/v.scale()
	v.originY = wy - float64(v.area.H)/2/v.scale()
	v.clamp()
}

// clamp keeps the map inside the viewport: centred when it is smaller than the
// viewport and edge-locked when it is larger.
func (v *canvasView) clamp() {
	if v.spec.cols == 0 || v.area.empty() {
		return
	}
	worldW, worldH := v.worldSize()
	viewW := float64(v.area.W) / v.scale()
	viewH := float64(v.area.H) / v.scale()

	if viewW >= worldW {
		v.originX = (worldW - viewW) / 2
	} else {
		v.originX = math.Max(0, math.Min(v.originX, worldW-viewW))
	}
	if viewH >= worldH {
		v.originY = (worldH - viewH) / 2
	} else {
		v.originY = math.Max(0, math.Min(v.originY, worldH-viewH))
	}
}

// zoomAt multiplies the zoom while keeping the world point under the cursor
// fixed. x and y are client pixels.
func (v *canvasView) zoomAt(x, y int, factor float64) {
	if factor <= 0 {
		return
	}
	wx, wy := v.deviceToWorld(x, y)
	z := v.zoom * factor
	if z < minZoom {
		z = minZoom
	}
	if z > maxZoom {
		z = maxZoom
	}
	if z == v.zoom {
		return
	}
	v.zoom = z
	v.originX = wx - float64(x-v.area.X)/v.scale()
	v.originY = wy - float64(y-v.area.Y)/v.scale()
	v.clamp()
}

// fit shows the whole subnet and never magnifies a small map beyond its natural
// size. The map is centred.
func (v *canvasView) fit() {
	if v.spec.cols == 0 || v.area.empty() {
		return
	}
	worldW, worldH := v.worldSize()
	zx := float64(v.area.W) / v.dpi / worldW
	zy := float64(v.area.H) / v.dpi / worldH
	z := math.Min(zx, zy)
	if z > 1 {
		z = 1
	}
	if z < minZoom {
		z = minZoom
	}
	v.zoom = z
	v.clamp()
}

// panBy moves the camera by a device-pixel delta.
func (v *canvasView) panBy(dx, dy int) {
	v.originX -= float64(dx) / v.scale()
	v.originY -= float64(dy) / v.scale()
	v.clamp()
}

func (v *canvasView) deviceToWorld(x, y int) (float64, float64) {
	return v.originX + float64(x-v.area.X)/v.scale(),
		v.originY + float64(y-v.area.Y)/v.scale()
}

func (v *canvasView) worldToDevice(wx, wy float64) (float64, float64) {
	return float64(v.area.X) + (wx-v.originX)*v.scale(),
		float64(v.area.Y) + (wy-v.originY)*v.scale()
}

// cellSize returns the on-screen size of one canvas slot in device pixels.
func (v *canvasView) cellSize() (float64, float64) {
	return cellW * v.scale(), cellH * v.scale()
}

// visibleCells returns the inclusive range of canvas columns and rows that
// intersect the viewport. It is used to render only what is on screen.
func (v *canvasView) visibleCells() (c0, r0, c1, r1 int) {
	if v.spec.cols == 0 || v.area.empty() {
		return 0, -1, -1, -1
	}
	wx0, wy0 := v.deviceToWorld(v.area.X, v.area.Y)
	wx1, wy1 := v.deviceToWorld(v.area.X+v.area.W, v.area.Y+v.area.H)

	c0 = int(math.Floor(wx0 / cellW))
	c1 = int(math.Ceil(wx1/cellW)) - 1
	r0 = int(math.Floor(wy0 / cellH))
	r1 = int(math.Ceil(wy1/cellH)) - 1
	if c0 < 0 {
		c0 = 0
	}
	if r0 < 0 {
		r0 = 0
	}
	if c1 > v.spec.cols-1 {
		c1 = v.spec.cols - 1
	}
	if r1 > v.spec.rows-1 {
		r1 = v.spec.rows - 1
	}
	return c0, r0, c1, r1
}

// visibleIndexRange returns the host indexes of the visible cells. Canvas
// indexes are row-major, so a rectangular viewport maps to one contiguous host
// range and the model can copy it with a single lock.
func (v *canvasView) visibleIndexRange() (lo, hi int, ok bool) {
	c0, r0, c1, r1 := v.visibleCells()
	if c1 < c0 || r1 < r0 {
		return 0, 0, false
	}
	first := r0*v.spec.cols + c0 + 1
	last := r1*v.spec.cols + c1 + 1
	if first < 1 {
		first = 1
	}
	if last > v.spec.usable {
		last = v.spec.usable
	}
	if first > last {
		return 0, 0, false
	}
	return first, last, true
}

// cellDeviceRect returns the top-left corner and the fill size of host i in
// device pixels. The fill is inset from the slot so neighbouring cells keep the
// Version 3 gap.
func (v *canvasView) cellDeviceRect(i int) (x, y, w, h float64) {
	col, row := v.spec.slotXY(v.spec.slotOf(i))
	x, y = v.worldToDevice(float64(col)*cellW, float64(row)*cellH)
	s := v.scale()
	return x, y, cellFillW * s, cellFillH * s
}

// cellAt maps a client pixel to a host index using the inverse transform. The
// whole slot is clickable, including the gap.
func (v *canvasView) cellAt(x, y int) (int, bool) {
	if v.spec.cols == 0 || v.area.empty() {
		return 0, false
	}
	if x < v.area.X || y < v.area.Y || x >= v.area.X+v.area.W || y >= v.area.Y+v.area.H {
		return 0, false
	}
	wx, wy := v.deviceToWorld(x, y)
	if wx < 0 || wy < 0 {
		return 0, false
	}
	col := int(wx / cellW)
	row := int(wy / cellH)
	return v.spec.cell(col, row)
}

// level returns the detail level for the current zoom.
func (v *canvasView) level(fontPx int) detailLevel {
	w, h := v.cellSize()
	return detailLevelFor(w, h, fontPx)
}

// visibleIndexes lists the host indexes of the visible cells in row-major
// order. The discovery queue uses it as a viewport hint.
func (v *canvasView) visibleIndexes(dst []int32) []int32 {
	c0, r0, c1, r1 := v.visibleCells()
	dst = dst[:0]
	for row := r0; row <= r1; row++ {
		for col := c0; col <= c1; col++ {
			if i, ok := v.spec.cell(col, row); ok {
				dst = append(dst, int32(i))
			}
		}
	}
	return dst
}
