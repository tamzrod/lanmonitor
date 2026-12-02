package main

import "math"

const (
	mapSide  = 256
	mapCells = mapSide * mapSide
)

// DIB pixel values are little-endian 0x00RRGGBB, which stores B,G,R,0 in
// memory. These are the exact colours required by the V1 visualisation.
const (
	colorValid      uint32 = 0x00459520 // #459520
	colorIllegal    uint32 = 0x00606060 // #606060
	colorUnscanned  uint32 = 0x00AAAAAA // #AAAAAA
	colorInProgress uint32 = 0x004088DD // #4088DD
	colorTimeout    uint32 = 0x00D4A017 // #D4A017
	colorError      uint32 = 0x007A3DB8 // #7A3DB8
)

func stateColor(state addrState) uint32 {
	switch state {
	case stateValid:
		return colorValid
	case stateIllegal:
		return colorIllegal
	case stateInProgress:
		return colorInProgress
	case stateTimeout:
		return colorTimeout
	case stateError, stateUnsupported:
		return colorError
	default:
		return colorUnscanned
	}
}

// mapIndex returns the fixed sequential mapping: column = offset % 256,
// row = offset / 256.
func mapIndex(offset int) (col, row int) {
	return offset % mapSide, offset / mapSide
}

func offsetAt(col, row int) int {
	return row*mapSide + col
}

// fillColorBuffer writes a 256x256 BGRA buffer from a scan snapshot.
func fillColorBuffer(snap scanSnapshot, buf []byte) {
	if len(buf) < mapCells*4 {
		return
	}
	for offset := 0; offset < mapCells; offset++ {
		state := stateUnscanned
		if offset < snap.Limit && offset < len(snap.States) {
			state = snap.States[offset]
		}
		c := stateColor(state)
		i := offset * 4
		buf[i] = byte(c)
		buf[i+1] = byte(c >> 8)
		buf[i+2] = byte(c >> 16)
		buf[i+3] = 0
	}
}

type mapView struct {
	X, Y, W, H int
}

func (v mapView) empty() bool {
	return v.W <= 0 || v.H <= 0
}

type mapTransform struct {
	View mapView
	Zoom float64
	PanX float64
	PanY float64
}

const (
	minZoom = 0.5
	maxZoom = 32.0
)

func fitTransform(view mapView) mapTransform {
	return mapTransform{View: view, Zoom: 1}
}

func (t mapTransform) baseScale() float64 {
	side := t.View.W
	if t.View.H < side {
		side = t.View.H
	}
	if side <= 0 {
		return 0
	}
	return float64(side) / mapSide
}

func (t mapTransform) scale() float64 {
	return t.baseScale() * t.Zoom
}

func (t mapTransform) centeredOrigin() (float64, float64) {
	s := t.scale()
	return float64(t.View.X) + (float64(t.View.W)-mapSide*s)/2,
		float64(t.View.Y) + (float64(t.View.H)-mapSide*s)/2
}

func (t mapTransform) origin() (float64, float64) {
	x, y := t.centeredOrigin()
	return x + t.PanX, y + t.PanY
}

func (t mapTransform) mapRect() (x, y, w, h float64) {
	ox, oy := t.origin()
	s := t.scale()
	return ox, oy, mapSide * s, mapSide * s
}

func (t mapTransform) clampPan() mapTransform {
	if t.View.empty() {
		return t
	}
	s := t.scale()
	cx, cy := t.centeredOrigin()
	ox, oy := cx+t.PanX, cy+t.PanY
	const visible = 24.0
	ox = math.Min(math.Max(ox, float64(t.View.X)-mapSide*s+visible), float64(t.View.X+t.View.W)-visible)
	oy = math.Min(math.Max(oy, float64(t.View.Y)-mapSide*s+visible), float64(t.View.Y+t.View.H)-visible)
	t.PanX = ox - cx
	t.PanY = oy - cy
	return t
}

// OffsetAtPoint maps a client point to an address, or reports false when the
// point is outside the viewport or the 256x256 map.
func (t mapTransform) OffsetAtPoint(x, y int) (int, bool) {
	if t.View.empty() || t.scale() <= 0 {
		return 0, false
	}
	if x < t.View.X || y < t.View.Y || x >= t.View.X+t.View.W || y >= t.View.Y+t.View.H {
		return 0, false
	}
	ox, oy := t.origin()
	s := t.scale()
	col := int(math.Floor((float64(x) - ox) / s))
	row := int(math.Floor((float64(y) - oy) / s))
	if col < 0 || col >= mapSide || row < 0 || row >= mapSide {
		return 0, false
	}
	return offsetAt(col, row), true
}

func (t mapTransform) CellRect(offset int) (x, y, w, h float64) {
	col, row := mapIndex(offset)
	ox, oy := t.origin()
	s := t.scale()
	return ox + float64(col)*s, oy + float64(row)*s, s, s
}

// ZoomAt keeps the map point under the cursor fixed while changing zoom.
func (t mapTransform) ZoomAt(x, y int, factor float64) mapTransform {
	if t.View.empty() {
		return t
	}
	newZoom := t.Zoom * factor
	if newZoom < minZoom {
		newZoom = minZoom
	}
	if newZoom > maxZoom {
		newZoom = maxZoom
	}
	if newZoom == t.Zoom {
		return t
	}
	s0 := t.scale()
	ox, oy := t.origin()
	mx := (float64(x) - ox) / s0
	my := (float64(y) - oy) / s0

	next := t
	next.Zoom = newZoom
	s1 := next.scale()
	cx, cy := next.centeredOrigin()
	next.PanX = float64(x) - mx*s1 - cx
	next.PanY = float64(y) - my*s1 - cy
	return next.clampPan()
}

// ViewportMapRect returns the visible part of the map in 0..256 coordinates.
func (t mapTransform) ViewportMapRect() (x, y, w, h float64) {
	if t.View.empty() || t.scale() <= 0 {
		return 0, 0, 0, 0
	}
	ox, oy := t.origin()
	s := t.scale()
	x0 := math.Max(float64(t.View.X), ox)
	y0 := math.Max(float64(t.View.Y), oy)
	x1 := math.Min(float64(t.View.X+t.View.W), ox+mapSide*s)
	y1 := math.Min(float64(t.View.Y+t.View.H), oy+mapSide*s)
	if x1 <= x0 || y1 <= y0 {
		return 0, 0, 0, 0
	}
	return (x0 - ox) / s, (y0 - oy) / s, (x1 - x0) / s, (y1 - y0) / s
}

// minimapBounds places a square minimap in the top-right corner of the view.
func minimapBounds(view mapView, preferred int) mapView {
	if view.empty() {
		return mapView{}
	}
	size := preferred
	if size <= 0 {
		size = 120
	}
	if limit := view.W / 4; size > limit {
		size = limit
	}
	if limit := view.H / 4; size > limit {
		size = limit
	}
	if size < 32 {
		size = 32
	}
	const margin = 8
	return mapView{
		X: view.X + view.W - size - margin,
		Y: view.Y + margin,
		W: size,
		H: size,
	}
}

// MinimapPoint converts map coordinates (0..256) to minimap client points.
func MinimapPoint(mm mapView, mx, my float64) (int, int) {
	return mm.X + int(math.Round(mx/float64(mapSide)*float64(mm.W))),
		mm.Y + int(math.Round(my/float64(mapSide)*float64(mm.H)))
}

// MinimapViewport returns the viewport rectangle in minimap client coordinates.
func MinimapViewport(mm mapView, t mapTransform) (x, y, w, h int) {
	mx, my, mw, mh := t.ViewportMapRect()
	x0, y0 := MinimapPoint(mm, mx, my)
	x1, y1 := MinimapPoint(mm, mx+mw, my+mh)
	if x1 <= x0 {
		x1 = x0 + 1
	}
	if y1 <= y0 {
		y1 = y0 + 1
	}
	return x0, y0, x1 - x0, y1 - y0
}
