package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/nanodot-go/core"
)

// ストックの周り: 下のバー（倍率・注釈）、スクロールバー、注釈の表示と編集

// stockPane はストックと、その下のバー
func (a *app) stockPane() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Box().Style(s.Grow(1), s.MinHeight(60), s.Width(s.Fill)).Children(a.stockCanvas)
		a.stockBar()
	})
}

func (a *app) stockBar() {
	v := &a.stock
	zoomBy := func(d int) func() {
		return func() {
			v.stepZoom(a, d, v.w/2, v.h/2)
			a.stockEl.Repaint()
			a.rev.Set(a.rev.Peek() + 1)
		}
	}
	ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Padding(2, 8), s.Height(26), s.Background(s.Palette.Background),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Text(func() string { a.rev.Get(); return fmt.Sprintf("%d%%", int(v.zoom*100+0.5)) }).
			Style(muted, s.Width(44), s.TextAlign(s.End))
		ui.Button("−").Label(T("ストックを縮小")).Tooltip(T("縮小")).Style(smallButton).OnClick(zoomBy(-1))
		ui.Button("＋").Label(T("ストックを拡大")).Tooltip(T("拡大")).Style(smallButton).OnClick(zoomBy(1))
		ui.Button(T("幅に合わせる")).Tooltip(T("シートの幅に合わせる")).Style(smallButton).OnClick(func() {
			v.fit(a)
			a.stockEl.Repaint()
			a.rev.Set(a.rev.Peek() + 1)
		})
		ui.Spacer()
		ui.Checkbox(a.showAnnotations, T("注釈")).Tooltip(T("通行不可（×）・重なり順（★）・名前をストックとマップに表示")).Style(s.FontSize(11))
		ui.Button("🏷").Tooltip(T("マーク範囲のセルの注釈を編集")).Style(smallButton).OnClick(a.openAnnotation)
	})
	ui.Watch(a.showAnnotations.Get, func(v, prev bool) {
		if v != prev {
			a.savePrefs()
		}
	})
}

// MARK: - スクロールバー

// stockBars はストックの縦横のスクロールバー（要素の中の座標）
func (v *stockView) stockBars(a *app) (vert, horz ui.Scrollbar) {
	img := a.ed.Image()
	box := ui.Rect{W: v.w, H: v.h}
	cw, ch := float32(img.W)*v.zoom+stockMargin*2, float32(img.H)*v.zoom+stockMargin*2
	vert = ui.Scrollbar{Box: box, View: v.h, Content: ch, Offset: stockMargin - v.oy}
	horz = ui.Scrollbar{Box: box, Horizontal: true, View: v.w, Content: cw, Offset: stockMargin - v.ox}
	return
}

// barWidth はスクロールバーの当たり判定の幅
const barWidth = 12

// onBar は (x, y) がスクロールバーの上なら、その向き（縦 1、横 2）
func (v *stockView) onBar(a *app, x, y float32) int {
	vert, horz := v.stockBars(a)
	if vert.Scrolls() && x >= v.w-barWidth && y < v.h-barWidth {
		return 1
	}
	if horz.Scrolls() && y >= v.h-barWidth && x < v.w-barWidth {
		return 2
	}
	return 0
}

// startBarDrag はスクロールバーを押したとき。つまみの外なら、そこへつまみの真ん中を持ってくる
func (v *stockView) startBarDrag(a *app, which int, x, y float32) {
	vert, horz := v.stockBars(a)
	bar, at := vert, y
	if which == 2 {
		bar, at = horz, x
	}
	start, length := bar.Thumb()
	if at < start || at > start+length {
		v.setBarOffset(a, which, bar.OffsetAt(at-length/2))
		bar.Offset = v.barOffset(which)
		start, _ = bar.Thumb()
	}
	v.barDrag = which
	v.barGrab = at - start
}

func (v *stockView) barOffset(which int) float32 {
	if which == 1 {
		return stockMargin - v.oy
	}
	return stockMargin - v.ox
}

func (v *stockView) setBarOffset(a *app, which int, off float32) {
	if which == 1 {
		v.oy = stockMargin - off
	} else {
		v.ox = stockMargin - off
	}
	v.clamp(a)
}

func (v *stockView) moveBarDrag(a *app, x, y float32) {
	vert, horz := v.stockBars(a)
	bar, at := vert, y
	if v.barDrag == 2 {
		bar, at = horz, x
	}
	v.setBarOffset(a, v.barDrag, bar.OffsetAt(at-v.barGrab))
}

func (a *app) drawStockBars(p *ui.Painter, r ui.Rect) {
	v := &a.stock
	vert, horz := v.stockBars(a)
	for i, b := range []ui.Scrollbar{vert, horz} {
		b.Box = offset(b.Box, r.X, r.Y)
		// 縦と横が重なる右下の角は空ける
		if i == 0 && horz.Scrolls() {
			b.Box.H -= barWidth
		}
		if i == 1 && vert.Scrolls() {
			b.Box.W -= barWidth
		}
		p.Scrollbar(b, ui.ScrollbarState{Hovered: v.barHover == i+1, Dragging: v.barDrag == i+1})
	}
}

// MARK: - 注釈

// drawAnnotations はストックに注釈を描く: 通行不可は赤い ×、重なり順は ★数字、名前
func (a *app) drawAnnotations(p *ui.Painter, r ui.Rect) {
	m := a.ed.Meta()
	if !a.showAnnotations.Peek() || len(m.Annotations) == 0 {
		return
	}
	v := &a.stock
	small := float32(min(m.CellWidth, m.CellHeight))*v.zoom < 28
	label := s.Of(s.FontSize(9), s.FontWeight(s.Semibold))
	for _, an := range m.Annotations {
		cr := offset(v.screenRect(m.CellRect(an.Col, an.Row)), r.X, r.Y)
		if _, ok := intersect(cr, r); !ok {
			continue
		}
		if !an.Passable {
			drawCross(p, cr)
		}
		if small {
			continue
		}
		var parts []string
		if an.Z != 0 {
			parts = append(parts, fmt.Sprintf("★%d", an.Z))
		}
		if an.Name != "" {
			parts = append(parts, an.Name)
		}
		if len(parts) == 0 {
			continue
		}
		l := p.ShapeText(strings.Join(parts, " "), label, 0)
		if l == nil {
			continue
		}
		bg := ui.Rect{X: cr.X + 1, Y: cr.Y + 1, W: min(l.Width+4, cr.W-2), H: l.Height}
		p.Fill(bg, s.RGBA(0, 0, 0, 0.6), 0)
		p.Clip(bg, 0, func() { p.Text(l, bg.X+2, bg.Y, s.RGB(255, 255, 255)) })
	}
}

// drawCross は通行不可のセルの印（薄い赤と ×）
func drawCross(p *ui.Painter, cr ui.Rect) {
	p.Fill(cr, s.RGBA(255, 51, 64, 0.18), 0)
	x := ui.Rect{X: cr.X + cr.W*0.3, Y: cr.Y + cr.H*0.3, W: cr.W * 0.4, H: cr.H * 0.4}
	c := s.RGBA(255, 51, 64, 0.9)
	p.StrokePolyline([][2]float32{{x.X, x.Y}, {x.X + x.W, x.Y + x.H}}, 2, c)
	p.StrokePolyline([][2]float32{{x.X + x.W, x.Y}, {x.X, x.Y + x.H}}, 2, c)
}

// annForm は注釈の編集ダイアログの値（開いたときの値を覚え、変えた項目だけをセルに書く）
type annForm struct {
	open     *ui.Signal[bool]
	title    *ui.Signal[string]
	name     *ui.Signal[string]
	passable *ui.Signal[bool]
	z        *ui.Signal[float64]
	cells    []core.Point
	first    core.CellAnnotation
}

func (a *app) openAnnotation() {
	f := &a.ann
	m := a.ed.Meta()
	img := a.ed.Image()
	f.cells = m.CellsIn(a.ed.MarkRect(), img.W, img.H)
	if len(f.cells) == 0 {
		a.say(T("マーク範囲がシートの外です"))
		return
	}
	c := f.cells[0]
	f.first = m.Annotation(c.X, c.Y)
	if len(f.cells) == 1 {
		f.title.Set(T("セル (%d, %d)", c.X, c.Y))
	} else {
		f.title.Set(T("%d セル（マーク範囲）", len(f.cells)))
	}
	f.name.Set(f.first.Name)
	f.passable.Set(f.first.Passable)
	f.z.Set(float64(f.first.Z))
	f.open.Set(true)
}

// applyAnnotation は変えた項目だけを、マーク範囲にかかるすべてのセルに書く
func (a *app) applyAnnotation(clear bool) {
	f := &a.ann
	name, passable, z := strings.TrimSpace(f.name.Peek()), f.passable.Peek(), int(f.z.Peek())
	a.ed.UpdateMeta(func(m *core.SheetMeta) {
		for _, c := range f.cells {
			an := m.Annotation(c.X, c.Y)
			switch {
			case clear:
				an = core.NewAnnotation(c.X, c.Y)
			default:
				if name != f.first.Name {
					an.Name = name
				}
				if passable != f.first.Passable {
					an.Passable = passable
				}
				if z != f.first.Z {
					an.Z = z
				}
			}
			m.SetAnnotation(an)
		}
	})
	f.open.Set(false)
	a.changed()
}

func (a *app) annotationDialog() {
	f := &a.ann
	ui.Dialog(f.open, func(panel ui.Element) {
		panel.Style(s.Gap(8), s.Padding(20), s.Width(300))
		ui.Text(f.title).Style(s.FontSize(15), s.FontWeight(s.Bold))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(T("名前")).Style(s.Width(80), s.FontSize(13))
			ui.TextInput(f.name).OnSubmit(func() { a.applyAnnotation(false) }).Label(T("名前")).Style(s.Grow(1))
		})
		ui.Checkbox(f.passable, T("通行できる"))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(T("重なり順")).Style(s.Width(80), s.FontSize(13))
			ui.NumberInput(f.z, -9, 9, 1).Label(T("重なり順")).Style(s.Width(90))
		})
		ui.Text(T("重なり順 0 が通常、大きいほど手前")).Style(muted)
		ui.Row().Style(s.Gap(8), s.MarginTop(8)).Children(func() {
			ui.Button(T("クリア")).OnClick(func() { a.applyAnnotation(true) })
			ui.Spacer()
			ui.Button(T("キャンセル")).OnClick(func() { f.open.Set(false) })
			ui.PrimaryButton(T("適用")).OnClick(func() { a.applyAnnotation(false) })
		})
	})
}
