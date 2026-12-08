package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hashrock/nanodot-go/core"
)

func cli(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := run(args, &out, strings.NewReader("")); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return out.String()
}

func cliErr(t *testing.T, args ...string) error {
	t.Helper()
	var out bytes.Buffer
	return run(args, &out, strings.NewReader(""))
}

// new → 描く → info / get-pixels で確かめる
func TestNewDrawInfo(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "hero.png")
	cli(t, "new", p, "--width", "64", "--height", "32", "--cell-width", "16", "--cell-height", "16")
	if err := cliErr(t, "new", p, "--width", "8", "--height", "8"); err == nil {
		t.Error("あるファイルを上書きしてはいけない")
	}
	cli(t, "set-pixels", p, "--pixels", `[{"x":1,"y":2,"color":"#ff004d"}]`)
	cli(t, "set-pixels", "--x", "4", "--y", "0", "--palette", "#000000,#ffec27cc", "--row", ". 0 1", p)
	cli(t, "draw-shape", p, "--shape", "line", "--x1", "0", "--y1", "10", "--x2", "7", "--y2", "10", "--color", "#29adff")
	cli(t, "fill-rect", p, "--x", "16", "--y", "16", "--width", "4", "--height", "4", "--color", "#00e436")
	cli(t, "fill", p, "--x", "40", "--y", "20", "--color", "#ffffff", "--region", "32,16,16,16")
	cli(t, "copy-region", p, "--x", "0", "--y", "0", "--width", "8", "--height", "8", "--dest-x", "56", "--dest-y", "0", "--transform", "flip_h")
	cli(t, "replace-color", p, "--from", "#29adff", "--to", "#1d2b53")

	var info struct {
		Width, Height, Cell_width, Sheet_columns int
	}
	_ = json.Unmarshal([]byte(cli(t, "info", p)), &info)
	if info.Width != 64 || info.Height != 32 || info.Cell_width != 16 || info.Sheet_columns != 4 {
		t.Errorf("info %+v", info)
	}
	img, _, err := core.LoadSheet(p)
	if err != nil {
		t.Fatal(err)
	}
	check := func(x, y int, want string) {
		t.Helper()
		if got := colorString(img.At(x, y)); got != want {
			t.Errorf("(%d,%d) = %s, want %s", x, y, got, want)
		}
	}
	check(1, 2, "#ff004d")
	check(4, 0, "transparent")
	check(5, 0, "#000000")
	check(6, 0, "#ffec27cc")
	check(3, 10, "#1d2b53")
	check(17, 17, "#00e436")
	check(47, 31, "#ffffff")
	check(31, 31, "transparent")
	check(62, 2, "#ff004d") // 左右反転して写した (1,2)

	var px struct {
		Palette []string
		Rows    []string
	}
	_ = json.Unmarshal([]byte(cli(t, "get-pixels", p, "--x", "0", "--y", "2", "--width", "3", "--height", "1")), &px)
	if strings.Join(px.Palette, ",") != "transparent,#ff004d" || px.Rows[0] != "0 1 0" {
		t.Errorf("get-pixels %+v", px)
	}
	out := filepath.Join(dir, "look.png")
	cli(t, "export-png", p, "--out", out, "--scale", "4", "--width", "8", "--height", "8")
	look, _, _ := core.LoadSheet(out)
	if look.W != 32 || colorString(look.At(5, 9)) != "#ff004d" {
		t.Errorf("export-png %dx%d", look.W, look.H)
	}
}

// 画素だけ変えてもサイドカーには触らない。設定を変えても Swift 版の知らないキーは残る
func TestKeepsSwiftSidecar(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "s.png")
	data, _ := core.EncodePNG(core.NewBuffer(64, 64))
	_ = os.WriteFile(p, data, 0o644)
	side := `{"cellWidth":32,"cellHeight":32,"snap":"cell/2","futureKey":{"a":[1,2]},"annotations":[{"col":1,"row":0,"name":"木","passable":false,"z":0}],"maps":[],"anims":[],"slots":[]}`
	sp := core.SidecarPath(p)
	_ = os.WriteFile(sp, []byte(side), 0o644)

	cli(t, "set-pixels", p, "--pixels", `[{"x":0,"y":0,"color":"#ffffff"}]`)
	if b, _ := os.ReadFile(sp); string(b) != side {
		t.Fatal("画素だけ変えたのにサイドカーが変わった")
	}
	cli(t, "set-annotation", p, "--col", "0", "--row", "1", "--passable", "false", "--z", "2")
	cli(t, "create-map", p, "--name", "村", "--width", "4", "--height", "3")
	cli(t, "set-map-tiles", p, "--map", "村", "--layer", "1", "--x", "1", "--y", "1", "--tiles", `[[0,null,3],[-1,1]]`)
	cli(t, "set-anim", p, "--name", "歩き", "--frames", `[{"x":0,"y":0},{"x":32,"y":0,"duration":80}]`)
	cli(t, "set-palette", p, "--palette", "ゲームボーイ", "--slots", "#ff0000,null,#00ff00", "--start", "62")

	b, _ := os.ReadFile(sp)
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(b, &raw)
	if string(raw["futureKey"]) == "" || !strings.Contains(string(raw["futureKey"]), `[`) {
		t.Errorf("知らないキーが消えた: %s", b)
	}
	m, ok := core.DecodeMeta(b)
	if !ok {
		t.Fatal("サイドカーが読めない")
	}
	if len(m.Annotations) != 2 || m.Annotations[0].Name != "木" || m.Annotations[1].Z != 2 {
		t.Errorf("注釈 %+v", m.Annotations)
	}
	if m.Maps[0].Tile(1, 1, 1) != 0 || m.Maps[0].Tile(1, 2, 1) != -1 || m.Maps[0].Tile(1, 3, 1) != 3 || m.Maps[0].Tile(1, 2, 2) != 1 {
		t.Errorf("タイル %v", m.Maps[0].Layers[1].Tiles)
	}
	if m.Anims[0].Mode != core.AnimList || m.Anims[0].Frames[0].Duration != 150 || m.Anims[0].Frames[1].Duration != 80 {
		t.Errorf("アニメ %+v", m.Anims[0])
	}
	if m.Palette != "緑の濃淡" || m.Slots[62] == nil || m.Slots[63] != nil {
		t.Errorf("パレット %s", m.Palette)
	}
	if m.Snap != core.SnapCell(2) {
		t.Error("スナップが変わった")
	}
	var maps []struct{ Name string }
	_ = json.Unmarshal([]byte(cli(t, "maps", p)), &maps)
	if len(maps) != 1 || maps[0].Name != "村" {
		t.Errorf("maps %v", maps)
	}
	var got struct{ Layers []struct{ Rows [][]int } }
	_ = json.Unmarshal([]byte(cli(t, "get-map", p, "--map", "0")), &got)
	if got.Layers[1].Rows[1][3] != 3 {
		t.Errorf("get-map %v", got)
	}

	exp := filepath.Join(dir, "out")
	_ = os.Mkdir(exp, 0o755)
	msg := cli(t, "export-engine", p, "--folder", exp)
	if !strings.Contains(msg, "s.atlas.json") || !strings.Contains(msg, "s.村.tmj") {
		t.Errorf("export-engine: %s", msg)
	}
	if _, err := os.Stat(filepath.Join(exp, "s.村.tmj")); err != nil {
		t.Error(err)
	}
}

func TestErrorsAndSkill(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.png")
	cli(t, "new", p, "--width", "8", "--height", "8")
	for _, args := range [][]string{
		{"nope", p},
		{"info"},
		{"set-pixels", p},
		{"draw-shape", p, "--shape", "star", "--x1", "0", "--y1", "0", "--x2", "1", "--y2", "1", "--color", "#000000"},
		{"fill-rect", p, "--x", "0", "--y", "0", "--width", "2", "--height", "2", "--color", "red"},
		{"get-pixels", p, "--x", "100"},
		{"get-map", p},
		{"info", filepath.Join(dir, "none.png")},
	} {
		if err := cliErr(t, args...); err == nil {
			t.Errorf("%v はエラーになるはず", args)
		}
	}
	s := cli(t, "--skill")
	if !strings.HasPrefix(s, "---\nname: nanodot\n") || !strings.Contains(s, "セル番号") {
		t.Error("--skill の形式")
	}
}
