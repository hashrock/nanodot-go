package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hashrock/nanodot-go/core"
)

func newTester(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newApp()
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	return a, tt
}

// saveShot は NANODOT_SHOT が指すフォルダーに画面を書き出す（見た目の確認用）
func saveShot(t *testing.T, tt *ui.Tester, name string) {
	dir := os.Getenv("NANODOT_SHOT")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	_ = png.Encode(f, tt.Image())
}

func center(r ui.Rect) ui.Point { return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2} }

func find(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(name)
	if !ok {
		t.Fatalf("%q が見つからない。texts %q", name, tt.Texts())
	}
	return r
}

func TestViewDrawsAndEdits(t *testing.T) {
	a, tt := newTester(t)
	main := find(t, tt, "メイン")
	if main.W < 300 || main.H < 300 {
		t.Fatalf("メインが小さい: %+v", main)
	}
	// ペンで描く（マーク (0,0) 32×32 の中央あたり）
	a.ed.Color = core.RGB(255, 0, 0)
	p := center(main)
	tt.Drag(p, ui.Point{X: p.X + 60, Y: p.Y})
	tt.Frame()
	m := a.ed.Meta()
	d := a.main.dot(a, p.X-main.X, p.Y-main.Y)
	if !a.ed.WorkRect().Contains(d) {
		t.Fatalf("押した点 %v がマーク範囲 %v の外", d, a.ed.MarkRect())
	}
	if got := a.ed.Image().At(d.X, d.Y); got != core.RGB(255, 0, 0) {
		t.Errorf("ペンで描けていない: %v at %v (mark %v)", got, d, m.Mark)
	}
	if a.ed.UndoLabel() != "ペン" {
		t.Errorf("取り消しの名前 %q", a.ed.UndoLabel())
	}
	// ⌘Z で戻る
	tt.Key(ui.Cmd, ui.KeyZ)
	if a.ed.Image().At(d.X, d.Y) != core.Clear {
		t.Error("⌘Z で戻らない")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)

	// ストックをクリックするとマーク位置が動く
	stock := find(t, tt, "ストック")
	sv := &a.stock
	target := ui.Point{X: stock.X + sv.ox + 100*sv.zoom, Y: stock.Y + sv.oy + 70*sv.zoom}
	tt.ClickAt(target)
	tt.Frame()
	want := a.ed.Meta().Snapped(core.Pt(100, 70))
	if a.ed.Meta().Mark != a.ed.ClampedMark(want) {
		t.Errorf("マーク %v、期待 %v", a.ed.Meta().Mark, want)
	}

	// ツールのキー
	tt.Key(0, ui.KeyM)
	if a.ed.Tool() != core.ToolSelect {
		t.Error("M で選択のツールにならない")
	}
	tt.Key(0, ui.KeyB)
	if a.ed.Tool() != core.ToolPen {
		t.Error("B でペンにならない")
	}
	saveShot(t, tt, "tester-main.png")
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("バインディングの外で読んだ signal: %v", u)
	}
}

// 右クリックはスポイト、右ドラッグはコピーしてスタンプモード
func TestRightButton(t *testing.T) {
	a, tt := newTester(t)
	main := find(t, tt, "メイン")
	// マーク範囲を緑で塗る
	a.ed.Color = core.RGB(0, 200, 0)
	a.apply(core.RegionOp{Kind: core.OpFill})
	a.ed.Color = core.Black
	tt.Frame()
	p := center(main)
	tt.PressButton(p, 1, 1)
	tt.ReleaseButton(p, 1)
	if a.ed.Color != core.RGB(0, 200, 0) {
		t.Errorf("スポイトで色を拾えない: %v", a.ed.Color)
	}
	tt.PressButton(p, 1, 1)
	tt.MoveTo(ui.Point{X: p.X + 80, Y: p.Y + 80})
	tt.ReleaseButton(ui.Point{X: p.X + 80, Y: p.Y + 80}, 1)
	if !a.ed.StampActive || a.ed.Clipboard() == nil {
		t.Fatal("右ドラッグでスタンプモードにならない")
	}
	tt.Key(0, ui.KeyEscape)
	if a.ed.StampActive {
		t.Error("Esc でスタンプモードを抜けない")
	}
}

func TestColorSliders(t *testing.T) {
	a, tt := newTester(t)
	a.setColor(core.RGB(0, 0, 0))
	r := find(t, tt, "R のスライダー")
	tt.ClickAt(ui.Point{X: r.X + r.W - 6, Y: r.Y + r.H/2})
	if a.ed.Color.R < 250 {
		t.Errorf("R のスライダーの右端で R が 255 にならない: %v", a.ed.Color)
	}
	if a.hexText.Peek() != "ff0000ff" {
		t.Errorf("16 進数 %q", a.hexText.Peek())
	}
}

// stockPoint はストックの中の、シートのドット (x, y) の中心の位置
func stockPoint(t *testing.T, a *app, tt *ui.Tester, x, y int) ui.Point {
	st := find(t, tt, "ストック")
	sv := &a.stock
	return ui.Point{X: st.X + sv.ox + (float32(x)+0.5)*sv.zoom, Y: st.Y + sv.oy + (float32(y)+0.5)*sv.zoom}
}

func TestStockSwapResizeAndPaste(t *testing.T) {
	a, tt := newTester(t)
	// マーク (0,0) 32×32 に点を打ち、マークの中から右へ 32 ドラッグすると入れ替え
	a.ed.BeginEdit()
	a.ed.Plot([]core.Point{{X: 1, Y: 1}}, core.Black, nil)
	a.ed.EndEdit("ペン")
	a.changed()
	tt.Frame()
	tt.Drag(stockPoint(t, a, tt, 4, 4), stockPoint(t, a, tt, 36, 4))
	if a.ed.Meta().Mark != core.Pt(32, 0) || a.ed.Image().At(33, 1) != core.Black || a.ed.Image().At(1, 1) != core.Clear {
		t.Fatalf("入れ替えになっていない: mark %v", a.ed.Meta().Mark)
	}
	if a.ed.UndoLabel() != "入れ替え" {
		t.Errorf("取り消しの名前 %q", a.ed.UndoLabel())
	}
	// 右下のつまみを引くとルーペサイズがスナップ単位（16）で変わる
	tt.Frame()
	tt.Drag(stockPoint(t, a, tt, 63, 31), stockPoint(t, a, tt, 79, 47))
	if m := a.ed.Meta(); m.LupeWidth != 48 || m.LupeHeight != 48 {
		t.Errorf("ルーペ %d×%d", m.LupeWidth, m.LupeHeight)
	}
	// 右ドラッグでマークの大きさ単位にコピーし、ダブルクリックで貼る
	a.ed.SetLupe(32, 32)
	a.changed()
	tt.Frame()
	p := stockPoint(t, a, tt, 33, 1)
	tt.PressButton(p, 1, 1)
	tt.ReleaseButton(p, 1)
	if cb := a.ed.Clipboard(); cb == nil || cb.W != 32 || cb.At(1, 1) != core.Black {
		t.Fatalf("右クリックでマークの大きさをコピーしていない: %+v", cb)
	}
	q := stockPoint(t, a, tt, 130, 70)
	tt.ClickCount(q, 2)
	if a.ed.Image().At(129, 65) != core.Black {
		t.Errorf("ダブルクリックで貼れていない（スナップした位置 (128,64) が左上）")
	}
}

func TestSelectToolMovesAndCommits(t *testing.T) {
	a, tt := newTester(t)
	main := find(t, tt, "メイン")
	a.ed.BeginEdit()
	a.ed.Plot([]core.Point{{X: 2, Y: 2}}, core.Black, nil)
	a.ed.EndEdit("ペン")
	a.changed()
	tt.Key(0, ui.KeyM)
	tt.Frame()
	at := func(x, y int) ui.Point {
		r := a.main.screenRect(a, core.Rect{X: x, Y: y, W: 1, H: 1})
		return ui.Point{X: main.X + r.X + r.W/2, Y: main.Y + r.Y + r.H/2}
	}
	tt.Drag(at(1, 1), at(4, 4))
	if s := a.ed.Selection(); s == nil || *s != (core.Rect{X: 1, Y: 1, W: 4, H: 4}) {
		t.Fatalf("選択範囲 %v", s)
	}
	tt.Drag(at(2, 2), at(10, 2))
	if !a.ed.IsFloating() || a.ed.Image().At(10, 2) != core.Black {
		t.Fatal("中身を持ち上げて動かしていない")
	}
	tt.Key(0, ui.KeyRight)
	if a.ed.Image().At(11, 2) != core.Black {
		t.Error("矢印で 1 ドット動かない")
	}
	tt.Key(0, ui.KeyEnter)
	if a.ed.IsFloating() || a.ed.UndoLabel() != "移動" {
		t.Errorf("Return で確定しない: %q", a.ed.UndoLabel())
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if a.ed.Image().At(2, 2) != core.Black {
		t.Error("取り消しで元に戻らない")
	}
}

func TestArrowsMoveMark(t *testing.T) {
	a, tt := newTester(t)
	tt.Key(0, ui.KeyRight)
	if a.ed.Meta().Mark != core.Pt(16, 0) {
		t.Errorf("→ でスナップ単位（16）動かない: %v", a.ed.Meta().Mark)
	}
	tt.Key(ui.Shift, ui.KeyDown)
	if a.ed.Meta().Mark != core.Pt(16, 32) {
		t.Errorf("Shift+↓ でルーペサイズ（32）動かない: %v", a.ed.Meta().Mark)
	}
	if a.ed.IsDirty() {
		t.Error("マーク位置を動かしただけで未保存扱い")
	}
}

func TestSaveAndOpen(t *testing.T) {
	a, _ := newTester(t)
	a.ed.BeginEdit()
	a.ed.Plot([]core.Point{{X: 3, Y: 4}}, core.RGB(1, 2, 3), nil)
	a.ed.EndEdit("ペン")
	a.setSlot(5, &a.ed.Color)
	path := filepath.Join(t.TempDir(), "s.png")
	a.saveTo(path)
	if a.ed.IsDirty() || a.ed.FilePath != path {
		t.Fatal("保存したのに未保存のまま")
	}
	b, _ := newTester(t)
	b.openPath(path)
	if b.ed.Image().At(3, 4) != core.RGB(1, 2, 3) || b.ed.Meta().Slots[5] == nil {
		t.Error("開いた内容が違う")
	}
}

func TestAnimPanel(t *testing.T) {
	a, tt := newTester(t)
	a.ed.SetMark(core.Pt(32, 64))
	a.changed()
	if err := tt.Click("アニメ"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("アニメを追加"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	an, ok := a.currentAnim()
	if !ok || an.OriginX != 32 || an.OriginY != 64 || an.FrameWidth != 32 {
		t.Fatalf("アニメを足せていない: %+v", an)
	}
	// 枚数を変えるとアニメに入る
	a.anim.count.Set(5)
	tt.Frame()
	if an, _ := a.currentAnim(); an.Count != 5 {
		t.Errorf("枚数 %d", an.Count)
	}
	if !a.ed.IsDirty() {
		t.Error("アニメを足したら未保存扱い")
	}
	tt.Advance(500 * time.Millisecond)
	saveShot(t, tt, "tester-anim.png")
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("バインディングの外で読んだ signal: %v", u)
	}
}

func TestFrameAt(t *testing.T) {
	an := core.NewAnimDef("a", 8, 8)
	an.Interval = 100
	f, next, ok := frameAt(an, time.UnixMilli(250))
	if !ok || f.X != 16 || next != 50*time.Millisecond {
		t.Errorf("%+v %v", f, next)
	}
}
