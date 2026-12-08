package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/nanodot-go/core"
)

// メイン: マーク範囲を拡大して描く

type mainInteraction int

const (
	miNone mainInteraction = iota
	miStroke
	miShape
	// miStamp はスタンプをドラッグで続けて押している
	miStamp
	// miRightPending は右ボタンを押した直後（離せばスポイト、動かせば範囲選択）
	miRightPending
	miRightSelect
	// miPan はスペース + ドラッグでマーク位置を動かす
	miPan
	// miSelect は選択のツールで範囲を選んでいる（動かさずに離せば選択を解除）
	miSelect
	// miMoveSelection は選択範囲の中身を動かしている
	miMoveSelection
)

type mainView struct {
	w, h        float32
	interaction mainInteraction
	start, last core.Point // 押した点・直前の点
	current     core.Point // 図形・範囲の今の端
	strokeColor core.RGBA
	overwrite   bool
	moved       bool
	panStart    ui.Point
	panMark     core.Point
	hover       *core.Point
	scrollAccum float32
}

const mainPadding = 24

// zoom はルーペ範囲が収まる倍率（1 以上なら整数）
func (v *mainView) zoom(a *app) float32 {
	m := a.ed.Meta()
	z := min((v.w-mainPadding*2)/float32(m.LupeWidth), (v.h-mainPadding*2)/float32(m.LupeHeight))
	if z >= 1 {
		return float32(math.Floor(float64(z)))
	}
	return max(z, 0.05)
}

// markOrigin はマーク位置（左上）の、要素の中の座標
func (v *mainView) markOrigin(a *app) (float32, float32) {
	m := a.ed.Meta()
	z := v.zoom(a)
	return float32(math.Round(float64((v.w - float32(m.LupeWidth)*z) / 2))),
		float32(math.Round(float64((v.h - float32(m.LupeHeight)*z) / 2)))
}

// screenRect はシートの矩形の、要素の中の座標
func (v *mainView) screenRect(a *app, r core.Rect) ui.Rect {
	ox, oy := v.markOrigin(a)
	z := v.zoom(a)
	mk := a.ed.Meta().Mark
	return ui.Rect{X: ox + float32(r.X-mk.X)*z, Y: oy + float32(r.Y-mk.Y)*z, W: float32(r.W) * z, H: float32(r.H) * z}
}

func (v *mainView) dot(a *app, x, y float32) core.Point {
	ox, oy := v.markOrigin(a)
	z := v.zoom(a)
	mk := a.ed.Meta().Mark
	return core.Pt(mk.X+int(math.Floor(float64((x-ox)/z))), mk.Y+int(math.Floor(float64((y-oy)/z))))
}

// panUnit はパンの単位（セルの 1/8）
func (v *mainView) panUnit(a *app) (int, int) {
	m := a.ed.Meta()
	return max(1, m.CellWidth/8), max(1, m.CellHeight/8)
}

func offset(r ui.Rect, dx, dy float32) ui.Rect {
	return ui.Rect{X: r.X + dx, Y: r.Y + dy, W: r.W, H: r.H}
}

func intersect(a, b ui.Rect) (ui.Rect, bool) {
	x0, y0 := max(a.X, b.X), max(a.Y, b.Y)
	x1, y1 := min(a.X+a.W, b.X+b.W), min(a.Y+a.H, b.Y+b.H)
	if x1 <= x0 || y1 <= y0 {
		return ui.Rect{}, false
	}
	return ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, true
}

func styleColor(c core.RGBA) s.Color { return s.RGBA(c.R, c.G, c.B, float32(c.A)/255) }

var (
	canvasBackground = s.LightDark(s.Hex("#c9c9cc"), s.Hex("#1c1c1e"))
	cellGridColor    = s.RGBA(51, 140, 255, 0.6)
	dotGridColor     = s.RGBA(128, 128, 128, 0.22)
	outlineColor     = s.RGBA(255, 255, 255, 0.9)
	outlineShadow    = s.RGBA(0, 0, 0, 0.6)
)

// drawChecker は市松模様を vis に敷く（origin を基準に size DIP のマス）
func drawChecker(p *ui.Painter, a *app, vis ui.Rect, ox, oy, size float32) {
	if size <= 0 {
		return
	}
	sx := float32(math.Mod(float64((vis.X-ox)/size), 2))
	sy := float32(math.Mod(float64((vis.Y-oy)/size), 2))
	if sx < 0 {
		sx += 2
	}
	if sy < 0 {
		sy += 2
	}
	p.ImageRegion(a.checker, ui.Rect{X: sx, Y: sy, W: vis.W / size, H: vis.H / size}, vis)
}

// drawSheet はシートの見えている部分を描く（box は要素の箱、sheet はシート全体の画面上の矩形、z は倍率）
// under はチェッカーの上、シートの下に描くもの（オニオンスキン。なければ nil）。
// baked は市松模様を焼き込んだタイル（なければ nil）。市松模様の 1 マスが 1 ドットになる倍率（8 以上）で、
// 下に描くものがなければ、市松模様を別に描かずにこれを描く（iPad で 1 フレームの描画を軽くする）
func drawSheet(p *ui.Painter, a *app, box, sheet ui.Rect, z float32, under func(), baked *sheetTiles) {
	vis, ok := intersect(sheet, box)
	if !ok {
		return
	}
	checker := float32(8)
	if z >= 8 {
		checker = z
	}
	useBaked := baked != nil && baked.tiles != nil && z >= 8 && under == nil
	if !useBaked {
		drawChecker(p, a, vis, sheet.X, sheet.Y, checker)
	}
	if under != nil {
		under()
	}
	// 見えているドットだけ切り出して描く
	img := a.ed.Image()
	x0 := max(0, int(math.Floor(float64((vis.X-sheet.X)/z))))
	y0 := max(0, int(math.Floor(float64((vis.Y-sheet.Y)/z))))
	x1 := min(img.W, int(math.Ceil(float64((vis.X+vis.W-sheet.X)/z))))
	y1 := min(img.H, int(math.Ceil(float64((vis.Y+vis.H-sheet.Y)/z))))
	if x1 <= x0 || y1 <= y0 {
		return
	}
	src := core.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
	dst := ui.Rect{X: sheet.X + float32(x0)*z, Y: sheet.Y + float32(y0)*z, W: float32(x1-x0) * z, H: float32(y1-y0) * z}
	if useBaked {
		baked.draw(p, src, dst)
		return
	}
	a.drawSheetRegion(p, src, dst)
}

// drawGrid は area の中に origin からの間隔 step の線を引く
func drawGrid(p *ui.Painter, area ui.Rect, ox, oy, stepX, stepY float32, c s.Color) {
	if stepX >= 2 {
		start := ox + float32(math.Ceil(float64((area.X-ox)/stepX)))*stepX
		for x := start; x <= area.X+area.W; x += stepX {
			p.Fill(ui.Rect{X: float32(math.Round(float64(x))), Y: area.Y, W: 1, H: area.H}, c, 0)
		}
	}
	if stepY >= 2 {
		start := oy + float32(math.Ceil(float64((area.Y-oy)/stepY)))*stepY
		for y := start; y <= area.Y+area.H; y += stepY {
			p.Fill(ui.Rect{X: area.X, Y: float32(math.Round(float64(y))), W: area.W, H: 1}, c, 0)
		}
	}
}

// drawOutline は白と黒の 2 重の枠（どの色の上でも見える）
func drawOutline(p *ui.Painter, r ui.Rect, dashed bool) {
	p.Border(ui.Rect{X: r.X - 1, Y: r.Y - 1, W: r.W + 2, H: r.H + 2}, outlineShadow, 1, 0)
	if dashed {
		p.StrokeDashed(r, outlineColor, 0, 1)
	} else {
		p.Border(r, outlineColor, 1, 0)
	}
}

func (a *app) mainCanvas() {
	v := &a.main
	ui.Box().Ref(&a.mainEl).Focusable().Label(T("メイン")).
		Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(80), s.MinHeight(80), s.Background(canvasBackground), s.Cursor(s.CursorCrosshair)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			v.w, v.h = r.W, r.H
			a.drawMain(p, r)
		}).
		OnPointer(func(ev ui.PointerEvent) { v.pointer(a, ev) }).
		OnPointerMove(func(x, y float32) { v.setHover(a, x, y) }).
		OnHover(func(in bool) {
			if !in && v.interaction == miNone {
				v.hover = nil
				a.hover.Set(hoverInfo{})
				a.mainEl.Repaint()
			}
		}).
		OnScroll(func(ev ui.ScrollEvent) bool { v.scroll(a, ev); return true })
	a.mainSize = a.mainEl.Size()
}

func (a *app) drawMain(p *ui.Painter, r ui.Rect) {
	v := &a.main
	ed := a.ed
	m := ed.Meta()
	z := v.zoom(a)
	img := ed.Image()
	sheet := offset(v.screenRect(a, img.Bounds()), r.X, r.Y)
	a.mainOrigin = ui.Point{X: r.X, Y: r.Y}
	p.Clip(r, 0, func() {
		var under func()
		if _, _, ok := a.onionFrames(); ok {
			under = func() { a.drawOnion(p) }
		}
		drawSheet(p, a, r, sheet, z, under, &a.mainTiles)
		a.drawFlash(p, r, sheet, z)

		// 図形のプレビュー
		if v.interaction == miShape {
			c := styleColor(ed.Color)
			if ed.Color.A == 0 {
				c = s.RGBA(255, 255, 255, 0.6)
			}
			work := ed.WorkRect()
			for _, pt := range core.ShapePoints(ed.Tool(), v.start, v.current, ed.ShapeFilled) {
				if work.Contains(pt) {
					p.Fill(offset(v.screenRect(a, core.Rect{X: pt.X, Y: pt.Y, W: 1, H: 1}), r.X, r.Y), c, 0)
				}
			}
		}

		// グリッド
		if vis, ok := intersect(sheet, r); ok {
			// 焼いた画像で描けなければ、線を 1 本ずつ描く
			if !a.drawGridBaked(p, vis, sheet.X, sheet.Y, z, m.CellWidth, m.CellHeight, z >= 8, m.ShowCellGrid) {
				if z >= 8 {
					drawGrid(p, vis, sheet.X, sheet.Y, z, z, dotGridColor)
				}
				if m.ShowCellGrid {
					drawGrid(p, vis, sheet.X, sheet.Y, float32(m.CellWidth)*z, float32(m.CellHeight)*z, cellGridColor)
				}
			}
		}

		// マーク範囲の外を暗く
		mark := offset(v.screenRect(a, ed.MarkRect()), r.X, r.Y)
		dark := s.RGBA(0, 0, 0, 0.45)
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: mark.Y - r.Y}, dark, 0)
		p.Fill(ui.Rect{X: r.X, Y: mark.Y + mark.H, W: r.W, H: r.Y + r.H - mark.Y - mark.H}, dark, 0)
		p.Fill(ui.Rect{X: r.X, Y: mark.Y, W: mark.X - r.X, H: mark.H}, dark, 0)
		p.Fill(ui.Rect{X: mark.X + mark.W, Y: mark.Y, W: r.X + r.W - mark.X - mark.W, H: mark.H}, dark, 0)
		p.Border(ui.Rect{X: mark.X - 1, Y: mark.Y - 1, W: mark.W + 2, H: mark.H + 2}, s.Palette.Accent, 1, 0)

		// 選択範囲
		if sel := ed.Selection(); sel != nil {
			drawOutline(p, offset(v.screenRect(a, *sel), r.X, r.Y), true)
		}
		// 右ドラッグの範囲
		if v.interaction == miRightSelect {
			drawOutline(p, offset(v.screenRect(a, core.RectCorner(v.start, v.current)), r.X, r.Y), true)
		}

		// スタンプの影、またはカーソル位置のドット
		if h := v.hover; h != nil {
			switch {
			case ed.StampActive && a.clipBmp != nil:
				cb := ed.Clipboard()
				sr := offset(v.screenRect(a, core.Rect{X: h.X, Y: h.Y, W: cb.W, H: cb.H}), r.X, r.Y)
				p.ImageRegion(a.clipBmp, ui.Rect{}, sr, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, 0.75)})
				drawOutline(p, sr, false)
			case v.interaction == miRightSelect:
			case (ed.Tool() == core.ToolPen || ed.Tool() == core.ToolEraser) && (z >= 4 || ed.PenSize > 1):
				a.drawBrushCursor(p, r, *h, ed.PenSize)
			case z >= 4:
				a.drawBrushCursor(p, r, *h, 1)
			}
		}
	})
}

// drawBrushCursor はペン先の形をカーソル位置に示す
func (a *app) drawBrushCursor(p *ui.Painter, r ui.Rect, h core.Point, size int) {
	v := &a.main
	if size <= 1 {
		drawOutline(p, offset(v.screenRect(a, core.Rect{X: h.X, Y: h.Y, W: 1, H: 1}), r.X, r.Y), false)
		return
	}
	set := map[core.Point]bool{}
	offs := core.BrushOffsets(size)
	for _, o := range offs {
		set[o] = true
	}
	z := v.zoom(a)
	for _, o := range offs {
		cell := offset(v.screenRect(a, core.Rect{X: h.X + o.X, Y: h.Y + o.Y, W: 1, H: 1}), r.X, r.Y)
		// 外周の辺だけ引く
		if !set[core.Pt(o.X, o.Y-1)] {
			p.Fill(ui.Rect{X: cell.X, Y: cell.Y, W: z, H: 1}, outlineColor, 0)
		}
		if !set[core.Pt(o.X, o.Y+1)] {
			p.Fill(ui.Rect{X: cell.X, Y: cell.Y + z - 1, W: z, H: 1}, outlineColor, 0)
		}
		if !set[core.Pt(o.X-1, o.Y)] {
			p.Fill(ui.Rect{X: cell.X, Y: cell.Y, W: 1, H: z}, outlineColor, 0)
		}
		if !set[core.Pt(o.X+1, o.Y)] {
			p.Fill(ui.Rect{X: cell.X + z - 1, Y: cell.Y, W: 1, H: z}, outlineColor, 0)
		}
	}
}

func (v *mainView) setHover(a *app, x, y float32) {
	d := v.dot(a, x, y)
	if v.hover != nil && *v.hover == d {
		return
	}
	v.hover = &d
	img := a.ed.Image()
	a.hover.Set(hoverInfo{X: d.X, Y: d.Y, OK: img.Contains(d.X, d.Y)})
	a.mainEl.Repaint()
}

func spaceHeld(a *app) bool { return a.c != nil && a.c.KeyDown(ui.KeySpace) }

func (v *mainView) pointer(a *app, ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		a.mainEl.Focus(ui.FocusOptions{PreventScroll: true})
		if ev.Button == 1 {
			v.rightDown(a, ev)
		} else if ev.Button == 0 {
			v.leftDown(a, ev)
		}
	case ui.PointerMove:
		if ev.Button == 1 {
			v.rightDragged(a, ev)
		} else {
			v.leftDragged(a, ev)
		}
	case ui.PointerRelease:
		if ev.Button == 1 {
			v.rightUp(a)
		} else {
			v.leftUp(a)
		}
	case ui.PointerCancel:
		v.cancel(a)
		a.changed()
	}
}

func (v *mainView) leftDown(a *app, ev ui.PointerEvent) {
	ed := a.ed
	if spaceHeld(a) {
		v.interaction = miPan
		v.panStart = ui.Point{X: ev.X, Y: ev.Y}
		v.panMark = ed.Meta().Mark
		return
	}
	d := v.dot(a, ev.X, ev.Y)
	v.setHover(a, ev.X, ev.Y)
	v.start, v.last, v.current, v.moved = d, d, d, false
	if ed.StampActive {
		v.overwrite = ev.Mods&ui.Alt == 0
		ed.BeginEdit()
		ed.Stamp(d, v.overwrite, true)
		v.interaction = miStamp
		a.changed()
		return
	}
	switch ed.Tool() {
	case core.ToolPen, core.ToolEraser:
		c := ed.Color
		if ed.Tool() == core.ToolEraser {
			c = core.Clear
		}
		v.strokeColor = c
		ed.BeginEdit()
		ed.PlotSized([]core.Point{d}, c, ed.PenSize, nil)
		v.interaction = miStroke
	case core.ToolFill:
		ed.FloodFill(d, ed.Color)
	case core.ToolLine, core.ToolRect, core.ToolEllipse:
		v.interaction = miShape
	case core.ToolSelect:
		if sel := ed.Selection(); sel != nil && sel.Contains(d) {
			// 選択範囲の中から: 中身を動かす（⌥ なら複製して動かす）
			ed.BeginMoveSelection(ev.Mods&ui.Alt != 0)
			v.interaction = miMoveSelection
		} else {
			v.interaction = miSelect
		}
	}
	a.changed()
}

func (v *mainView) leftDragged(a *app, ev ui.PointerEvent) {
	ed := a.ed
	if v.interaction == miPan {
		ux, uy := v.panUnit(a)
		z := v.zoom(a)
		dx := int(math.Round(float64((v.panStart.X-ev.X)/z/float32(ux)))) * ux
		dy := int(math.Round(float64((v.panStart.Y-ev.Y)/z/float32(uy)))) * uy
		m := core.Pt(v.panMark.X+dx, v.panMark.Y+dy)
		if ed.ClampedMark(m) != ed.Meta().Mark {
			ed.SetMark(m)
			a.stock.scrollMarkToVisible(a)
			a.changed()
		}
		return
	}
	d := v.dot(a, ev.X, ev.Y)
	v.setHover(a, ev.X, ev.Y)
	switch v.interaction {
	case miStroke:
		if d == v.last {
			return
		}
		ed.PlotSized(core.Line(v.last, d), v.strokeColor, ed.PenSize, nil)
		v.last = d
		a.strokeChanged()
		return
	case miStamp:
		if d == v.last {
			return
		}
		ed.StampAlong(core.Line(v.last, d)[1:], v.overwrite, true)
		v.last = d
		a.strokeChanged()
		return
	case miShape:
		b := d
		if ev.Mods&ui.Shift != 0 {
			b = core.Constrain(v.start, d, ed.Tool() == core.ToolLine)
		}
		v.current = b
	case miSelect:
		if !v.moved && d == v.start {
			return
		}
		b := d
		if ev.Mods&ui.Shift != 0 {
			b = core.Constrain(v.start, d, false)
		}
		r := core.RectCorner(v.start, b)
		ed.SetSelection(&r)
		v.moved = true
	case miMoveSelection:
		ed.MoveSelection(d.X-v.start.X, d.Y-v.start.Y)
	default:
		return
	}
	a.changed()
}

func (v *mainView) leftUp(a *app) {
	ed := a.ed
	switch v.interaction {
	case miStroke:
		if ed.Tool() == core.ToolEraser {
			ed.EndEdit("消しゴム")
		} else {
			ed.EndEdit("ペン")
		}
	case miStamp:
		ed.EndEdit("スタンプ")
	case miShape:
		ed.DrawShape(ed.Tool(), v.start, v.current, ed.ShapeFilled, ed.Color)
	case miSelect:
		// 動かさずに離した（選択の外をクリックした）: 浮かせた中身は確定して、解除
		if !v.moved {
			ed.SetSelection(nil)
		}
	case miMoveSelection:
		ed.EndMoveSelection()
	}
	v.interaction = miNone
	a.changed()
}

func (v *mainView) rightDown(a *app, ev ui.PointerEvent) {
	ed := a.ed
	if ed.StampActive {
		if v.interaction == miStamp {
			ed.EndEdit("スタンプ")
		}
		ed.StampActive = false
		v.interaction = miNone
		a.say("")
		a.changed()
		return
	}
	if v.interaction == miNone {
		v.interaction = miRightPending
		v.start = v.dot(a, ev.X, ev.Y)
		v.current = v.start
	}
}

func (v *mainView) rightDragged(a *app, ev ui.PointerEvent) {
	d := v.dot(a, ev.X, ev.Y)
	v.setHover(a, ev.X, ev.Y)
	switch v.interaction {
	case miRightPending:
		if max(absf(d.X-v.start.X), absf(d.Y-v.start.Y)) >= max(1, a.dragThreshold) {
			v.interaction = miRightSelect
			v.current = d
			a.mainEl.Repaint()
		}
	case miRightSelect:
		v.current = d
		a.mainEl.Repaint()
	}
}

func absf(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (v *mainView) rightUp(a *app) {
	ed := a.ed
	switch v.interaction {
	case miRightPending:
		ed.Pick(v.start)
		a.syncColor()
	case miRightSelect:
		if b := ed.Copy(core.RectCorner(v.start, v.current)); b != nil {
			a.setClipboard(b)
			ed.StampActive = true
			a.say(T("スタンプ: クリックで押す（⌥ で透明部分を抜く）。Esc か右クリックで抜ける"))
		}
	default:
		return
	}
	v.interaction = miNone
	a.changed()
}

// scroll はホイールで拡大縮小（ルーペサイズを 1/2・2 倍に。カーソル下のドットを中心に）
func (v *mainView) scroll(a *app, ev ui.ScrollEvent) {
	steps := 0
	if ev.Precise {
		v.scrollAccum += ev.DY
		const step = 40
		steps = int(v.scrollAccum / step)
		if steps == 0 {
			return
		}
		v.scrollAccum -= float32(steps) * step
	} else if ev.DY > 0 {
		steps = 1
	} else if ev.DY < 0 {
		steps = -1
	}
	if steps == 0 || a.ed.IsEditing() {
		return
	}
	anchor := v.dot(a, ev.X, ev.Y)
	for range absf(steps) {
		a.ed.ZoomLupe(steps > 0, anchor)
	}
	a.stock.scrollMarkToVisible(a)
	v.hover = nil
	v.setHover(a, ev.X, ev.Y)
	a.changed()
}

// cancel は描きかけをやめる（Esc）
func (v *mainView) cancel(a *app) {
	switch v.interaction {
	case miStroke, miStamp:
		a.ed.CancelEdit()
	case miMoveSelection:
		a.ed.EndMoveSelection()
	}
	v.interaction = miNone
}

// reset は描きかけを確定してから、文書を差し替えるときに呼ぶ
func (v *mainView) reset(a *app) {
	v.cancel(a)
	v.hover = nil
}
