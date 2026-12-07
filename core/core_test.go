package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func eq[T comparable](t *testing.T, got, want T, msg ...string) {
	t.Helper()
	if got != want {
		t.Errorf("%v: got %v, want %v", msg, got, want)
	}
}

// MARK: - 画素

func TestHexRoundTrip(t *testing.T) {
	c := RGBA{0x12, 0xab, 0xcd, 0x80}
	got, ok := ParseHex(c.Hex())
	eq(t, ok, true)
	eq(t, got, c)
	red, _ := ParseHex("#ff0000")
	eq(t, red, RGB(255, 0, 0))
	_, ok = ParseHex("xyz")
	eq(t, ok, false)
}

func TestTransparentIsNormalized(t *testing.T) {
	b := NewBuffer(2, 1)
	b.Set(0, 0, RGBA{10, 20, 30, 0})
	eq(t, b.At(0, 0), Clear)
}

func TestRotateAndFlip(t *testing.T) {
	a, b := RGB(255, 0, 0), RGB(0, 255, 0)
	buf := BufferOf(2, 1, []RGBA{a, b})
	cw := buf.RotatedCW()
	eq(t, cw.W, 1)
	if !slices.Equal(cw.Pix, []RGBA{a, b}) {
		t.Errorf("cw %v", cw.Pix)
	}
	if !slices.Equal(buf.RotatedCCW().Pix, []RGBA{b, a}) {
		t.Errorf("ccw")
	}
	if !slices.Equal(buf.FlippedH().Pix, []RGBA{b, a}) {
		t.Errorf("flipH")
	}
	if !buf.RotatedCW().RotatedCCW().Equal(buf) {
		t.Errorf("cw→ccw は元に戻る")
	}
}

func TestShiftWraps(t *testing.T) {
	a, b, c := RGB(1, 1, 1), RGB(2, 2, 2), RGB(3, 3, 3)
	buf := BufferOf(3, 1, []RGBA{a, b, c})
	if !slices.Equal(buf.Shifted(1, 0).Pix, []RGBA{c, a, b}) {
		t.Error("shift +1")
	}
	if !slices.Equal(buf.Shifted(-1, 0).Pix, []RGBA{b, c, a}) {
		t.Error("shift -1")
	}
}

func TestPasteSkipsTransparent(t *testing.T) {
	dst := NewBuffer(2, 1, White)
	src := BufferOf(2, 1, []RGBA{Black, Clear})
	dst.Paste(src, Point{}, true, nil)
	if !slices.Equal(dst.Pix, []RGBA{Black, White}) {
		t.Error("skipTransparent")
	}
	dst.Paste(src, Point{}, false, nil)
	if !slices.Equal(dst.Pix, []RGBA{Black, Clear}) {
		t.Error("overwrite")
	}
}

func TestCopyOutOfBoundsIsTransparent(t *testing.T) {
	buf := NewBuffer(2, 2, White)
	c := buf.Copy(Rect{1, 1, 2, 2})
	if !slices.Equal(c.Pix, []RGBA{White, Clear, Clear, Clear}) {
		t.Errorf("%v", c.Pix)
	}
}

// MARK: - ラスタライズ

func TestLineEndpoints(t *testing.T) {
	pts := Line(Pt(0, 0), Pt(5, 2))
	eq(t, pts[0], Pt(0, 0))
	eq(t, pts[len(pts)-1], Pt(5, 2))
	eq(t, len(pts), 6)
}

func TestRectOutline(t *testing.T) {
	eq(t, len(RectPoints(Pt(0, 0), Pt(2, 2), false)), 8)
	eq(t, len(RectPoints(Pt(2, 2), Pt(0, 0), true)), 9)
}

func TestEllipseSymmetric(t *testing.T) {
	pts := map[Point]bool{}
	for _, p := range EllipsePoints(Pt(0, 0), Pt(9, 6), false) {
		pts[p] = true
	}
	for p := range pts {
		if !pts[Pt(9-p.X, p.Y)] || !pts[Pt(p.X, 6-p.Y)] {
			t.Fatalf("対称でない: %v", p)
		}
	}
	if len(EllipsePoints(Pt(0, 0), Pt(9, 6), true)) <= len(pts) {
		t.Error("塗りは輪郭より多い")
	}
}

func TestConstrain(t *testing.T) {
	eq(t, Constrain(Pt(0, 0), Pt(5, 1), true), Pt(5, 0))
	eq(t, Constrain(Pt(0, 0), Pt(5, 4), true), Pt(5, 5))
	eq(t, Constrain(Pt(0, 0), Pt(-3, 1), false), Pt(-3, 3))
}

func TestFloodClip(t *testing.T) {
	buf := NewBuffer(10, 10)
	eq(t, len(FloodRegion(buf, Pt(1, 1), Rect{0, 0, 4, 4})), 16)
}

// MARK: - エディター

func makeEditor() *Editor {
	e := NewEditor(64, 64)
	e.UpdateMeta(func(m *SheetMeta) { m.LupeWidth, m.LupeHeight = 16, 16 })
	return e
}

func pen(e *Editor, c RGBA, pts ...Point) {
	e.BeginEdit()
	e.Plot(pts, c, nil)
	e.EndEdit("ペン")
}

func rp(x, y, w, h int) *Rect { return &Rect{x, y, w, h} }

func eqSel(t *testing.T, e *Editor, want *Rect, msg ...string) {
	t.Helper()
	got := e.Selection()
	if (got == nil) != (want == nil) || (got != nil && *got != *want) {
		t.Errorf("%v: selection %v, want %v", msg, got, want)
	}
}

func TestPlotIsClippedToMark(t *testing.T) {
	e := makeEditor()
	pen(e, Black, Pt(0, 0), Pt(20, 20))
	eq(t, e.Image().At(0, 0), Black)
	eq(t, e.Image().At(20, 20), Clear)
}

func TestUndoRedo(t *testing.T) {
	e := makeEditor()
	pen(e, Black, Pt(1, 1))
	eq(t, e.CanUndo(), true)
	eq(t, e.IsDirty(), true)
	e.Undo()
	eq(t, e.Image().At(1, 1), Clear)
	e.Redo()
	eq(t, e.Image().At(1, 1), Black)
}

func TestEmptyEditIsNotRecorded(t *testing.T) {
	e := makeEditor()
	pen(e, Black, Pt(100, 100))
	eq(t, e.CanUndo(), false)
}

func TestMarkMoveIsNotDirty(t *testing.T) {
	e := makeEditor()
	e.SetMark(Pt(8, 8))
	e.SetLupe(8, 8)
	eq(t, e.IsDirty(), false)
	e.UpdateMeta(func(m *SheetMeta) { m.CellWidth = 16 })
	eq(t, e.IsDirty(), true)
}

func TestMarkClamp(t *testing.T) {
	e := makeEditor()
	e.SetMark(Pt(100, -5))
	eq(t, e.Meta().Mark, Pt(48, 0))
}

func TestSwapRegion(t *testing.T) {
	e := makeEditor()
	pen(e, Black, Pt(0, 0))
	e.SwapMarkRegion(Pt(16, 0))
	eq(t, e.Image().At(0, 0), Clear)
	eq(t, e.Image().At(16, 0), Black)
	eq(t, e.Meta().Mark, Pt(16, 0))
	e.Undo()
	eq(t, e.Image().At(0, 0), Black)
	eq(t, e.Meta().Mark, Pt(0, 0))
}

func TestStampSkipsTransparent(t *testing.T) {
	e := makeEditor()
	e.SetClipboard(BufferOf(2, 1, []RGBA{Black, Clear}))
	e.Apply(RegionOp{Kind: OpFill}) // 黒で塗ってから白で塗り直す
	e.Color = White
	e.Apply(RegionOp{Kind: OpFill})
	e.Stamp(Pt(0, 0), false, true)
	eq(t, e.Image().At(0, 0), Black)
	eq(t, e.Image().At(1, 0), White)
	e.Stamp(Pt(0, 0), true, true)
	eq(t, e.Image().At(1, 0), Clear)
}

func TestRoundPenShape(t *testing.T) {
	if !reflect.DeepEqual(BrushOffsets(1), []Point{{0, 0}}) {
		t.Error("1")
	}
	three := map[Point]bool{}
	for _, p := range BrushOffsets(3) {
		three[p] = true
	}
	if !reflect.DeepEqual(three, map[Point]bool{{0, -1}: true, {-1, 0}: true, {0, 0}: true, {1, 0}: true, {0, 1}: true}) {
		t.Errorf("3: %v", three)
	}
	five := map[Point]bool{}
	for _, p := range BrushOffsets(5) {
		five[p] = true
	}
	eq(t, len(five), 21) // 5×5 から四隅を落とす
	eq(t, five[Pt(2, 2)], false)
	eq(t, five[Pt(2, 1)], true)
}

func TestThickPenIsClippedToMark(t *testing.T) {
	e := makeEditor()
	e.BeginEdit()
	e.PlotSized([]Point{{1, 1}}, Black, 5, nil) // 中心 (1,1)。マーク範囲の外は塗らない
	e.EndEdit("ペン")
	eq(t, e.Image().At(0, 0), Black)
	eq(t, e.Image().At(3, 1), Black)
	eq(t, e.Image().At(3, 3), Clear, "角は丸く落ちる")
	e.BeginEdit()
	e.PlotSized([]Point{{15, 5}}, Black, 3, nil)
	e.EndEdit("ペン")
	eq(t, e.Image().At(15, 4), Black)
	eq(t, e.Image().At(14, 4), Clear)
	eq(t, e.Image().At(16, 5), Clear)
}

func TestStampDragIsOneUndo(t *testing.T) {
	e := makeEditor()
	e.SetClipboard(BufferOf(1, 1, []RGBA{Black}))
	e.BeginEdit()
	e.Stamp(Pt(0, 0), true, true)
	e.StampAlong(Line(Pt(0, 0), Pt(5, 0))[1:], true, true)
	e.EndEdit("スタンプ")
	for x := 0; x <= 5; x++ {
		eq(t, e.Image().At(x, 0), Black)
	}
	e.Undo()
	eq(t, e.CanUndo(), false)
	for x := 0; x <= 5; x++ {
		eq(t, e.Image().At(x, 0), Clear)
	}
}

func TestFloodFillAndReplace(t *testing.T) {
	e := makeEditor()
	e.Color = RGB(255, 0, 0)
	e.FloodFill(Pt(3, 3), e.Color)
	eq(t, e.Image().At(15, 15), RGB(255, 0, 0))
	eq(t, e.Image().At(16, 16), Clear)
	e.ReplaceColor(RGB(255, 0, 0), Black, false)
	eq(t, e.Image().At(15, 15), Black)
	n := 0
	for _, s := range e.ColorStats() {
		if s.Color == Black {
			n = s.Count
		}
	}
	eq(t, n, 256)
}

func TestRegionOps(t *testing.T) {
	e := makeEditor()
	pen(e, Black, Pt(0, 0))
	e.Apply(RegionOp{Kind: OpFlipH})
	eq(t, e.Image().At(15, 0), Black)
	e.Apply(RegionOp{Kind: OpRotateCW})
	eq(t, e.Image().At(15, 15), Black)
	e.Apply(RegionOp{Kind: OpShift, DX: 1, DY: 1})
	eq(t, e.Image().At(0, 0), Black)
}

func TestZoomLupe(t *testing.T) {
	e := makeEditor() // 64x64、ルーペ 16x16、スナップはセル(32)の 1/2 = 16
	e.SetMark(Pt(16, 16))
	e.ZoomLupe(false, Pt(24, 24))
	eq(t, e.Meta().LupeWidth, 32)
	eq(t, e.Meta().Mark, Pt(16, 16))
	e.ZoomLupe(false, Pt(24, 24))
	eq(t, e.Meta().LupeWidth, 64)
	eq(t, e.Meta().Mark, Pt(0, 0))
	e.ZoomLupe(false, Pt(24, 24))
	eq(t, e.Meta().LupeWidth, 64, "シート全体より大きくはしない")
	e.ZoomLupe(true, Pt(40, 40))
	eq(t, e.Meta().LupeWidth, 32)
	eq(t, e.Meta().Mark, Pt(16, 16))
	eq(t, e.IsDirty(), false)
}

func TestResizeUndo(t *testing.T) {
	e := makeEditor()
	e.ResizeSheet(32, 16)
	eq(t, e.Image().W, 32)
	e.Undo()
	eq(t, e.Image().W, 64)
}

// 選択範囲はマーク範囲の中に切り詰め、選択のツールの間・同じマーク範囲の間だけ持つ
func TestSelectionIsClippedAndCleared(t *testing.T) {
	e := makeEditor() // マーク (0,0) 16x16
	e.SetTool(ToolSelect)
	e.SetSelection(rp(10, 10, 20, 20))
	eqSel(t, e, rp(10, 10, 6, 6))
	eq(t, e.TargetRect(), *e.Selection())
	e.SetSelection(rp(20, 20, 4, 4))
	eqSel(t, e, nil, "マーク範囲の外だけなら選ばない")

	e.SetSelection(rp(2, 2, 4, 4))
	e.SetMark(Pt(16, 16))
	eqSel(t, e, nil, "マーク位置を動かしたら解除")
	e.SetSelection(rp(18, 18, 4, 4))
	e.SetTool(ToolPen)
	eqSel(t, e, nil, "ほかのツールに変えたら解除")
	eq(t, e.TargetRect(), e.MarkRect())
}

// 動かした中身は確定かキャンセルまで浮かせたまま。何度動かしても、確定すれば 1 回の取り消し単位
func TestFloatingMoveAndCommit(t *testing.T) {
	e := makeEditor()
	e.SetTool(ToolSelect)
	pen(e, Black, Pt(1, 1), Pt(2, 1))
	e.SetSelection(rp(1, 1, 2, 1))

	// 触っただけ（動かさない）なら持ち上げない
	e.BeginMoveSelection(false)
	e.EndMoveSelection()
	eq(t, e.IsFloating(), false)

	e.BeginMoveSelection(false)
	e.MoveSelection(1, 0)
	eq(t, e.IsFloating(), true)
	eq(t, e.IsEditing(), false, "浮かせている間は描いている途中に数えない")
	eq(t, e.Image().At(1, 1), Clear, "持ち上げると元の場所は透明")
	e.MoveSelection(3, 2)
	e.EndMoveSelection()
	eq(t, e.IsFloating(), true, "離しても確定しない")
	eq(t, e.UndoLabel(), "ペン")
	// 2 回目のドラッグは今の位置から
	e.BeginMoveSelection(false)
	e.MoveSelection(1, 0)
	e.EndMoveSelection()
	eqSel(t, e, rp(5, 3, 2, 1))
	eq(t, e.Image().At(5, 3), Black)
	eq(t, e.Image().At(4, 3), Clear, "途中の位置に残らない")

	e.CommitSelection()
	eq(t, e.IsFloating(), false)
	eqSel(t, e, rp(5, 3, 2, 1))
	eq(t, e.UndoLabel(), "移動")
	e.Undo()
	eq(t, e.Image().At(1, 1), Black)
	eq(t, e.Image().At(5, 3), Clear)
	eq(t, e.UndoLabel(), "ペン")
	eqSel(t, e, nil, "取り消したら選択は解除")

	// マーク範囲からはみ出さないように止まる
	e.SetSelection(rp(1, 1, 2, 1))
	e.NudgeSelection(100, -100)
	eqSel(t, e, rp(14, 0, 2, 1))
	eq(t, e.IsFloating(), true, "矢印でも浮かせたまま")
	// ほかのツールに変えると確定
	e.SetTool(ToolPen)
	eq(t, e.IsFloating(), false)
	eq(t, e.Image().At(14, 0), Black)
	eq(t, e.UndoLabel(), "移動")
}

func TestCancelFloatingAndDuplicate(t *testing.T) {
	e := makeEditor()
	e.SetTool(ToolSelect)
	pen(e, Black, Pt(0, 0))
	e.SetSelection(rp(0, 0, 1, 1))

	// キャンセルは持ち上げる前に戻す（選択も元の位置）
	e.NudgeSelection(3, 0)
	e.NudgeSelection(0, 2)
	e.Apply(RegionOp{Kind: OpFlipH})
	e.CancelSelection()
	eq(t, e.IsFloating(), false)
	eq(t, e.Image().At(0, 0), Black)
	eq(t, e.Image().At(3, 2), Clear)
	eqSel(t, e, rp(0, 0, 1, 1))
	eq(t, e.UndoLabel(), "ペン", "履歴に残らない")

	// 浮かせている間の取り消しはキャンセル
	e.NudgeSelection(1, 0)
	e.Undo()
	eq(t, e.IsFloating(), false)
	eq(t, e.Image().At(0, 0), Black)
	eq(t, e.UndoLabel(), "ペン")

	// ドラッグの途中でやめたら、そのドラッグの前の位置に戻る（浮かせたまま）
	e.NudgeSelection(1, 0)
	e.BeginMoveSelection(false)
	e.MoveSelection(4, 4)
	e.CancelMoveSelection()
	eq(t, e.IsFloating(), true)
	eqSel(t, e, rp(1, 0, 1, 1))
	eq(t, e.Image().At(1, 0), Black)
	eq(t, e.Image().At(5, 4), Clear)
	e.CancelSelection()

	// 複製（⌥）は元を残す
	e.BeginMoveSelection(true)
	e.MoveSelection(2, 0)
	e.EndMoveSelection()
	e.CommitSelection()
	eq(t, e.Image().At(0, 0), Black)
	eq(t, e.Image().At(2, 0), Black)
	eq(t, e.UndoLabel(), "複製")

	// マーク位置を動かすと確定して解除
	e.NudgeSelection(0, 1)
	e.SetMark(Pt(16, 16))
	eq(t, e.IsFloating(), false)
	eqSel(t, e, nil)
	eq(t, e.Image().At(2, 1), Black)
	eq(t, e.UndoLabel(), "移動")
}

// 浮かせている中身の反転・回転は浮かせたまま。ほかの操作は確定してからかける
func TestTransformFloating(t *testing.T) {
	e := makeEditor()
	e.SetTool(ToolSelect)
	e.Color = Black
	e.SetSelection(rp(2, 2, 3, 1))
	e.Apply(RegionOp{Kind: OpFill})
	pen(e, White, Pt(2, 2))
	e.SetSelection(rp(2, 2, 3, 1))
	e.NudgeSelection(0, 3)
	e.Apply(RegionOp{Kind: OpRotateCW})
	eq(t, e.IsFloating(), true)
	eqSel(t, e, rp(3, 4, 1, 3))
	eq(t, e.Image().At(3, 4), White, "右に回すと左端が上に")
	eq(t, e.Image().At(2, 5), Clear)
	e.Apply(RegionOp{Kind: OpClear})
	eq(t, e.IsFloating(), false)
	eq(t, e.Image().At(3, 4), Clear)
	eq(t, e.UndoLabel(), "消去")
	e.Undo()
	eq(t, e.UndoLabel(), "移動")
	eq(t, e.Image().At(3, 4), White)
}

// マーク範囲の操作は、選択範囲があればその範囲にかかる
func TestRegionOpsOnSelection(t *testing.T) {
	e := makeEditor()
	e.SetTool(ToolSelect)
	e.Color = Black
	e.SetSelection(rp(2, 2, 3, 1))
	e.Apply(RegionOp{Kind: OpFill})
	eq(t, e.Image().At(2, 2), Black)
	eq(t, e.Image().At(4, 2), Black)
	eq(t, e.Image().At(5, 2), Clear)
	eq(t, e.Image().At(0, 0), Clear)

	// 正方形でなくても回せる（中心を保つ）
	eq(t, e.CanRotate(), true)
	e.Apply(RegionOp{Kind: OpRotateCW})
	eqSel(t, e, rp(3, 1, 1, 3))
	eq(t, e.Image().At(2, 2), Clear)
	eq(t, e.Image().At(3, 1), Black)
	eq(t, e.Image().At(3, 3), Black)

	// 回すとマーク範囲からはみ出すなら中へ寄せ、収まらなければ回さない
	e.SetLupe(16, 8)
	e.SetSelection(rp(0, 0, 12, 2))
	eq(t, e.CanRotate(), false, "12×2 は 16×8 の中で回せない")
	e.SetLupe(16, 16)
	e.SetSelection(rp(0, 0, 4, 2))
	eq(t, e.CanRotate(), true)
	e.Apply(RegionOp{Kind: OpRotateCCW})
	eqSel(t, e, rp(1, 0, 2, 4))

	b := e.Cut(e.TargetRect())
	eq(t, b.W, 2)
	eq(t, e.Clipboard().H, 4)
	eq(t, e.UndoLabel(), "切り取り")
	eq(t, e.Image().At(1, 1), Clear)
}

// MARK: - アニメ・スナップ

func TestGridFrames(t *testing.T) {
	a := NewAnimDef("歩き", 24, 32)
	a.OriginX, a.Columns, a.Rows, a.Count = 48, 3, 2, 5
	f := a.ResolvedFrames()
	eq(t, len(f), 5)
	eq(t, f[1].X, 72)
	eq(t, f[3].X, 48)
	eq(t, f[3].Y, 32)
}

func TestSnap(t *testing.T) {
	m := DefaultMeta()
	m.Snap = SnapPixels(8)
	eq(t, m.Snapped(Pt(15, -1)), Pt(8, -8))
	m.Snap = SnapCell(1)
	m.CellWidth = 24
	eq(t, m.Snapped(Pt(50, 40)), Pt(48, 32))
	eq(t, m.SnappedDelta(Pt(13, -17)), Pt(24, -32))
	m.Snap = SnapCell(2)
	eq(t, m.Snapped(Pt(50, 40)), Pt(48, 32))
	eq(t, m.Snapped(Pt(37, 17)), Pt(36, 16))
	m.Snap = SnapCell(4)
	eq(t, m.SnapX(), 6)
	eq(t, m.SnapY(), 8)
}

func TestSnapCoding(t *testing.T) {
	for _, s := range SnapChoices {
		data, err := json.Marshal([]Snap{s})
		if err != nil {
			t.Fatal(err)
		}
		var back []Snap
		if err := json.Unmarshal(data, &back); err != nil {
			t.Fatal(err)
		}
		eq(t, back[0], s)
	}
	eq(t, DefaultMeta().Snap, SnapCell(2))
	// Swift 版の JSONEncoder は / を \/ と書く
	var s Snap
	_ = json.Unmarshal([]byte(`"cell\/4"`), &s)
	eq(t, s, SnapCell(4))
}

// MARK: - ファイル

func TestSaveLoadRoundTrip(t *testing.T) {
	img := NewBuffer(4, 3)
	img.Set(0, 0, RGBA{1, 2, 3, 255})
	img.Set(1, 0, RGBA{200, 100, 50, 128})
	meta := DefaultMeta()
	meta.CellWidth = 24
	c := RGB(9, 8, 7)
	meta.Slots[3] = &c
	a := NewAnimDef("a", 2, 2)
	a.Mode = AnimList
	a.Frames = []AnimFrame{{X: 1, Y: 2, Duration: 100}}
	meta.Anims = []AnimDef{a}
	meta.Maps = json.RawMessage(`[{"name":"村の広場","width":2,"height":1,"layers":[]}]`)
	dir := t.TempDir()
	path := filepath.Join(dir, "sheet.png")
	if err := SaveSheet(img, meta, path); err != nil {
		t.Fatal(err)
	}
	// 書くのは PNG と、名前が同じで拡張子が 1 段だけ違うサイドカー
	eq(t, filepath.Base(SidecarPath(path)), "sheet.nanodot")
	if names := dirNames(t, dir); !slices.Equal(names, []string{"sheet.nanodot", "sheet.png"}) {
		t.Errorf("files %v", names)
	}
	loaded, m, err := LoadSheet(path)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Equal(img) {
		t.Error("画像が一致しない")
	}
	eq(t, m.CellWidth, 24)
	eq(t, *m.Slots[3], RGB(9, 8, 7))
	eq(t, m.Anims[0].Frames[0].X, 1)
	eq(t, m.Anims[0].Mode, AnimList)
	var maps []map[string]any
	_ = json.Unmarshal(m.Maps, &maps)
	eq(t, maps[0]["name"].(string), "村の広場")
	// 上書き
	img.Set(2, 2, RGBA{7, 7, 7, 255})
	meta.CellWidth = 12
	if err := SaveSheet(img, meta, path); err != nil {
		t.Fatal(err)
	}
	again, m2, _ := LoadSheet(path)
	if !again.Equal(img) {
		t.Error("上書きした画像が一致しない")
	}
	eq(t, m2.CellWidth, 12)
	if names := dirNames(t, dir); !slices.Equal(names, []string{"sheet.nanodot", "sheet.png"}) {
		t.Errorf("files %v", names)
	}
}

func dirNames(t *testing.T, dir string) []string {
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range ents {
		out = append(out, e.Name())
	}
	slices.Sort(out)
	return out
}

// サイドカーがない・壊れている PNG は素の画像として開く
func TestPlainPNGAndBrokenSidecar(t *testing.T) {
	img := NewBuffer(3, 2)
	img.Set(1, 1, RGBA{10, 20, 30, 200})
	dir := t.TempDir()
	path := filepath.Join(dir, "p.png")
	data, _ := EncodePNG(img)
	_ = os.WriteFile(path, data, 0o644)
	plain, m, err := LoadSheet(path)
	if err != nil || !plain.Equal(img) || m != nil {
		t.Errorf("plain: %v %v", err, m)
	}
	_ = os.WriteFile(SidecarPath(path), []byte("こわれた"), 0o644)
	broken, m, _ := LoadSheet(path)
	if !broken.Equal(img) || m != nil {
		t.Error("broken sidecar")
	}
	if _, _, err := LoadSheet(filepath.Join(dir, "none.png")); err == nil {
		t.Error("ないファイルはエラー")
	}
}

// 古い名前（<名前>.nanodot.json）は読めるまま。新しい名前があればそちらを優先し、保存は新しい名前だけに書く
func TestLegacySidecar(t *testing.T) {
	img := NewBuffer(4, 4)
	img.Set(1, 1, RGBA{10, 20, 30, 255})
	dir := t.TempDir()
	png := filepath.Join(dir, "old.png")
	legacy := filepath.Join(dir, "old.nanodot.json")
	eq(t, LegacySidecarPath(png), legacy)
	data, _ := EncodePNG(img)
	_ = os.WriteFile(png, data, 0o644)
	old := DefaultMeta()
	old.CellWidth = 2
	js, _ := EncodeMeta(old)
	var obj map[string]any
	_ = json.Unmarshal(js, &obj)
	obj["engineExport"] = true
	legacyData, _ := json.Marshal(obj)
	_ = os.WriteFile(legacy, legacyData, 0o644)

	loaded, m, _ := LoadSheet(png)
	if !loaded.Equal(img) {
		t.Error("画像")
	}
	eq(t, m.CellWidth, 2)
	// 知らないキーは残して書き戻す
	eq(t, string(m.Extra["engineExport"]), "true")

	nm := m.Clone()
	nm.CellWidth = 3
	if err := SaveSheet(loaded, nm, png); err != nil {
		t.Fatal(err)
	}
	if names := dirNames(t, dir); !slices.Equal(names, []string{"old.nanodot", "old.nanodot.json", "old.png"}) {
		t.Errorf("files %v", names)
	}
	if b, _ := os.ReadFile(legacy); string(b) != string(legacyData) {
		t.Error("古いサイドカーは書き換えない")
	}
	_, m3, _ := LoadSheet(png)
	eq(t, m3.CellWidth, 3, "両方あれば新しい名前を優先")
	_ = os.Remove(SidecarPath(png))
	_, m4, _ := LoadSheet(png)
	eq(t, m4.CellWidth, 2, "新しいほうがなくなれば古い名前を読む")
}

// Swift 版が書いたサイドカー（prettyPrinted・sortedKeys、/ は \/）を読める
func TestReadSwiftSidecar(t *testing.T) {
	js := `{
  "anims" : [
    {
      "columns" : 3,
      "count" : 3,
      "frameHeight" : 32,
      "frameWidth" : 32,
      "frames" : [

      ],
      "interval" : 150,
      "mode" : "grid",
      "name" : "歩き",
      "originX" : 0,
      "originY" : 32,
      "rows" : 1
    }
  ],
  "annotations" : [
    {
      "col" : 1,
      "name" : "木",
      "passable" : false,
      "row" : 0,
      "z" : 0
    }
  ],
  "cellHeight" : 32,
  "cellWidth" : 32,
  "lupeHeight" : 64,
  "lupeWidth" : 64,
  "maps" : [

  ],
  "mark" : {
    "x" : 32,
    "y" : 0
  },
  "palette" : "ゲームボーイ",
  "showCellGrid" : true,
  "slots" : [
    "#ff0000ff",
    null
  ],
  "snap" : "cell\/2"
}`
	m, ok := DecodeMeta([]byte(js))
	if !ok {
		t.Fatal("読めない")
	}
	eq(t, m.Palette, "緑の濃淡", "古いパレット名は今の名前で読む")
	eq(t, m.Snap, SnapCell(2))
	eq(t, m.Mark, Pt(32, 0))
	eq(t, len(m.Slots), SlotCount)
	eq(t, *m.Slots[0], RGB(255, 0, 0))
	eq(t, m.Slots[1] == nil, true)
	eq(t, m.Anims[0].Name, "歩き")
	eq(t, m.Anims[0].OriginY, 32)
	// 書き戻しても注釈は残る
	out, _ := EncodeMeta(*m)
	back, _ := DecodeMeta(out)
	var anns []map[string]any
	_ = json.Unmarshal(back.Annotations, &anns)
	eq(t, anns[0]["name"].(string), "木")
	// Swift 版の AnimDef はすべてのキーが要る
	var obj struct {
		Anims []map[string]any `json:"anims"`
	}
	_ = json.Unmarshal(out, &obj)
	for _, k := range []string{"name", "mode", "frameWidth", "frameHeight", "originX", "originY", "columns", "rows", "count", "interval", "frames"} {
		if _, ok := obj.Anims[0][k]; !ok {
			t.Errorf("anim のキー %s がない", k)
		}
	}
}

func TestAnimExport(t *testing.T) {
	img := NewBuffer(8, 4)
	img.Fill(Rect{4, 0, 4, 4}, Black)
	a := NewAnimDef("a", 4, 4)
	a.Columns, a.Count = 2, 2
	frames := AnimFramesOf(a, img, 2)
	eq(t, len(frames), 2)
	eq(t, frames[0].Image.W, 8)
	d := t.TempDir()
	if err := WriteGIF(frames, filepath.Join(d, "a.gif")); err != nil {
		t.Fatal(err)
	}
	seq, err := WritePNGSequence(frames, d, "walk")
	if err != nil {
		t.Fatal(err)
	}
	eq(t, filepath.Base(seq[0]), "walk_000.png")
	eq(t, filepath.Base(seq[1]), "walk_001.png")
}

// MARK: - スロット

func cp(c RGBA) *RGBA { return &c }

func TestGradientRGB(t *testing.T) {
	s := make([]*RGBA, 8)
	s[1] = cp(RGB(0, 0, 0))
	s[5] = cp(RGB(200, 100, 40))
	g := SlotGradient(s, 5, 1, false)
	eq(t, *g[3], RGB(100, 50, 20))
	eq(t, *g[1], *s[1])
	eq(t, *g[5], *s[5])
	eq(t, g[6] == nil, true)
	// 端が空なら変えない
	g2 := SlotGradient(s, 1, 6, false)
	eq(t, g2[3] == nil, true)
}

func TestGradientHSLShortHue(t *testing.T) {
	// 赤(0°)→マゼンタ(300°) は 330° 付近を通る（緑側を回らない）
	mid := LerpHSL(RGB(255, 0, 0), RGB(255, 0, 255), 0.5)
	eq(t, mid.G, 0)
	if mid.R <= mid.B {
		t.Errorf("%v", mid)
	}
}

func TestHSLRoundTrip(t *testing.T) {
	for _, c := range []RGBA{RGB(12, 200, 99), RGB(255, 255, 255), RGB(0, 0, 0), RGB(128, 64, 200)} {
		eq(t, ToHSL(c).RGBA(255), c)
	}
}

func TestMoveAndReverse(t *testing.T) {
	a, b := cp(RGB(1, 1, 1)), cp(RGB(2, 2, 2))
	s := []*RGBA{a, nil, b}
	if !slices.Equal(SlotMove(s, 0, 1, false), []*RGBA{nil, a, b}) {
		t.Error("move")
	}
	if !slices.Equal(SlotMove(s, 0, 2, true), []*RGBA{a, nil, a}) {
		t.Error("copy")
	}
	if !slices.Equal(SlotReversed(s, 0, 2), []*RGBA{b, nil, a}) {
		t.Error("reverse")
	}
}
