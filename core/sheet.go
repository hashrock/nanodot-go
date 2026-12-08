package core

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// Snap はマーク位置を丸める単位
type Snap struct {
	// Cell なら「セルの 1/N」、そうでなければ N ドット
	Cell bool
	N    int
}

func SnapPixels(n int) Snap { return Snap{N: max(1, n)} }
func SnapCell(n int) Snap   { return Snap{Cell: true, N: max(1, n)} }

// SnapChoices はメニューに並べるスナップ単位
var SnapChoices = []Snap{SnapCell(1), SnapCell(2), SnapCell(4), SnapPixels(1), SnapPixels(2), SnapPixels(4), SnapPixels(8), SnapPixels(16), SnapPixels(32)}

func (s Snap) Label() string {
	if !s.Cell {
		return fmt.Sprintf("%d ドット", s.N)
	}
	if s.N <= 1 {
		return "セル"
	}
	return fmt.Sprintf("セルの 1/%d", s.N)
}

// MarshalJSON は Swift 版と同じ形: ドットなら数、セルなら "cell" / "cell/2"
func (s Snap) MarshalJSON() ([]byte, error) {
	if !s.Cell {
		return json.Marshal(s.N)
	}
	if s.N <= 1 {
		return json.Marshal("cell")
	}
	return json.Marshal(fmt.Sprintf("cell/%d", s.N))
}

func (s *Snap) UnmarshalJSON(b []byte) error {
	var n int
	if err := json.Unmarshal(b, &n); err == nil {
		*s = SnapPixels(n)
		return nil
	}
	var str string
	if err := json.Unmarshal(b, &str); err == nil && strings.HasPrefix(str, "cell/") {
		if n, err := strconv.Atoi(str[5:]); err == nil {
			*s = SnapCell(n)
			return nil
		}
	}
	*s = SnapCell(1)
	return nil
}

// AnimFrame はアニメのコマ（表示時間はミリ秒）
type AnimFrame struct {
	X        int `json:"x"`
	Y        int `json:"y"`
	Duration int `json:"duration"`
}

// AnimMode はアニメの種類
type AnimMode string

const (
	// AnimGrid は起点から列数 × 行数に並んだコマを順に再生
	AnimGrid AnimMode = "grid"
	// AnimList は登録したコマを登録順に再生
	AnimList AnimMode = "list"
)

// AnimDef はアニメの定義
type AnimDef struct {
	Name        string      `json:"name"`
	Mode        AnimMode    `json:"mode"`
	FrameWidth  int         `json:"frameWidth"`
	FrameHeight int         `json:"frameHeight"`
	OriginX     int         `json:"originX"`
	OriginY     int         `json:"originY"`
	Columns     int         `json:"columns"`
	Rows        int         `json:"rows"`
	Count       int         `json:"count"`
	Interval    int         `json:"interval"`
	Frames      []AnimFrame `json:"frames"`
}

func NewAnimDef(name string, fw, fh int) AnimDef {
	return AnimDef{Name: name, Mode: AnimGrid, FrameWidth: fw, FrameHeight: fh, Columns: 3, Rows: 1, Count: 3, Interval: 150, Frames: []AnimFrame{}}
}

func (a *AnimDef) UnmarshalJSON(b []byte) error {
	type plain AnimDef
	d := plain(NewAnimDef("", 0, 0))
	if err := json.Unmarshal(b, &d); err != nil {
		return err
	}
	if d.Mode != AnimList {
		d.Mode = AnimGrid
	}
	if d.Frames == nil {
		d.Frames = []AnimFrame{}
	}
	*a = AnimDef(d)
	return nil
}

// ResolvedFrames は再生するコマの列
func (a AnimDef) ResolvedFrames() []AnimFrame {
	if a.Mode == AnimList {
		return a.Frames
	}
	cols := max(1, a.Columns)
	total := min(max(0, a.Count), cols*max(1, a.Rows))
	out := make([]AnimFrame, total)
	for i := range total {
		out[i] = AnimFrame{X: a.OriginX + (i%cols)*a.FrameWidth, Y: a.OriginY + (i/cols)*a.FrameHeight, Duration: max(10, a.Interval)}
	}
	return out
}

func (a AnimDef) RectOf(f AnimFrame) Rect { return Rect{f.X, f.Y, a.FrameWidth, a.FrameHeight} }

// SlotCount はスロットの数
const SlotCount = 64

// SheetMeta は PNG とは別に保存する設定（隣のサイドカー `<名前>.nanodot`。中身は JSON）
type SheetMeta struct {
	CellWidth    int
	CellHeight   int
	Snap         Snap
	LupeWidth    int
	LupeHeight   int
	Mark         Point
	ShowCellGrid bool
	// Palette は使うサンプルパレットの名前
	Palette string
	// Slots は 64 個の色置き場（nil は空き）。指す色は書き換えない（差し替える）
	Slots []*RGBA
	Anims []AnimDef
	// Annotations は設定のあるセルだけの注釈（行・列の順）
	Annotations []CellAnnotation
	// Maps はマップの仮組み
	Maps []TileMapDef
	// Extra は知らないキー。そのまま書き戻す
	Extra map[string]json.RawMessage
}

// DefaultMeta は初期値の設定
func DefaultMeta() SheetMeta {
	return SheetMeta{
		CellWidth: 32, CellHeight: 32, Snap: SnapCell(2), LupeWidth: 32, LupeHeight: 32,
		ShowCellGrid: true, Palette: Palettes[0].Name, Slots: make([]*RGBA, SlotCount), Anims: []AnimDef{},
	}
}

// Clone は書き換えても元に響かない写し
func (m SheetMeta) Clone() SheetMeta {
	c := m
	c.Slots = append([]*RGBA(nil), m.Slots...)
	c.Anims = make([]AnimDef, len(m.Anims))
	for i, a := range m.Anims {
		a.Frames = append([]AnimFrame{}, a.Frames...)
		c.Anims[i] = a
	}
	c.Annotations = slices.Clone(m.Annotations)
	c.Maps = make([]TileMapDef, len(m.Maps))
	for i, mp := range m.Maps {
		c.Maps[i] = mp.Clone()
	}
	if m.Extra != nil {
		c.Extra = make(map[string]json.RawMessage, len(m.Extra))
		for k, v := range m.Extra {
			c.Extra[k] = v
		}
	}
	return c
}

// Document は表示状態（マーク位置・ルーペ・スナップ）を除いた内容
func (m SheetMeta) Document() SheetMeta {
	d := m
	d.Mark = Point{}
	d.LupeWidth, d.LupeHeight = 0, 0
	d.Snap = SnapCell(1)
	// マップの ID は開いている間だけのもの
	if len(m.Maps) > 0 {
		d.Maps = make([]TileMapDef, len(m.Maps))
		for i, mp := range m.Maps {
			mp.ID = 0
			d.Maps[i] = mp
		}
	}
	return d
}

// DocumentEqual は表示状態を除いた内容が同じか
func (m SheetMeta) DocumentEqual(o SheetMeta) bool {
	a, b := m.Document(), o.Document()
	if len(a.Slots) != len(b.Slots) {
		return false
	}
	for i := range a.Slots {
		if (a.Slots[i] == nil) != (b.Slots[i] == nil) || (a.Slots[i] != nil && *a.Slots[i] != *b.Slots[i]) {
			return false
		}
	}
	a.Slots, b.Slots = nil, nil
	// 空と nil は同じとみなす
	for _, d := range []*SheetMeta{&a, &b} {
		if len(d.Annotations) == 0 {
			d.Annotations = nil
		}
		if len(d.Maps) == 0 {
			d.Maps = nil
		}
		if len(d.Anims) == 0 {
			d.Anims = nil
		}
	}
	return reflect.DeepEqual(a, b)
}

func (m SheetMeta) SnapX() int {
	if !m.Snap.Cell {
		return max(1, m.Snap.N)
	}
	return max(1, m.CellWidth/max(1, m.Snap.N))
}

func (m SheetMeta) SnapY() int {
	if !m.Snap.Cell {
		return max(1, m.Snap.N)
	}
	return max(1, m.CellHeight/max(1, m.Snap.N))
}

func floorDiv(v, u int) int { return int(math.Floor(float64(v) / float64(u))) }

// Snapped は点をスナップ単位に切り捨て
func (m SheetMeta) Snapped(p Point) Point {
	ux, uy := m.SnapX(), m.SnapY()
	return Point{floorDiv(p.X, ux) * ux, floorDiv(p.Y, uy) * uy}
}

// SnappedDelta は移動量をスナップ単位に丸める（四捨五入）
func (m SheetMeta) SnappedDelta(d Point) Point {
	ux, uy := m.SnapX(), m.SnapY()
	f := func(v, u int) int { return int(math.Round(float64(v)/float64(u))) * u }
	return Point{f(d.X, ux), f(d.Y, uy)}
}

var metaKeys = map[string]bool{
	"cellWidth": true, "cellHeight": true, "snap": true, "lupeWidth": true, "lupeHeight": true, "mark": true,
	"showCellGrid": true, "palette": true, "slots": true, "anims": true, "annotations": true, "maps": true,
}

// MarshalJSON はキーを並べた JSON（Swift 版の sortedKeys と同じ順）
func (m SheetMeta) MarshalJSON() ([]byte, error) {
	out := map[string]any{}
	for k, v := range m.Extra {
		out[k] = v
	}
	slots := make([]any, SlotCount)
	for i := range SlotCount {
		if i < len(m.Slots) && m.Slots[i] != nil {
			slots[i] = m.Slots[i].Hex()
		}
	}
	anims := m.Anims
	if anims == nil {
		anims = []AnimDef{}
	}
	annotations, maps := m.Annotations, m.Maps
	if annotations == nil {
		annotations = []CellAnnotation{}
	}
	if maps == nil {
		maps = []TileMapDef{}
	}
	out["cellWidth"] = m.CellWidth
	out["cellHeight"] = m.CellHeight
	out["snap"] = m.Snap
	out["lupeWidth"] = m.LupeWidth
	out["lupeHeight"] = m.LupeHeight
	out["mark"] = m.Mark
	out["showCellGrid"] = m.ShowCellGrid
	out["palette"] = m.Palette
	out["slots"] = slots
	out["anims"] = anims
	out["annotations"] = annotations
	out["maps"] = maps
	return json.MarshalIndent(out, "", "  ")
}

// UnmarshalJSON はキーごとに読み、読めないキーは初期値にする（Swift 版と同じく寛容に）
func (m *SheetMeta) UnmarshalJSON(b []byte) error {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}
	d := DefaultMeta()
	readInt := func(key string, dst *int, minimum int) {
		var v int
		if r, ok := obj[key]; ok && json.Unmarshal(r, &v) == nil {
			*dst = max(minimum, v)
		}
	}
	readInt("cellWidth", &d.CellWidth, 1)
	readInt("cellHeight", &d.CellHeight, 1)
	readInt("lupeWidth", &d.LupeWidth, 1)
	readInt("lupeHeight", &d.LupeHeight, 1)
	if r, ok := obj["snap"]; ok {
		var s Snap
		if json.Unmarshal(r, &s) == nil {
			d.Snap = s
		}
	}
	if r, ok := obj["mark"]; ok {
		var p Point
		if json.Unmarshal(r, &p) == nil {
			d.Mark = p
		}
	}
	if r, ok := obj["showCellGrid"]; ok {
		var v bool
		if json.Unmarshal(r, &v) == nil {
			d.ShowCellGrid = v
		}
	}
	if r, ok := obj["palette"]; ok {
		var v string
		if json.Unmarshal(r, &v) == nil {
			d.Palette = CurrentPaletteName(v)
		}
	}
	if r, ok := obj["slots"]; ok {
		var v []*string
		if json.Unmarshal(r, &v) == nil {
			for i := 0; i < len(v) && i < SlotCount; i++ {
				if v[i] == nil {
					continue
				}
				if c, ok := ParseHex(*v[i]); ok {
					d.Slots[i] = &c
				}
			}
		}
	}
	if r, ok := obj["anims"]; ok {
		var list []json.RawMessage
		if json.Unmarshal(r, &list) == nil {
			for _, ar := range list {
				var a AnimDef
				if json.Unmarshal(ar, &a) == nil {
					d.Anims = append(d.Anims, a)
				}
			}
		}
	}
	// 注釈とマップは 1 件ずつ読み、読めないものは飛ばす
	if r, ok := obj["annotations"]; ok {
		var list []json.RawMessage
		if json.Unmarshal(r, &list) == nil {
			for _, ar := range list {
				var a CellAnnotation
				if json.Unmarshal(ar, &a) == nil {
					d.Annotations = append(d.Annotations, a)
				}
			}
		}
	}
	if r, ok := obj["maps"]; ok {
		var list []json.RawMessage
		if json.Unmarshal(r, &list) == nil {
			for _, mr := range list {
				var mp TileMapDef
				if json.Unmarshal(mr, &mp) == nil {
					d.Maps = append(d.Maps, mp)
				}
			}
		}
	}
	for k, v := range obj {
		if !metaKeys[k] {
			if d.Extra == nil {
				d.Extra = map[string]json.RawMessage{}
			}
			d.Extra[k] = append(json.RawMessage(nil), v...)
		}
	}
	*m = d
	return nil
}
