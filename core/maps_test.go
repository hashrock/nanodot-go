package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// Swift 版が書いたサイドカーの注釈・マップを読み、書き戻しても同じになる
func TestAnnotationsAndMapsJSON(t *testing.T) {
	js := `{"cellWidth":16,"cellHeight":16,"annotations":[{"col":1,"row":0,"name":"木","passable":false,"z":2},{"col":0,"row":1}],
	"maps":[{"name":"村","width":3,"height":2,"layers":[{"name":"地面","visible":true,"tiles":[0,1,2,-1,-1,5]},{"name":"上","visible":false,"tiles":[1]}]}]}`
	m, ok := DecodeMeta([]byte(js))
	if !ok {
		t.Fatal("読めない")
	}
	eq(t, len(m.Annotations), 2)
	eq(t, m.Annotations[1].Passable, true, "欠けた passable は true")
	eq(t, m.Maps[0].Tile(0, 2, 1), 5)
	eq(t, m.Maps[0].Tile(1, 0, 0), 1)
	eq(t, m.Maps[0].Tile(1, 1, 0), -1, "短いタイル列は空で埋める")
	eq(t, m.Maps[0].Layers[1].Visible, false)
	out, _ := EncodeMeta(*m)
	var obj struct {
		Annotations []map[string]any
		Maps        []map[string]any
	}
	_ = json.Unmarshal(out, &obj)
	for _, k := range []string{"col", "row", "name", "passable", "z"} {
		if _, ok := obj.Annotations[0][k]; !ok {
			t.Errorf("注釈のキー %s がない", k)
		}
	}
	for _, k := range []string{"name", "width", "height", "layers"} {
		if _, ok := obj.Maps[0][k]; !ok {
			t.Errorf("マップのキー %s がない", k)
		}
	}
	if _, ok := obj.Maps[0]["ID"]; ok {
		t.Error("ID を書いてはいけない")
	}
	back, _ := DecodeMeta(out)
	if !back.DocumentEqual(*m) {
		t.Error("書き戻すと内容が変わる")
	}
}

func TestSetAnnotation(t *testing.T) {
	m := DefaultMeta()
	a := m.Annotation(2, 1)
	eq(t, a.IsDefault(), true)
	a.Name = "宝箱"
	m.SetAnnotation(a)
	b := m.Annotation(0, 0)
	b.Passable = false
	m.SetAnnotation(b)
	eq(t, len(m.Annotations), 2)
	eq(t, m.Annotations[0].Col, 0, "行・列の順")
	b.Passable = true
	m.SetAnnotation(b)
	eq(t, len(m.Annotations), 1, "既定値に戻すと消える")
	cells := m.CellsIn(Rect{20, 20, 30, 20}, 64, 64)
	eq(t, fmt.Sprint(cells), "[{0 0} {1 0} {0 1} {1 1}]")
}

func TestTileMapOps(t *testing.T) {
	m := NewTileMap("m", 4, 3, 2, func(n int) string { return fmt.Sprint("L", n) })
	eq(t, m.Layers[1].Name, "L2")
	m.Stamp(0, 1, 1, MapBrush{2, 1, []int{7, -1}}, false)
	m.Set(0, 2, 1, 3)
	m.Stamp(0, 1, 1, MapBrush{2, 1, []int{7, -1}}, false)
	eq(t, m.Tile(0, 2, 1), 3, "ブラシの空は下を残す")
	m.Stamp(0, 1, 1, MapBrush{2, 1, []int{7, -1}}.Erasing(), true)
	eq(t, m.Tile(0, 1, 1), -1)
	m.Fill(0, 0, 0, 9)
	eq(t, m.Tile(0, 3, 2), 9)
	m.Resize(2, 2)
	eq(t, len(m.Layers[0].Tiles), 4)
	m.Resize(3, 3)
	eq(t, m.Tile(0, 2, 2), -1)
	eq(t, m.Tile(0, 1, 1), 9)
	eq(t, MapBrush{2, 2, nil}.AlignedOrigin(Pt(5, -1), Pt(1, 1)), Pt(5, -1))
	eq(t, MapBrush{2, 2, nil}.AlignedOrigin(Pt(4, 4), Pt(1, 1)), Pt(3, 3))
}

func TestMarkBrush(t *testing.T) {
	m := DefaultMeta() // セル 32
	m.Mark = Pt(32, 0)
	m.LupeWidth, m.LupeHeight = 64, 32
	b := m.MarkBrush(96, 64) // 3 列 2 行
	eq(t, fmt.Sprint(b), "{2 1 [1 2]}")
	m.Mark = Pt(64, 32)
	b = m.MarkBrush(96, 64)
	eq(t, fmt.Sprint(b), "{2 1 [5 -1]}", "シートの外は空")
}

func TestMapSessionUndo(t *testing.T) {
	e := NewEditor(64, 64)
	s := NewMapSession(e)
	if s.Map() != nil {
		t.Fatal("マップはまだない")
	}
	s.AddMap("村", 4, 4)
	s.AddMap("森", 2, 2)
	eq(t, s.Map().Name, "森")
	s.Select(e.Meta().Maps[0].ID)
	e.UpdateMeta(func(m *SheetMeta) { m.Mark = Pt(32, 0); m.LupeWidth, m.LupeHeight = 32, 32 })
	s.BeginEdit()
	s.Apply(Pt(1, 1))
	eq(t, s.Map().Tile(0, 1, 1), 1, "マーク範囲のセル")
	s.PickTile(Pt(1, 1))
	s.BeginEdit()
	s.Apply(Pt(2, 2))
	eq(t, s.Map().Tile(0, 2, 2), 1)
	s.Undo()
	eq(t, s.Map().Tile(0, 2, 2), -1)
	s.Undo()
	eq(t, s.Map().Tile(0, 1, 1), -1)
	eq(t, s.CanUndo(), false)
	s.Redo()
	eq(t, s.Map().Tile(0, 1, 1), 1)
	s.Tool = MapFill
	s.BeginEdit()
	s.Apply(Pt(0, 0))
	eq(t, s.Map().Tile(0, 3, 3), 1)
	s.CancelEdit()
	eq(t, s.Map().Tile(0, 3, 3), -1, "描きかけをやめる")
	s.AddLayer()
	eq(t, s.Layer, 2)
	s.MoveLayer(-1)
	eq(t, s.Layer, 1)
	eq(t, s.Map().Layers[2].Name, "レイヤー 2")
	s.Undo()
	s.Undo()
	eq(t, len(s.Map().Layers), 2)
	s.RemoveMap()
	eq(t, s.Map().Name, "森")
	if !e.IsDirty() {
		t.Error("マップを変えたら未保存")
	}
}

func TestEngineExport(t *testing.T) {
	meta := DefaultMeta() // セル 32
	meta.Anims = []AnimDef{NewAnimDef("歩き", 32, 32), NewAnimDef("歩き", 32, 32)}
	meta.Anims[1].OriginX = 64 // 3 コマ目がシートの外
	meta.SetAnnotation(CellAnnotation{Col: 1, Row: 1, Name: "宝箱", Passable: false, Z: 1})
	mp := NewTileMap("村 の/広場", 2, 1, 1, func(int) string { return "地面" })
	mp.Set(0, 0, 0, 3)
	mp.Set(0, 1, 0, 99)
	meta.Maps = []TileMapDef{mp, mp.Clone()}
	files := EngineFiles("hero.png", 128, 64, meta)
	var names []string
	for _, f := range files {
		names = append(names, f.Name)
	}
	eq(t, fmt.Sprint(names), "[hero.atlas.json hero.村_の_広場.tmj hero.村_の_広場-2.tmj]")
	var atlas struct {
		Frames []struct {
			Filename string
			Frame    struct{ X, Y, W, H int }
		}
		Meta struct {
			FrameTags []struct {
				Name     string
				From, To int
			}
		}
	}
	_ = json.Unmarshal(files[0].Data, &atlas)
	eq(t, len(atlas.Frames), 3+2+1)
	eq(t, atlas.Meta.FrameTags[1].Name, "歩き-2")
	eq(t, atlas.Frames[5].Filename, "宝箱")
	eq(t, atlas.Frames[5].Frame.X, 32)
	var tmj struct {
		Layers   []struct{ Data []int }
		Tilesets []struct {
			Tilecount int
			Tiles     []struct{ ID int }
		}
	}
	_ = json.Unmarshal(files[1].Data, &tmj)
	eq(t, fmt.Sprint(tmj.Layers[0].Data), "[4 0]", "gid はセル番号 + 1、シート外は 0")
	eq(t, tmj.Tilesets[0].Tilecount, 8)
	eq(t, tmj.Tilesets[0].Tiles[0].ID, 5)

	dir := t.TempDir()
	if _, err := WriteEngineFiles("hero.png", 128, 64, meta, dir); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "hero.atlas.json")
	st, _ := os.Stat(p)
	_ = os.Chtimes(p, st.ModTime().Add(-3600e9), st.ModTime().Add(-3600e9))
	before, _ := os.Stat(p)
	_, _ = WriteEngineFiles("hero.png", 128, 64, meta, dir)
	after, _ := os.Stat(p)
	eq(t, after.ModTime(), before.ModTime(), "中身が同じなら書き直さない")
	eq(t, len(EngineFiles("x.png", 64, 64, DefaultMeta())), 0, "書くものがない")
}

func TestAPNG(t *testing.T) {
	a := NewBuffer(3, 2, RGB(255, 0, 0))
	b := NewBuffer(3, 2, RGBA{0, 0, 255, 128})
	data, err := EncodeAPNG([]ExportFrame{{a, 100}, {b, 250}})
	if err != nil {
		t.Fatal(err)
	}
	eq(t, DecodeAPNGFrameCount(data), 2)
	// APNG を知らないデコーダーには最初のコマが見える
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	eq(t, FromImage(img).Equal(a), true)
	if _, err := EncodeAPNG([]ExportFrame{{a, 100}, {NewBuffer(1, 1), 100}}); err == nil {
		t.Error("大きさの違うコマ")
	}
}
