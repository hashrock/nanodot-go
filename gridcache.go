package main

import (
	"fmt"
	"image"
	"math"

	"github.com/egoist/mygo/ui"
)

// メインのグリッド線は、1 本ずつ四角形で描くと数十〜百の図形になり、iPad では 1 フレームの描画が重くなる。
// そこで、繰り返しの 1 周期（セル、なければ数ドット）の線を画像に焼いておき、見えている範囲に並べて描く。
// 画像は倍率・セルの大きさ・表示の切り替えが変わったときだけ作り直す（描いている間は作り直さない）

// gridPeriodMin は 1 周期の最小の幅（DIP）。小さいと並べる数が増えるので、数周期をまとめて 1 枚にする
const gridPeriodMin = 256

// gridMaxPx は焼いた画像の一辺の上限（ピクセル）。超えるときは焼かずに線を描く
const gridMaxPx = 4096

type gridCache struct {
	key string
	bmp *ui.Bitmap
	// 1 周期の大きさ（ドット）
	periodW, periodH int
}

// drawGridBaked は sheet の原点 (ox, oy) から、倍率 z のドットのグリッド（dot）とセルのグリッド（cell）を area に描く。
// 焼いた画像で描けないとき（倍率が整数でない、画像が大きすぎる）は false を返す
func (a *app) drawGridBaked(p *ui.Painter, area ui.Rect, ox, oy, z float32, cellW, cellH int, dot, cell bool) bool {
	if !dot && !cell {
		return true
	}
	if z != float32(math.Trunc(float64(z))) || z < 1 || cellW < 1 || cellH < 1 {
		return false
	}
	scale := p.Scale()
	if scale <= 0 {
		scale = 1
	}
	baseW, baseH := 1, 1
	if cell {
		baseW, baseH = cellW, cellH
	}
	reps := func(base int) int { return max(1, int(math.Ceil(gridPeriodMin/(float64(base)*float64(z))))) }
	pw, ph := baseW*reps(baseW), baseH*reps(baseH)
	wpx, hpx := int(math.Round(float64(float32(pw)*z*scale))), int(math.Round(float64(float32(ph)*z*scale)))
	if wpx > gridMaxPx || hpx > gridMaxPx || wpx < 1 || hpx < 1 {
		return false
	}
	g := &a.gridCache
	key := fmt.Sprint(z, scale, pw, ph, cellW, cellH, dot, cell)
	if g.key != key {
		*g = gridCache{key: key, periodW: pw, periodH: ph,
			bmp: ui.NewBitmap(bakeGrid(wpx, hpx, pw, ph, z*scale, scale, cellW, cellH, dot, cell)).Pixelated()}
	}
	// 周期を並べる。原点は装置のピクセルに揃える
	ox, oy = snapPx(ox, scale), snapPx(oy, scale)
	pdw, pdh := float32(pw)*z, float32(ph)*z
	// 右端・下端の線（次の周期の左端・上端）も見えるよう、1 DIP 広げる
	area.W++
	area.H++
	kx0 := int(math.Floor(float64((area.X - ox) / pdw)))
	ky0 := int(math.Floor(float64((area.Y - oy) / pdh)))
	for ky := ky0; oy+float32(ky)*pdh < area.Y+area.H; ky++ {
		for kx := kx0; ox+float32(kx)*pdw < area.X+area.W; kx++ {
			cellR := ui.Rect{X: ox + float32(kx)*pdw, Y: oy + float32(ky)*pdh, W: pdw, H: pdh}
			in, ok := intersect(cellR, area)
			if !ok {
				continue
			}
			src := ui.Rect{X: (in.X - cellR.X) * scale, Y: (in.Y - cellR.Y) * scale, W: in.W * scale, H: in.H * scale}
			p.ImageRegion(g.bmp, src, in)
		}
	}
	return true
}

// bakeGrid は 1 周期（pw×ph ドット、1 ドットは zpx ピクセル）のグリッド線を乗算済み RGBA に描く。
// 線の太さは 1 DIP。セルの線はドットの線の上に重ねる
func bakeGrid(wpx, hpx, pw, ph int, zpx, scale float32, cellW, cellH int, dot, cell bool) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, wpx, hpx))
	lw := max(1, int(math.Round(float64(scale))))
	type rgba struct{ r, g, b, a float64 }
	dotC := rgba{128, 128, 128, 0.22}
	cellC := rgba{51, 140, 255, 0.6}
	// over は乗算済みの画素に色 c を重ねる
	over := func(o int, c rgba) {
		px := img.Pix[o : o+4]
		k := 1 - c.a
		px[0] = uint8(math.Round(c.r*c.a + float64(px[0])*k))
		px[1] = uint8(math.Round(c.g*c.a + float64(px[1])*k))
		px[2] = uint8(math.Round(c.b*c.a + float64(px[2])*k))
		px[3] = uint8(math.Round(255*c.a + float64(px[3])*k))
	}
	// lineAt は i 番目のドットの境目に引く線の色（なければ空）。cellN はセルの大きさ（ドット）
	lineAt := func(i, cellN int) []rgba {
		var cs []rgba
		if dot {
			cs = append(cs, dotC)
		}
		if cell && i%cellN == 0 {
			cs = append(cs, cellC)
		}
		return cs
	}
	// 縦の線と横の線が交わる所は、それぞれの色を重ねる（四角形を 2 本重ねて描いていた見た目と同じ）
	for i := range pw {
		cs := lineAt(i, cellW)
		x0 := int(math.Round(float64(float32(i) * zpx)))
		for x := x0; x < min(wpx, x0+lw); x++ {
			for y := range hpx {
				for _, c := range cs {
					over(y*img.Stride+x*4, c)
				}
			}
		}
	}
	for j := range ph {
		cs := lineAt(j, cellH)
		y0 := int(math.Round(float64(float32(j) * zpx)))
		for y := y0; y < min(hpx, y0+lw); y++ {
			for x := range wpx {
				for _, c := range cs {
					over(y*img.Stride+x*4, c)
				}
			}
		}
	}
	return img
}
