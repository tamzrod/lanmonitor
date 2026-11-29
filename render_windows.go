//go:build windows

package main

import (
	"math"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// dibSection is a 32-bit top-down DIB with its own memory DC. It is used for the
// minimap and for the subpixel aggregate view so those are drawn with one
// BitBlt instead of thousands of GDI calls.
type dibSection struct {
	dc   uintptr
	bmp  uintptr
	old  uintptr
	bits unsafe.Pointer
	w    int
	h    int
}

func (d *dibSection) ensure(w, h int) bool {
	if w <= 0 || h <= 0 {
		d.release()
		return false
	}
	if d.dc != 0 && d.w == w && d.h == h {
		return true
	}
	d.release()
	dc := call(gdi32, "CreateCompatibleDC", uintptr(0))
	if dc == 0 {
		return false
	}
	var bmi bitmapInfoHeader
	bmi.Size = uint32(unsafe.Sizeof(bmi))
	bmi.Width = int32(w)
	bmi.Height = int32(-h) // top-down
	bmi.Planes = 1
	bmi.BitCount = 32
	bmi.Compression = biRGB
	var bits unsafe.Pointer
	bmp := call(gdi32, "CreateDIBSection", dc, unsafe.Pointer(&bmi), uintptr(dibRGBColors),
		uintptr(unsafe.Pointer(&bits)), uintptr(0), uintptr(0))
	if bmp == 0 || bits == nil {
		call(gdi32, "DeleteDC", dc)
		return false
	}
	d.dc = dc
	d.bmp = bmp
	d.bits = bits
	d.old = call(gdi32, "SelectObject", dc, bmp)
	d.w = w
	d.h = h
	return true
}

func (d *dibSection) release() {
	if d.dc == 0 && d.bmp == 0 {
		return
	}
	if d.dc != 0 {
		if d.old != 0 {
			call(gdi32, "SelectObject", d.dc, d.old)
		}
		call(gdi32, "DeleteDC", d.dc)
	}
	if d.bmp != 0 {
		call(gdi32, "DeleteObject", d.bmp)
	}
	*d = dibSection{}
}

func (d *dibSection) pixels() []uint32 {
	if d.bits == nil || d.w <= 0 || d.h <= 0 {
		return nil
	}
	return unsafe.Slice((*uint32)(d.bits), d.w*d.h)
}

// gdiBuffer is the double buffer for the window client area. depth is the
// colour depth of the bitmap; a 1-bit buffer dithers every fill, which is what
// the field report showed as a black-and-white checkerboard.
type gdiBuffer struct {
	dc    uintptr
	bmp   uintptr
	old   uintptr
	w     int
	h     int
	depth int
}

// screenDC returns a device context in the screen's colour format and the window
// that owns it (0 for the screen). Callers must pass both to ReleaseDC.
func screenDC() (uintptr, uintptr) {
	if mainWindow != 0 {
		if dc := call(user32, "GetDC", mainWindow); dc != 0 {
			return dc, mainWindow
		}
	}
	return call(user32, "GetDC", uintptr(0)), 0
}

func (b *gdiBuffer) ensure(w, h int) bool {
	if w <= 0 || h <= 0 {
		return false
	}
	if b.dc != 0 && b.w == w && b.h == h {
		return true
	}
	b.release()

	// CreateCompatibleBitmap copies the format of the DC it is given, and the
	// default bitmap of a memory DC is 1-bit monochrome. Creating this bitmap
	// from a memory DC therefore produced a monochrome buffer, and every solid
	// brush fill came out as a black-and-white dither instead of a solid colour.
	// The bitmap has to be created from a colour DC: the window or the screen.
	src, owner := screenDC()
	if src == 0 {
		return false
	}
	if depth := int(call(gdi32, "GetDeviceCaps", src, uintptr(bitsPixel))); depth < 8 {
		call(user32, "ReleaseDC", owner, src)
		return false
	}
	dc := call(gdi32, "CreateCompatibleDC", src)
	if dc == 0 {
		call(user32, "ReleaseDC", owner, src)
		return false
	}
	bmp := call(gdi32, "CreateCompatibleBitmap", src, uintptr(w), uintptr(h))
	call(user32, "ReleaseDC", owner, src)
	if bmp == 0 {
		call(gdi32, "DeleteDC", dc)
		return false
	}

	var bm bitmap
	if call(gdi32, "GetObjectW", bmp, unsafe.Sizeof(bm), unsafe.Pointer(&bm)) != 0 {
		b.depth = int(bm.BitsPixel)
	}
	if b.depth > 0 && b.depth < 8 {
		// Never paint through a monochrome buffer; draw to the window instead.
		call(gdi32, "DeleteObject", bmp)
		call(gdi32, "DeleteDC", dc)
		return false
	}

	b.dc = dc
	b.bmp = bmp
	b.depth = maxInt(b.depth, 8)
	b.old = call(gdi32, "SelectObject", dc, bmp)
	b.w = w
	b.h = h
	return true
}

func (b *gdiBuffer) release() {
	if b.dc == 0 && b.bmp == 0 {
		return
	}
	if b.dc != 0 {
		if b.old != 0 {
			call(gdi32, "SelectObject", b.dc, b.old)
		}
		call(gdi32, "DeleteDC", b.dc)
	}
	if b.bmp != 0 {
		call(gdi32, "DeleteObject", b.bmp)
	}
	*b = gdiBuffer{}
}

var (
	backBuffer gdiBuffer
	stateBrush [8]uintptr
	whiteBrush uintptr
	darkBrush  uintptr
	greyBrush  uintptr
	viewBrush  uintptr

	cellBuf []hostRecord

	mmDIB    dibSection
	mmGeom   minimap
	mmShown  bool
	mmBuilt  time.Time
	mmStates []hostState

	aggDIB   dibSection
	aggBuf   []uint8
	aggBuilt time.Time
)

func createBrushes() {
	for i := range stateBrush {
		if i < len(hostStateColors) {
			stateBrush[i] = createSolid(hostStateColors[i])
		}
	}
	whiteBrush = createSolid(0x00FFFFFF)
	darkBrush = createSolid(0x00505050)
	greyBrush = createSolid(0x00C0C0C0)
	viewBrush = createSolid(0x000000FF) // red BGR: viewport frame
}

func createSolid(c uintptr) uintptr {
	return call(gdi32, "CreateSolidBrush", c)
}

func releaseRenderResources() {
	for i := range stateBrush {
		if stateBrush[i] != 0 {
			call(gdi32, "DeleteObject", stateBrush[i])
			stateBrush[i] = 0
		}
	}
	for _, b := range []uintptr{whiteBrush, darkBrush, greyBrush, viewBrush} {
		if b != 0 {
			call(gdi32, "DeleteObject", b)
		}
	}
	whiteBrush, darkBrush, greyBrush, viewBrush = 0, 0, 0, 0
	backBuffer.release()
	mmDIB.release()
	aggDIB.release()
}

func brushFor(st hostState) uintptr {
	if int(st) >= 0 && int(st) < len(stateBrush) && stateBrush[st] != 0 {
		return stateBrush[st]
	}
	return greyBrush
}

func paintWindow() {
	var ps paintStruct
	hdc := call(user32, "BeginPaint", mainWindow, unsafe.Pointer(&ps))
	if hdc == 0 {
		return
	}
	defer call(user32, "EndPaint", mainWindow, unsafe.Pointer(&ps))

	var cr rect
	if call(user32, "GetClientRect", mainWindow, unsafe.Pointer(&cr)) == 0 {
		return
	}
	cw, ch := int(cr.Right-cr.Left), int(cr.Bottom-cr.Top)
	clip := ps.Paint
	if clip.Right <= clip.Left || clip.Bottom <= clip.Top {
		return
	}
	if !backBuffer.ensure(cw, ch) {
		drawScene(hdc, clip)
		return
	}
	drawScene(backBuffer.dc, clip)
	call(gdi32, "BitBlt", hdc, uintptr(clip.Left), uintptr(clip.Top),
		uintptr(clip.Right-clip.Left), uintptr(clip.Bottom-clip.Top),
		backBuffer.dc, uintptr(clip.Left), uintptr(clip.Top), uintptr(srcCopy))
}

// drawScene paints the whole client area into the double buffer, limited to the
// dirty rectangle where it matters.
func drawScene(dc uintptr, clip rect) {
	if whiteBrush != 0 {
		call(user32, "FillRect", dc, unsafe.Pointer(&clip), whiteBrush)
	}
	if !view.spec.valid() {
		return
	}
	drawCells(dc, clip)
	drawMinimap(dc)
}

func overlaps(a, b rect) bool {
	return a.Left < b.Right && b.Left < a.Right && a.Top < b.Bottom && b.Top < a.Bottom
}

func cellRectFor(i int, level detailLevel) rect {
	x, y, w, h := view.cellDeviceRect(i)
	if level == detailHeat {
		col, row := view.spec.slotXY(view.spec.slotOf(i))
		x, y = view.worldToDevice(float64(col)*cellW, float64(row)*cellH)
		w = cellW * view.scale()
		h = cellH * view.scale()
	}
	return rect{
		Left:   int32(math.Floor(x)),
		Top:    int32(math.Floor(y)),
		Right:  int32(math.Ceil(x + w)),
		Bottom: int32(math.Ceil(y + h)),
	}
}

func drawText(dc uintptr, text string, r rect, flags uintptr) {
	if text == "" {
		return
	}
	u, err := syscall.UTF16FromString(text)
	if err != nil {
		return
	}
	call(user32, "DrawTextW", dc, unsafe.Pointer(&u[0]), uintptr(len(u)-1),
		unsafe.Pointer(&r), flags)
	runtime.KeepAlive(u)
}

func drawCells(dc uintptr, clip rect) {
	level := view.level(px(cellFontPoints))
	if level == detailAggregate {
		drawAggregate(dc, clip)
		return
	}
	lo, hi, ok := view.visibleIndexRange()
	if !ok {
		return
	}
	cellBuf = subnet.Model().SnapshotRange(lo, hi+1, cellBuf)

	oldFont := uintptr(0)
	if level >= detailAbbrev {
		font := cellFont
		if level == detailAbbrev {
			font = smallFont
		}
		if font != 0 {
			oldFont = call(gdi32, "SelectObject", dc, font)
		}
		call(gdi32, "SetBkMode", dc, uintptr(transparentBk))
	}
	defer func() {
		if oldFont != 0 {
			call(gdi32, "SelectObject", dc, oldFont)
		}
	}()

	for i := lo; i <= hi; i++ {
		st := cellBuf[i-lo].state
		if int(st) >= len(stateBrush) {
			st = stateUnscanned
		}
		r := cellRectFor(i, level)
		if r.Right <= r.Left || r.Bottom <= r.Top || !overlaps(r, clip) {
			continue
		}
		call(user32, "FillRect", dc, unsafe.Pointer(&r), brushFor(st))
		if level < detailAbbrev {
			continue
		}
		label := cellLabel(i)
		if level == detailAbbrev {
			if r.Right-r.Left < 16 || r.Bottom-r.Top < 10 {
				continue
			}
		} else if r.Right-r.Left < 14 {
			continue
		}
		if st == stateUnscanned {
			call(gdi32, "SetTextColor", dc, 0x00000000)
		} else {
			call(gdi32, "SetTextColor", dc, 0x00FFFFFF)
		}
		drawText(dc, label, r, dtCell)
	}
}

func priorityState(p uint8) hostState {
	switch p {
	case 7:
		return stateLost
	case 6:
		return stateSuspect
	case 5:
		return stateError
	case 4:
		return stateResponding
	case 3:
		return stateInProgress
	case 2:
		return stateNoResponse
	}
	return stateUnscanned
}

func dibColor(c uintptr) uint32 {
	r := uint32(c & 0xff)
	g := uint32((c >> 8) & 0xff)
	b := uint32((c >> 16) & 0xff)
	return 0xFF000000 | r<<16 | g<<8 | b
}

// drawAggregate renders cells smaller than one pixel by aggregating them into
// one bitmap pixel. The bitmap is rebuilt at most five times per second.
func drawAggregate(dc uintptr, clip rect) {
	a := view.area
	if a.empty() {
		return
	}
	if time.Since(aggBuilt) > 200*time.Millisecond || aggDIB.w != a.W || aggDIB.h != a.H {
		buildAggregate()
	}
	if aggDIB.dc == 0 {
		return
	}
	x0 := maxInt(int(clip.Left), a.X)
	y0 := maxInt(int(clip.Top), a.Y)
	x1 := minInt(int(clip.Right), a.X+a.W)
	y1 := minInt(int(clip.Bottom), a.Y+a.H)
	if x1 <= x0 || y1 <= y0 {
		return
	}
	call(gdi32, "BitBlt", dc, uintptr(x0), uintptr(y0),
		uintptr(x1-x0), uintptr(y1-y0), aggDIB.dc,
		uintptr(x0-a.X), uintptr(y0-a.Y), uintptr(srcCopy))
}

func buildAggregate() {
	defer func() { aggBuilt = time.Now() }()
	a := view.area
	if a.empty() {
		return
	}
	need := a.W * a.H
	if cap(aggBuf) < need {
		aggBuf = make([]uint8, need)
	}
	aggBuf = aggBuf[:need]
	for i := range aggBuf {
		aggBuf[i] = 0
	}
	lo, hi, ok := view.visibleIndexRange()
	if !ok {
		return
	}
	cellBuf = subnet.Model().SnapshotRange(lo, hi+1, cellBuf)
	spec := view.spec
	scale := view.scale()
	for i := lo; i <= hi; i++ {
		p := uint8(statePriority(cellBuf[i-lo].state))
		col, row := spec.slotXY(spec.slotOf(i))
		x0f, y0f := view.worldToDevice(float64(col)*cellW, float64(row)*cellH)
		_ = scale
		x0 := int(x0f) - a.X
		y0 := int(y0f) - a.Y
		x1 := int(x0f+cellW*view.scale()) - a.X
		y1 := int(y0f+cellH*view.scale()) - a.Y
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
		if x1 > a.W {
			x1 = a.W
		}
		if y1 > a.H {
			y1 = a.H
		}
		for y := y0; y < y1; y++ {
			rowOff := y * a.W
			for x := x0; x < x1; x++ {
				if p > aggBuf[rowOff+x] {
					aggBuf[rowOff+x] = p
				}
			}
		}
	}
	if !aggDIB.ensure(a.W, a.H) {
		return
	}
	px := aggDIB.pixels()
	if px == nil {
		return
	}
	for i := range px {
		px[i] = 0xFFFFFFFF
	}
	for y := 0; y < a.H; y++ {
		rowOff := y * a.W
		for x := 0; x < a.W; x++ {
			if p := aggBuf[rowOff+x]; p != 0 {
				px[rowOff+x] = dibColor(stateColor(priorityState(p)))
			}
		}
	}
}

// currentMinimap returns the minimap placement for the current view.
func currentMinimap() (minimap, bool) {
	if !view.spec.valid() {
		return minimap{}, false
	}
	return minimapFor(view.spec, view, px(cellFontPoints))
}

// invalidateMinimap repaints only the minimap rectangle.
func invalidateMinimap() {
	minimapDirty = false
	mm, ok := currentMinimap()
	if !ok || mainWindow == 0 || minimized {
		return
	}
	r := rect{
		Left:   int32(mm.X - 2),
		Top:    int32(mm.Y - 2),
		Right:  int32(mm.X + mm.W + 2),
		Bottom: int32(mm.Y + mm.H + 2),
	}
	call(user32, "InvalidateRect", mainWindow, unsafe.Pointer(&r), uintptr(0))
}

// drawMinimap paints the whole-subnet overview, its viewport frame and a border.
func drawMinimap(dc uintptr) {
	mm, ok := currentMinimap()
	if !ok {
		mmShown = false
		return
	}
	mmShown = true
	if !mmDIB.ensure(mm.W, mm.H) {
		return
	}
	if minimapDirty || mmGeom != mm || time.Since(mmBuilt) > 300*time.Millisecond {
		mmStates = subnet.Model().MinimapStates(view.spec, mm)
		px := mmDIB.pixels()
		for i := range px {
			px[i] = 0xFFFFFFFF
		}
		for mr := 0; mr < mm.Rows; mr++ {
			for mc := 0; mc < mm.Cols; mc++ {
				st := mmStates[mr*mm.Cols+mc]
				x, y, w, h := mm.pixelRect(mc, mr)
				c := dibColor(stateColor(st))
				for yy := y; yy < y+h; yy++ {
					rowOff := yy * mm.W
					for xx := x; xx < x+w; xx++ {
						px[rowOff+xx] = c
					}
				}
			}
		}
		mmBuilt = time.Now()
		minimapDirty = false
		mmGeom = mm
	}
	call(gdi32, "BitBlt", dc, uintptr(mm.X), uintptr(mm.Y), uintptr(mm.W), uintptr(mm.H),
		mmDIB.dc, uintptr(0), uintptr(0), uintptr(srcCopy))

	border := rect{int32(mm.X), int32(mm.Y), int32(mm.X + mm.W), int32(mm.Y + mm.H)}
	if darkBrush != 0 {
		call(user32, "FrameRect", dc, unsafe.Pointer(&border), darkBrush)
	}
	vx, vy, vw, vh := mm.viewportRect(view.spec, view)
	if vw > 0 && vh > 0 {
		frame := rect{int32(vx), int32(vy), int32(vx + vw), int32(vy + vh)}
		if whiteBrush != 0 {
			call(user32, "FrameRect", dc, unsafe.Pointer(&frame), whiteBrush)
		}
		if viewBrush != 0 {
			inner := rect{frame.Left + 1, frame.Top + 1, frame.Right - 1, frame.Bottom - 1}
			if inner.Right > inner.Left && inner.Bottom > inner.Top {
				call(user32, "FrameRect", dc, unsafe.Pointer(&inner), viewBrush)
			}
		}
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
