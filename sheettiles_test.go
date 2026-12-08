package main

import (
	"bytes"
	"fmt"
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/hashrock/nanodot-go/core"
)

// tilesImage はタイルの今の中身をつないだ 1 枚の画像
func tilesImage(t *sheetTiles) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, t.w, t.h))
	for _, tl := range t.tiles {
		src := tl.imgs[tl.cur]
		for y := 0; y < tl.r.H; y++ {
			copy(out.Pix[(tl.r.Y+y)*out.Stride+tl.r.X*4:], src.Pix[y*src.Stride:y*src.Stride+tl.r.W*4])
		}
	}
	return out
}

// 差分だけ更新したタイルが、毎回全体を変換したものと一致する
func TestTilesMatchFullConversion(t *testing.T) {
	e := core.NewEditor(300, 200) // 端のタイルは半端な大きさ
	e.UpdateMeta(func(m *core.SheetMeta) { m.LupeWidth, m.LupeHeight = 300, 200 })
	var tiles sheetTiles
	tiles.update(e.Image(), e.TakeDirty())
	if tiles.cols != 3 || tiles.rows != 2 || tiles.converted != 6 {
		t.Fatalf("タイル %d×%d、変換 %d", tiles.cols, tiles.rows, tiles.converted)
	}
	check := func(step string) {
		t.Helper()
		tiles.update(e.Image(), e.TakeDirty())
		if got, want := tilesImage(&tiles), toPremultiplied(e.Image()); !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("%s のあとタイルが全体の変換と一致しない", step)
		}
	}
	e.BeginEdit()
	e.Plot([]core.Point{{X: 127, Y: 127}}, core.RGBA{R: 200, G: 100, B: 50, A: 128}, nil)
	e.EndEdit("ペン")
	check("ペン")
	if tiles.converted != 1 {
		t.Errorf("1 点で %d 枚変換した", tiles.converted)
	}
	e.DrawShape(core.ToolLine, core.Pt(100, 100), core.Pt(140, 140), false, core.Black)
	check("境目をまたぐ直線")
	if tiles.converted != 4 {
		t.Errorf("境目をまたぐ直線で %d 枚変換した", tiles.converted)
	}
	// 交互に使うバッファの古い中身が残らないこと（同じタイルを続けて部分更新する）
	for i := range 5 {
		e.BeginEdit()
		e.Plot([]core.Point{{X: 10 + i, Y: 10}}, core.RGB(uint8(i*40), 0, 0), nil)
		e.EndEdit("ペン")
		check(fmt.Sprintf("続けて描く %d", i))
	}
	e.Color = core.RGB(0, 255, 0)
	e.FloodFill(core.Pt(250, 150), e.Color)
	check("塗りつぶし")
	e.Undo()
	check("取り消し")
	e.ResizeSheet(129, 260)
	check("サイズ変更")
	if tiles.cols != 2 || tiles.rows != 3 {
		t.Errorf("サイズ変更でタイルを作り直していない: %d×%d", tiles.cols, tiles.rows)
	}
}

// 拡大率が 1 未満や半端でも、タイルの境目に隙間が出ない
func TestTileSeams(t *testing.T) {
	a := newApp()
	a.ed.NewDocument(520, 390, 32, 32) // タイルの境目が 128・256・384
	a.ed.Color = core.RGB(255, 0, 0)
	a.ed.UpdateMeta(func(m *core.SheetMeta) { m.LupeWidth, m.LupeHeight = 520, 390; m.ShowCellGrid = false })
	a.ed.Apply(core.RegionOp{Kind: core.OpFill})
	a.ed.UpdateMeta(func(m *core.SheetMeta) { m.LupeWidth, m.LupeHeight = 32, 32 })
	a.changed()
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	stock := find(t, tt, "ストック")
	for _, z := range stockZoomLevels {
		a.stock.zoom = z
		a.stock.ox, a.stock.oy = 7.3, 5.6 // 半端な位置
		a.stockEl.Repaint()
		tt.Frame()
		img := tt.Image()
		sheet := a.stock.screenRect(a.ed.Image().Bounds())
		x0, y0 := int(stock.X+sheet.X)+2, int(stock.Y+sheet.Y)+2
		// スクロールバーの所は除く
		x1 := min(int(stock.X+sheet.X+sheet.W)-2, int(stock.X+stock.W)-barWidth-1)
		y1 := min(int(stock.Y+sheet.Y+sheet.H)-2, int(stock.Y+stock.H)-barWidth-1)
		// マーク範囲の右下のつまみ（白い枠）は除く
		h := a.stock.resizeHandle(a)
		hx0, hy0 := int(stock.X+h.X)-3, int(stock.Y+h.Y)-3
		hx1, hy1 := int(stock.X+h.X+h.W)+3, int(stock.Y+h.Y+h.H)+3
		bad := 0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				if x >= hx0 && x < hx1 && y >= hy0 && y < hy1 {
					continue
				}
				c := img.RGBAAt(x, y)
				if c.R < 200 || c.G > 60 || c.B > 60 {
					bad++
				}
			}
		}
		if bad > 0 {
			t.Errorf("倍率 %g で赤でない画素が %d（タイルの継ぎ目？）", z, bad)
			saveShot(t, tt, fmt.Sprintf("seam-%g.png", z))
		}
	}
}

// 2048×2048 のシートに 1 点描いたときの、GPU 用の画像の作り直し
func BenchmarkUpdateOneDot(b *testing.B) {
	img := core.NewBuffer(2048, 2048, core.White)
	b.Run("全体を変換", func(b *testing.B) {
		var dst *image.RGBA
		for b.Loop() {
			img.Set(100, 100, core.RGB(uint8(b.N), 0, 0))
			if dst == nil {
				dst = toPremultiplied(img)
			} else {
				premultiplyInto(dst, img, img.Bounds(), core.Point{})
			}
		}
	})
	b.Run("タイルの差分", func(b *testing.B) {
		var t sheetTiles
		t.update(img, img.Bounds())
		for b.Loop() {
			img.Set(100, 100, core.RGB(uint8(b.N), 0, 0))
			t.update(img, core.Rect{X: 100, Y: 100, W: 1, H: 1})
		}
	})
}
