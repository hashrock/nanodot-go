package main

import (
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/nanodot-go/core"
)

// アニメーション（パラパラアニメのみ）: 右下のパネルのタブで登録・再生・書き出しをする

type animForm struct {
	// sel は選んでいるアニメ（"1. 名前" の形。なければ ""）
	sel                                                     *ui.Signal[string]
	originX, originY, frameW, frameH, cols, rows, count, iv *ui.Signal[float64]
	name                                                    *ui.Signal[string]
	scale                                                   *ui.Signal[string]
}

// animIndex は選んでいるアニメの番号（なければ -1）
func (a *app) animIndex() int {
	sel := a.anim.sel.Peek()
	i := strings.Index(sel, ".")
	if i <= 0 {
		return -1
	}
	n, err := strconv.Atoi(sel[:i])
	if err != nil || n < 1 || n > len(a.ed.Meta().Anims) {
		return -1
	}
	return n - 1
}

func animLabels(anims []core.AnimDef) []string {
	out := make([]string, len(anims))
	for i, an := range anims {
		out[i] = fmt.Sprintf("%d. %s", i+1, an.Name)
	}
	return out
}

// currentAnim は選んでいるアニメ
func (a *app) currentAnim() (core.AnimDef, bool) {
	i := a.animIndex()
	if i < 0 {
		return core.AnimDef{}, false
	}
	return a.ed.Meta().Anims[i], true
}

// selectAnim はアニメを選び、フォームに値を写す
func (a *app) selectAnim(i int) {
	anims := a.ed.Meta().Anims
	if i < 0 || i >= len(anims) {
		a.anim.sel.Set("")
		return
	}
	an := anims[i]
	f := &a.anim
	f.sel.Set(animLabels(anims)[i])
	f.name.Set(an.Name)
	f.originX.Set(float64(an.OriginX))
	f.originY.Set(float64(an.OriginY))
	f.frameW.Set(float64(an.FrameWidth))
	f.frameH.Set(float64(an.FrameHeight))
	f.cols.Set(float64(an.Columns))
	f.rows.Set(float64(an.Rows))
	f.count.Set(float64(an.Count))
	f.iv.Set(float64(an.Interval))
}

// updateAnim は選んでいるアニメを書き換える
func (a *app) updateAnim(fn func(an *core.AnimDef)) {
	i := a.animIndex()
	if i < 0 {
		return
	}
	a.ed.UpdateMeta(func(m *core.SheetMeta) { fn(&m.Anims[i]) })
	a.changed()
}

// addAnim は今のマーク位置を起点に、ルーペの大きさのコマを横に 3 枚並べたアニメを足す
func (a *app) addAnim() {
	m := a.ed.Meta()
	an := core.NewAnimDef(T("アニメ %d", len(m.Anims)+1), m.LupeWidth, m.LupeHeight)
	an.OriginX, an.OriginY = m.Mark.X, m.Mark.Y
	a.ed.UpdateMeta(func(m *core.SheetMeta) { m.Anims = append(m.Anims, an) })
	a.changed()
	a.selectAnim(len(a.ed.Meta().Anims) - 1)
}

func (a *app) removeAnim() {
	i := a.animIndex()
	if i < 0 {
		return
	}
	a.ed.UpdateMeta(func(m *core.SheetMeta) { m.Anims = append(m.Anims[:i], m.Anims[i+1:]...) })
	a.changed()
	a.selectAnim(min(i, len(a.ed.Meta().Anims)-1))
}

// addMarkFrame は登録アニメに今のマーク位置をコマとして足す
func (a *app) addMarkFrame() {
	mk := a.ed.Meta().Mark
	a.updateAnim(func(an *core.AnimDef) {
		an.Mode = core.AnimList
		iv := max(10, an.Interval)
		an.Frames = append(an.Frames, core.AnimFrame{X: mk.X, Y: mk.Y, Duration: iv})
	})
}

// previewFrame はプレビューとストックの枠に見せるコマ。止めているときは animStep 番目で、次の時間は 0
func (a *app) previewFrame(an core.AnimDef, now time.Time) (core.AnimFrame, time.Duration, bool) {
	if !a.animPaused.Peek() {
		return frameAt(an, now)
	}
	frames := an.ResolvedFrames()
	if len(frames) == 0 {
		return core.AnimFrame{}, 0, false
	}
	return frames[((a.animStep%len(frames))+len(frames))%len(frames)], 0, true
}

// frameIndexAt は時刻 now に見せるコマの番号
func frameIndexAt(an core.AnimDef, now time.Time) int {
	fr, _, ok := frameAt(an, now)
	if !ok {
		return 0
	}
	for i, f := range an.ResolvedFrames() {
		if f == fr {
			return i
		}
	}
	return 0
}

// toggleAnimPlay はプレビューの再生と一時停止を切り替える。止めるときは今見えているコマで止める
func (a *app) toggleAnimPlay() {
	if !a.animPaused.Peek() {
		if an, ok := a.currentAnim(); ok {
			a.animStep = frameIndexAt(an, time.Now())
		}
	}
	a.animPaused.Set(!a.animPaused.Peek())
	a.stockEl.Repaint()
}

// stepAnim は止めて 1 コマ進める・戻す
func (a *app) stepAnim(d int) {
	an, ok := a.currentAnim()
	if !ok {
		return
	}
	if !a.animPaused.Peek() {
		a.animStep = frameIndexAt(an, time.Now())
		a.animPaused.Set(true)
	}
	if n := len(an.ResolvedFrames()); n > 0 {
		a.animStep = ((a.animStep+d)%n + n) % n
	}
	a.rev.Set(a.rev.Peek() + 1)
}

// frameAt は時刻 now に見せるコマと、次のコマまでの時間
func frameAt(an core.AnimDef, now time.Time) (core.AnimFrame, time.Duration, bool) {
	frames := an.ResolvedFrames()
	if len(frames) == 0 {
		return core.AnimFrame{}, 0, false
	}
	total := 0
	for _, f := range frames {
		total += max(10, f.Duration)
	}
	t := int(now.UnixMilli() % int64(total))
	for _, f := range frames {
		d := max(10, f.Duration)
		if t < d {
			return f, time.Duration(d-t) * time.Millisecond, true
		}
		t -= d
	}
	return frames[0], 10 * time.Millisecond, true
}

func (a *app) animPanel() {
	f := &a.anim
	labels := func() []string { a.rev.Get(); return animLabels(a.ed.Meta().Anims) }
	ui.Watch(f.sel.Get, func(v, prev string) {
		if v != prev {
			a.selectAnim(a.animIndex())
			a.stockEl.Repaint()
		}
	})
	num := func(name string, sig *ui.Signal[float64], lo, hi float64, put func(an *core.AnimDef, v int)) {
		ui.Watch(sig.Get, func(v, _ float64) {
			a.updateAnim(func(an *core.AnimDef) { put(an, int(v)) })
		})
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(T(name)).Style(muted, s.Width(52))
			ui.NumberInput(sig, lo, hi, 1).Label(T(name)).Style(s.Width(96), s.FontSize(12))
		})
	}
	ui.ScrollView().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0)).Children(func() {
		ui.Column().Style(s.Gap(6), s.Padding(8)).Children(func() {
			ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
				ui.Select(f.sel, labels).Label(T("アニメ")).Style(s.FontSize(12), s.Grow(1), s.MinWidth(0))
				iconButton(icPlus, T("アニメを追加"), T("マーク位置を起点にアニメを足す")).OnClick(a.addAnim)
				iconButton(icMinus, T("アニメを削除"), T("アニメを消す")).OnClick(a.removeAnim).
					Disabled(func() bool { a.rev.Get(); f.sel.Get(); return a.animIndex() < 0 })
			})
			// プレビュー（描いた内容がすぐ反映される）
			var prev ui.Element
			ui.Box().Ref(&prev).Label(T("アニメのプレビュー")).Style(s.Width(s.Fill), s.Height(120), s.Background(canvasBackground), s.Radius(4)).
				Draw(func(p *ui.Painter, r ui.Rect) {
					an, ok := a.currentAnim()
					if !ok {
						return
					}
					fr, next, ok := a.previewFrame(an, p.Now())
					if !ok || an.FrameWidth <= 0 || an.FrameHeight <= 0 {
						return
					}
					z := min((r.W-8)/float32(an.FrameWidth), (r.H-8)/float32(an.FrameHeight))
					if z >= 1 {
						z = float32(math.Floor(float64(z)))
					}
					w, h := float32(an.FrameWidth)*z, float32(an.FrameHeight)*z
					dst := ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}
					drawChecker(p, a, dst, dst.X, dst.Y, 8)
					// シートからはみ出す部分は描かない
					src := an.RectOf(fr)
					vis := src.Intersect(a.ed.Image().Bounds())
					if !vis.IsEmpty() {
						d := ui.Rect{X: dst.X + float32(vis.X-src.X)*z, Y: dst.Y + float32(vis.Y-src.Y)*z, W: float32(vis.W) * z, H: float32(vis.H) * z}
						a.drawSheetRegion(p, vis, d)
					}
					if next > 0 {
						p.RepaintAfter(next)
					}
				})
			ui.Effect(func() { a.rev.Get(); f.sel.Get(); a.animPaused.Get(); prev.Repaint() })
			// 再生の操作
			ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				iconButton(icStepBack, T("前のコマ"), T("止めて 1 コマ戻す")).OnClick(func() { a.stepAnim(-1) })
				iconButton(func() *ui.SVG {
					if a.animPaused.Get() {
						return icPlay
					}
					return icPause
				}, T("再生・一時停止"), T("プレビューの再生・一時停止")).OnClick(a.toggleAnimPlay)
				iconButton(icStepForward, T("次のコマ"), T("止めて 1 コマ進める")).OnClick(func() { a.stepAnim(1) })
				ui.Text(func() string {
					a.rev.Get()
					f.sel.Get()
					an, ok := a.currentAnim()
					if !ok || !a.animPaused.Get() {
						return ""
					}
					n := len(an.ResolvedFrames())
					if n == 0 {
						return ""
					}
					return fmt.Sprintf("%d / %d", ((a.animStep%n)+n)%n+1, n)
				}).Style(muted)
			})
			ui.Checkbox(a.onionSkin, T("オニオンスキン")).
				Tooltip(T("マーク位置がコマと同じとき、メインに前のコマ（赤）と次のコマ（青）を重ねる")).Style(s.FontSize(12))
			ui.Watch(a.onionSkin.Get, func(v, prev bool) {
				if v != prev {
					a.savePrefs()
				}
			})
			ui.Show(func() bool { a.rev.Get(); f.sel.Get(); return a.animIndex() >= 0 }, func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(T("名前")).Style(muted, s.Width(52))
					ui.TextInput(f.name).OnSubmit(func() {
						name := strings.TrimSpace(f.name.Peek())
						if name != "" {
							i := a.animIndex()
							a.updateAnim(func(an *core.AnimDef) { an.Name = name })
							a.selectAnim(i)
						}
					}).Label(T("アニメの名前")).Style(s.Grow(1), s.FontSize(12))
				})
				num("コマ幅", f.frameW, 1, 1024, func(an *core.AnimDef, v int) { an.FrameWidth = v })
				num("コマ高さ", f.frameH, 1, 1024, func(an *core.AnimDef, v int) { an.FrameHeight = v })
				ui.Show(func() bool { a.rev.Get(); an, _ := a.currentAnim(); return an.Mode == core.AnimGrid }, func() {
					num("起点 X", f.originX, 0, 8192, func(an *core.AnimDef, v int) { an.OriginX = v })
					num("起点 Y", f.originY, 0, 8192, func(an *core.AnimDef, v int) { an.OriginY = v })
					num("列数", f.cols, 1, 64, func(an *core.AnimDef, v int) { an.Columns = v })
					num("行数", f.rows, 1, 64, func(an *core.AnimDef, v int) { an.Rows = v })
					num("枚数", f.count, 1, 256, func(an *core.AnimDef, v int) { an.Count = v })
					num("間隔 ms", f.iv, 10, 5000, func(an *core.AnimDef, v int) { an.Interval = v })
					ui.Button(T("起点をマーク位置に")).Style(smallButton).OnClick(func() {
						mk := a.ed.Meta().Mark
						f.originX.Set(float64(mk.X))
						f.originY.Set(float64(mk.Y))
					})
				}, a.frameList)
				ui.Row().Style(s.Gap(4), s.Wrap(true)).Children(func() {
					ui.Button(T("マーク位置を追加")).Tooltip(T("今のマーク位置をコマとして追加（登録アニメにする）")).Style(smallButton).OnClick(a.addMarkFrame)
				})
				ui.Row().Style(s.Gap(4), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Select(f.scale, []string{"1", "2", "3", "4", "6", "8"}).Label(T("拡大率")).Style(s.Width(64), s.FontSize(12))
					ui.Text(T("倍で")).Style(muted)
					iconTextButton(icDownload, "GIF", T("アニメ GIF を書き出す")).OnClick(func() {
						if an, ok := a.currentAnim(); ok {
							a.exportAnim(an, a.animScale(), "gif")
						}
					})
					iconTextButton(icDownload, "APNG", T("アニメ PNG（APNG）を書き出す")).OnClick(func() {
						if an, ok := a.currentAnim(); ok {
							a.exportAnim(an, a.animScale(), "png")
						}
					})
					iconTextButton(icDownload, T("連番 PNG"), T("フォルダーを選んで連番 PNG を書き出す")).OnClick(func() {
						if an, ok := a.currentAnim(); ok {
							a.exportPNGSequence(an, a.animScale())
						}
					})
				})
			})
		})
	})
}

func (a *app) animScale() int {
	n, err := strconv.Atoi(a.anim.scale.Peek())
	if err != nil {
		return 1
	}
	return n
}

func (a *app) exportPNGSequence(anim core.AnimDef, scale int) {
	c := a.c
	frames := core.AnimFramesOf(anim, a.ed.Image(), scale)
	base := strings.TrimSuffix(a.documentName(), filepath.Ext(a.documentName())) + "-" + anim.Name
	go func() {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: T("連番 PNG の書き出し先"), Directory: true, CreateDirectories: true})
		if err != nil || len(dirs) == 0 {
			return
		}
		paths, err := core.WritePNGSequence(frames, dirs[0], base)
		c.Post(func() {
			if err != nil {
				a.alert(T("書き出せませんでした"), err.Error())
			} else {
				a.say(T("%d 枚書き出しました: %s", len(paths), dirs[0]))
			}
		})
	}()
}

// drawAnimFrame は再生中のコマをストックに枠で示す
func (a *app) drawAnimFrame(p *ui.Painter, r ui.Rect) {
	if a.rightTab.Peek() != 1 {
		return
	}
	an, ok := a.currentAnim()
	if !ok {
		return
	}
	fr, next, ok := a.previewFrame(an, p.Now())
	if !ok {
		return
	}
	p.StrokeDashed(offset(a.stock.screenRect(an.RectOf(fr)), r.X, r.Y), s.RGBA(26, 204, 102, 0.95), 0, 2)
	if next > 0 {
		p.RepaintAfter(next)
	}
}

// frameList は登録アニメのコマの一覧。順序の入れ替え・削除・マーク位置への移動ができる
func (a *app) frameList() {
	key := func() string {
		a.rev.Get()
		a.anim.sel.Get()
		an, _ := a.currentAnim()
		return fmt.Sprint(a.animIndex(), an.Frames)
	}
	ui.Text(func() string {
		a.rev.Get()
		an, _ := a.currentAnim()
		return T("登録アニメ: %d コマ", len(an.Frames))
	}).Style(muted)
	ui.DynamicOn(key, func(string) {
		an, ok := a.currentAnim()
		if !ok {
			return
		}
		ui.Column().Style(s.Gap(2), s.Width(s.Fill)).Children(func() {
			for i, fr := range an.Frames {
				n := len(an.Frames)
				ui.Row().Style(s.Gap(3), s.Align(s.Center)).Children(func() {
					ui.Button(T("%d. (%d, %d)", i+1, fr.X, fr.Y)).Tooltip(T("マーク位置をこのコマに")).Style(smallButton, s.Grow(1), s.MinWidth(0)).
						OnClick(func() {
							a.ed.SetMark(core.Pt(fr.X, fr.Y))
							a.stock.scrollMarkToVisible(a)
							a.changed()
						})
					ui.Text(T("%d ms", fr.Duration)).Style(muted, s.Width(52), s.TextAlign(s.End))
					move := func(d int) func() {
						return func() {
							a.updateAnim(func(an *core.AnimDef) {
								j := i + d
								if j >= 0 && j < len(an.Frames) {
									an.Frames[i], an.Frames[j] = an.Frames[j], an.Frames[i]
								}
							})
						}
					}
					iconButton(icChevronUp, T("コマ %d を前へ", i+1), T("前へ")).Disabled(i == 0).OnClick(move(-1))
					iconButton(icChevronDown, T("コマ %d を後ろへ", i+1), T("後ろへ")).Disabled(i == n-1).OnClick(move(1))
					iconButton(icTrash, T("コマ %d を消す", i+1), T("このコマを消す")).OnClick(func() {
						a.updateAnim(func(an *core.AnimDef) {
							if i < len(an.Frames) {
								an.Frames = append(an.Frames[:i:i], an.Frames[i+1:]...)
							}
						})
					})
				})
			}
		})
	})
}
