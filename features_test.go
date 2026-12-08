package main

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hashrock/nanodot-go/core"
)

// 画面のその位置の色
func pixelAt(tt *ui.Tester, p ui.Point) color.RGBA {
	return tt.Image().RGBAAt(int(p.X), int(p.Y))
}

// mainDot はメインでシートの (x, y) のドットの真ん中（画面の座標）
func mainDot(t *testing.T, a *app, tt *ui.Tester, x, y int) ui.Point {
	m := find(t, tt, "メイン")
	r := a.main.screenRect(a, core.Rect{X: x, Y: y, W: 1, H: 1})
	return ui.Point{X: m.X + r.X + r.W/2, Y: m.Y + r.Y + r.H/2}
}

func TestAnnotationsEditAndShow(t *testing.T) {
	a, tt := newTester(t)
	a.ed.SetLupe(64, 32) // セル 2 つ
	a.changed()
	a.openAnnotation()
	tt.Frame()
	if a.ann.title.Peek() != "2 セル（マーク範囲）" {
		t.Errorf("見出し %q", a.ann.title.Peek())
	}
	a.ann.passable.Set(false)
	a.ann.z.Set(2)
	if err := tt.Click("適用"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	m := a.ed.Meta()
	if len(m.Annotations) != 2 || m.Annotations[1].Passable || m.Annotations[1].Z != 2 || m.Annotations[1].Name != "" {
		t.Fatalf("注釈 %+v", m.Annotations)
	}
	// 1 セルだけ名前を変えると、ほかの項目はそのまま
	a.ed.SetLupe(32, 32)
	a.openAnnotation()
	a.ann.name.Set("宝箱")
	a.applyAnnotation(false)
	if an := a.ed.Meta().Annotation(0, 0); an.Name != "宝箱" || an.Passable || an.Z != 2 {
		t.Errorf("名前だけ変える %+v", an)
	}
	// ストックに赤い × が出る（セルの真ん中は × の交点）
	stock := find(t, tt, "ストック")
	tt.Frame()
	cell := a.stock.screenRect(core.Rect{X: 32, Y: 0, W: 32, H: 32})
	c := pixelAt(tt, ui.Point{X: stock.X + cell.X + cell.W/2, Y: stock.Y + cell.Y + cell.H/2})
	if c.R < 180 || c.G > 120 {
		t.Errorf("× が見えない: %v", c)
	}
	a.showAnnotations.Set(false)
	tt.Frame()
	c = pixelAt(tt, ui.Point{X: stock.X + cell.X + cell.W/2, Y: stock.Y + cell.Y + cell.H/2})
	if c.R > 180 && c.G < 120 {
		t.Errorf("注釈を消しても × が出ている: %v", c)
	}
	saveShot(t, tt, "tester-annotations.png")
	a.openAnnotation()
	a.applyAnnotation(true)
	if len(a.ed.Meta().Annotations) != 1 {
		t.Error("クリア")
	}
}

func TestOnionSkin(t *testing.T) {
	a, tt := newTester(t)
	// コマ 0 は (0,0)、コマ 1 は (32,0)、コマ 2 は (64,0)。コマ 0 に赤、コマ 2 に緑
	a.ed.BeginEdit()
	a.ed.Plot([]core.Point{{X: 5, Y: 5}}, core.RGB(255, 255, 255), &core.Rect{W: 256, H: 256})
	a.ed.Plot([]core.Point{{X: 64 + 6, Y: 5}}, core.RGB(255, 255, 255), &core.Rect{W: 256, H: 256})
	a.ed.EndEdit("ペン")
	an := core.NewAnimDef("歩き", 32, 32)
	a.ed.UpdateMeta(func(m *core.SheetMeta) { m.Anims = []core.AnimDef{an} })
	a.changed()
	a.selectAnim(0)
	a.rightTab.Set(1)
	a.ed.SetMark(core.Pt(32, 0))
	a.changed()
	if _, _, ok := a.onionFrames(); ok {
		t.Error("オフなら重ねない")
	}
	a.onionSkin.Set(true)
	tt.Frame()
	_, frames, ok := a.onionFrames()
	if !ok || len(frames) != 2 || frames[0].X != 0 || frames[1].X != 64 {
		t.Fatalf("前後のコマ %+v", frames)
	}
	prev := pixelAt(tt, mainDot(t, a, tt, 32+5, 5))
	next := pixelAt(tt, mainDot(t, a, tt, 32+6, 5))
	if prev.R <= prev.B || next.B <= next.R {
		t.Errorf("前は赤、次は青のはず: %v %v", prev, next)
	}
	saveShot(t, tt, "tester-onion.png")
	// マーク位置がコマと違えば重ねない
	a.ed.SetMark(core.Pt(8, 0))
	if _, _, ok := a.onionFrames(); ok {
		t.Error("コマの位置でなければ重ねない")
	}
}

func TestFlashUsage(t *testing.T) {
	a, tt := newTester(t)
	a.ed.BeginEdit()
	a.ed.Plot([]core.Point{{X: 3, Y: 3}, {X: 4, Y: 3}}, core.RGB(10, 20, 30), nil)
	a.ed.EndEdit("ペン")
	a.changed()
	tt.Frame()
	a.flashUsage(core.RGB(10, 20, 30))
	tt.Frame()
	if c := pixelAt(tt, mainDot(t, a, tt, 4, 3)); c.R < 200 || c.G < 200 {
		t.Errorf("点滅で反転色にならない: %v", c)
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if c := pixelAt(tt, mainDot(t, a, tt, 4, 3)); c.R > 50 {
		t.Errorf("消える番: %v", c)
	}
	tt.Advance(3 * time.Second)
	tt.Frame()
	if a.flash.active {
		t.Error("少しの間で終わる")
	}
	a.flashUsage(core.RGB(1, 1, 1))
	if a.flash.active || !strings.Contains(a.status.Peek(), "使われていません") {
		t.Error("使っていない色")
	}
}

func TestSwatchDragToSlot(t *testing.T) {
	a, tt := newTester(t)
	pal := core.PaletteNamed(a.ed.Meta().Palette)
	tt.Drag(center(find(t, tt, "パレット 3")), center(find(t, tt, "スロット 5")))
	tt.Frame()
	if c := a.ed.Meta().Slots[4]; c == nil || *c != pal.Colors[2] {
		t.Fatalf("パレットの色をスロットへ置けない: %v", c)
	}
	// スロット同士は入れ替え
	tt.Drag(center(find(t, tt, "スロット 5")), center(find(t, tt, "スロット 1")))
	tt.Frame()
	sl := a.ed.Meta().Slots
	if sl[0] == nil || *sl[0] != pal.Colors[2] || sl[4] != nil {
		t.Errorf("入れ替え: %v %v", sl[0], sl[4])
	}
	// 描画色のプレビューからも置ける
	a.setColor(core.RGB(1, 2, 3))
	tt.Frame()
	tt.Drag(center(find(t, tt, "描画色")), center(find(t, tt, "スロット 2")))
	if c := a.ed.Meta().Slots[1]; c == nil || *c != core.RGB(1, 2, 3) {
		t.Errorf("描画色から置けない: %v", c)
	}
}

func TestFrameReorder(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1280, 1400)
	tt.Frame()
	an := core.NewAnimDef("a", 32, 32)
	an.Mode = core.AnimList
	an.Frames = []core.AnimFrame{{X: 0, Y: 0, Duration: 100}, {X: 32, Y: 0, Duration: 200}, {X: 64, Y: 0, Duration: 300}}
	a.ed.UpdateMeta(func(m *core.SheetMeta) { m.Anims = []core.AnimDef{an} })
	a.changed()
	a.selectAnim(0)
	a.rightTab.Set(1)
	tt.Frame()
	if err := tt.Click("コマ 1 を後ろへ"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("コマ 3 を消す"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	got, _ := a.currentAnim()
	if len(got.Frames) != 2 || got.Frames[0].X != 32 || got.Frames[1].X != 0 {
		t.Errorf("並べ替え %+v", got.Frames)
	}
	if err := tt.Click("2. (0, 0)"); err != nil {
		t.Fatal(err)
	}
	if a.ed.Meta().Mark != core.Pt(0, 0) {
		t.Error("コマを押すとマーク位置がそこへ")
	}
}

func TestStockScrollbar(t *testing.T) {
	a, tt := newTester(t)
	a.stock.zoom = 8
	a.stock.clamp(a)
	a.stockEl.Repaint()
	tt.Frame()
	stock := find(t, tt, "ストック")
	vert, _ := a.stock.stockBars(a)
	if !vert.Scrolls() {
		t.Fatal("拡大したらスクロールできる")
	}
	before := a.stock.oy
	// 縦のバーの下の方を押すと、つまみがそこへ動く
	tt.Drag(ui.Point{X: stock.X + stock.W - 5, Y: stock.Y + stock.H - 40}, ui.Point{X: stock.X + stock.W - 5, Y: stock.Y + stock.H - 30})
	if a.stock.oy >= before {
		t.Errorf("スクロールしない: %v → %v", before, a.stock.oy)
	}
	if a.ed.Meta().Mark != (core.Point{}) {
		t.Error("バーを押してもマーク位置は動かない")
	}
	saveShot(t, tt, "tester-stockbar.png")
}

func TestMapMode(t *testing.T) {
	a, tt := newTester(t)
	a.ed.BeginEdit()
	a.ed.Plot([]core.Point{{X: 40, Y: 4}}, core.RGB(255, 0, 0), &core.Rect{W: 256, H: 256})
	a.ed.EndEdit("ペン")
	a.toggleMapMode()
	tt.Frame()
	if err := tt.Click("マップを追加"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.maps.Map() == nil || a.maps.Map().Name != "マップ 1" {
		t.Fatal("マップを足せない")
	}
	// マーク範囲（セル 1）をブラシにして置く
	a.ed.SetMark(core.Pt(32, 0))
	a.changed()
	tt.Frame()
	mp := find(t, tt, "マップ")
	tile := func(x, y int) ui.Point {
		r := a.mapView.tileRect(a, x, y, 1, 1)
		return ui.Point{X: mp.X + r.X + r.W/2, Y: mp.Y + r.Y + r.H/2}
	}
	tt.PressButton(tile(1, 1), 0, 1)
	tt.MoveTo(tile(2, 1))
	tt.MoveTo(tile(3, 1))
	tt.ReleaseButton(tile(3, 1), 0)
	tt.Frame()
	m := a.maps.Map()
	if m.Tile(0, 1, 1) != 1 || m.Tile(0, 2, 1) != 1 || m.Tile(0, 3, 1) != 1 {
		t.Fatalf("ペンで置けない: %v", m.Layers[0].Tiles[:30])
	}
	if !a.ed.IsDirty() {
		t.Error("マップを変えたら未保存")
	}
	// タイルに描いた赤い点が見える
	r := a.mapView.tileRect(a, 1, 1, 1, 1)
	if c := pixelAt(tt, ui.Point{X: mp.X + r.X + 8.5*a.mapView.zoom, Y: mp.Y + r.Y + 4.5*a.mapView.zoom}); c.R < 200 || c.G > 50 {
		t.Errorf("タイルの絵が見えない: %v", c)
	}
	saveShot(t, tt, "tester-map.png")
	// 取り消しはマップの履歴（シートの画素は戻らない）
	tt.Key(ui.Cmd, ui.KeyZ)
	tt.Frame()
	if a.maps.Map().Tile(0, 2, 1) != -1 {
		t.Error("マップの取り消し")
	}
	if a.ed.Image().At(40, 4) != core.RGB(255, 0, 0) {
		t.Error("シートは取り消さない")
	}
	// 右クリックで空のタイルを拾い、消しゴムのように置く
	tt.PressButton(tile(5, 5), 1, 1)
	tt.ReleaseButton(tile(5, 5), 1)
	tt.Frame()
	if b := a.maps.Brush(); b.W != 1 || b.Tiles[0] != -1 {
		t.Errorf("拾ったブラシ %+v", b)
	}
	a.ed.SetMark(core.Pt(0, 0))
	a.changed()
	if a.maps.BrushOverride != nil {
		t.Error("マーク位置を選び直すとマーク範囲のブラシに戻る")
	}
	if err := tt.Click("レイヤーを追加"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.maps.Map().Layers) != 3 || a.maps.Layer != 2 {
		t.Error("レイヤーを足せない")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyM)
	tt.Frame()
	if a.mapMode.Peek() {
		t.Error("⇧⌘M でシートに戻る")
	}
	find(t, tt, "メイン")
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("バインディングの外で読んだ signal: %v", u)
	}
}

func TestPrefsAndRecent(t *testing.T) {
	dir := t.TempDir()
	a, _ := newTester(t)
	a.prefsPath = filepath.Join(dir, "settings.json")
	a.rightWidth.Set(500)
	a.onionSkin.Set(true)
	a.dragThreshold = 4
	for i := range 12 {
		p := filepath.Join(dir, "s"+string(rune('a'+i))+".png")
		a.addRecent(p)
	}
	a.setExportFolder("/tmp/x") // ファイルがないので覚えない
	b := newApp()
	b.applyPrefs(loadPrefs(a.prefsPath))
	if b.rightWidth.Peek() != 500 || !b.onionSkin.Peek() || b.dragThreshold != 4 {
		t.Errorf("設定が戻らない: %v %v %v", b.rightWidth.Peek(), b.onionSkin.Peek(), b.dragThreshold)
	}
	if len(b.prefs.Recent) != maxRecent || !strings.HasSuffix(b.prefs.Recent[0], "sl.png") {
		t.Errorf("最近使った項目 %v", b.prefs.Recent)
	}
	a.clearRecent()
	if len(loadPrefs(a.prefsPath).Recent) != 0 {
		t.Error("消去")
	}
	// 見つからない書類を開こうとすると知らせる
	a.openRecent(filepath.Join(dir, "none.png"))
	if !strings.Contains(a.status.Peek(), "見つかりません") {
		t.Errorf("知らせない: %q", a.status.Peek())
	}
}

func TestReloadWhenChangedOutside(t *testing.T) {
	a, _ := newTester(t)
	path := filepath.Join(t.TempDir(), "s.png")
	a.saveTo(path)
	sw := &sheetWatcher{path: path, cancel: func() {}, known: sheetSigOf(path)}
	a.sheetWatch = sw
	// ほかのアプリ（CLI）が画素を変えた
	img := core.NewBuffer(256, 256)
	img.Set(1, 1, core.RGB(9, 9, 9))
	data, _ := core.EncodePNG(img)
	time.Sleep(10 * time.Millisecond)
	_ = os.WriteFile(path, data, 0o644)
	a.sheetChangedOutside(sw)
	if a.ed.Image().At(1, 1) != core.RGB(9, 9, 9) {
		t.Fatal("保存していない変更がなければ読み直す")
	}
	// 保存していない変更があれば読み直さない
	a.ed.BeginEdit()
	a.ed.Plot([]core.Point{{X: 0, Y: 0}}, core.RGB(1, 1, 1), nil)
	a.ed.EndEdit("ペン")
	img.Set(2, 2, core.RGB(8, 8, 8))
	data, _ = core.EncodePNG(img)
	time.Sleep(10 * time.Millisecond)
	_ = os.WriteFile(path, data, 0o644)
	a.sheetChangedOutside(sw)
	if a.ed.Image().At(2, 2) == core.RGB(8, 8, 8) || a.ed.Image().At(0, 0) != core.RGB(1, 1, 1) {
		t.Error("保存していない変更を上書きした")
	}
	if !strings.Contains(a.status.Peek(), "書き換えられました") {
		t.Errorf("知らせない: %q", a.status.Peek())
	}
}
