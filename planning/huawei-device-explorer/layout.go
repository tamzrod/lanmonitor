package main

import "math"

const (
	uiMargin        = 8
	uiGap           = 8
	uiTopH          = 44
	uiStatusH       = 20
	uiProgressH     = 22
	uiSplitterW     = 8
	uiTreeMinW      = 200
	uiInventoryMinW = 320
	uiDetailsMinH   = 60
	uiDetailsMaxH   = 240
	uiInventoryMinH = 120
)

type paneRect struct {
	X, Y, W, H int
}

func (r paneRect) contains(x, y int) bool {
	return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H
}

type paneSizes struct {
	TreeW    int
	DetailsH int
}

func defaultPaneSizes() paneSizes {
	return paneSizes{TreeW: 320, DetailsH: 120}
}

type uiLayout struct {
	Width, Height int

	Top         paneRect
	Tree        paneRect
	SplitTree   paneRect
	Inventory   paneRect
	SplitDetail paneRect
	Details     paneRect
	Progress    paneRect
	Status      paneRect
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

func normalizePaneSizes(p paneSizes, width, height int, scale float64) paneSizes {
	if scale <= 0 {
		scale = 1
	}
	maxTreeW := unscaleSize(width-scaleSize(2*uiMargin+uiSplitterW+uiInventoryMinW, scale), scale)
	if maxTreeW < uiTreeMinW {
		maxTreeW = uiTreeMinW
	}
	p.TreeW = clampInt(p.TreeW, uiTreeMinW, maxTreeW)

	maxDetailsH := unscaleSize(height-scaleSize(uiMargin+uiTopH+uiGap+uiProgressH+uiGap+uiStatusH+uiGap+uiInventoryMinH, scale), scale)
	if maxDetailsH < uiDetailsMinH {
		maxDetailsH = uiDetailsMinH
	}
	if maxDetailsH > uiDetailsMaxH {
		maxDetailsH = uiDetailsMaxH
	}
	p.DetailsH = clampInt(p.DetailsH, uiDetailsMinH, maxDetailsH)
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
	topH := s(uiTopH)
	statusH := s(uiStatusH)
	progressH := s(uiProgressH)
	splitW := s(uiSplitterW)
	treeW := s(p.TreeW)
	detailsH := s(p.DetailsH)
	contentW := width - 2*margin

	top := paneRect{X: margin, Y: margin, W: contentW, H: topH}
	status := paneRect{X: margin, Y: height - margin - statusH, W: contentW, H: statusH}
	progress := paneRect{X: margin, Y: status.Y - gap - progressH, W: contentW, H: progressH}

	mainTop := top.Y + top.H + gap
	mainBottom := progress.Y - gap
	mainH := mainBottom - mainTop
	if mainH < s(uiInventoryMinH) {
		mainH = s(uiInventoryMinH)
	}

	tree := paneRect{X: margin, Y: mainTop, W: treeW, H: mainH}
	splitTree := paneRect{X: margin + treeW, Y: mainTop, W: splitW, H: mainH}
	rightX := margin + treeW + splitW
	rightW := width - margin - rightX
	if rightW < s(uiInventoryMinW) {
		rightW = s(uiInventoryMinW)
	}
	details := paneRect{X: rightX, Y: mainBottom - detailsH, W: rightW, H: detailsH}
	inventoryH := mainH - detailsH - gap
	if inventoryH < s(uiInventoryMinH) {
		inventoryH = s(uiInventoryMinH)
	}
	inventory := paneRect{X: rightX, Y: mainTop, W: rightW, H: inventoryH}
	splitDetail := paneRect{X: rightX, Y: inventory.Y + inventory.H, W: rightW, H: gap}
	details = paneRect{X: rightX, Y: splitDetail.Y + splitDetail.H, W: rightW, H: mainBottom - (splitDetail.Y + splitDetail.H)}

	return uiLayout{
		Width:       width,
		Height:      height,
		Top:         top,
		Tree:        tree,
		SplitTree:   splitTree,
		Inventory:   inventory,
		SplitDetail: splitDetail,
		Details:     details,
		Progress:    progress,
		Status:      status,
	}
}

// splitterAt returns 1 for the vertical tree/inventory splitter, 2 for the
// horizontal inventory/details splitter and 0 for none.
func splitterAt(l uiLayout, x, y int) int {
	switch {
	case l.SplitTree.contains(x, y):
		return 1
	case l.SplitDetail.contains(x, y):
		return 2
	default:
		return 0
	}
}

func dragPanes(start paneSizes, splitter, dx, dy int, width, height int, scale float64) paneSizes {
	p := start
	switch splitter {
	case 1:
		p.TreeW += unscaleSize(dx, scale)
	case 2:
		p.DetailsH -= unscaleSize(dy, scale)
	}
	return normalizePaneSizes(p, width, height, scale)
}
