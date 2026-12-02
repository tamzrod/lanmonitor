package main

import "math"

const (
	uiMargin      = 8
	uiGap         = 8
	uiTop         = 48
	uiStatusH     = 20
	uiStatusGap   = 26
	uiMapBottom   = 34
	uiMapMinH     = 120
	uiPortMinH    = 140
	uiMidMinH     = 160
	uiRegMinH     = 80
	uiPortMaxH    = 400
	uiMidMaxH     = 400
	uiRegMaxH     = 160
	uiUnitMinW    = 320
	uiTestMinW    = 320
	uiUnitListGap = 56
	uiTestListGap = 54
)

type paneSizes struct {
	PortH int
	MidH  int
	RegH  int
	UnitW int
}

func defaultPaneSizes() paneSizes {
	return paneSizes{PortH: 168, MidH: 180, RegH: 80, UnitW: 488}
}

type paneRect struct {
	X, Y, W, H int
}

func (r paneRect) contains(x, y int) bool {
	return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H
}

type uiLayout struct {
	Width, Height int

	PortGroup paneRect
	PortList  paneRect
	UnitGroup paneRect
	UnitList  paneRect
	TestGroup paneRect
	TestOut   paneRect
	RegGroup  paneRect
	Map       paneRect
	Status    paneRect

	SplitPort paneRect
	SplitMid  paneRect
	SplitUnit paneRect
}

func scaleSize(v int, scale float64) int {
	return int(math.Round(float64(v) * scale))
}

func unscaleSize(v int, scale float64) int {
	if scale <= 0 {
		return v
	}
	return int(math.Round(float64(v) / scale))
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// normalizePaneSizes clamps logical pane sizes to usable minimums and to the
// space available above the map. It does not change the window size.
func normalizePaneSizes(p paneSizes, width, height int, scale float64) paneSizes {
	if scale <= 0 {
		scale = 1
	}
	p.PortH = clampInt(p.PortH, uiPortMinH, uiPortMaxH)
	p.MidH = clampInt(p.MidH, uiMidMinH, uiMidMaxH)
	p.RegH = clampInt(p.RegH, uiRegMinH, uiRegMaxH)

	maxUnitW := unscaleSize(width-scaleSize(2*uiMargin+uiGap+uiTestMinW, scale), scale)
	if maxUnitW < uiUnitMinW {
		maxUnitW = uiUnitMinW
	}
	p.UnitW = clampInt(p.UnitW, uiUnitMinW, maxUnitW)

	available := unscaleSize(height-scaleSize(uiTop+3*uiGap+p.RegH+uiMapBottom+uiMapMinH, scale), scale)
	if available < uiPortMinH+uiMidMinH {
		available = uiPortMinH + uiMidMinH
	}
	if p.PortH+p.MidH > available {
		p.MidH = clampInt(p.MidH, uiMidMinH, available-uiPortMinH)
		p.PortH = clampInt(p.PortH, uiPortMinH, available-p.MidH)
	}
	return p
}

func computeLayout(width, height int, p paneSizes, scale float64) uiLayout {
	if scale <= 0 {
		scale = 1
	}
	p = normalizePaneSizes(p, width, height, scale)
	s := func(v int) int { return scaleSize(v, scale) }

	margin := s(uiMargin)
	gap := s(uiGap)
	top := s(uiTop)
	portH := s(p.PortH)
	midH := s(p.MidH)
	regH := s(p.RegH)
	unitW := s(p.UnitW)
	contentW := width - 2*margin

	portGroup := paneRect{X: margin, Y: top, W: contentW, H: portH}
	portList := paneRect{
		X: portGroup.X + s(12),
		Y: portGroup.Y + s(46),
		W: portGroup.W - s(24),
		H: portH - s(58),
	}
	if portList.H < s(40) {
		portList.H = s(40)
	}

	splitPort := paneRect{X: margin, Y: top + portH, W: contentW, H: gap}
	midTop := top + portH + gap

	unitGroup := paneRect{X: margin, Y: midTop, W: unitW, H: midH}
	unitList := paneRect{
		X: unitGroup.X + s(12),
		Y: unitGroup.Y + s(48),
		W: unitGroup.W - s(24),
		H: midH - s(uiUnitListGap),
	}
	if unitList.H < s(40) {
		unitList.H = s(40)
	}

	splitUnit := paneRect{X: margin + unitW, Y: midTop, W: gap, H: midH}
	testX := margin + unitW + gap
	testW := width - margin - testX
	testGroup := paneRect{X: testX, Y: midTop, W: testW, H: midH}
	testOut := paneRect{
		X: testGroup.X + s(112),
		Y: testGroup.Y + s(46),
		W: testW - s(124),
		H: midH - s(uiTestListGap),
	}
	if testOut.H < s(40) {
		testOut.H = s(40)
	}

	splitMid := paneRect{X: margin, Y: midTop + midH, W: contentW, H: gap}
	regTop := midTop + midH + gap
	regGroup := paneRect{X: margin, Y: regTop, W: contentW, H: regH}
	mapY := regTop + regH + gap
	mapH := height - mapY - s(uiMapBottom)
	if mapH < s(uiMapMinH) {
		mapH = s(uiMapMinH)
	}
	mapRect := paneRect{X: margin, Y: mapY, W: contentW, H: mapH}
	status := paneRect{X: s(12), Y: height - s(uiStatusGap), W: width - s(24), H: s(uiStatusH)}

	return uiLayout{
		Width:     width,
		Height:    height,
		PortGroup: portGroup,
		PortList:  portList,
		UnitGroup: unitGroup,
		UnitList:  unitList,
		TestGroup: testGroup,
		TestOut:   testOut,
		RegGroup:  regGroup,
		Map:       mapRect,
		Status:    status,
		SplitPort: splitPort,
		SplitMid:  splitMid,
		SplitUnit: splitUnit,
	}
}

func splitterAt(l uiLayout, x, y int) int {
	switch {
	case l.SplitPort.contains(x, y):
		return 1
	case l.SplitMid.contains(x, y):
		return 2
	case l.SplitUnit.contains(x, y):
		return 3
	default:
		return 0
	}
}

// dragPanes applies a splitter drag in logical units and returns clamped sizes.
func dragPanes(start paneSizes, splitter, dx, dy int, width, height int, scale float64) paneSizes {
	p := start
	switch splitter {
	case 1:
		p.PortH += unscaleSize(dy, scale)
	case 2:
		p.MidH += unscaleSize(dy, scale)
	case 3:
		p.UnitW += unscaleSize(dx, scale)
	}
	return normalizePaneSizes(p, width, height, scale)
}
