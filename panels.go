package main

import (
	"fmt"
	"math"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/nanodot-go/core"
)

var (
	toolbarStyle = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(4), s.Padding(6, 8), s.Align(s.Center),
		s.Background(s.Palette.Surface), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0))
	smallButton = s.Of(s.FontSize(12), s.Padding(3, 7), s.MinWidth(0))
	// selected は選んでいるもの（ツールなど）。ポインターが乗っていても押していても強調のまま
	selected = s.Of(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText),
		s.Hover(s.Background(s.Palette.AccentHover)), s.Pressed(s.Background(s.Palette.AccentPressed)))
	separator   = s.Of(s.Width(1), s.Height(18), s.Background(s.Palette.Border), s.Margin(0, 4))
	statusStyle = s.Of(s.Direction(s.Horizontal), s.Gap(16), s.Padding(4, 10), s.Align(s.Center),
		s.BorderColor(s.Palette.Border), s.BorderWidth(1, 0, 0, 0), s.Background(s.Palette.Surface))
	muted = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
	label = s.Of(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Width(14))
)

// toolButton はツールの切り替えボタン
func (a *app) toolButton(t core.Tool, icon *ui.SVG, name string) {
	iconButton(icon, T(name), T(t.DisplayName())).
		Style(s.Dynamic(func() s.Attr {
			a.rev.Get()
			if a.ed.Tool() == t {
				return selected
			}
			return s.Of()
		})).
		OnClick(func() { a.setTool(t) })
}

// opButton はマーク範囲（選択中はその範囲）への操作のボタン。name は読み上げの名前、tip はツールチップ
func (a *app) opButton(icon *ui.SVG, name, tip string, op core.RegionOp, enabled ...func() bool) {
	b := iconButton(icon, T(name), T(tip)).OnClick(func() { a.apply(op) })
	if len(enabled) > 0 {
		b.Disabled(func() bool { a.rev.Get(); return !enabled[0]() })
	}
}

func (a *app) toolbar() {
	// Cache: 描いている間は変わらないので、GPU の画像 1 枚として描く（毎フレーム中身を描き直さない）
	ui.Row().Style(toolbarStyle).KeepFocus().Label(T("ツールバー")).Cache().Children(func() {
		a.toolButton(core.ToolPen, icPen, "ペン")
		a.toolButton(core.ToolEraser, icEraser, "消しゴム")
		a.toolButton(core.ToolFill, icFill, "塗りつぶし")
		a.toolButton(core.ToolLine, icLine, "直線")
		a.toolButton(core.ToolRect, icRect, "矩形")
		a.toolButton(core.ToolEllipse, icEllipse, "楕円")
		a.toolButton(core.ToolSelect, icSelect, "選択")
		filled := ui.NewSignal(a.ed.ShapeFilled)
		ui.Watch(filled.Get, func(v, _ bool) { a.ed.ShapeFilled = v; a.changed() })
		ui.Checkbox(filled, T("塗り")).Style(s.FontSize(12))
		sizes := make([]string, len(core.PenSizes))
		for i, n := range core.PenSizes {
			sizes[i] = strconv.Itoa(n)
		}
		penSize := ui.NewSignal("1")
		ui.Watch(penSize.Get, func(v, _ string) {
			if n, err := strconv.Atoi(v); err == nil {
				a.ed.PenSize = n
				a.changed()
			}
		})
		ui.Select(penSize, sizes).Label(T("ペンの太さ")).Tooltip(T("ペンと消しゴムの太さ")).Style(s.FontSize(12), s.Width(64))
		ui.Box().Style(separator)
		a.opButton(icFlipH, "左右反転", "左右反転", core.RegionOp{Kind: core.OpFlipH})
		a.opButton(icFlipV, "上下反転", "上下反転", core.RegionOp{Kind: core.OpFlipV})
		a.opButton(icRotateCW, "右に 90° 回転", "右に 90° 回転", core.RegionOp{Kind: core.OpRotateCW}, a.ed.CanRotate)
		a.opButton(icRotateCCW, "左に 90° 回転", "左に 90° 回転", core.RegionOp{Kind: core.OpRotateCCW}, a.ed.CanRotate)
		a.opButton(icLeft, "1px 左へシフト", "1px 左へシフト", core.RegionOp{Kind: core.OpShift, DX: -1})
		a.opButton(icRight, "1px 右へシフト", "1px 右へシフト", core.RegionOp{Kind: core.OpShift, DX: 1})
		a.opButton(icUp, "1px 上へシフト", "1px 上へシフト", core.RegionOp{Kind: core.OpShift, DY: -1})
		a.opButton(icDown, "1px 下へシフト", "1px 下へシフト", core.RegionOp{Kind: core.OpShift, DY: 1})
		a.opButton(icTrash, "消去", "消去 (Delete)", core.RegionOp{Kind: core.OpClear})
		a.opButton(icPaint, "描画色で塗りつぶし", "描画色で塗りつぶし (⌥Delete)", core.RegionOp{Kind: core.OpFill})
		ui.Box().Style(separator)
		iconButton(icUndo, T("取り消す"), T("取り消す (⌘Z)")).
			Disabled(func() bool { a.rev.Get(); return !a.ed.CanUndo() && !a.ed.IsFloating() }).OnClick(a.undo)
		iconButton(icRedo, T("やり直す"), T("やり直す (⇧⌘Z)")).
			Disabled(func() bool { a.rev.Get(); return !a.ed.CanRedo() }).OnClick(a.redo)
		ui.Show(func() bool { a.rev.Get(); return a.ed.IsFloating() }, func() {
			ui.Box().Style(separator)
			iconTextButton(icCheck, T("確定"), T("確定 (Return)")).OnClick(a.commit)
			iconTextButton(icX, T("キャンセル"), T("キャンセル (Esc)")).OnClick(a.escape)
		})
		ui.Spacer()
		iconButton(icLupeCell, T("ルーペ=セル"), T("ルーペをセルの大きさに")).OnClick(a.lupeToCell)
		ui.Box().Style(separator)
		iconButton(icMap, T("マップの仮組み"), T("メインの場所をマップの仮組みにする (⇧⌘M)")).
			Style(s.Dynamic(func() s.Attr {
				if a.mapMode.Get() {
					return selected
				}
				return s.Of()
			})).OnClick(a.toggleMapMode)
		iconButton(icSettings, T("設定"), T("設定 (⌘,)")).OnClick(a.openSettings)
	})
}

func (a *app) statusBar() {
	ui.Row().Style(statusStyle).Children(func() {
		ui.Text(func() string {
			h := a.hover.Get()
			if !h.OK {
				return "—"
			}
			a.rev.Get()
			c := a.ed.Image().At(h.X, h.Y)
			return fmt.Sprintf("(%d, %d) %s", h.X, h.Y, c.Hex())
		}).Style(muted, s.MinWidth(150))
		ui.Text(func() string {
			a.rev.Get()
			sz := a.mainSize.Get()
			m := a.ed.Meta()
			img := a.ed.Image()
			zoom := ""
			if sz.Width > 0 {
				v := mainView{w: sz.Width, h: sz.Height}
				zoom = fmt.Sprintf("  ×%g", math.Round(float64(v.zoom(a))*100)/100)
			}
			return T("マーク (%d, %d)  ルーペ %d×%d  シート %d×%d  セル %d×%d  スナップ %s%s",
				m.Mark.X, m.Mark.Y, m.LupeWidth, m.LupeHeight, img.W, img.H, m.CellWidth, m.CellHeight, snapLabel(m.Snap), zoom)
		}).Style(muted)
		ui.Spacer()
		ui.Text(func() string { return a.status.Get() }).Style(muted, s.NoWrap(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
		ui.Text(func() string {
			a.rev.Get()
			if l := a.ed.UndoLabel(); l != "" {
				return T("取り消し: %s", T(l))
			}
			return ""
		}).Style(muted)
	})
}

// MARK: - 色

// gradSlider はグラデーション付きのスライダー。get は 0〜1、grad は位置 t の色
func (a *app) gradSlider(name string, get func() float64, set func(float64), grad func(t float64) core.RGBA, value func() string) {
	ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
		ui.Text(name).Style(label)
		var el ui.Element
		drag := func(x float32) {
			w := el.Bounds().W - 12
			if w <= 0 {
				return
			}
			set(math.Max(0, math.Min(1, float64((x-6)/w))))
		}
		ui.Box().Ref(&el).Label(T("%s のスライダー", name)).Style(s.Grow(1), s.Height(18), s.Cursor(s.CursorPointer)).
			Draw(func(p *ui.Painter, r ui.Rect) {
				bar := ui.Rect{X: r.X + 6, Y: r.Y + 3, W: r.W - 12, H: r.H - 6}
				drawChecker(p, a, bar, bar.X, bar.Y, 4)
				var stops []ui.GradientStop
				for i := 0; i <= 12; i++ {
					t := float64(i) / 12
					stops = append(stops, ui.GradientStop{Color: styleColor(grad(t)), At: float32(t)})
				}
				p.FillGradient(bar, ui.LinearGradient{Angle: 90, Stops: stops}, 3)
				p.Border(bar, s.Palette.Border, 1, 3)
				x := bar.X + bar.W*float32(get())
				knob := ui.Rect{X: x - 4, Y: r.Y, W: 8, H: r.H}
				p.Fill(knob, s.RGB(255, 255, 255), 3)
				p.Border(knob, s.RGBA(0, 0, 0, 0.6), 1, 3)
			}).
			OnPointer(func(ev ui.PointerEvent) {
				if ev.Button == 0 && (ev.Kind == ui.PointerPress || ev.Kind == ui.PointerMove) {
					drag(ev.X)
				}
			})
		ui.Effect(func() {
			a.rev.Get()
			el.Repaint()
		})
		ui.Text(func() string { a.rev.Get(); return value() }).Style(muted, s.Width(30), s.TextAlign(s.End))
	})
}

func u8(v float64) uint8 { return uint8(math.Round(math.Max(0, math.Min(255, v*255)))) }

func (a *app) colorPicker() {
	ui.Column().Style(s.Gap(6), s.Padding(8), s.Width(230), s.NoShrink(true)).Cache().Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			// プレビュー（透明は市松模様が透ける）
			var prev ui.Element
			ui.Box().Ref(&prev).Label(T("描画色")).Tooltip(T("ドラッグでスロットへ置ける")).Style(s.Width(36), s.Height(36)).Draw(func(p *ui.Painter, r ui.Rect) {
				drawChecker(p, a, r, r.X, r.Y, 6)
				p.Fill(r, styleColor(a.ed.Color), 0)
				p.Border(r, s.Palette.Border, 1, 0)
			}).DragFrom(func() any { return swatchDrag{slot: -1, color: a.ed.Color} })
			ui.Effect(func() { a.rev.Get(); prev.Repaint() })
			ui.Column().Style(s.Gap(4), s.Grow(1)).Children(func() {
				ui.Segmented(a.colorMode, "RGB", "HSL").Style(s.FontSize(11))
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					ui.Text("#").Style(muted)
					ui.TextInput(a.hexText).OnSubmit(a.applyHex).MaxLength(9).
						Label(T("16 進数")).Style(s.FontSize(12), s.Grow(1), s.MinWidth(0)).OnFocusLeave(a.applyHex)
				})
			})
		})
		ch := func(get func(core.RGBA) uint8, put func(*core.RGBA, uint8)) (func() float64, func(float64), func() string) {
			return func() float64 { return float64(get(a.ed.Color)) / 255 },
				func(t float64) {
					c := a.ed.Color
					put(&c, u8(t))
					a.setColor(c)
				},
				func() string { return strconv.Itoa(int(get(a.ed.Color))) }
		}
		with := func(f func(*core.RGBA, float64)) func(t float64) core.RGBA {
			return func(t float64) core.RGBA {
				c := a.ed.Color
				c.A = 255
				f(&c, t)
				return c
			}
		}
		ui.Show(func() bool { return a.colorMode.Get() == 0 }, func() {
			g, st, v := ch(func(c core.RGBA) uint8 { return c.R }, func(c *core.RGBA, x uint8) { c.R = x })
			a.gradSlider("R", g, st, with(func(c *core.RGBA, t float64) { c.R = u8(t) }), v)
			g, st, v = ch(func(c core.RGBA) uint8 { return c.G }, func(c *core.RGBA, x uint8) { c.G = x })
			a.gradSlider("G", g, st, with(func(c *core.RGBA, t float64) { c.G = u8(t) }), v)
			g, st, v = ch(func(c core.RGBA) uint8 { return c.B }, func(c *core.RGBA, x uint8) { c.B = x })
			a.gradSlider("B", g, st, with(func(c *core.RGBA, t float64) { c.B = u8(t) }), v)
		}, func() {
			hsl := func(f func(*core.HSL, float64)) func(t float64) core.RGBA {
				return func(t float64) core.RGBA {
					h := a.hsl
					f(&h, t)
					return h.RGBA(255)
				}
			}
			a.gradSlider("H", func() float64 { return a.hsl.H / 360 }, func(t float64) { h := a.hsl; h.H = math.Min(t*360, 359.999); a.setHSL(h) },
				hsl(func(h *core.HSL, t float64) { h.H = math.Min(t*360, 359.999) }), func() string { return strconv.Itoa(int(math.Round(a.hsl.H))) })
			a.gradSlider("S", func() float64 { return a.hsl.S }, func(t float64) { h := a.hsl; h.S = t; a.setHSL(h) },
				hsl(func(h *core.HSL, t float64) { h.S = t }), func() string { return strconv.Itoa(int(math.Round(a.hsl.S * 100))) })
			a.gradSlider("L", func() float64 { return a.hsl.L }, func(t float64) { h := a.hsl; h.L = t; a.setHSL(h) },
				hsl(func(h *core.HSL, t float64) { h.L = t }), func() string { return strconv.Itoa(int(math.Round(a.hsl.L * 100))) })
		})
		g, _, v := ch(func(c core.RGBA) uint8 { return c.A }, func(c *core.RGBA, x uint8) { c.A = x })
		a.gradSlider("A", g, func(t float64) {
			c := a.ed.Color
			c.A = u8(t)
			a.ed.Color = c // 不透明度だけ変えるときは HSL の値を保つ
			a.hexText.Set(c.Hex()[1:])
			a.changed()
		}, func(t float64) core.RGBA { c := a.ed.Color; c.A = u8(t); return c }, v)
		ui.Text(T("右クリック: スポイト / 右ドラッグ: コピーしてスタンプ")).Style(muted, s.MaxLines(3))
	})
}

// swatchGrid は色見本を隙間なく並べた格子（cols 列）。count 個、color(i) が nil なら空き
// swatchDrag はドラッグしている色（パレット・スロット・カラーピッカーのプレビューから。スロットへ置ける）
type swatchDrag struct {
	// slot はスロットからなら、その番号（それ以外は -1）
	slot  int
	color core.RGBA
}

// swatchGrid は色見本を cols 列に隙間なく並べる。色見本は 1 つずつの要素で、ドラッグでスロットへ置ける。
// slot が true ならスロット（ドロップを受ける）
func (a *app) swatchGrid(name string, cols int, slot bool, count func() int, color func(i int) *core.RGBA, isSelected func(i int) bool,
	click func(i int, mods ui.Modifiers), menu func(i int, m *ui.Menu)) {
	dropAt := -1
	var els []ui.Element
	ui.DynamicOn(func() int { a.rev.Get(); return count() }, func(n int) {
		els = make([]ui.Element, n)
		ui.Row().Label(name).Style(s.Width(s.Fill), s.Wrap(true)).Children(func() {
			for i := range n {
				b := ui.Box().Ref(&els[i]).Label(T("%s %d", name, i+1)).
					Style(s.Width(s.Percent(100/float32(cols))), s.AspectRatio(1)).
					Draw(func(p *ui.Painter, r ui.Rect) {
						if i >= count() {
							return
						}
						if c := color(i); c != nil {
							drawChecker(p, a, r, r.X, r.Y, r.W/2)
							p.Fill(r, styleColor(*c), 0)
						} else {
							p.Fill(r, s.Palette.Background, 0)
							p.Border(r, s.Palette.Border, 0.5, 0)
						}
						if isSelected(i) || dropAt == i {
							p.Border(r, s.RGB(255, 255, 255), 2, 0)
							p.Border(ui.Rect{X: r.X - 1, Y: r.Y - 1, W: r.W + 2, H: r.H + 2}, s.RGB(0, 0, 0), 1, 0)
						}
					}).
					OnClick(func() { click(i, a.c.Modifiers()) }).
					DragFrom(func() any {
						c := color(i)
						if c == nil {
							return nil
						}
						from := -1
						if slot {
							from = i
						}
						return swatchDrag{slot: from, color: *c}
					})
				if menu != nil {
					b.ContextMenu(func(m *ui.Menu) { menu(i, m) })
				}
				if slot {
					b.OnDrop(func(d swatchDrag, _ ui.Point) {
						dropAt = -1
						a.dropOnSlot(d, i, a.c.Modifiers()&ui.Alt != 0)
					}).OnDragOver(func(_ swatchDrag, over bool) {
						if over {
							dropAt = i
						} else if dropAt == i {
							dropAt = -1
						}
						els[i].Repaint()
					})
				}
			}
		})
	})
	ui.Effect(func() {
		a.rev.Get()
		for _, el := range els {
			el.Repaint()
		}
	})
}

// dropOnSlot は色見本をスロット i に置く。スロット同士なら入れ替え（copy なら写す）
func (a *app) dropOnSlot(d swatchDrag, i int, copy bool) {
	if d.slot == i {
		return
	}
	a.ed.UpdateMeta(func(m *core.SheetMeta) {
		c := d.color
		if d.slot >= 0 && !copy {
			m.Slots[i], m.Slots[d.slot] = &c, m.Slots[i]
		} else {
			m.Slots[i] = &c
		}
	})
	a.selectedSlot = i
	a.changed()
}

func (a *app) palettePanel() {
	// 同梱パレットの名前は日本語のまま保存し、表示のときに訳す
	names := make([]string, len(core.Palettes))
	for i, p := range core.Palettes {
		names[i] = T(p.Name)
	}
	shown := ui.NewSignal(T(a.palette.Peek()))
	ui.Watch(a.palette.Get, func(v, _ string) { shown.Set(T(v)) })
	ui.Watch(shown.Get, func(v, _ string) {
		for _, p := range core.Palettes {
			if T(p.Name) == v && a.palette.Peek() != p.Name {
				a.palette.Set(p.Name)
			}
		}
	})
	ui.Watch(a.palette.Get, func(v, _ string) {
		if a.ed.Meta().Palette != v {
			a.ed.UpdateMeta(func(m *core.SheetMeta) { m.Palette = v })
			a.changed()
		}
	})
	rangeEnd := -1
	ui.ScrollView().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
		ui.Column().Style(s.Gap(6), s.Padding(8)).Children(func() {
			ui.Select(shown, names).Label(T("パレット")).Style(s.FontSize(12), s.Width(s.Fill))
			a.swatchGrid(T("パレット"), 8, false,
				func() int { return len(core.PaletteNamed(a.ed.Meta().Palette).Colors) },
				func(i int) *core.RGBA { c := core.PaletteNamed(a.ed.Meta().Palette).Colors[i]; return &c },
				func(i int) bool { return false },
				func(i int, _ ui.Modifiers) { a.setColor(core.PaletteNamed(a.ed.Meta().Palette).Colors[i]) },
				func(i int, m *ui.Menu) {
					c := core.PaletteNamed(a.ed.Meta().Palette).Colors[i]
					a.colorMenu(c, m)
				})
			ui.Text(T("スロット")).Style(muted)
			inRange := func(i int) bool {
				if a.selectedSlot < 0 {
					return false
				}
				if rangeEnd < 0 {
					return i == a.selectedSlot
				}
				return i >= min(a.selectedSlot, rangeEnd) && i <= max(a.selectedSlot, rangeEnd)
			}
			a.swatchGrid(T("スロット"), 8, true,
				func() int { return core.SlotCount },
				func(i int) *core.RGBA { return a.ed.Meta().Slots[i] },
				inRange,
				func(i int, mods ui.Modifiers) {
					if mods&ui.Shift != 0 && a.selectedSlot >= 0 {
						rangeEnd = i
					} else {
						a.selectedSlot, rangeEnd = i, -1
						if c := a.ed.Meta().Slots[i]; c != nil {
							a.setColor(*c)
							return
						}
					}
					a.changed()
				},
				func(i int, m *ui.Menu) {
					m.Item(T("描画色で上書き")).OnClick(func() { a.setSlot(i, &a.ed.Color) })
					m.Item(T("消去")).OnClick(func() { a.setSlot(i, nil) })
					if c := a.ed.Meta().Slots[i]; c != nil {
						m.Separator()
						a.colorMenu(*c, m)
					}
					m.Separator()
					m.Item(T("パレットの色をスロットに追加")).OnClick(a.addPaletteToSlots)
					m.Item(T("すべて消去")).OnClick(func() {
						a.ed.UpdateMeta(func(m *core.SheetMeta) { m.Slots = make([]*core.RGBA, core.SlotCount) })
						a.changed()
					})
				})
			ui.Row().Style(s.Gap(4), s.Wrap(true)).Children(func() {
				ui.Show(func() bool {
					a.rev.Get()
					if a.selectedSlot < 0 || rangeEnd >= 0 {
						return false
					}
					c := a.ed.Meta().Slots[a.selectedSlot]
					return c == nil || *c != a.ed.Color
				}, func() {
					ui.Button(T("スロットに登録")).Tooltip(T("選んでいるスロットに描画色を置く (⌘↩)")).Style(smallButton).
						OnClick(func() { a.setSlot(a.selectedSlot, &a.ed.Color) })
				})
				ui.Show(func() bool { a.rev.Get(); return a.selectedSlot >= 0 && rangeEnd >= 0 }, func() {
					rng := func(f func(sl []*core.RGBA, lo, hi int) []*core.RGBA) func() {
						return func() {
							a.ed.UpdateMeta(func(m *core.SheetMeta) { m.Slots = f(m.Slots, a.selectedSlot, rangeEnd) })
							a.changed()
						}
					}
					ui.Button(T("グラデーション RGB")).Style(smallButton).OnClick(rng(func(sl []*core.RGBA, lo, hi int) []*core.RGBA { return core.SlotGradient(sl, lo, hi, false) }))
					ui.Button("HSL").Style(smallButton).OnClick(rng(func(sl []*core.RGBA, lo, hi int) []*core.RGBA { return core.SlotGradient(sl, lo, hi, true) }))
					ui.Button(T("反転")).Style(smallButton).OnClick(rng(core.SlotReversed))
					ui.Button(T("消去")).Style(smallButton).OnClick(rng(func(sl []*core.RGBA, lo, hi int) []*core.RGBA {
						for k := min(lo, hi); k <= max(lo, hi); k++ {
							sl[k] = nil
						}
						return sl
					}))
				})
			})
		})
	})
}

// colorMenu は色の右クリックメニュー: 描画色に置換
func (a *app) colorMenu(c core.RGBA, m *ui.Menu) {
	m.Item(T("使っている場所を点滅")).OnClick(func() { a.flashUsage(c) })
	m.Separator()
	m.Item(T("この色を描画色に置換（シート全体）")).OnClick(func() { a.ed.ReplaceColor(c, a.ed.Color, false); a.changed() })
	m.Item(T("この色を描画色に置換（マーク範囲）")).OnClick(func() { a.ed.ReplaceColor(c, a.ed.Color, true); a.changed() })
}

func (a *app) setSlot(i int, c *core.RGBA) {
	if i < 0 || i >= core.SlotCount {
		return
	}
	var v *core.RGBA
	if c != nil {
		cc := *c
		v = &cc
	}
	a.ed.UpdateMeta(func(m *core.SheetMeta) { m.Slots[i] = v })
	a.changed()
}

// addPaletteToSlots はパレットの色のうちスロットにないものを空きに入れる
func (a *app) addPaletteToSlots() {
	a.ed.UpdateMeta(func(m *core.SheetMeta) {
		have := map[core.RGBA]bool{}
		for _, c := range m.Slots {
			if c != nil {
				have[*c] = true
			}
		}
		k := 0
		for _, c := range core.PaletteNamed(m.Palette).Colors {
			if have[c] {
				continue
			}
			for k < len(m.Slots) && m.Slots[k] != nil {
				k++
			}
			if k >= len(m.Slots) {
				return
			}
			cc := c
			m.Slots[k] = &cc
		}
	})
	a.changed()
}

// MARK: - 設定

type settingsForm struct {
	cellW, cellH, lupeW, lupeH, sheetW, sheetH, threshold *ui.Signal[float64]
	gridOn                                                *ui.Signal[bool]
	snap                                                  *ui.Signal[string]
	// lang は表示言語の選択肢の表示名
	lang *ui.Signal[string]
}

// snapLabel はスナップ単位の表示名
func snapLabel(sn core.Snap) string {
	switch {
	case !sn.Cell:
		return T("%d ドット", sn.N)
	case sn.N <= 1:
		return T("セル")
	}
	return T("セルの 1/%d", sn.N)
}

func (a *app) openSettings() {
	f := a.settings
	m := a.ed.Meta()
	f.cellW.Set(float64(m.CellWidth))
	f.cellH.Set(float64(m.CellHeight))
	f.lupeW.Set(float64(m.LupeWidth))
	f.lupeH.Set(float64(m.LupeHeight))
	f.sheetW.Set(float64(a.ed.Image().W))
	f.sheetH.Set(float64(a.ed.Image().H))
	f.threshold.Set(float64(a.dragThreshold))
	f.gridOn.Set(m.ShowCellGrid)
	f.snap.Set(snapLabel(m.Snap))
	for _, l := range languageChoices {
		if l.value == a.language.Peek() {
			f.lang.Set(T(l.label))
		}
	}
	a.settingsOpen.Set(true)
}

func (a *app) applySettings() {
	f := a.settings
	a.ed.CommitSelection()
	a.ed.UpdateMeta(func(m *core.SheetMeta) {
		m.CellWidth = max(1, int(f.cellW.Peek()))
		m.CellHeight = max(1, int(f.cellH.Peek()))
		m.ShowCellGrid = f.gridOn.Peek()
		for _, sn := range core.SnapChoices {
			if snapLabel(sn) == f.snap.Peek() {
				m.Snap = sn
			}
		}
	})
	a.ed.ResizeSheet(max(1, int(f.sheetW.Peek())), max(1, int(f.sheetH.Peek())))
	a.ed.SetLupe(int(f.lupeW.Peek()), int(f.lupeH.Peek()))
	a.dragThreshold = max(1, int(f.threshold.Peek()))
	a.stock.fitted = false
	a.settingsOpen.Set(false)
	a.changed()
	lang := a.language.Peek()
	for _, l := range languageChoices {
		if T(l.label) == f.lang.Peek() {
			lang = l.value
		}
	}
	a.savePrefs()
	if lang != a.language.Peek() {
		a.setLanguage(lang)
	}
}

func (a *app) newFromSettings() {
	f := a.settings
	w, h, cw, ch := max(1, int(f.sheetW.Peek())), max(1, int(f.sheetH.Peek())), max(1, int(f.cellW.Peek())), max(1, int(f.cellH.Peek()))
	a.settingsOpen.Set(false)
	a.confirmDiscard(func() { a.newDocument(w, h, cw, ch) })
}

func (a *app) settingsDialog() {
	f := a.settings
	snaps := make([]string, len(core.SnapChoices))
	for i, sn := range core.SnapChoices {
		snaps[i] = snapLabel(sn)
	}
	langs := make([]string, len(languageChoices))
	for i, l := range languageChoices {
		langs[i] = T(l.label)
	}
	field := func(name string, v *ui.Signal[float64], hi float64) {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(T(name)).Style(s.Width(110), s.FontSize(13))
			ui.NumberInput(v, 1, hi, 1).Label(T(name)).Style(s.Width(110))
		})
	}
	ui.Dialog(a.settingsOpen, func(panel ui.Element) {
		panel.Style(s.Gap(8), s.Padding(20), s.Width(320))
		ui.Text(T("設定")).Style(s.FontSize(17), s.FontWeight(s.Bold))
		field("セルの幅", f.cellW, 1024)
		field("セルの高さ", f.cellH, 1024)
		field("ルーペの幅", f.lupeW, 1024)
		field("ルーペの高さ", f.lupeH, 1024)
		field("シートの幅", f.sheetW, 8192)
		field("シートの高さ", f.sheetH, 8192)
		field("右ドラッグのしきい値", f.threshold, 64)
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(T("スナップ")).Style(s.Width(110), s.FontSize(13))
			ui.Select(f.snap, snaps).Label(T("スナップ")).Style(s.Width(110))
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(T("表示言語")).Style(s.Width(110), s.FontSize(13))
			ui.Select(f.lang, langs).Label(T("表示言語")).Style(s.Width(150))
		})
		ui.Checkbox(f.gridOn, T("セルのグリッドを表示"))
		ui.Text(T("シートの大きさを変えると左上を基準に切り詰め・広げます（取り消せます）。")).Style(muted, s.MaxLines(3))
		ui.Row().Style(s.Gap(8), s.Justify(s.End), s.MarginTop(8)).Children(func() {
			ui.Button(T("この大きさで新規")).OnClick(a.newFromSettings)
			ui.Spacer()
			ui.Button(T("キャンセル")).OnClick(func() { a.settingsOpen.Set(false) })
			ui.PrimaryButton(T("適用")).OnClick(a.applySettings)
		})
	})
}
