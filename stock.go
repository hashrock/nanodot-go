package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/nanodot-go/core"
)

// ストック: シート全体を表示し、マーク位置の指定・コピー・貼り付け・入れ替えを行う

type stockInteraction int

const (
	siNone stockInteraction = iota
	// siMoveMark はマーク位置を追従させる
	siMoveMark
	// siSwap はマーク範囲を掴んで移動先と入れ替える
	siSwap
	// siResize はマーク範囲の右下を掴んでルーペサイズを変える
	siResize
	// siPan はスペース + ドラッグで表示を動かす
	siPan
	// siCopy は右ボタンで範囲コピー（マークの大きさ単位で広がる）
	siCopy
)

type stockView struct {
	w, h        float32
	zoom        float32
	ox, oy      float32 // シート左上の、要素の中の座標
	fitted      bool
	interaction stockInteraction
	start       core.Point
	target      *core.Point
	current     core.Point
	panStart    ui.Point
	panOrigin   ui.Point
	hover       *core.Point
	magnify     float32
	// barDrag はつまみを動かしているスクロールバー（縦 1、横 2）。barGrab はつまみの中の掴んだ位置
	barDrag  int
	barGrab  float32
	barHover int
}

const stockMargin = 8

// stockZoomLevels は倍率の段階（縦長のシートも全体を見渡せるよう 1 未満もある）
var stockZoomLevels = []float32{0.125, 0.25, 0.5, 1, 2, 3, 4, 6, 8, 12, 16}

func (v *stockView) screenRect(r core.Rect) ui.Rect {
	return ui.Rect{X: v.ox + float32(r.X)*v.zoom, Y: v.oy + float32(r.Y)*v.zoom, W: float32(r.W) * v.zoom, H: float32(r.H) * v.zoom}
}

func (v *stockView) dot(x, y float32) core.Point {
	return core.Pt(int(math.Floor(float64((x-v.ox)/v.zoom))), int(math.Floor(float64((y-v.oy)/v.zoom))))
}

// fit はシートの幅が収まる倍率で表示する（縦長なら縦はスクロール）
func (v *stockView) fit(a *app) {
	img := a.ed.Image()
	if v.w <= 0 || img.W <= 0 {
		return
	}
	z := (v.w - stockMargin*2) / float32(img.W)
	v.zoom = stockZoomLevels[0]
	for _, l := range stockZoomLevels {
		if l <= min(z, 8) {
			v.zoom = l
		}
	}
	v.ox, v.oy = stockMargin, stockMargin
	v.clamp(a)
	v.fitted = true
}

// clamp はシートが見えなくならないように制限する（収まるなら左上に寄せる）
func (v *stockView) clamp(a *app) {
	img := a.ed.Image()
	cw, ch := float32(img.W)*v.zoom+stockMargin*2, float32(img.H)*v.zoom+stockMargin*2
	f := func(o, content, view float32) float32 {
		if content <= view {
			return stockMargin
		}
		return float32(math.Round(float64(min(stockMargin, max(view-content+stockMargin, o)))))
	}
	v.ox, v.oy = f(v.ox, cw, v.w), f(v.oy, ch, v.h)
}

func (v *stockView) stepZoom(a *app, d int, px, py float32) {
	i := len(stockZoomLevels) - 1
	for k, l := range stockZoomLevels {
		if l >= v.zoom {
			i = k
			break
		}
	}
	nz := stockZoomLevels[min(max(0, i+d), len(stockZoomLevels)-1)]
	if nz == v.zoom {
		return
	}
	ix, iy := (px-v.ox)/v.zoom, (py-v.oy)/v.zoom
	v.zoom = nz
	v.ox, v.oy = px-ix*nz, py-iy*nz
	v.clamp(a)
}

// scrollMarkToVisible はマーク範囲が見えるように表示を動かす
func (v *stockView) scrollMarkToVisible(a *app) {
	if v.w <= 0 {
		return
	}
	r := v.screenRect(a.ed.MarkRect())
	var dx, dy float32
	if r.X < 0 {
		dx = -r.X + stockMargin
	} else if r.X+r.W > v.w {
		dx = v.w - r.X - r.W - stockMargin
	}
	if r.Y < 0 {
		dy = -r.Y + stockMargin
	} else if r.Y+r.H > v.h {
		dy = v.h - r.Y - r.H - stockMargin
	}
	if dx == 0 && dy == 0 {
		return
	}
	v.ox += dx
	v.oy += dy
	v.clamp(a)
}

// resizeHandle はルーペサイズ変更のつまみ（マーク範囲の右下）
func (v *stockView) resizeHandle(a *app) ui.Rect {
	r := v.screenRect(a.ed.MarkRect())
	return ui.Rect{X: r.X + r.W - 5, Y: r.Y + r.H - 5, W: 10, H: 10}
}

func (v *stockView) onHandle(a *app, x, y float32) bool {
	h := v.resizeHandle(a)
	return x >= h.X-2 && y >= h.Y-2 && x < h.X+h.W+2 && y < h.Y+h.H+2
}

// copyRect は右ドラッグのコピー範囲: 起点と現在位置それぞれのマーク大の矩形を合わせたもの
func (v *stockView) copyRect(a *app) core.Rect {
	m := a.ed.Meta()
	return core.Rect{X: v.start.X, Y: v.start.Y, W: m.LupeWidth, H: m.LupeHeight}.
		Union(core.Rect{X: v.current.X, Y: v.current.Y, W: m.LupeWidth, H: m.LupeHeight})
}

var markColor = s.RGB(255, 38, 51)

func (a *app) stockCanvas() {
	v := &a.stock
	ui.Box().Ref(&a.stockEl).Focusable().Label(T("ストック")).
		Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(60), s.Background(canvasBackground), s.Cursor(func() s.CursorShape {
			a.rev.Get()
			if v.interaction == siPan {
				return s.CursorGrabbing
			}
			return s.CursorDefault
		})).
		Draw(func(p *ui.Painter, r ui.Rect) {
			if v.w != r.W || v.h != r.H {
				v.w, v.h = r.W, r.H
				if !v.fitted {
					v.fit(a)
					v.scrollMarkToVisible(a)
				} else {
					v.clamp(a)
				}
			}
			a.drawStock(p, r)
		}).
		OnPointer(func(ev ui.PointerEvent) { v.pointer(a, ev) }).
		OnPointerMove(func(x, y float32) {
			if b := v.onBar(a, x, y); b != v.barHover {
				v.barHover = b
				a.stockEl.Repaint()
			}
			v.setHover(a, x, y)
		}).
		OnHover(func(in bool) {
			if !in && v.interaction == siNone {
				v.barHover = 0
				v.hover = nil
				a.hover.Set(hoverInfo{})
				a.stockEl.Repaint()
			}
		}).
		OnScroll(func(ev ui.ScrollEvent) bool { v.scroll(a, ev); return true }).
		OnPinch(func(pn ui.Pinch) {
			v.magnify += (pn.Scale - 1) * 4
			if math.Abs(float64(v.magnify)) >= 1 {
				d := 1
				if v.magnify < 0 {
					d = -1
				}
				v.stepZoom(a, d, pn.X, pn.Y)
				v.magnify = 0
				a.stockEl.Repaint()
			}
		})
}

func (a *app) drawStock(p *ui.Painter, r ui.Rect) {
	v := &a.stock
	if !v.fitted {
		v.fit(a)
	}
	ed := a.ed
	m := ed.Meta()
	img := ed.Image()
	sheet := offset(v.screenRect(img.Bounds()), r.X, r.Y)
	p.Clip(r, 0, func() {
		drawSheet(p, a, r, sheet, v.zoom, nil, nil)
		if m.ShowCellGrid {
			if vis, ok := intersect(sheet, r); ok {
				drawGrid(p, vis, sheet.X, sheet.Y, float32(m.CellWidth)*v.zoom, float32(m.CellHeight)*v.zoom, s.RGBA(51, 140, 255, 0.35))
			}
		}

		a.drawAnnotations(p, r)
		a.drawFlash(p, r, sheet, v.zoom)
		a.drawAnimFrame(p, r)

		// マーク位置
		mark := offset(v.screenRect(ed.MarkRect()), r.X, r.Y)
		p.Border(ui.Rect{X: mark.X - 2, Y: mark.Y - 2, W: mark.W + 4, H: mark.H + 4}, markColor, 2, 0)
		h := offset(v.resizeHandle(a), r.X, r.Y)
		p.Fill(h, markColor, 0)
		p.Border(h, s.RGB(255, 255, 255), 1, 0)

		switch {
		case v.interaction == siSwap && v.target != nil:
			t := offset(v.screenRect(core.Rect{X: v.target.X, Y: v.target.Y, W: m.LupeWidth, H: m.LupeHeight}), r.X, r.Y)
			src := ed.MarkRect().Intersect(img.Bounds())
			a.drawSheetRegion(p, src,
				ui.Rect{X: t.X, Y: t.Y, W: float32(src.W) * v.zoom, H: float32(src.H) * v.zoom}, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, 0.8)})
			drawOutline(p, t, false)
		case v.interaction == siCopy:
			drawOutline(p, offset(v.screenRect(v.copyRect(a)), r.X, r.Y), true)
		case v.hover != nil && ed.Clipboard() != nil && v.interaction == siNone:
			// 貼り付け位置の目安（ダブルクリックで貼る）
			cb := ed.Clipboard()
			q := m.Snapped(*v.hover)
			p.StrokeDashed(offset(v.screenRect(core.Rect{X: q.X, Y: q.Y, W: cb.W, H: cb.H}), r.X, r.Y), s.RGBA(255, 255, 255, 0.5), 0, 1)
		}
		a.drawStockBars(p, r)
	})
}

func (v *stockView) setHover(a *app, x, y float32) {
	d := v.dot(x, y)
	if v.hover != nil && *v.hover == d {
		return
	}
	v.hover = &d
	a.hover.Set(hoverInfo{X: d.X, Y: d.Y, OK: a.ed.Image().Contains(d.X, d.Y)})
	a.stockEl.Repaint()
}

func (v *stockView) pointer(a *app, ev ui.PointerEvent) {
	ed := a.ed
	switch ev.Kind {
	case ui.PointerPress:
		a.stockEl.Focus(ui.FocusOptions{PreventScroll: true})
		if b := v.onBar(a, ev.X, ev.Y); b != 0 && ev.Button == 0 {
			v.startBarDrag(a, b, ev.X, ev.Y)
			a.changed()
			return
		}
		if ev.Button == 1 {
			v.start = ed.Meta().Snapped(v.dot(ev.X, ev.Y))
			v.current = v.start
			v.interaction = siCopy
			a.stockEl.Repaint()
			return
		}
		if ev.Button != 0 {
			return
		}
		if spaceHeld(a) {
			v.interaction = siPan
			v.panStart = ui.Point{X: ev.X, Y: ev.Y}
			v.panOrigin = ui.Point{X: v.ox, Y: v.oy}
			a.changed()
			return
		}
		d := v.dot(ev.X, ev.Y)
		if ev.Clicks == 2 {
			// ダブルクリック: クリップボードを貼り付け（スナップした位置が左上）
			v.interaction = siNone
			if ed.Clipboard() != nil && !ed.IsEditing() {
				ed.Stamp(ed.Meta().Snapped(d), ev.Mods&ui.Alt == 0, false)
				a.changed()
			}
			return
		}
		if ed.IsEditing() {
			return
		}
		switch {
		case v.onHandle(a, ev.X, ev.Y):
			v.interaction = siResize
		case ed.MarkRect().Contains(d):
			v.interaction = siSwap
			v.start = d
			v.target = nil
		default:
			ed.SetMark(ed.Meta().Snapped(d))
			v.interaction = siMoveMark
		}
		a.changed()
	case ui.PointerMove:
		if v.barDrag != 0 {
			v.moveBarDrag(a, ev.X, ev.Y)
			a.stockEl.Repaint()
			return
		}
		if v.interaction == siPan {
			v.ox = v.panOrigin.X + ev.X - v.panStart.X
			v.oy = v.panOrigin.Y + ev.Y - v.panStart.Y
			v.clamp(a)
			a.stockEl.Repaint()
			return
		}
		d := v.dot(ev.X, ev.Y)
		v.setHover(a, ev.X, ev.Y)
		m := ed.Meta()
		switch v.interaction {
		case siMoveMark:
			ed.SetMark(m.Snapped(d))
			a.changed()
		case siResize:
			// スナップ単位で大きさを変える（最小 1 単位）
			size := func(val, u int) int { return max(u, int(math.Round(float64(val)/float64(u)))*u) }
			ed.SetLupe(size(d.X-m.Mark.X+1, m.SnapX()), size(d.Y-m.Mark.Y+1, m.SnapY()))
			a.changed()
		case siSwap:
			t := ed.ClampedMark(m.Mark.Add(m.SnappedDelta(d.Sub(v.start))))
			if t == m.Mark {
				v.target = nil
			} else {
				v.target = &t
			}
			a.stockEl.Repaint()
		case siCopy:
			v.current = m.Snapped(d)
			a.stockEl.Repaint()
		}
	case ui.PointerRelease:
		if v.barDrag != 0 {
			v.barDrag = 0
			a.changed()
			return
		}
		switch v.interaction {
		case siSwap:
			if v.target != nil {
				ed.SwapMarkRegion(*v.target)
			} else {
				// 掴んだだけで動かさなければ、普通のクリックとしてマーク位置を指定
				d := v.dot(ev.X, ev.Y)
				if ed.Meta().SnappedDelta(d.Sub(v.start)) == (core.Point{}) {
					ed.SetMark(ed.Meta().Snapped(d))
				}
			}
		case siCopy:
			if b := ed.Copy(v.copyRect(a)); b != nil {
				a.setClipboard(b)
			}
		}
		v.interaction = siNone
		v.target = nil
		a.changed()
	case ui.PointerCancel:
		v.barDrag = 0
		v.interaction = siNone
		v.target = nil
		a.changed()
	}
}

// scroll はマウスホイールで拡大縮小（カーソル位置を中心に）。トラックパッドは 2 本指で移動、⌘ + スクロールかピンチで拡大縮小
func (v *stockView) scroll(a *app, ev ui.ScrollEvent) {
	if ev.Mods&ui.Cmd != 0 || (!ev.Precise && ev.Mods&(ui.Shift|ui.Alt) == 0) {
		dy := ev.DY
		if ev.Precise {
			dy /= 40
		} else if dy != 0 {
			dy = float32(math.Copysign(1, float64(dy)))
		}
		v.magnify += dy
		if math.Abs(float64(v.magnify)) >= 1 {
			d := 1
			if v.magnify < 0 {
				d = -1
			}
			v.stepZoom(a, d, ev.X, ev.Y)
			v.magnify = 0
		}
	} else {
		dx, dy := ev.DX, ev.DY
		if ev.Mods&ui.Shift != 0 && dx == 0 {
			dx, dy = dy, dx
		}
		v.ox += dx
		v.oy += dy
		v.clamp(a)
	}
	v.hover = nil
	v.setHover(a, ev.X, ev.Y)
	a.stockEl.Repaint()
}
