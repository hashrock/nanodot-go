package core

import "strconv"

// MapTool はマップの仮組みのツール
type MapTool int

const (
	MapPen MapTool = iota
	MapEraser
	MapFill
)

var MapTools = []MapTool{MapPen, MapEraser, MapFill}

// Label は表示名（日本語。表示のときに訳す）
func (t MapTool) Label() string {
	switch t {
	case MapEraser:
		return "消しゴム"
	case MapFill:
		return "塗りつぶし"
	}
	return "ペン"
}

type mapHistory struct {
	id int64
	m  TileMapDef
}

// MapSession はマップの仮組みの編集状態。マップそのものは Editor の設定（サイドカーの maps）にあり、
// ここに持つのは選択・ツール・ブラシと、マップごとの取り消し履歴（シートの取り消しとは別）
type MapSession struct {
	ed *Editor

	SelectedID int64
	Layer      int
	Tool       MapTool
	// BrushOverride はマップで拾ったブラシ（右クリック・右ドラッグ）。nil ならマーク範囲のセル
	BrushOverride *MapBrush
	MaxUndo       int

	undo, redo []mapHistory
	// LayerName は新しいレイヤーの名前（表示言語で決める）
	LayerName func(n int) string
}

func NewMapSession(ed *Editor) *MapSession {
	s := &MapSession{ed: ed, MaxUndo: 100, LayerName: func(n int) string { return "レイヤー " + strconv.Itoa(n) }}
	s.SheetReplaced()
	return s
}

// Index は選んでいるマップの番号（なければ -1）
func (s *MapSession) Index() int {
	for i, m := range s.ed.meta.Maps {
		if m.ID == s.SelectedID {
			return i
		}
	}
	return -1
}

// Map は選んでいるマップ（なければ nil。書き換えないこと）
func (s *MapSession) Map() *TileMapDef {
	if i := s.Index(); i >= 0 {
		return &s.ed.meta.Maps[i]
	}
	return nil
}

func (s *MapSession) firstID() int64 {
	if len(s.ed.meta.Maps) > 0 {
		return s.ed.meta.Maps[0].ID
	}
	return 0
}

// SheetReplaced はシートを開き直した・新規にしたとき: 最初のマップを選び、履歴を捨てる
func (s *MapSession) SheetReplaced() {
	s.SelectedID = s.firstID()
	s.Layer = 0
	s.BrushOverride = nil
	s.ResetHistory()
}

// EnsureSelection は選んでいるマップがなくなっていたら最初のマップを選び直す
func (s *MapSession) EnsureSelection() {
	if s.Index() < 0 {
		s.SelectedID = s.firstID()
	}
	if m := s.Map(); m != nil {
		s.Layer = min(max(0, s.Layer), len(m.Layers)-1)
	}
}

func (s *MapSession) Select(id int64) {
	s.SelectedID = id
	s.Layer = 0
}

// SheetColumns はシートの列数（セル番号の計算に使う）
func (s *MapSession) SheetColumns() int { return s.ed.meta.Columns(s.ed.image.W) }

func (s *MapSession) MarkBrush() MapBrush { return s.ed.meta.MarkBrush(s.ed.image.W, s.ed.image.H) }

func (s *MapSession) Brush() MapBrush {
	if s.BrushOverride != nil {
		return *s.BrushOverride
	}
	return s.MarkBrush()
}

// PickTile はタイルを 1 枚拾う（拾ったら消しゴムはペンに戻す）
func (s *MapSession) PickTile(p Point) {
	m := s.Map()
	if m == nil {
		return
	}
	b := SingleBrush(m.Tile(s.Layer, p.X, p.Y))
	s.BrushOverride = &b
	if s.Tool == MapEraser {
		s.Tool = MapPen
	}
}

// PickRange は範囲のタイルを拾う
func (s *MapSession) PickRange(a, b Point) {
	m := s.Map()
	if m == nil {
		return
	}
	r := RectCorner(a, b).Intersect(Rect{0, 0, m.Width, m.Height})
	if !r.IsEmpty() {
		br := m.Brush(s.Layer, r)
		s.BrushOverride = &br
	}
	if s.Tool == MapEraser {
		s.Tool = MapPen
	}
}

// BeginEdit は取り消し点を記録する（ドラッグ 1 回につき 1 回）
func (s *MapSession) BeginEdit() {
	m := s.Map()
	if m == nil {
		return
	}
	s.undo = append(s.undo, mapHistory{m.ID, m.Clone()})
	if len(s.undo) > s.MaxUndo {
		s.undo = s.undo[1:]
	}
	s.redo = nil
}

// Mutate は選んでいるマップを書き換える
func (s *MapSession) Mutate(fn func(m *TileMapDef)) {
	i := s.Index()
	if i < 0 {
		return
	}
	s.ed.UpdateMeta(func(meta *SheetMeta) { fn(&meta.Maps[i]) })
}

// Apply はツールで p に置く（ペン・消しゴムはブラシを左上に、塗りつぶしはブラシの左上のタイルで）
func (s *MapSession) Apply(p Point) {
	l, b := s.Layer, s.Brush()
	switch s.Tool {
	case MapPen:
		s.Mutate(func(m *TileMapDef) { m.Stamp(l, p.X, p.Y, b, false) })
	case MapEraser:
		s.Mutate(func(m *TileMapDef) { m.Stamp(l, p.X, p.Y, b.Erasing(), true) })
	case MapFill:
		t := -1
		if len(b.Tiles) > 0 {
			t = b.Tiles[0]
		}
		s.Mutate(func(m *TileMapDef) { m.Fill(l, p.X, p.Y, t) })
	}
}

// CancelEdit は描きかけをやめる: 最後の BeginEdit の前に戻し、その取り消し点も捨てる
func (s *MapSession) CancelEdit() {
	if len(s.undo) == 0 {
		return
	}
	h := s.undo[len(s.undo)-1]
	s.undo = s.undo[:len(s.undo)-1]
	s.replace(h)
}

func (s *MapSession) replace(h mapHistory) bool {
	for i, m := range s.ed.meta.Maps {
		if m.ID == h.id {
			s.ed.UpdateMeta(func(meta *SheetMeta) { meta.Maps[i] = h.m.Clone() })
			return true
		}
	}
	return false
}

func (s *MapSession) CanUndo() bool { return len(s.undo) > 0 }
func (s *MapSession) CanRedo() bool { return len(s.redo) > 0 }

func (s *MapSession) Undo() { s.step(&s.undo, &s.redo) }
func (s *MapSession) Redo() { s.step(&s.redo, &s.undo) }

func (s *MapSession) step(from, to *[]mapHistory) {
	for len(*from) > 0 {
		h := (*from)[len(*from)-1]
		*from = (*from)[:len(*from)-1]
		var cur *TileMapDef
		for i := range s.ed.meta.Maps {
			if s.ed.meta.Maps[i].ID == h.id {
				cur = &s.ed.meta.Maps[i]
			}
		}
		if cur == nil {
			// 消したマップの履歴は飛ばす
			continue
		}
		*to = append(*to, mapHistory{h.id, cur.Clone()})
		s.replace(h)
		s.SelectedID = h.id
		s.Layer = min(s.Layer, len(h.m.Layers)-1)
		return
	}
}

func (s *MapSession) ResetHistory() { s.undo, s.redo = nil, nil }

// MARK: - マップ・レイヤー

// AddMap はマップを作って選ぶ
func (s *MapSession) AddMap(name string, w, h int) {
	m := NewTileMap(name, w, h, 2, s.LayerName)
	s.ed.UpdateMeta(func(meta *SheetMeta) { meta.Maps = append(meta.Maps, m) })
	s.Select(m.ID)
}

// RemoveMap は選んでいるマップを消す（取り消しの履歴も捨てる）
func (s *MapSession) RemoveMap() {
	i := s.Index()
	if i < 0 {
		return
	}
	s.ed.UpdateMeta(func(meta *SheetMeta) { meta.Maps = append(meta.Maps[:i:i], meta.Maps[i+1:]...) })
	s.Select(s.firstID())
	s.ResetHistory()
}

func (s *MapSession) Resize(w, h int) {
	m := s.Map()
	if m == nil || (w == m.Width && h == m.Height) {
		return
	}
	s.BeginEdit()
	s.Mutate(func(m *TileMapDef) { m.Resize(w, h) })
}

func (s *MapSession) AddLayer() {
	m := s.Map()
	if m == nil {
		return
	}
	s.BeginEdit()
	name := s.LayerName(len(m.Layers) + 1)
	s.Mutate(func(m *TileMapDef) { m.AddLayer(name) })
	s.Layer = len(s.Map().Layers) - 1
}

func (s *MapSession) RemoveLayer() {
	m := s.Map()
	if m == nil || len(m.Layers) <= 1 || s.Layer < 0 || s.Layer >= len(m.Layers) {
		return
	}
	s.BeginEdit()
	l := s.Layer
	s.Mutate(func(m *TileMapDef) { m.Layers = append(m.Layers[:l:l], m.Layers[l+1:]...) })
	s.Layer = min(l, len(s.Map().Layers)-1)
}

// MoveLayer は選んでいるレイヤーを d だけ上（+）・下（-）へ
func (s *MapSession) MoveLayer(d int) {
	m := s.Map()
	i, j := s.Layer, s.Layer+d
	if m == nil || i < 0 || j < 0 || i >= len(m.Layers) || j >= len(m.Layers) {
		return
	}
	s.BeginEdit()
	s.Mutate(func(m *TileMapDef) { m.Layers[i], m.Layers[j] = m.Layers[j], m.Layers[i] })
	s.Layer = j
}

func (s *MapSession) ToggleLayerVisible(i int) {
	s.Mutate(func(m *TileMapDef) {
		if i >= 0 && i < len(m.Layers) {
			m.Layers[i].Visible = !m.Layers[i].Visible
		}
	})
}

func (s *MapSession) RenameLayer(i int, name string) {
	m := s.Map()
	if m == nil || i < 0 || i >= len(m.Layers) || name == "" || name == m.Layers[i].Name {
		return
	}
	s.Mutate(func(m *TileMapDef) { m.Layers[i].Name = name })
}

func (s *MapSession) RenameMap(name string) {
	m := s.Map()
	if m == nil || name == m.Name {
		return
	}
	s.Mutate(func(m *TileMapDef) { m.Name = name })
}
