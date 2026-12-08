package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hashrock/nanodot-go/core"
)

// region の中で cond に合う画素の数
func countPixels(tt *ui.Tester, r ui.Rect, cond func(r, g, b uint8) bool) int {
	img := tt.Image()
	n := 0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			c := img.RGBAAt(x, y)
			if cond(c.R, c.G, c.B) {
				n++
			}
		}
	}
	return n
}

func TestIconButtons(t *testing.T) {
	a, tt := newTester(t)
	// アイコンだけのボタンも名前で見つかり、ボタンとして読み上げられる
	for _, name := range []string{"ペン", "消しゴム", "選択", "左右反転", "右に 90° 回転", "1px 下へシフト", "消去", "描画色で塗りつぶし",
		"取り消す", "やり直す", "ルーペ=セル", "マップの仮組み", "設定", "ストックを拡大", "幅に合わせる", "注釈を編集"} {
		find(t, tt, name)
		if info, ok := tt.AccessNamed(name); !ok || info.Role != ui.RoleButton {
			t.Errorf("%s がボタンとして読まれない: %+v", name, info)
		}
	}
	accent := func(r, g, b uint8) bool { return int(b) > int(r)+80 }
	dark := func(r, g, b uint8) bool { return r < 90 && g < 90 && b < 90 }
	pen, eraser := find(t, tt, "ペン"), find(t, tt, "消しゴム")
	// 選んでいるツールは強調（アクセントの背景）、ほかは文字色の線
	if countPixels(tt, pen, accent) < int(pen.W*pen.H/2) {
		t.Error("選んでいるツールが強調されない")
	}
	if countPixels(tt, eraser, accent) > 0 || countPixels(tt, eraser, dark) == 0 {
		t.Error("選んでいないツールのアイコン")
	}
	if err := tt.Click("消しゴム"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.ed.Tool() != core.ToolEraser || countPixels(tt, eraser, accent) < int(eraser.W*eraser.H/2) {
		t.Error("押したツールに切り替わらない")
	}
	saveShot(t, tt, "icons-toolbar.png")
	// ダークモードではアイコンも明るい文字色になる
	tt.SetDark(true)
	tt.Frame()
	light := func(r, g, b uint8) bool { return r > 170 && g > 170 && b > 170 }
	if countPixels(tt, pen, light) == 0 || countPixels(tt, pen, dark) < int(pen.W*pen.H/2) {
		t.Error("ダークモードでアイコンが文字色に追従しない")
	}
	saveShot(t, tt, "icons-dark.png")
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("バインディングの外で読んだ signal: %v", u)
	}
}

func TestAnimPlayControls(t *testing.T) {
	a, tt := newTester(t)
	an := core.NewAnimDef("a", 32, 32)
	an.Mode = core.AnimList
	an.Frames = []core.AnimFrame{{X: 0, Y: 0, Duration: 100}, {X: 32, Y: 0, Duration: 100}, {X: 64, Y: 0, Duration: 100}}
	a.ed.UpdateMeta(func(m *core.SheetMeta) { m.Anims = []core.AnimDef{an} })
	a.changed()
	a.selectAnim(0)
	a.rightTab.Set(1)
	tt.Frame()
	if err := tt.Click("再生・一時停止"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.animPaused.Peek() {
		t.Fatal("止まらない")
	}
	start := a.animStep
	if err := tt.Click("次のコマ"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	fr, next, _ := a.previewFrame(an, time.Now())
	if want := an.Frames[(start+1)%3]; fr != want || next != 0 {
		t.Errorf("1 コマ進める: %+v", fr)
	}
	if !tt.HasText("2 / 3") && !tt.HasText("1 / 3") && !tt.HasText("3 / 3") {
		t.Error("止めている間はコマ番号を出す")
	}
	_ = tt.Click("前のコマ")
	_ = tt.Click("前のコマ")
	if a.animStep != ((start-1)%3+3)%3 {
		t.Errorf("戻す: %d", a.animStep)
	}
	saveShot(t, tt, "icons-anim.png")
	_ = tt.Click("再生・一時停止")
	if a.animPaused.Peek() {
		t.Error("再生に戻らない")
	}
}

func TestMapPaneIcons(t *testing.T) {
	a, tt := newTester(t)
	if err := tt.Click("マップの仮組み"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.mapMode.Peek() {
		t.Fatal("ツールバーのボタンでマップにならない")
	}
	_ = tt.Click("マップを追加")
	tt.Frame()
	for _, name := range []string{"マップを削除", "マップを拡大", "マップの取り消し", "シートに戻る", "レイヤーを追加", "レイヤーを上へ"} {
		find(t, tt, name)
	}
	if err := tt.Click("レイヤー 1 を表示・非表示（表示中）"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.maps.Map().Layers[0].Visible {
		t.Error("目のボタンで隠れない")
	}
	find(t, tt, "レイヤー 1 を表示・非表示（非表示）")
	saveShot(t, tt, "icons-map.png")
}
