package core

import "testing"

// 画素を変えた範囲（表示の差分更新用）
func TestTakeDirty(t *testing.T) {
	e := makeEditor() // 64x64、マーク (0,0) 16x16
	if r := e.TakeDirty(); r != e.Image().Bounds() {
		t.Errorf("作った直後は全体: %v", r)
	}
	eq(t, e.TakeDirty(), Rect{}, "取り出したら空")

	pen(e, Black, Pt(3, 4))
	eq(t, e.TakeDirty(), Rect{3, 4, 1, 1}, "ペン")

	e.BeginEdit()
	e.PlotSized([]Point{{1, 1}}, Black, 5, nil) // マーク範囲で切れる
	e.EndEdit("ペン")
	eq(t, e.TakeDirty(), Rect{0, 0, 4, 4}, "太いペン")

	e.DrawShape(ToolLine, Pt(2, 10), Pt(8, 12), false, Black)
	eq(t, e.TakeDirty(), Rect{2, 10, 7, 3}, "直線")

	// 同じ色で塗り直しても画素は変わらない
	pen(e, Black, Pt(3, 4))
	eq(t, e.TakeDirty(), Rect{}, "変わらない点")

	e.Color = RGB(255, 0, 0)
	e.FloodFill(Pt(15, 15), e.Color)
	eq(t, e.TakeDirty(), Rect{0, 0, 16, 16}, "塗りつぶし")

	e.SetClipboard(NewBuffer(2, 3, White))
	e.Stamp(Pt(14, 14), true, true)
	eq(t, e.TakeDirty(), Rect{14, 14, 2, 2}, "スタンプはマーク範囲で切れる")

	e.SwapMarkRegion(Pt(32, 16))
	eq(t, e.TakeDirty(), Rect{0, 0, 48, 32}, "入れ替えは両方の範囲")

	e.Undo()
	eq(t, e.TakeDirty(), Rect{0, 0, 48, 32}, "取り消しは履歴の範囲")
	e.Redo()
	eq(t, e.TakeDirty(), Rect{0, 0, 48, 32}, "やり直しも")

	e.ResizeSheet(80, 40)
	eq(t, e.TakeDirty(), Rect{0, 0, 80, 40}, "サイズ変更は全体")
	e.Undo()
	eq(t, e.TakeDirty(), Rect{0, 0, 64, 64}, "サイズ変更の取り消しも全体")

	e.Load(NewBuffer(8, 8), DefaultMeta(), "")
	eq(t, e.TakeDirty(), Rect{0, 0, 8, 8}, "読み込みは全体")
}

// 範囲の外の画素は前と同じ（差分だけ写せば全体と一致する）
func TestDirtyCoversAllChanges(t *testing.T) {
	e := makeEditor()
	e.SetTool(ToolSelect)
	pen(e, Black, Pt(1, 1), Pt(2, 2))
	e.SetSelection(&Rect{0, 0, 4, 4})
	steps := []func(){
		func() { e.NudgeSelection(5, 3) },
		func() { e.Apply(RegionOp{Kind: OpRotateCW}) },
		func() { e.CommitSelection() },
		func() { e.Apply(RegionOp{Kind: OpShift, DX: 1}) },
		func() { e.Cut(Rect{4, 2, 3, 3}) },
		func() { e.ReplaceColor(Black, White, false) },
		func() { e.Undo() },
	}
	shown := e.Image().Clone()
	e.TakeDirty()
	for i, step := range steps {
		step()
		r := e.TakeDirty()
		shown.Paste(e.Image().Copy(r), r.Origin(), false, nil)
		if !shown.Equal(e.Image()) {
			t.Fatalf("手順 %d の差分 %v で画像が一致しない", i, r)
		}
	}
}
