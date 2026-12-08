package core

import (
	"encoding/json"
	"fmt"
	"slices"
	"sync/atomic"
)

// CellAnnotation はセルごとの注釈（名前・通行可否・重なり順）
type CellAnnotation struct {
	// Col, Row はシート上のセルの位置（列・行）
	Col      int    `json:"col"`
	Row      int    `json:"row"`
	Name     string `json:"name"`
	Passable bool   `json:"passable"`
	// Z は重なり順（0 = 通常。大きいほど手前）
	Z int `json:"z"`
}

// NewAnnotation は何も設定していない注釈
func NewAnnotation(col, row int) CellAnnotation {
	return CellAnnotation{Col: col, Row: row, Passable: true}
}

// IsDefault は何も設定していないか
func (a CellAnnotation) IsDefault() bool { return a.Name == "" && a.Passable && a.Z == 0 }

// UnmarshalJSON は欠けた項目を初期値にする（Swift 版と同じく寛容に）
func (a *CellAnnotation) UnmarshalJSON(b []byte) error {
	var v struct {
		Col, Row *int
		Name     *string
		Passable *bool
		Z        *int
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if v.Col == nil || v.Row == nil {
		return fmt.Errorf("注釈に col / row がない")
	}
	*a = NewAnnotation(*v.Col, *v.Row)
	if v.Name != nil {
		a.Name = *v.Name
	}
	if v.Passable != nil {
		a.Passable = *v.Passable
	}
	if v.Z != nil {
		a.Z = *v.Z
	}
	return nil
}

// MapBrush はマップに置くタイルのかたまり（セル番号の W × H。-1 は空）
type MapBrush struct {
	W, H  int
	Tiles []int
}

func SingleBrush(t int) MapBrush { return MapBrush{1, 1, []int{t}} }

// Erasing は同じ大きさの空（消しゴム）
func (b MapBrush) Erasing() MapBrush {
	t := make([]int, len(b.Tiles))
	for i := range t {
		t[i] = -1
	}
	return MapBrush{b.W, b.H, t}
}

// AlignedOrigin はドラッグ中に置く位置。ドラッグ開始のタイル start から、ブラシの大きさ単位でそろえる
func (b MapBrush) AlignedOrigin(t, start Point) Point {
	align := func(v, s, n int) int { return s + floorDiv(v-s, max(1, n))*max(1, n) }
	return Point{align(t.X, start.X, b.W), align(t.Y, start.Y, b.H)}
}

// MapLayer はマップのレイヤー
type MapLayer struct {
	Name    string `json:"name"`
	Visible bool   `json:"visible"`
	// Tiles は行優先のタイル（セル番号 = 行 × シートの列数 + 列。-1 は空）
	Tiles []int `json:"tiles"`
}

func newLayer(name string, count int) MapLayer {
	t := make([]int, count)
	for i := range t {
		t[i] = -1
	}
	return MapLayer{Name: name, Visible: true, Tiles: t}
}

func (l *MapLayer) UnmarshalJSON(b []byte) error {
	type plain MapLayer
	v := plain{Visible: true}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*l = MapLayer(v)
	return nil
}

var mapIDs atomic.Int64

// TileMapDef はマップの仮組み
type TileMapDef struct {
	// ID は開いている間だけの識別子（保存しない。取り消しの対象や選択を追うため）
	ID     int64      `json:"-"`
	Name   string     `json:"name"`
	Width  int        `json:"width"`
	Height int        `json:"height"`
	Layers []MapLayer `json:"layers"`
}

// NewTileMap はレイヤー layerCount 枚の空のマップ。レイヤーの名前は layerName(番号) で決める
func NewTileMap(name string, w, h, layerCount int, layerName func(n int) string) TileMapDef {
	w, h = max(1, w), max(1, h)
	m := TileMapDef{ID: mapIDs.Add(1), Name: name, Width: w, Height: h}
	for i := range max(1, layerCount) {
		m.Layers = append(m.Layers, newLayer(layerName(i+1), w*h))
	}
	return m
}

func (m *TileMapDef) UnmarshalJSON(b []byte) error {
	var v struct {
		Name          *string
		Width, Height int
		Layers        []json.RawMessage
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if v.Width == 0 || v.Height == 0 {
		return fmt.Errorf("マップに width / height がない")
	}
	d := TileMapDef{ID: mapIDs.Add(1), Name: "マップ", Width: max(1, v.Width), Height: max(1, v.Height)}
	if v.Name != nil {
		d.Name = *v.Name
	}
	n := d.Width * d.Height
	for _, r := range v.Layers {
		var l MapLayer
		if json.Unmarshal(r, &l) != nil {
			continue
		}
		if len(l.Tiles) != n {
			t := newLayer("", n).Tiles
			copy(t, l.Tiles)
			l.Tiles = t
		}
		d.Layers = append(d.Layers, l)
	}
	if len(d.Layers) == 0 {
		d.Layers = []MapLayer{newLayer("レイヤー 1", n)}
	}
	*m = d
	return nil
}

// Clone は書き換えても元に響かない写し（ID は同じ）
func (m TileMapDef) Clone() TileMapDef {
	c := m
	c.Layers = make([]MapLayer, len(m.Layers))
	for i, l := range m.Layers {
		l.Tiles = slices.Clone(l.Tiles)
		c.Layers[i] = l
	}
	return c
}

func (m TileMapDef) Contains(x, y int) bool { return x >= 0 && y >= 0 && x < m.Width && y < m.Height }

func (m TileMapDef) Tile(layer, x, y int) int {
	if layer < 0 || layer >= len(m.Layers) || !m.Contains(x, y) {
		return -1
	}
	return m.Layers[layer].Tiles[y*m.Width+x]
}

func (m *TileMapDef) Set(layer, x, y, t int) {
	if layer < 0 || layer >= len(m.Layers) || !m.Contains(x, y) {
		return
	}
	m.Layers[layer].Tiles[y*m.Width+x] = t
}

// Stamp はブラシを (x, y) を左上にして置く。eraseEmpty でなければブラシの空は下を残す
func (m *TileMapDef) Stamp(layer, x, y int, b MapBrush, eraseEmpty bool) {
	for by := range b.H {
		for bx := range b.W {
			t := b.Tiles[by*b.W+bx]
			if t < 0 && !eraseEmpty {
				continue
			}
			m.Set(layer, x+bx, y+by, t)
		}
	}
}

// Brush は範囲のタイルをブラシとして取り出す
func (m TileMapDef) Brush(layer int, r Rect) MapBrush {
	var t []int
	for y := r.Y; y < r.MaxY(); y++ {
		for x := r.X; x < r.MaxX(); x++ {
			t = append(t, m.Tile(layer, x, y))
		}
	}
	return MapBrush{r.W, r.H, t}
}

// Fill は 4 近傍で同じタイルがつながる範囲を塗る
func (m *TileMapDef) Fill(layer, x, y, t int) {
	if layer < 0 || layer >= len(m.Layers) || !m.Contains(x, y) {
		return
	}
	target := m.Tile(layer, x, y)
	if target == t {
		return
	}
	stack := []Point{{x, y}}
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !m.Contains(p.X, p.Y) || m.Tile(layer, p.X, p.Y) != target {
			continue
		}
		m.Set(layer, p.X, p.Y, t)
		stack = append(stack, Point{p.X - 1, p.Y}, Point{p.X + 1, p.Y}, Point{p.X, p.Y - 1}, Point{p.X, p.Y + 1})
	}
}

// MaxMapSize はマップの一辺の上限（タイル）
const MaxMapSize = 512

// Resize は左上を基準に大きさを変える
func (m *TileMapDef) Resize(w, h int) {
	w, h = max(1, min(w, MaxMapSize)), max(1, min(h, MaxMapSize))
	if w == m.Width && h == m.Height {
		return
	}
	for i := range m.Layers {
		t := newLayer("", w*h).Tiles
		for y := range min(h, m.Height) {
			copy(t[y*w:y*w+min(w, m.Width)], m.Layers[i].Tiles[y*m.Width:])
		}
		m.Layers[i].Tiles = t
	}
	m.Width, m.Height = w, h
}

// AddLayer はレイヤーを一番上に足す
func (m *TileMapDef) AddLayer(name string) {
	m.Layers = append(m.Layers, newLayer(name, m.Width*m.Height))
}

// MARK: - セルと注釈

// CellIndex はセル番号（行 × 列数 + 列）
func CellIndex(col, row, columns int) int { return row*max(1, columns) + col }

// CellPosition はセル番号の列と行
func CellPosition(index, columns int) (col, row int) {
	return index % max(1, columns), index / max(1, columns)
}

// Columns はシートに並ぶセルの列数（端の欠けたセルは数えない）
func (m SheetMeta) Columns(imageWidth int) int { return max(1, imageWidth/max(1, m.CellWidth)) }

// Rows はシートに並ぶセルの行数
func (m SheetMeta) Rows(imageHeight int) int { return max(1, imageHeight/max(1, m.CellHeight)) }

func (m SheetMeta) CellRect(col, row int) Rect {
	return Rect{col * m.CellWidth, row * m.CellHeight, m.CellWidth, m.CellHeight}
}

// Annotation はセルの注釈（なければ初期値）
func (m SheetMeta) Annotation(col, row int) CellAnnotation {
	for _, a := range m.Annotations {
		if a.Col == col && a.Row == row {
			return a
		}
	}
	return NewAnnotation(col, row)
}

// SetAnnotation は注釈を置く。設定のない注釈は取り除く。行・列の順に並べる
func (m *SheetMeta) SetAnnotation(a CellAnnotation) {
	m.Annotations = slices.DeleteFunc(slices.Clone(m.Annotations), func(o CellAnnotation) bool { return o.Col == a.Col && o.Row == a.Row })
	if !a.IsDefault() {
		m.Annotations = append(m.Annotations, a)
		slices.SortFunc(m.Annotations, func(x, y CellAnnotation) int {
			if x.Row != y.Row {
				return x.Row - y.Row
			}
			return x.Col - y.Col
		})
	}
}

// CellsIn は範囲 r にかかるセル（列, 行）。シートの外は含めない
func (m SheetMeta) CellsIn(r Rect, imageW, imageH int) []Point {
	r = r.Intersect(Rect{0, 0, imageW, imageH})
	if r.IsEmpty() {
		return nil
	}
	cw, ch := max(1, m.CellWidth), max(1, m.CellHeight)
	var out []Point
	for row := r.Y / ch; row <= (r.MaxY()-1)/ch; row++ {
		for col := r.X / cw; col <= (r.MaxX()-1)/cw; col++ {
			out = append(out, Point{col, row})
		}
	}
	return out
}

// MarkBrush はマーク範囲にかかるセルをブラシにしたもの（シートの外のセルは空）
func (m SheetMeta) MarkBrush(imageW, imageH int) MapBrush {
	cw, ch := max(1, m.CellWidth), max(1, m.CellHeight)
	c0, r0 := floorDiv(m.Mark.X, cw), floorDiv(m.Mark.Y, ch)
	c1 := max(c0, floorDiv(m.Mark.X+m.LupeWidth-1, cw))
	r1 := max(r0, floorDiv(m.Mark.Y+m.LupeHeight-1, ch))
	cols, rows := m.Columns(imageW), m.Rows(imageH)
	var t []int
	for r := r0; r <= r1; r++ {
		for c := c0; c <= c1; c++ {
			if c >= 0 && r >= 0 && c < cols && r < rows {
				t = append(t, CellIndex(c, r, cols))
			} else {
				t = append(t, -1)
			}
		}
	}
	return MapBrush{c1 - c0 + 1, r1 - r0 + 1, t}
}

// BlockedCells は通行不可の注釈が付いたセルの番号
func (m SheetMeta) BlockedCells(columns int) map[int]bool {
	out := map[int]bool{}
	for _, a := range m.Annotations {
		if !a.Passable {
			out[CellIndex(a.Col, a.Row, columns)] = true
		}
	}
	return out
}
