package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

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
