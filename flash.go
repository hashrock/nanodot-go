package main

import (
	"fmt"
	"image"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/nanodot-go/core"
)

// 「使っている場所を点滅」: その色の画素を、メインとストックで少しの間点滅させる

const (
	flashTick  = 250 * time.Millisecond
	flashTicks = 8
)

// flashRun は同じ色が横に続く画素（y 行の x0〜x1-1）
type flashRun struct{ y, x0, x1 int }

type flashState struct {
	active bool
	color  core.RGBA
	start  time.Time
	runs   []flashRun
}

// flashUsage は色 c を使っている場所の点滅を始める
func (a *app) flashUsage(c core.RGBA) {
	img := a.ed.Image()
	c = c.Normalized()
	var runs []flashRun
	n := 0
	for y := range img.H {
		row := img.Pix[y*img.W : (y+1)*img.W]
		for x := 0; x < img.W; {
			if row[x].Normalized() != c {
				x++
				continue
			}
			x0 := x
			for x < img.W && row[x].Normalized() == c {
				x++
			}
			runs = append(runs, flashRun{y, x0, x})
			n += x - x0
		}
	}
	if n == 0 {
		a.say(T("この色はシートで使われていません"))
		return
	}
	// 始めた時刻は最初に描くときに決める（描くときの時計に合わせる）
	a.flash = flashState{active: true, color: c, runs: runs}
	a.say(T("%d ドットで使われています", n))
	a.mainEl.Repaint()
	a.stockEl.Repaint()
}

// flashColor は点滅の色（元の色の反転。透明ならマゼンタ）
func flashColor(c core.RGBA) s.Color {
	if c.A == 0 {
		return s.RGB(255, 0, 255)
	}
	return s.RGB(255-c.R, 255-c.G, 255-c.B)
}

// drawFlash は点滅を描く。sheet はシート全体の画面の矩形、z は倍率、r は見えている範囲
func (a *app) drawFlash(p *ui.Painter, r, sheet ui.Rect, z float32) {
	f := &a.flash
	if !f.active {
		return
	}
	if f.start.IsZero() {
		f.start = p.Now()
	}
	elapsed := p.Now().Sub(f.start)
	tick := int(elapsed / flashTick)
	if tick >= flashTicks || elapsed < 0 {
		f.active = false
		f.runs = nil
		return
	}
	p.RepaintAfter(flashTick - elapsed%flashTick)
	if tick%2 == 1 {
		return
	}
	col := flashColor(f.color)
	for _, run := range f.runs {
		cell := ui.Rect{X: sheet.X + float32(run.x0)*z, Y: sheet.Y + float32(run.y)*z, W: float32(run.x1-run.x0) * z, H: z}
		if _, ok := intersect(cell, r); ok {
			p.Fill(cell, col, 0)
		}
	}
}

// MARK: - オニオンスキン

// onionCache は前後のコマの影の画像（画素・コマが変わったら作り直す）
type onionCache struct {
	key  string
	bmps [2]*ui.Bitmap
	n    int
}

// onionFrames は、アニメのタブを開いていてマーク位置が選んでいるアニメのコマと同じとき、
// 前のコマと（3 コマ以上なら）次のコマ
func (a *app) onionFrames() (an core.AnimDef, frames []core.AnimFrame, ok bool) {
	if !a.onionSkin.Peek() || a.rightTab.Peek() != 1 || a.mapMode.Peek() {
		return
	}
	an, ok = a.currentAnim()
	if !ok {
		return
	}
	all := an.ResolvedFrames()
	n := len(all)
	mk := a.ed.Meta().Mark
	for i, f := range all {
		if n > 1 && f.X == mk.X && f.Y == mk.Y {
			frames = append(frames, all[(i-1+n)%n])
			if n > 2 {
				frames = append(frames, all[(i+1)%n])
			}
			return an, frames, true
		}
	}
	return an, nil, false
}

// onionTints は前のコマ（赤）と次のコマ（青）の色
var onionTints = [2]core.RGBA{{R: 255, G: 60, B: 70, A: 255}, {R: 40, G: 120, B: 255, A: 255}}

// drawOnion はメインのシートの下に、前後のコマを半透明の色で重ねる
func (a *app) drawOnion(p *ui.Painter) {
	an, frames, ok := a.onionFrames()
	if !ok {
		return
	}
	img := a.ed.Image()
	key := fmt.Sprint(a.ed.PixelVersion, an.FrameWidth, an.FrameHeight, frames)
	if a.onion.key != key {
		a.onion = onionCache{key: key, n: len(frames)}
		for i, f := range frames {
			a.onion.bmps[i] = ui.NewBitmap(onionImage(img.Copy(an.RectOf(f)), onionTints[i])).Pixelated()
		}
	}
	mk := a.ed.Meta().Mark
	dst := a.main.screenRect(a, core.Rect{X: mk.X, Y: mk.Y, W: an.FrameWidth, H: an.FrameHeight})
	for i := range a.onion.n {
		p.ImageRegion(a.onion.bmps[i], ui.Rect{}, offset(dst, a.mainOrigin.X, a.mainOrigin.Y))
	}
}

// onionImage は buf の形を色 c で塗った、不透明度 0.4 の影（乗算済み RGBA）
func onionImage(buf *core.Buffer, c core.RGBA) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, max(1, buf.W), max(1, buf.H)))
	for i, px := range buf.Pix {
		al := uint32(px.A) * 4 / 10
		o := i * 4
		out.Pix[o] = uint8(uint32(c.R) * al / 255)
		out.Pix[o+1] = uint8(uint32(c.G) * al / 255)
		out.Pix[o+2] = uint8(uint32(c.B) * al / 255)
		out.Pix[o+3] = uint8(al)
	}
	return out
}
