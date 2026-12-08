package core

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

// ゲームエンジン向けのデータ（「ファイル > ゲームエンジン用データを書き出す...」で選んだフォルダーへ書く。保存のたびには書かない）
//   - <名前>.atlas.json: アニメと名前付きセルのフレーム（Aseprite / TexturePacker の JSON Array 形式）
//   - <名前>.<マップ名>.tmj: マップ（Tiled の JSON 形式。注釈はタイルのプロパティ）

// EngineFile は書き出すファイル 1 つ
type EngineFile struct {
	Name string
	Data []byte
}

type obj = map[string]any

// EngineFiles は書き出すファイル（書くものがなければ空）。imageName は PNG のファイル名
func EngineFiles(imageName string, w, h int, meta SheetMeta) []EngineFile {
	base := strings.TrimSuffix(imageName, filepath.Ext(imageName))
	var out []EngineFile
	if a := atlas(imageName, w, h, meta); a != nil {
		out = append(out, EngineFile{base + ".atlas.json", engineJSON(a)})
	}
	if len(meta.Maps) == 0 {
		return out
	}
	ts := tileset(base, imageName, w, h, meta)
	used := map[string]bool{}
	for _, m := range meta.Maps {
		name := uniqueName(fileSafe(m.Name), used)
		out = append(out, EngineFile{base + "." + name + ".tmj", engineJSON(tiledMap(m, ts, meta))})
	}
	return out
}

// WriteEngineFiles はフォルダーへ書き出し、書き出したファイル名を返す。
// 中身が同じファイルは書き直さない（ゲーム側のホットリロードを無駄に起こさない）
func WriteEngineFiles(imageName string, w, h int, meta SheetMeta, dir string) ([]string, error) {
	var names []string
	for _, f := range EngineFiles(imageName, w, h, meta) {
		p := filepath.Join(dir, f.Name)
		names = append(names, f.Name)
		if old, err := os.ReadFile(p); err == nil && bytes.Equal(old, f.Data) {
			continue
		}
		if err := writeAtomic(p, f.Data); err != nil {
			return names, err
		}
	}
	return names, nil
}

func atlas(imageName string, w, h int, meta SheetMeta) obj {
	bounds := Rect{0, 0, w, h}
	frames := []any{}
	tags := []any{}
	usedTags, usedFrames := map[string]bool{}, map[string]bool{}
	for _, an := range meta.Anims {
		var fs []AnimFrame
		for _, f := range an.ResolvedFrames() {
			if r := an.RectOf(f); bounds.Intersect(r) == r {
				fs = append(fs, f)
			}
		}
		if len(fs) == 0 {
			continue
		}
		name := uniqueName(an.Name, usedTags)
		tags = append(tags, obj{"name": name, "from": len(frames), "to": len(frames) + len(fs) - 1, "direction": "forward"})
		for i, f := range fs {
			frames = append(frames, atlasFrame(uniqueName(name+" "+strconv.Itoa(i), usedFrames), an.RectOf(f), f.Duration))
		}
	}
	cols, rows := meta.Columns(w), meta.Rows(h)
	for _, a := range meta.Annotations {
		if a.Name != "" && a.Col < cols && a.Row < rows {
			frames = append(frames, atlasFrame(uniqueName(a.Name, usedFrames), meta.CellRect(a.Col, a.Row), 100))
		}
	}
	if len(frames) == 0 {
		return nil
	}
	return obj{
		"frames": frames,
		"meta": obj{
			"app": "https://hashrock.github.io/nanodot/", "image": imageName, "format": "RGBA8888",
			"size": obj{"w": w, "h": h}, "scale": "1", "frameTags": tags,
		},
	}
}

func atlasFrame(name string, r Rect, duration int) obj {
	return obj{
		"filename":         name,
		"frame":            obj{"x": r.X, "y": r.Y, "w": r.W, "h": r.H},
		"rotated":          false,
		"trimmed":          false,
		"spriteSourceSize": obj{"x": 0, "y": 0, "w": r.W, "h": r.H},
		"sourceSize":       obj{"w": r.W, "h": r.H},
		"duration":         duration,
	}
}

func tileset(name, imageName string, w, h int, meta SheetMeta) obj {
	cols, rows := meta.Columns(w), meta.Rows(h)
	tiles := []any{}
	for _, a := range meta.Annotations {
		if a.Col >= cols || a.Row >= rows {
			continue
		}
		props := []any{
			obj{"name": "passable", "type": "bool", "value": a.Passable},
			obj{"name": "z", "type": "int", "value": a.Z},
		}
		if a.Name != "" {
			props = append(props, obj{"name": "name", "type": "string", "value": a.Name})
		}
		tiles = append(tiles, obj{"id": CellIndex(a.Col, a.Row, cols), "properties": props})
	}
	return obj{
		"firstgid": 1, "name": name, "image": imageName, "imagewidth": w, "imageheight": h,
		"tilewidth": meta.CellWidth, "tileheight": meta.CellHeight, "columns": cols, "tilecount": cols * rows,
		"margin": 0, "spacing": 0, "tiles": tiles,
	}
}

// tiledMap は Tiled の JSON マップ。gid はセル番号 + 1（空とシート外は 0）
func tiledMap(m TileMapDef, ts obj, meta SheetMeta) obj {
	count := ts["tilecount"].(int)
	layers := []any{}
	for i, l := range m.Layers {
		data := make([]int, len(l.Tiles))
		for k, t := range l.Tiles {
			if t >= 0 && t < count {
				data[k] = t + 1
			}
		}
		layers = append(layers, obj{
			"type": "tilelayer", "id": i + 1, "name": l.Name, "visible": l.Visible, "opacity": 1,
			"x": 0, "y": 0, "width": m.Width, "height": m.Height, "data": data,
		})
	}
	return obj{
		"type": "map", "version": "1.10", "orientation": "orthogonal", "renderorder": "right-down", "infinite": false,
		"width": m.Width, "height": m.Height, "tilewidth": meta.CellWidth, "tileheight": meta.CellHeight,
		"nextlayerid": len(layers) + 1, "nextobjectid": 1, "layers": layers, "tilesets": []any{ts},
	}
}

// fileSafe はファイル名に使えない文字と空白を _ にする
func fileSafe(s string) string {
	t := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || unicode.IsSpace(r) || unicode.IsControl(r) {
			return '_'
		}
		return r
	}, s)
	if t == "" {
		return "map"
	}
	return t
}

// uniqueName は used にない名前にする（重なったら -2, -3 … を付ける）
func uniqueName(base string, used map[string]bool) string {
	name := base
	for n := 2; used[name]; n++ {
		name = base + "-" + strconv.Itoa(n)
	}
	used[name] = true
	return name
}

func engineJSON(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
	return b.Bytes()
}
