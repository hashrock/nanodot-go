package main

import (
	"image"
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/hashrock/nanodot-go/core"
)

// シートの画像を GPU に送るときは、固定の大きさのタイルに分け、変わった範囲にかかるタイルだけ作り直す。
// MyGo の Bitmap には一部だけ書き換える API がなく、Update は画像をまるごと差し替えるため

// tileSize はタイルの一辺（ドット）
const tileSize = 128

type sheetTile struct {
	r   core.Rect
	bmp *ui.Bitmap
	// Update に渡した *image.RGBA は次の Update まで書き換えられないので、2 枚を交互に使う
	imgs [2]*image.RGBA
	cur  int
}

type sheetTiles struct {
	// checker なら、透明の部分にドットごとの市松模様を敷いた不透明のタイルにする（メインの表示用。
	// 市松模様を別に描かずに済み、iPad で 1 フレームの描画が軽くなる）
	checker          bool
	w, h, cols, rows int
	tiles            []*sheetTile
	// converted は直近の update で変換したタイルの数（テスト・ベンチ用）
	converted int
}

// update は dirty にかかるタイルを img から作り直す。大きさが変わっていればタイルを作り直す
func (t *sheetTiles) update(img *core.Buffer, dirty core.Rect) {
	t.converted = 0
	if img.W != t.w || img.H != t.h || t.tiles == nil {
		t.rebuild(img)
		return
	}
	dirty = dirty.Intersect(img.Bounds())
	if dirty.IsEmpty() {
		return
	}
	for ty := dirty.Y / tileSize; ty <= (dirty.MaxY()-1)/tileSize; ty++ {
		for tx := dirty.X / tileSize; tx <= (dirty.MaxX()-1)/tileSize; tx++ {
			tl := t.tiles[ty*t.cols+tx]
			part := dirty.Intersect(tl.r)
			next := tl.imgs[tl.cur^1]
			if next == nil {
				next = image.NewRGBA(image.Rect(0, 0, tl.r.W, tl.r.H))
				tl.imgs[tl.cur^1] = next
			}
			// 交互に使う相手の中身は 2 回前のものなので、今の中身を写してから変わった所だけ変換する
			if part != tl.r {
				copy(next.Pix, tl.imgs[tl.cur].Pix)
			}
			t.convert(next, img, part, tl.r.Origin())
			tl.cur ^= 1
			tl.bmp.Update(next)
			t.converted++
		}
	}
}

func (t *sheetTiles) rebuild(img *core.Buffer) {
	t.w, t.h = img.W, img.H
	t.cols, t.rows = (img.W+tileSize-1)/tileSize, (img.H+tileSize-1)/tileSize
	t.tiles = make([]*sheetTile, 0, t.cols*t.rows)
	for ty := range t.rows {
		for tx := range t.cols {
			r := core.Rect{X: tx * tileSize, Y: ty * tileSize, W: min(tileSize, img.W-tx*tileSize), H: min(tileSize, img.H-ty*tileSize)}
			dst := image.NewRGBA(image.Rect(0, 0, r.W, r.H))
			t.convert(dst, img, r, r.Origin())
			t.tiles = append(t.tiles, &sheetTile{r: r, bmp: ui.NewBitmap(dst).Pixelated(), imgs: [2]*image.RGBA{dst}})
			t.converted++
		}
	}
}

func (t *sheetTiles) convert(dst *image.RGBA, b *core.Buffer, r core.Rect, origin core.Point) {
	if t.checker {
		checkerInto(dst, b, r, origin)
	} else {
		premultiplyInto(dst, b, r, origin)
	}
}

// checkerLight・checkerDark は市松模様の 2 色（makeChecker と同じ）
const checkerLight, checkerDark = 0xff, 0xd6

// checkerInto はシートの r の画素を、ドットごとの市松模様の上に重ねた不透明の RGBA にして dst へ書く。
// 模様はシートの (x+y) が偶数のドットを明るい色にする（倍率がドットの大きさと同じときの drawChecker と同じ並び）
func checkerInto(dst *image.RGBA, b *core.Buffer, r core.Rect, origin core.Point) {
	for y := r.Y; y < r.MaxY(); y++ {
		src := b.Pix[y*b.W+r.X : y*b.W+r.MaxX()]
		o := (y-origin.Y)*dst.Stride + (r.X-origin.X)*4
		row := dst.Pix[o : o+len(src)*4]
		for i, c := range src {
			k := i * 4
			if c.A == 255 {
				row[k], row[k+1], row[k+2], row[k+3] = c.R, c.G, c.B, 255
				continue
			}
			bg := uint32(checkerLight)
			if (r.X+i+y)%2 == 1 {
				bg = checkerDark
			}
			a := uint32(c.A)
			row[k] = uint8((uint32(c.R)*a + bg*(255-a) + 127) / 255)
			row[k+1] = uint8((uint32(c.G)*a + bg*(255-a) + 127) / 255)
			row[k+2] = uint8((uint32(c.B)*a + bg*(255-a) + 127) / 255)
			row[k+3] = 255
		}
	}
}

// premultiplyInto はシートの r の画素を、乗算済み RGBA にして dst（origin がシートの左上）へ書く
func premultiplyInto(dst *image.RGBA, b *core.Buffer, r core.Rect, origin core.Point) {
	for y := r.Y; y < r.MaxY(); y++ {
		src := b.Pix[y*b.W+r.X : y*b.W+r.MaxX()]
		o := (y-origin.Y)*dst.Stride + (r.X-origin.X)*4
		row := dst.Pix[o : o+len(src)*4]
		for i, c := range src {
			k := i * 4
			if c.A == 255 {
				row[k], row[k+1], row[k+2], row[k+3] = c.R, c.G, c.B, 255
				continue
			}
			a := uint32(c.A)
			row[k] = uint8((uint32(c.R)*a + 127) / 255)
			row[k+1] = uint8((uint32(c.G)*a + 127) / 255)
			row[k+2] = uint8((uint32(c.B)*a + 127) / 255)
			row[k+3] = c.A
		}
	}
}

// toPremultiplied は非乗算の画素を GPU 用の乗算済み RGBA にする（スタンプの影など小さい画像用）
func toPremultiplied(b *core.Buffer) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, max(1, b.W), max(1, b.H)))
	premultiplyInto(dst, b, b.Bounds(), core.Point{})
	return dst
}

// drawSheetRegion はシートの src（ドット）を画面の dst に引き伸ばして描く。タイルにまたがってもよい。
// タイルの境目は装置のピクセルに丸めた同じ値を両側で使い、隙間も重なりも出ないようにする
func (a *app) drawSheetRegion(p *ui.Painter, src core.Rect, dst ui.Rect, opts ...ui.ImageOptions) {
	a.tiles.draw(p, src, dst, opts...)
}

// draw はタイルの src（ドット）を画面の dst に引き伸ばして描く
func (t *sheetTiles) draw(p *ui.Painter, src core.Rect, dst ui.Rect, opts ...ui.ImageOptions) {
	if t.tiles == nil {
		return
	}
	src = src.Intersect(core.Rect{W: t.w, H: t.h})
	if src.IsEmpty() || dst.W <= 0 || dst.H <= 0 {
		return
	}
	scale := p.Scale()
	if scale <= 0 {
		scale = 1
	}
	kx, ky := dst.W/float32(src.W), dst.H/float32(src.H)
	edgeX := func(x int) float32 { return snapPx(dst.X+float32(x-src.X)*kx, scale) }
	edgeY := func(y int) float32 { return snapPx(dst.Y+float32(y-src.Y)*ky, scale) }
	for ty := src.Y / tileSize; ty <= (src.MaxY()-1)/tileSize; ty++ {
		for tx := src.X / tileSize; tx <= (src.MaxX()-1)/tileSize; tx++ {
			tl := t.tiles[ty*t.cols+tx]
			part := src.Intersect(tl.r)
			if part.IsEmpty() {
				continue
			}
			x0, x1 := edgeX(part.X), edgeX(part.MaxX())
			y0, y1 := edgeY(part.Y), edgeY(part.MaxY())
			if x1 <= x0 || y1 <= y0 {
				continue
			}
			s := ui.Rect{X: float32(part.X - tl.r.X), Y: float32(part.Y - tl.r.Y), W: float32(part.W), H: float32(part.H)}
			p.ImageRegion(tl.bmp, s, ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, opts...)
		}
	}
}

// snapPx は DIP の座標を装置のピクセルの境目に丸める
func snapPx(v, scale float32) float32 { return float32(math.Floor(float64(v*scale)+0.5)) / scale }
