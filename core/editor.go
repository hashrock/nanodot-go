package core

// Tool は描画ツール
type Tool int

const (
	ToolPen Tool = iota
	ToolEraser
	ToolFill
	ToolLine
	ToolRect
	ToolEllipse
	ToolSelect
)

// Tools はツールバーに並べる順
var Tools = []Tool{ToolPen, ToolEraser, ToolFill, ToolLine, ToolRect, ToolEllipse, ToolSelect}

func (t Tool) DisplayName() string {
	switch t {
	case ToolPen:
		return "ペン (B)"
	case ToolEraser:
		return "消しゴム (E)"
	case ToolFill:
		return "塗りつぶし (G)"
	case ToolLine:
		return "直線 (L)"
	case ToolRect:
		return "矩形 (R)"
	case ToolEllipse:
		return "楕円 (O)"
	case ToolSelect:
		return "選択 (M)"
	}
	return ""
}

// IsShape は直線・矩形・楕円か
func (t Tool) IsShape() bool { return t == ToolLine || t == ToolRect || t == ToolEllipse }

// PenSizes はペンと消しゴムの太さの選択肢
var PenSizes = []int{1, 3, 5, 7, 9, 11, 15, 21, 31, 45, 63}

// historyEntry は取り消しの 1 単位（変更範囲の差分だけを持つ）
type historyEntry struct {
	label string
	// rect が nil なら画像全体の置き換え
	rect       *Rect
	before     *Buffer
	after      *Buffer
	markBefore Point
	markAfter  Point
}

// floating は選択範囲の中身を持ち上げて浮かせている間の状態（確定かキャンセルまで）。
// base は持ち上げたあと（元の場所を消したあと）の画像、lifted は浮かせている中身
type floating struct {
	base      *Buffer
	lifted    *Buffer
	start     Rect
	current   Rect
	duplicate bool
	moved     bool
	// label は動かさずに反転・回転だけしたときの取り消しの名前
	label string
}

// Editor は 1 枚のシートの編集状態
type Editor struct {
	image *Buffer
	meta  SheetMeta
	// Revision は画素が確定するたびに増える（パレット集計などの再計算用）
	Revision int

	tool        Tool
	ShapeFilled bool
	// PenSize はペンと消しゴムの太さ（丸いペン先の直径。奇数）
	PenSize int
	Color   RGBA
	// StampActive はスタンプモード
	StampActive bool
	clipboard   *Buffer
	// selection は選択範囲（シートの座標。マーク範囲（作業範囲）の中に限る）
	selection *Rect

	FilePath string
	dirty    bool

	undoStack []historyEntry
	redoStack []historyEntry
	MaxUndo   int

	editSnapshot  *Buffer
	editMark      Point
	editDirty     Rect
	suppressDirty bool
	float         *floating
	dragOrigin    *Rect
	dragDuplicate bool

	// PixelVersion は画素が変わるたび（編集中も）に増える。表示用キャッシュのキー
	PixelVersion int
	// dirty は TakeDirty で取り出すまでに画素が変わった範囲（表示の差分更新用）。dirtyAll なら全体
	dirtyRect Rect
	dirtyAll  bool
	// OnPixelsChanged は画素が変わるたびに呼ばれる
	OnPixelsChanged func()
}

// NewEditor は透明なシートの編集を始める
func NewEditor(w, h int) *Editor {
	return &Editor{image: NewBuffer(w, h), meta: DefaultMeta(), PenSize: 1, Color: Black, MaxUndo: 60, dirtyAll: true}
}

// Image は今の画像（書き換えないこと）
func (e *Editor) Image() *Buffer { return e.image }

// Meta は今の設定（スライスは書き換えないこと。変えるときは UpdateMeta）
func (e *Editor) Meta() SheetMeta { return e.meta }

func (e *Editor) IsDirty() bool { return e.dirty }

// Clipboard は内部のクリップボード
func (e *Editor) Clipboard() *Buffer { return e.clipboard }

// Selection は選択範囲（なければ nil）
func (e *Editor) Selection() *Rect {
	if e.selection == nil {
		return nil
	}
	s := *e.selection
	return &s
}

func (e *Editor) Tool() Tool { return e.tool }

// SetTool はツールを変える。選択範囲は選択のツールの間だけ持つ（浮かせた中身は確定する）
func (e *Editor) SetTool(t Tool) {
	e.tool = t
	if t != ToolSelect {
		e.CommitSelection()
		e.selection = nil
	}
}

// setMeta は設定を置き換える。マーク位置・ルーペ・スナップは表示状態なので、変えても未保存扱いにしない
func (e *Editor) setMeta(m SheetMeta) {
	old := e.meta
	e.meta = m
	if !e.suppressDirty && !m.DocumentEqual(old) {
		e.dirty = true
	}
	// 選択範囲はマーク範囲の中に限るので、マーク範囲が変わったら（浮かせた中身は確定して）解除する
	if e.selection != nil && (m.Mark != old.Mark || m.LupeWidth != old.LupeWidth || m.LupeHeight != old.LupeHeight) {
		e.CommitSelection()
		e.selection = nil
	}
}

// UpdateMeta は設定を書き換える（fn には写しを渡す）
func (e *Editor) UpdateMeta(fn func(m *SheetMeta)) {
	m := e.meta.Clone()
	fn(&m)
	e.setMeta(m)
}

func (e *Editor) assignMark(p Point) {
	m := e.meta
	m.Mark = p
	e.setMeta(m)
}

// MARK: - ドキュメント

// NewDocument は新しいシートにする（スロットは引き継ぐ）
func (e *Editor) NewDocument(w, h, cellW, cellH int) {
	m := DefaultMeta()
	m.CellWidth, m.CellHeight = max(1, cellW), max(1, cellH)
	m.LupeWidth, m.LupeHeight = m.CellWidth, m.CellHeight
	m.Slots = append([]*RGBA(nil), e.meta.Slots...)
	e.Load(NewBuffer(w, h), m, "")
}

// Load は画像と設定を読み込んだ状態にする
func (e *Editor) Load(img *Buffer, m SheetMeta, path string) {
	e.image = img
	e.suppressDirty = true
	e.selection = nil
	e.float = nil
	e.editSnapshot = nil
	e.setMeta(m)
	e.suppressDirty = false
	e.clampMark()
	e.FilePath = path
	e.undoStack, e.redoStack = nil, nil
	e.editSnapshot = nil
	e.dragOrigin = nil
	e.StampActive = false
	e.dirty = false
	e.pixelsChanged()
	e.Revision++
}

// MarkSaved は保存したことにする
func (e *Editor) MarkSaved(path string) {
	e.FilePath = path
	e.dirty = false
}

// MARK: - マーク位置

func (e *Editor) MarkRect() Rect {
	return Rect{e.meta.Mark.X, e.meta.Mark.Y, e.meta.LupeWidth, e.meta.LupeHeight}
}

// WorkRect は描画できる範囲（マーク範囲とシートの共通部分）
func (e *Editor) WorkRect() Rect { return e.MarkRect().Intersect(e.image.Bounds()) }

func (e *Editor) SetMark(p Point) { e.assignMark(e.ClampedMark(p)) }

// ClampedMark はマーク範囲がなるべくシートからはみ出さないよう制限
func (e *Editor) ClampedMark(p Point) Point {
	mx, my := max(0, e.image.W-e.meta.LupeWidth), max(0, e.image.H-e.meta.LupeHeight)
	return Point{min(max(0, p.X), mx), min(max(0, p.Y), my)}
}

func (e *Editor) clampMark() {
	if c := e.ClampedMark(e.meta.Mark); c != e.meta.Mark {
		e.assignMark(c)
	}
}

// MoveMark はスナップ単位で動かす（dx・dy はスナップ単位の個数）
func (e *Editor) MoveMark(dx, dy int) {
	e.SetMark(Point{e.meta.Mark.X + dx*e.meta.SnapX(), e.meta.Mark.Y + dy*e.meta.SnapY()})
}

// SetLupe はルーペサイズを変える
func (e *Editor) SetLupe(w, h int) {
	m := e.meta
	m.LupeWidth = max(1, min(w, 1024))
	m.LupeHeight = max(1, min(h, 1024))
	e.setMeta(m)
	e.clampMark()
}

// ZoomLupe はルーペサイズを 1/2（拡大）か 2 倍（縮小）にする。anchor のドットが画面上でなるべく動かないようにマーク位置を合わせる
func (e *Editor) ZoomLupe(zoomIn bool, anchor Point) {
	m := e.meta
	if zoomIn {
		if m.LupeWidth <= 1 && m.LupeHeight <= 1 {
			return
		}
	} else if m.LupeWidth >= e.image.W && m.LupeHeight >= e.image.H {
		return
	}
	nw, nh := m.LupeWidth*2, m.LupeHeight*2
	if zoomIn {
		nw, nh = max(1, m.LupeWidth/2), max(1, m.LupeHeight/2)
	}
	fx := min(1, max(0, float64(anchor.X-m.Mark.X)/float64(m.LupeWidth)))
	fy := min(1, max(0, float64(anchor.Y-m.Mark.Y)/float64(m.LupeHeight)))
	x := anchor.X - int(roundHalfAway(fx*float64(nw)))
	y := anchor.Y - int(roundHalfAway(fy*float64(nh)))
	e.SetLupe(nw, nh)
	// ルーペがスナップ単位以上ならマーク位置もスナップに合わせる
	snap := func(v, u, size int) int {
		if size >= u {
			return int(roundHalfAway(float64(v)/float64(u))) * u
		}
		return v
	}
	x = snap(x, m.SnapX(), e.meta.LupeWidth)
	y = snap(y, m.SnapY(), e.meta.LupeHeight)
	e.SetMark(Point{x, y})
}

func roundHalfAway(v float64) float64 {
	if v < 0 {
		return -float64(int(-v + 0.5))
	}
	return float64(int(v + 0.5))
}

// MARK: - 編集の開始と確定

// IsEditing は描いている・動かしている途中か（中身を浮かせて確定を待っている間は含めない）
func (e *Editor) IsEditing() bool { return e.editSnapshot != nil && e.float == nil }

// IsFloating は選択範囲の中身を浮かせている（確定かキャンセルを待っている）か
func (e *Editor) IsFloating() bool { return e.float != nil }

// BeginEdit は編集を始める。浮かせた中身があれば先に確定する
func (e *Editor) BeginEdit() {
	e.CommitSelection()
	e.beginEditRaw()
}

func (e *Editor) beginEditRaw() {
	if e.editSnapshot != nil {
		return
	}
	e.editSnapshot = e.image.Clone()
	e.editMark = e.meta.Mark
	e.editDirty = Rect{}
}

// EndEdit は編集を確定して履歴に積む
func (e *Editor) EndEdit(label string) {
	snap := e.editSnapshot
	if snap == nil {
		return
	}
	e.editSnapshot = nil
	e.float = nil
	e.dragOrigin = nil
	var r Rect
	if !e.editDirty.IsEmpty() {
		d := e.editDirty
		r = e.image.DiffBounds(snap, &d)
	}
	if r.IsEmpty() && e.editMark == e.meta.Mark {
		return
	}
	if r.IsEmpty() {
		// 画素の変化はなくマーク位置だけ動いた（入れ替え先が同じ内容など）
		e.push(historyEntry{label: label, rect: &Rect{}, before: NewBuffer(0, 0), after: NewBuffer(0, 0), markBefore: e.editMark, markAfter: e.meta.Mark})
	} else {
		e.push(historyEntry{label: label, rect: &r, before: snap.Copy(r), after: e.image.Copy(r), markBefore: e.editMark, markAfter: e.meta.Mark})
	}
	e.Revision++
}

// CancelEdit は編集を取り消して元に戻す
func (e *Editor) CancelEdit() {
	snap := e.editSnapshot
	if snap == nil {
		return
	}
	e.editSnapshot = nil
	f := e.float
	e.float = nil
	e.dragOrigin = nil
	e.image = snap
	e.assignMark(e.editMark)
	if f != nil {
		s := f.start
		e.selection = &s
	}
	e.pixelsChanged()
}

func (e *Editor) push(h historyEntry) {
	e.undoStack = append(e.undoStack, h)
	if n := len(e.undoStack) - e.MaxUndo; e.MaxUndo > 0 && n > 0 {
		e.undoStack = append([]historyEntry(nil), e.undoStack[n:]...)
	}
	e.redoStack = nil
	e.dirty = true
}

func (e *Editor) CanUndo() bool { return len(e.undoStack) > 0 }
func (e *Editor) CanRedo() bool { return len(e.redoStack) > 0 }

// UndoLabel は次に取り消す操作の名前（なければ ""）
func (e *Editor) UndoLabel() string {
	if len(e.undoStack) == 0 {
		return ""
	}
	return e.undoStack[len(e.undoStack)-1].label
}

func (e *Editor) RedoLabel() string {
	if len(e.redoStack) == 0 {
		return ""
	}
	return e.redoStack[len(e.redoStack)-1].label
}

// edit は 1 回で完結する編集
func (e *Editor) edit(label string, body func()) {
	e.CommitSelection()
	nested := e.editSnapshot != nil
	if !nested {
		e.BeginEdit()
	}
	body()
	if !nested {
		e.EndEdit(label)
	}
}

func (e *Editor) touched(r Rect) {
	if r.IsEmpty() {
		return
	}
	e.editDirty = e.editDirty.Union(r)
	e.pixelsChangedIn(r)
}

// pixelsChanged は画像全体が変わった（差し替えた）とき
func (e *Editor) pixelsChanged() {
	e.dirtyAll = true
	e.notifyPixels()
}

// pixelsChangedIn は r の中の画素が変わったとき
func (e *Editor) pixelsChangedIn(r Rect) {
	e.dirtyRect = e.dirtyRect.Union(r.Intersect(e.image.Bounds()))
	e.notifyPixels()
}

// TakeDirty は前に呼んでから画素が変わった範囲を返して空にする。
// 画像を差し替えた（読み込み・サイズ変更・キャンセルなど）ときは全体を返す
func (e *Editor) TakeDirty() Rect {
	r := e.dirtyRect
	if e.dirtyAll {
		r = e.image.Bounds()
	}
	e.dirtyRect, e.dirtyAll = Rect{}, false
	return r
}

func (e *Editor) notifyPixels() {
	e.PixelVersion++
	if e.OnPixelsChanged != nil {
		e.OnPixelsChanged()
	}
}

// MARK: - 履歴

func (e *Editor) Undo() {
	// 浮かせている間の取り消しは、キャンセル（持ち上げる前に戻す）
	if e.float != nil {
		e.CancelSelection()
		return
	}
	if e.editSnapshot != nil || len(e.undoStack) == 0 {
		return
	}
	h := e.undoStack[len(e.undoStack)-1]
	e.undoStack = e.undoStack[:len(e.undoStack)-1]
	e.applyHistory(h, false)
	e.redoStack = append(e.redoStack, h)
}

func (e *Editor) Redo() {
	if e.editSnapshot != nil || len(e.redoStack) == 0 {
		return
	}
	h := e.redoStack[len(e.redoStack)-1]
	e.redoStack = e.redoStack[:len(e.redoStack)-1]
	e.applyHistory(h, true)
	e.undoStack = append(e.undoStack, h)
}

func (e *Editor) applyHistory(h historyEntry, forward bool) {
	buf, mark := h.before, h.markBefore
	if forward {
		buf, mark = h.after, h.markAfter
	}
	if h.rect != nil {
		if !h.rect.IsEmpty() {
			e.pixelsChangedIn(e.image.Paste(buf, h.rect.Origin(), false, nil))
		}
	} else {
		e.image = buf.Clone()
		e.pixelsChanged()
	}
	e.assignMark(mark)
	e.clampMark()
	// 戻した画素と選択範囲が食い違わないよう、取り消し・やり直しでは選択を解除する
	e.selection = nil
	e.dirty = true
	e.Revision++
}

// MARK: - 描画

// Plot は作業範囲内に点を打つ（BeginEdit 〜 EndEdit の間で呼ぶ）。clip が nil ならマーク範囲（作業範囲）に限る
func (e *Editor) Plot(pts []Point, c RGBA, clip *Rect) {
	area := e.WorkRect()
	if clip != nil {
		area = *clip
	}
	area = area.Intersect(e.image.Bounds())
	c = c.Normalized()
	var r Rect
	for _, p := range pts {
		if area.Contains(p) && e.image.Pix[p.Y*e.image.W+p.X] != c {
			e.image.Pix[p.Y*e.image.W+p.X] = c
			r = r.UnionPoint(p)
		}
	}
	e.touched(r)
}

// BrushOffsets は直径 size の丸いペン先の形（中心からのずれ）
func BrushOffsets(size int) []Point {
	r := max(0, size/2)
	// 半径ちょうどだと上下左右だけ角が出て見えるので、少しふくらませる（3 は十字、5 は角を落とした四角）
	limit := 2*r*r + r
	var out []Point
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			if 2*(dx*dx+dy*dy) <= limit {
				out = append(out, Point{dx, dy})
			}
		}
	}
	return out
}

// PlotSized は点の並びに沿って、直径 size の丸いペン先で塗る
func (e *Editor) PlotSized(pts []Point, c RGBA, size int, clip *Rect) {
	if size <= 1 {
		e.Plot(pts, c, clip)
		return
	}
	area := e.WorkRect()
	if clip != nil {
		area = *clip
	}
	area = area.Intersect(e.image.Bounds())
	offsets := BrushOffsets(size)
	rad := size / 2
	c = c.Normalized()
	var r Rect
	for _, p := range pts {
		b := Rect{p.X - rad, p.Y - rad, rad*2 + 1, rad*2 + 1}.Intersect(area)
		if b.IsEmpty() {
			continue
		}
		for _, o := range offsets {
			q := Point{p.X + o.X, p.Y + o.Y}
			if b.Contains(q) {
				e.image.Pix[q.Y*e.image.W+q.X] = c
			}
		}
		r = r.Union(b)
	}
	e.touched(r)
}

// ShapePoints は図形の点
func ShapePoints(t Tool, a, b Point, filled bool) []Point {
	switch t {
	case ToolRect:
		return RectPoints(a, b, filled)
	case ToolEllipse:
		return EllipsePoints(a, b, filled)
	default:
		return Line(a, b)
	}
}

// DrawShape は図形を描く（1 回の取り消し単位）
func (e *Editor) DrawShape(t Tool, a, b Point, filled bool, c RGBA) {
	label := "楕円"
	switch t {
	case ToolLine:
		label = "直線"
	case ToolRect:
		label = "矩形"
	}
	e.edit(label, func() { e.Plot(ShapePoints(t, a, b, filled), c, nil) })
}

// FloodFill は 4 近傍で同じ色の領域を塗る（作業範囲内）
func (e *Editor) FloodFill(p Point, c RGBA) {
	area := e.WorkRect().Intersect(e.image.Bounds())
	if !area.Contains(p) || e.image.At(p.X, p.Y) == c.Normalized() {
		return
	}
	e.edit("塗りつぶし", func() { e.Plot(FloodRegion(e.image, p, area), c, &area) })
}

// Pick はスポイト
func (e *Editor) Pick(p Point) {
	if e.image.Contains(p.X, p.Y) {
		e.Color = e.image.At(p.X, p.Y)
	}
}

// MARK: - クリップボードとスタンプ

func (e *Editor) SetClipboard(b *Buffer) {
	if b == nil || b.W <= 0 || b.H <= 0 {
		return
	}
	e.clipboard = b
}

// Copy は範囲をコピー（シート外は切り詰める）
func (e *Editor) Copy(r Rect) *Buffer {
	c := r.Intersect(e.image.Bounds())
	if c.IsEmpty() {
		return nil
	}
	b := e.image.Copy(c)
	e.clipboard = b
	return b
}

// Stamp はクリップボードを貼る。clipToWork ならマーク範囲の外には書かない
func (e *Editor) Stamp(p Point, overwrite, clipToWork bool) {
	e.StampAlong([]Point{p}, overwrite, clipToWork)
}

// StampAlong は点の並びに沿ってスタンプを続けて押す。
// BeginEdit 〜 EndEdit の間で呼べば、ドラッグ全体が 1 回の取り消し単位になる
func (e *Editor) StampAlong(pts []Point, overwrite, clipToWork bool) {
	b := e.clipboard
	if b == nil || len(pts) == 0 {
		return
	}
	e.edit("スタンプ", func() {
		var clip *Rect
		if clipToWork {
			w := e.WorkRect()
			clip = &w
		}
		var r Rect
		for _, p := range pts {
			r = r.Union(e.image.Paste(b, p, !overwrite, clip))
		}
		e.touched(r)
	})
}

// SwapMarkRegion はマーク範囲の内容を移動先と入れ替え、マーク位置も移動先へ
func (e *Editor) SwapMarkRegion(dest Point) {
	a := e.MarkRect().Intersect(e.image.Bounds())
	dest = e.ClampedMark(dest)
	if a.IsEmpty() || dest == e.meta.Mark {
		return
	}
	b := Rect{dest.X + (a.X - e.meta.Mark.X), dest.Y + (a.Y - e.meta.Mark.Y), a.W, a.H}
	e.edit("入れ替え", func() {
		bufA, bufB := e.image.Copy(a), e.image.Copy(b)
		e.image.Paste(bufB, a.Origin(), false, nil)
		e.image.Paste(bufA, b.Origin(), false, nil)
		e.assignMark(dest)
		e.touched(a.Union(b).Intersect(e.image.Bounds()))
	})
}

// MARK: - マーク範囲の操作

// RegionOp はマーク範囲（選択範囲があればその範囲）へのワンクリック操作
type RegionOp struct {
	Kind   RegionOpKind
	DX, DY int
}

type RegionOpKind int

const (
	OpFlipH RegionOpKind = iota
	OpFlipV
	OpRotateCW
	OpRotateCCW
	OpShift
	OpClear
	OpFill
)

// CanRotate は 90° 回転できるか。選択範囲があればその範囲（回したあとがマーク範囲に収まるとき）、なければマーク範囲（正方形のとき）
func (e *Editor) CanRotate() bool {
	if e.selection != nil {
		_, ok := e.rotatedSelectionRect(*e.selection)
		return ok
	}
	return e.meta.LupeWidth == e.meta.LupeHeight
}

// rotatedSelectionRect は選択範囲を回したあとの範囲。中心を保ち、マーク範囲からはみ出すなら中へ寄せる
func (e *Editor) rotatedSelectionRect(s Rect) (Rect, bool) {
	if s.W == s.H {
		return s, true
	}
	work := e.WorkRect()
	if s.H > work.W || s.W > work.H {
		return Rect{}, false
	}
	x, y := s.X+(s.W-s.H)/2, s.Y+(s.H-s.W)/2
	x = min(max(x, work.X), work.MaxX()-s.H)
	y = min(max(y, work.Y), work.MaxY()-s.W)
	return Rect{x, y, s.H, s.W}, true
}

// TargetRect は操作をかける範囲（選択範囲があればそれ、なければマーク範囲）
func (e *Editor) TargetRect() Rect {
	if e.selection != nil {
		return *e.selection
	}
	return e.MarkRect()
}

// Apply はマーク範囲の操作をかける
func (e *Editor) Apply(op RegionOp) {
	// 浮かせている中身の反転・回転は、浮かせたまま中身にかける（ほかの操作は確定してから）
	if e.float != nil {
		switch op.Kind {
		case OpFlipH, OpFlipV, OpRotateCW, OpRotateCCW:
			e.transformFloating(op)
			return
		}
	}
	if s := e.selection; s != nil && s.W != s.H {
		switch op.Kind {
		case OpRotateCW:
			e.rotateSelection(*s, true)
			return
		case OpRotateCCW:
			e.rotateSelection(*s, false)
			return
		}
	}
	r := e.TargetRect()
	src := e.image.Copy(r)
	var out *Buffer
	var label string
	switch op.Kind {
	case OpFlipH:
		out, label = src.FlippedH(), "左右反転"
	case OpFlipV:
		out, label = src.FlippedV(), "上下反転"
	case OpRotateCW:
		if !e.CanRotate() {
			return
		}
		out, label = src.RotatedCW(), "右回転"
	case OpRotateCCW:
		if !e.CanRotate() {
			return
		}
		out, label = src.RotatedCCW(), "左回転"
	case OpShift:
		out, label = src.Shifted(op.DX, op.DY), "シフト"
	case OpClear:
		out, label = NewBuffer(r.W, r.H), "消去"
	case OpFill:
		out, label = NewBuffer(r.W, r.H, e.Color), "塗りつぶし"
	default:
		return
	}
	e.edit(label, func() { e.touched(e.image.Paste(out, r.Origin(), false, nil)) })
}

// rotateSelection は正方形でない選択範囲を回す（範囲の形が変わるので、元の範囲を消してから置く）
func (e *Editor) rotateSelection(s Rect, clockwise bool) {
	nr, ok := e.rotatedSelectionRect(s)
	if !ok {
		return
	}
	src := e.image.Copy(s)
	out, label := src.RotatedCCW(), "左回転"
	if clockwise {
		out, label = src.RotatedCW(), "右回転"
	}
	e.edit(label, func() {
		r := e.image.Paste(NewBuffer(s.W, s.H), s.Origin(), false, nil)
		r = r.Union(e.image.Paste(out, nr.Origin(), false, nil))
		e.touched(r)
	})
	e.selection = &nr
}

// MARK: - 選択範囲

// SetSelection は選択範囲を決める（マーク範囲の中に切り詰める。空なら解除）。浮かせた中身があれば先に確定する
func (e *Editor) SetSelection(r *Rect) {
	e.CommitSelection()
	if r == nil {
		e.selection = nil
		return
	}
	c := r.Intersect(e.WorkRect())
	if c.IsEmpty() {
		e.selection = nil
	} else {
		e.selection = &c
	}
}

// lift は選択範囲の中身を持ち上げて浮かせる（元の場所は透明になる。duplicate なら元を残す）
func (e *Editor) lift(duplicate bool) {
	s := e.selection
	if s == nil || e.float != nil || e.editSnapshot != nil {
		return
	}
	e.beginEditRaw()
	lifted := e.image.Copy(*s)
	if !duplicate {
		e.touched(e.image.Paste(NewBuffer(s.W, s.H), s.Origin(), false, nil))
	}
	e.float = &floating{base: e.image.Clone(), lifted: lifted, start: *s, current: *s, duplicate: duplicate}
}

// place は浮かせた中身を r に置き直す
func (e *Editor) place(out *Buffer, r Rect) {
	f := e.float
	if f == nil {
		return
	}
	e.image.Paste(f.base.Copy(f.current), f.current.Origin(), false, nil)
	e.image.Paste(out, r.Origin(), false, nil)
	e.touched(f.current.Union(r))
	f.lifted = out
	f.current = r
	e.selection = &r
}

// BeginMoveSelection はドラッグで動かし始める。中身は動かしたときに持ち上げる（duplicate なら元を残す。すでに浮かせていれば効かない）。
// MoveSelection で動かし、EndMoveSelection でドラッグを終える。中身は CommitSelection で確定するまで浮かせたまま
func (e *Editor) BeginMoveSelection(duplicate bool) {
	if e.selection == nil || (e.editSnapshot != nil && e.float == nil) {
		return
	}
	o := *e.selection
	e.dragOrigin = &o
	e.dragDuplicate = duplicate
}

// MoveSelection はドラッグを始めた位置からのずれ（ドット）で動かす。選択範囲がマーク範囲からはみ出さないように止める
func (e *Editor) MoveSelection(dx, dy int) {
	o := e.dragOrigin
	if o == nil {
		return
	}
	if e.float == nil {
		if dx == 0 && dy == 0 {
			return
		}
		e.lift(e.dragDuplicate)
	}
	f := e.float
	if f == nil {
		return
	}
	work := e.WorkRect()
	x := min(max(o.X+dx, work.X), work.MaxX()-o.W)
	y := min(max(o.Y+dy, work.Y), work.MaxY()-o.H)
	r := Rect{x, y, o.W, o.H}
	if r == f.current {
		return
	}
	f.moved = true
	e.place(f.lifted, r)
}

// EndMoveSelection はドラッグを終える（中身は浮かせたまま）
func (e *Editor) EndMoveSelection() { e.dragOrigin = nil }

// CancelMoveSelection はドラッグをやめて、ドラッグを始めた位置に戻す（それより前に動かした分は浮かせたまま）
func (e *Editor) CancelMoveSelection() {
	o := e.dragOrigin
	if o == nil {
		return
	}
	if f := e.float; f != nil && f.current != *o {
		e.place(f.lifted, *o)
	}
	e.dragOrigin = nil
}

// CommitSelection は浮かせた中身を置いて確定する（1 回の取り消し単位）
func (e *Editor) CommitSelection() {
	f := e.float
	if f == nil {
		return
	}
	r := f.current
	label := "移動"
	if f.moved {
		if f.duplicate {
			label = "複製"
		}
	} else if f.label != "" {
		label = f.label
	}
	e.EndEdit(label)
	e.selection = &r
}

// CancelSelection は浮かせた中身を捨てて、持ち上げる前に戻す（選択範囲も元の位置に）
func (e *Editor) CancelSelection() {
	if e.float == nil {
		return
	}
	e.CancelEdit()
}

// transformFloating は浮かせた中身を反転・回転する（浮かせたまま）
func (e *Editor) transformFloating(op RegionOp) {
	f := e.float
	if f == nil {
		return
	}
	r := f.current
	var out *Buffer
	var label string
	switch op.Kind {
	case OpFlipH:
		out, label = f.lifted.FlippedH(), "左右反転"
	case OpFlipV:
		out, label = f.lifted.FlippedV(), "上下反転"
	case OpRotateCW, OpRotateCCW:
		nr, ok := e.rotatedSelectionRect(f.current)
		if !ok {
			return
		}
		r = nr
		if op.Kind == OpRotateCW {
			out, label = f.lifted.RotatedCW(), "右回転"
		} else {
			out, label = f.lifted.RotatedCCW(), "左回転"
		}
	default:
		return
	}
	if f.label == "" || f.label == label {
		f.label = label
	} else {
		f.label = "変形"
	}
	e.place(out, r)
}

// NudgeSelection は選択範囲の中身を動かす（矢印キー）。中身は浮かせたまま
func (e *Editor) NudgeSelection(dx, dy int) {
	if e.selection == nil || (e.editSnapshot != nil && e.float == nil) {
		return
	}
	o := *e.selection
	e.dragOrigin = &o
	e.dragDuplicate = false
	e.MoveSelection(dx, dy)
	e.dragOrigin = nil
}

// Cut は範囲をコピーしてから消す
func (e *Editor) Cut(r Rect) *Buffer {
	b := e.Copy(r)
	if b == nil {
		return nil
	}
	c := r.Intersect(e.image.Bounds())
	e.edit("切り取り", func() { e.touched(e.image.Paste(NewBuffer(c.W, c.H), c.Origin(), false, nil)) })
	return b
}

// MARK: - 色

// ColorCount は色と画素数
type ColorCount struct {
	Color RGBA
	Count int
}

// ColorStats は使っている色と画素数（透明を含む）。色相・明度の順
func (e *Editor) ColorStats() []ColorCount {
	counts := map[RGBA]int{}
	for _, p := range e.image.Pix {
		counts[p]++
	}
	out := make([]ColorCount, 0, len(counts))
	for c, n := range counts {
		out = append(out, ColorCount{c, n})
	}
	less := func(a, b [3]int) bool {
		for i := range 3 {
			if a[i] != b[i] {
				return a[i] < b[i]
			}
		}
		return false
	}
	// 挿入ソート（色数は少ない）
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && less(out[j].Color.SortKey(), out[j-1].Color.SortKey()); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// ReplaceColor は色を置き換える（inMarkOnly ならマーク範囲だけ）
func (e *Editor) ReplaceColor(from, to RGBA, inMarkOnly bool) {
	area := e.image.Bounds()
	if inMarkOnly {
		area = e.WorkRect()
	}
	from, to = from.Normalized(), to.Normalized()
	if from == to || area.IsEmpty() {
		return
	}
	e.edit("色の置換", func() {
		var r Rect
		for y := area.Y; y < area.MaxY(); y++ {
			for x := area.X; x < area.MaxX(); x++ {
				if e.image.Pix[y*e.image.W+x] == from {
					e.image.Pix[y*e.image.W+x] = to
					r = r.UnionPoint(Point{x, y})
				}
			}
		}
		e.touched(r)
	})
}

// MARK: - キャンバス

// ResizeSheet は左上を基準にシートの大きさを変える
func (e *Editor) ResizeSheet(w, h int) {
	if w <= 0 || h <= 0 || (w == e.image.W && h == e.image.H) {
		return
	}
	e.CommitSelection()
	before := e.image
	markBefore := e.meta.Mark
	e.selection = nil
	out := NewBuffer(w, h)
	out.Paste(e.image, Point{}, false, nil)
	e.image = out
	e.clampMark()
	e.push(historyEntry{label: "シートサイズ", before: before.Clone(), after: out.Clone(), markBefore: markBefore, markAfter: e.meta.Mark})
	e.pixelsChanged()
	e.Revision++
}
