package main

import (
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/nanodot-go/core"
)

// マップの仮組み: メインの場所をマップに切り替える（1 ウィンドウのまま。iPad 版と同じ形）。
// 編集状態と取り消し履歴は core.MapSession が持ち、マップそのものはサイドカーの maps に入る

type mapInteraction int

const (
	mapNone mapInteraction = iota
	mapPaint
	mapPan
	mapRightPending
	mapRightSelect
)

type mapView struct {
	w, h        float32
	zoom        float32
	ox, oy      float32 // マップの左上の、要素の中の座標
	placed      bool
	interaction mapInteraction
	start       core.Point
	last        *core.Point
	current     core.Point
	panStart    ui.Point
	panOrigin   ui.Point
	hover       *core.Point
	magnify     float32
}

// mapZoomLevels は拡大縮小の段階
var mapZoomLevels = []float32{0.25, 0.5, 1, 2, 3, 4, 6, 8}

func (v *mapView) tileSize(a *app) (float32, float32) {
	m := a.ed.Meta()
	return float32(m.CellWidth) * v.zoom, float32(m.CellHeight) * v.zoom
}

func (v *mapView) tileRect(a *app, x, y, w, h int) ui.Rect {
	tw, th := v.tileSize(a)
	return ui.Rect{X: v.ox + float32(x)*tw, Y: v.oy + float32(y)*th, W: tw * float32(w), H: th * float32(h)}
}

func (v *mapView) tileAt(a *app, x, y float32) core.Point {
	tw, th := v.tileSize(a)
	return core.Pt(int(math.Floor(float64((x-v.ox)/tw))), int(math.Floor(float64((y-v.oy)/th))))
}

func (v *mapView) stepZoom(d int, px, py float32) {
	i := len(mapZoomLevels) - 1
	for k, l := range mapZoomLevels {
		if l >= v.zoom {
			i = k
			break
		}
	}
	nz := mapZoomLevels[min(max(0, i+d), len(mapZoomLevels)-1)]
	ix, iy := (px-v.ox)/v.zoom, (py-v.oy)/v.zoom
	v.zoom = nz
	v.ox, v.oy = float32(math.Round(float64(px-ix*nz))), float32(math.Round(float64(py-iy*nz)))
}

// brushOrigin はドラッグ中なら、ドラッグ開始の位置からブラシの大きさ単位でそろえた位置
func (v *mapView) brushOrigin(a *app, t core.Point) core.Point {
	if v.interaction != mapPaint || a.maps.Tool == core.MapFill {
		return t
	}
	return a.maps.Brush().AlignedOrigin(t, v.start)
}

func (a *app) toggleMapMode() {
	a.main.cancel(a)
	a.mapMode.Set(!a.mapMode.Peek())
	a.maps.EnsureSelection()
	a.savePrefs()
	a.changed()
}

// mapForm はマップの欄の値
type mapForm struct {
	sel        *ui.Signal[string]
	name       *ui.Signal[string]
	w, h       *ui.Signal[float64]
	tool       *ui.Signal[int]
	layerName  *ui.Signal[string]
	lastMarkID string
}

func mapLabels(maps []core.TileMapDef) []string {
	out := make([]string, len(maps))
	for i, m := range maps {
		name := m.Name
		if name == "" {
			name = T("（無題）")
		}
		out[i] = fmt.Sprintf("%d. %s", i+1, name)
	}
	return out
}

// syncMapForm は選んでいるマップの値を欄に写す
func (a *app) syncMapForm() {
	f := &a.mapForm
	a.maps.EnsureSelection()
	m := a.maps.Map()
	if m == nil {
		f.sel.Set("")
		return
	}
	f.sel.Set(mapLabels(a.ed.Meta().Maps)[a.maps.Index()])
	f.name.Set(m.Name)
	f.w.Set(float64(m.Width))
	f.h.Set(float64(m.Height))
	f.tool.Set(int(a.maps.Tool))
	if a.maps.Layer >= 0 && a.maps.Layer < len(m.Layers) {
		f.layerName.Set(m.Layers[a.maps.Layer].Name)
	}
}

// mapChanged はマップを変えたあと
func (a *app) mapChanged() {
	a.syncMapForm()
	a.changed()
}

func (a *app) mapPane() {
	f := &a.mapForm
	a.syncMapForm()
	ui.Watch(f.sel.Get, func(v, prev string) {
		if v == prev {
			return
		}
		for i, l := range mapLabels(a.ed.Meta().Maps) {
			if l == v && a.maps.Index() != i {
				a.maps.Select(a.ed.Meta().Maps[i].ID)
				a.mapView.placed = false
				a.mapChanged()
			}
		}
	})
	ui.Watch(f.tool.Get, func(v, _ int) {
		if core.MapTool(v) != a.maps.Tool {
			a.maps.Tool = core.MapTool(v)
			a.changed()
		}
	})
	hasMap := func() bool { a.rev.Get(); return a.maps.Map() != nil }
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(80), s.Background(s.Palette.Background)).Children(func() {
		// ツールバー
		ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Padding(4, 8), s.Wrap(true), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border)).Children(func() {
			ui.Select(f.sel, func() []string { a.rev.Get(); return mapLabels(a.ed.Meta().Maps) }).Label(T("マップの選択")).
				Style(s.FontSize(12), s.Width(140))
			ui.Button("＋").Label(T("マップを追加")).Tooltip(T("マップを追加")).Style(smallButton).OnClick(a.addMap)
			ui.Button("−").Label(T("マップを削除")).Tooltip(T("マップを削除")).Style(smallButton).Disabled(func() bool { return !hasMap() }).
				OnClick(func() { a.maps.RemoveMap(); a.mapView.placed = false; a.mapChanged() })
			ui.Show(hasMap, func() {
				ui.TextInput(f.name).OnSubmit(func() {
					a.maps.RenameMap(strings.TrimSpace(f.name.Peek()))
					a.mapChanged()
				}).Label(T("マップの名前")).Style(s.Width(100), s.FontSize(12))
				ui.NumberInput(f.w, 1, core.MaxMapSize, 1).Label(T("マップの幅")).Style(s.Width(96), s.FontSize(12))
				ui.Text("×").Style(muted)
				ui.NumberInput(f.h, 1, core.MaxMapSize, 1).Label(T("マップの高さ")).Style(s.Width(96), s.FontSize(12))
				ui.Button(T("変更")).Tooltip(T("マップの大きさを変える（左上を基準）")).Style(smallButton).
					Disabled(func() bool {
						a.rev.Get()
						m := a.maps.Map()
						return m == nil || (int(f.w.Get()) == m.Width && int(f.h.Get()) == m.Height)
					}).
					OnClick(func() { a.maps.Resize(int(f.w.Peek()), int(f.h.Peek())); a.mapChanged() })
			})
			ui.Spacer()
			labels := make([]string, len(core.MapTools))
			for i, t := range core.MapTools {
				labels[i] = T(t.Label())
			}
			ui.Segmented(f.tool, labels...).Style(s.FontSize(11))
			ui.Checkbox(a.showAnnotations, T("注釈")).Tooltip(T("通行不可のタイルに × を表示（ストックの「注釈」と共通）")).Style(s.FontSize(11))
			ui.Button("−").Label(T("マップを縮小")).Tooltip(T("縮小")).Style(smallButton).OnClick(func() { a.mapView.stepZoom(-1, a.mapView.w/2, a.mapView.h/2); a.mapEl.Repaint() })
			ui.Button("＋").Label(T("マップを拡大")).Tooltip(T("拡大")).Style(smallButton).OnClick(func() { a.mapView.stepZoom(1, a.mapView.w/2, a.mapView.h/2); a.mapEl.Repaint() })
			ui.Button("↶").Tooltip(T("マップの取り消し (⌘Z)")).Style(smallButton).
				Disabled(func() bool { a.rev.Get(); return !a.maps.CanUndo() }).OnClick(a.undo)
			ui.Button("↷").Tooltip(T("マップのやり直し (⇧⌘Z)")).Style(smallButton).
				Disabled(func() bool { a.rev.Get(); return !a.maps.CanRedo() }).OnClick(a.redo)
			ui.Button(T("シートに戻る")).Tooltip(T("メインをシートの編集に戻す (⇧⌘M)")).Style(smallButton).OnClick(a.toggleMapMode)
		})
		ui.Show(hasMap, func() {
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
				a.layerList()
				ui.Box().Style(s.Width(1), s.Background(s.Palette.Border))
				a.mapCanvas()
			})
			ui.Text(func() string {
				a.rev.Get()
				b := a.maps.Brush()
				m := a.ed.Meta()
				from := T("マーク範囲")
				if a.maps.BrushOverride != nil {
					from = T("マップから拾った")
				}
				return T("ブラシ %d×%d（%s）", b.W, b.H, from) + "   " + T("タイル %d×%d", m.CellWidth, m.CellHeight) + "   " +
					T("ストックでセルを選んで置く・右クリックで拾う・右ドラッグで範囲を拾う")
			}).Style(muted, s.Padding(3, 10), s.MaxLines(1))
		}, func() {
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Text(T("マップがありません")).Style(muted)
				ui.Button(T("マップを追加")).OnClick(a.addMap)
			})
		})
	})
}

func (a *app) addMap() {
	a.maps.AddMap(T("マップ %d", len(a.ed.Meta().Maps)+1), 20, 15)
	a.mapView.placed = false
	a.mapChanged()
}

// layerList はレイヤーの一覧（上のレイヤーを上に）と、名前・追加・削除・並べ替え
func (a *app) layerList() {
	f := &a.mapForm
	key := func() string {
		a.rev.Get()
		m := a.maps.Map()
		if m == nil {
			return ""
		}
		var b strings.Builder
		fmt.Fprint(&b, m.ID, a.maps.Layer)
		for _, l := range m.Layers {
			fmt.Fprint(&b, "|", l.Name, l.Visible)
		}
		return b.String()
	}
	ui.Column().Style(s.Width(170), s.Height(s.Fill), s.Gap(4), s.Padding(6)).Children(func() {
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.DynamicOn(key, func(string) {
				m := a.maps.Map()
				if m == nil {
					return
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					for i := len(m.Layers) - 1; i >= 0; i-- {
						l := m.Layers[i]
						selected := i == a.maps.Layer
						ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Height(26), s.Padding(0, 4), s.Radius(4),
							s.Background(func() s.Color {
								if selected {
									return s.Palette.Accent.Alpha(0.2)
								}
								return s.Color{}
							}())).Children(func() {
							eye := "●"
							if !l.Visible {
								eye = "○"
							}
							ui.Button(eye).Tooltip(T("表示・非表示")).Style(smallButton).OnClick(func() {
								a.maps.ToggleLayerVisible(i)
								a.mapChanged()
							})
							ui.Button(l.Name).Label(T("レイヤー: %s", l.Name)).Style(smallButton, s.Grow(1), s.MinWidth(0)).OnClick(func() {
								a.maps.Layer = i
								a.mapChanged()
							})
						})
					}
				})
			})
		})
		ui.TextInput(f.layerName).OnSubmit(func() {
			a.maps.RenameLayer(a.maps.Layer, strings.TrimSpace(f.layerName.Peek()))
			a.mapChanged()
		}).Label(T("レイヤーの名前")).Style(s.Width(s.Fill), s.FontSize(12))
		ui.Row().Style(s.Gap(2)).Children(func() {
			ui.Button("＋").Label(T("レイヤーを追加")).Tooltip(T("レイヤーを追加")).Style(smallButton).OnClick(func() { a.maps.AddLayer(); a.mapChanged() })
			ui.Button("−").Label(T("レイヤーを削除")).Tooltip(T("レイヤーを削除")).Style(smallButton).
				Disabled(func() bool { a.rev.Get(); m := a.maps.Map(); return m == nil || len(m.Layers) <= 1 }).
				OnClick(func() { a.maps.RemoveLayer(); a.mapChanged() })
			ui.Spacer()
			ui.Button("↑").Tooltip(T("上へ")).Style(smallButton).
				Disabled(func() bool { a.rev.Get(); m := a.maps.Map(); return m == nil || a.maps.Layer >= len(m.Layers)-1 }).
				OnClick(func() { a.maps.MoveLayer(1); a.mapChanged() })
			ui.Button("↓").Tooltip(T("下へ")).Style(smallButton).
				Disabled(func() bool { a.rev.Get(); return a.maps.Layer <= 0 }).
				OnClick(func() { a.maps.MoveLayer(-1); a.mapChanged() })
		})
	})
}

func (a *app) mapCanvas() {
	v := &a.mapView
	ui.Box().Ref(&a.mapEl).Focusable().Label(T("マップ")).
		Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(80), s.Background(canvasBackground), s.Cursor(func() s.CursorShape {
			a.rev.Get()
			if v.interaction == mapPan {
				return s.CursorGrabbing
			}
			return s.CursorCrosshair
		})).
		Draw(func(p *ui.Painter, r ui.Rect) {
			v.w, v.h = r.W, r.H
			if !v.placed {
				v.ox, v.oy = 16, 16
				v.placed = true
			}
			a.drawMap(p, r)
		}).
		OnPointer(func(ev ui.PointerEvent) { v.pointer(a, ev) }).
		OnPointerMove(func(x, y float32) {
			t := v.tileAt(a, x, y)
			if v.hover == nil || *v.hover != t {
				v.hover = &t
				a.mapEl.Repaint()
			}
		}).
		OnHover(func(in bool) {
			if !in && v.interaction == mapNone {
				v.hover = nil
				a.mapEl.Repaint()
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
				v.stepZoom(d, pn.X, pn.Y)
				v.magnify = 0
				a.mapEl.Repaint()
			}
		})
}

// drawTile はセル番号 idx の画像をタイルの位置に描く
func (a *app) drawTile(p *ui.Painter, r ui.Rect, idx, x, y int, opts ...ui.ImageOptions) {
	if idx < 0 {
		return
	}
	v := &a.mapView
	m := a.ed.Meta()
	col, row := core.CellPosition(idx, a.maps.SheetColumns())
	cell := m.CellRect(col, row)
	src := cell.Intersect(a.ed.Image().Bounds())
	if src.IsEmpty() {
		return
	}
	t := offset(v.tileRect(a, x, y, 1, 1), r.X, r.Y)
	dst := ui.Rect{X: t.X + float32(src.X-cell.X)*v.zoom, Y: t.Y + float32(src.Y-cell.Y)*v.zoom, W: float32(src.W) * v.zoom, H: float32(src.H) * v.zoom}
	a.drawSheetRegion(p, src, dst, opts...)
}

func (a *app) drawMap(p *ui.Painter, r ui.Rect) {
	v := &a.mapView
	mp := a.maps.Map()
	if mp == nil {
		return
	}
	m := a.ed.Meta()
	area := offset(v.tileRect(a, 0, 0, mp.Width, mp.Height), r.X, r.Y)
	tw, th := v.tileSize(a)
	p.Clip(r, 0, func() {
		if vis, ok := intersect(area, r); ok {
			drawChecker(p, a, vis, area.X, area.Y, max(8, v.zoom))
		}
		// 見えている範囲のタイルだけ描く
		x0, y0 := max(0, int(math.Floor(float64(-v.ox/tw)))), max(0, int(math.Floor(float64(-v.oy/th))))
		x1, y1 := min(mp.Width-1, int(math.Ceil(float64((v.w-v.ox)/tw)))), min(mp.Height-1, int(math.Ceil(float64((v.h-v.oy)/th))))
		for li, l := range mp.Layers {
			if !l.Visible {
				continue
			}
			var opts []ui.ImageOptions
			if li > a.maps.Layer {
				// 選択中より上のレイヤーは薄く
				opts = append(opts, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, 0.45)})
			}
			for y := y0; y <= y1; y++ {
				for x := x0; x <= x1; x++ {
					a.drawTile(p, r, l.Tiles[y*mp.Width+x], x, y, opts...)
				}
			}
		}
		// 通れないタイル（表示中のどれかのレイヤーで通行不可）に ×
		if a.showAnnotations.Peek() {
			blocked := m.BlockedCells(a.maps.SheetColumns())
			if len(blocked) > 0 {
				for y := y0; y <= y1; y++ {
					for x := x0; x <= x1; x++ {
						for _, l := range mp.Layers {
							if l.Visible && blocked[l.Tiles[y*mp.Width+x]] {
								t := offset(v.tileRect(a, x, y, 1, 1), r.X, r.Y)
								c := s.RGBA(255, 51, 64, 0.9)
								k := ui.Rect{X: t.X + t.W*0.3, Y: t.Y + t.H*0.3, W: t.W * 0.4, H: t.H * 0.4}
								p.StrokePolyline([][2]float32{{k.X, k.Y}, {k.X + k.W, k.Y + k.H}}, 2, c)
								p.StrokePolyline([][2]float32{{k.X + k.W, k.Y}, {k.X, k.Y + k.H}}, 2, c)
								break
							}
						}
					}
				}
			}
		}
		if vis, ok := intersect(area, r); ok {
			drawGrid(p, vis, area.X, area.Y, tw, th, s.RGBA(128, 128, 128, 0.25))
		}
		p.Border(ui.Rect{X: area.X - 1, Y: area.Y - 1, W: area.W + 2, H: area.H + 2}, s.RGBA(102, 102, 102, 0.8), 1, 0)

		// 右ドラッグの範囲、またはカーソル位置にブラシの影
		switch {
		case v.interaction == mapRightSelect:
			rr := core.RectCorner(v.start, v.current)
			drawOutline(p, offset(v.tileRect(a, rr.X, rr.Y, rr.W, rr.H), r.X, r.Y), true)
		case v.hover != nil && v.interaction != mapPan && !spaceHeld(a):
			o := v.brushOrigin(a, *v.hover)
			b := a.maps.Brush()
			if a.maps.Tool == core.MapFill {
				t := -1
				if len(b.Tiles) > 0 {
					t = b.Tiles[0]
				}
				b = core.SingleBrush(t)
			}
			if a.maps.Tool != core.MapEraser {
				for by := range b.H {
					for bx := range b.W {
						a.drawTile(p, r, b.Tiles[by*b.W+bx], o.X+bx, o.Y+by, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, 0.6)})
					}
				}
			}
			drawOutline(p, offset(v.tileRect(a, o.X, o.Y, b.W, b.H), r.X, r.Y), false)
		}
	})
}

func (v *mapView) paint(a *app, t core.Point) {
	o := v.brushOrigin(a, t)
	if v.last != nil && *v.last == o {
		return
	}
	v.last = &o
	a.maps.Apply(o)
	a.changed()
}

func (v *mapView) pointer(a *app, ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		a.mapEl.Focus(ui.FocusOptions{PreventScroll: true})
		t := v.tileAt(a, ev.X, ev.Y)
		if ev.Button == 1 {
			v.interaction = mapRightPending
			v.start, v.current = t, t
			return
		}
		if ev.Button != 0 {
			return
		}
		if spaceHeld(a) {
			v.interaction = mapPan
			v.panStart = ui.Point{X: ev.X, Y: ev.Y}
			v.panOrigin = ui.Point{X: v.ox, Y: v.oy}
			a.changed()
			return
		}
		m := a.maps.Map()
		if m == nil || a.maps.Layer < 0 || a.maps.Layer >= len(m.Layers) {
			return
		}
		a.maps.BeginEdit()
		if a.maps.Tool == core.MapFill {
			a.maps.Apply(t)
			v.interaction = mapNone
			a.changed()
			return
		}
		v.interaction = mapPaint
		v.start, v.last = t, nil
		v.paint(a, t)
	case ui.PointerMove:
		t := v.tileAt(a, ev.X, ev.Y)
		v.hover = &t
		switch v.interaction {
		case mapPan:
			v.ox = v.panOrigin.X + ev.X - v.panStart.X
			v.oy = v.panOrigin.Y + ev.Y - v.panStart.Y
		case mapPaint:
			v.paint(a, t)
		case mapRightPending, mapRightSelect:
			if t != v.start || v.interaction == mapRightSelect {
				v.interaction = mapRightSelect
				v.current = t
			}
		}
		a.mapEl.Repaint()
	case ui.PointerRelease:
		switch v.interaction {
		case mapRightPending:
			a.maps.PickTile(v.start)
			a.mapChanged()
		case mapRightSelect:
			a.maps.PickRange(v.start, v.current)
			a.mapChanged()
		}
		v.interaction = mapNone
		a.changed()
	case ui.PointerCancel:
		if v.interaction == mapPaint {
			a.maps.CancelEdit()
		}
		v.interaction = mapNone
		a.changed()
	}
}

// scroll はマウスホイールで拡大縮小、トラックパッドは 2 本指で移動（⌘ + スクロールかピンチで拡大縮小）
func (v *mapView) scroll(a *app, ev ui.ScrollEvent) {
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
			v.stepZoom(d, ev.X, ev.Y)
			v.magnify = 0
		}
	} else {
		dx, dy := ev.DX, ev.DY
		if ev.Mods&ui.Shift != 0 && dx == 0 {
			dx, dy = dy, dx
		}
		v.ox += dx
		v.oy += dy
	}
	a.mapEl.Repaint()
}
