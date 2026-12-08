// nanodot-cli は Nanodot のシート（PNG と隣のサイドカー <名前>.nanodot）を、アプリを起動せずに直接読み書きするコマンド。
// AI エージェントやスクリプトから使う（Swift 版の MCP サーバーのツールに相当する操作）。
//
//	nanodot-cli <コマンド> <シート.png> [オプション]
//	nanodot-cli --skill    エージェント向けの使い方（Agent Skill の Markdown）
package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/hashrock/nanodot-go/core"
)

//go:embed skill.md
var skillText string

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, "nanodot-cli:", err)
		os.Exit(1)
	}
}

// command は 1 つのサブコマンド
type command struct {
	name, args, help string
	// exists が false ならファイルがなくてよい（new）
	exists bool
	run    func(c *ctx) error
	flags  func(fs *flag.FlagSet, c *ctx)
}

// ctx はコマンド 1 回の状態
type ctx struct {
	path   string
	img    *core.Buffer
	meta   core.SheetMeta
	out    io.Writer
	in     io.Reader
	fs     *flag.FlagSet
	values map[string]*string
	bools  map[string]*bool
	// 書き戻すもの
	writePNG, writeMeta bool
}

func (c *ctx) str(name, def, usage string) {
	c.values[name] = c.fs.String(name, def, usage)
}

func (c *ctx) flagBool(name, usage string) { c.bools[name] = c.fs.Bool(name, false, usage) }

func (c *ctx) has(name string) bool {
	found := false
	c.fs.Visit(func(f *flag.Flag) { found = found || f.Name == name })
	return found
}

func (c *ctx) get(name string) string { return *c.values[name] }

func (c *ctx) int(name string) (int, error) {
	v, err := strconv.Atoi(strings.TrimSpace(c.get(name)))
	if err != nil {
		return 0, fmt.Errorf("--%s は整数です（%q）", name, c.get(name))
	}
	return v, nil
}

func (c *ctx) need(names ...string) error {
	for _, n := range names {
		if !c.has(n) {
			return fmt.Errorf("--%s を指定してください", n)
		}
	}
	return nil
}

func (c *ctx) intOr(name string, def int) (int, error) {
	if !c.has(name) {
		return def, nil
	}
	return c.int(name)
}

func (c *ctx) color(name string) (core.RGBA, error) { return parseColor(c.get(name)) }

// parseColor は "#rrggbb" / "#rrggbbaa" / "transparent"
func parseColor(s string) (core.RGBA, error) {
	if strings.EqualFold(strings.TrimSpace(s), "transparent") {
		return core.Clear, nil
	}
	col, ok := core.ParseHex(s)
	if !ok {
		return core.RGBA{}, fmt.Errorf("色 %q は #rrggbb / #rrggbbaa / transparent で書いてください", s)
	}
	return col.Normalized(), nil
}

// region は --x --y --width --height（省略時はシート全体・右端・下端まで）をシートの中に切ったもの
func (c *ctx) region(maxPixels int) (core.Rect, error) {
	x, err := c.intOr("x", 0)
	if err != nil {
		return core.Rect{}, err
	}
	y, err := c.intOr("y", 0)
	if err != nil {
		return core.Rect{}, err
	}
	w, err := c.intOr("width", c.img.W-x)
	if err != nil {
		return core.Rect{}, err
	}
	h, err := c.intOr("height", c.img.H-y)
	if err != nil {
		return core.Rect{}, err
	}
	r := core.Rect{X: x, Y: y, W: w, H: h}.Intersect(c.img.Bounds())
	if r.IsEmpty() {
		return r, fmt.Errorf("範囲がシートの外です（シートは %d×%d）", c.img.W, c.img.H)
	}
	if r.W*r.H > maxPixels {
		return r, fmt.Errorf("範囲が大きすぎます（最大 %d ドット）。小さく分けてください", maxPixels)
	}
	return r, nil
}

func regionFlags(_ *flag.FlagSet, c *ctx) {
	c.str("x", "0", "左上の x（省略時 0）")
	c.str("y", "0", "左上の y（省略時 0）")
	c.str("width", "", "幅（省略時はシートの右端まで）")
	c.str("height", "", "高さ（省略時はシートの下端まで）")
}

func (c *ctx) json(v any) error {
	enc := json.NewEncoder(c.out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func (c *ctx) printf(format string, a ...any) error {
	_, err := fmt.Fprintf(c.out, format+"\n", a...)
	return err
}

// jsonArg は値が "-" なら標準入力から読む
func (c *ctx) jsonArg(name string, v any) error {
	s := c.get(name)
	var data []byte
	if s == "-" {
		b, err := io.ReadAll(c.in)
		if err != nil {
			return err
		}
		data = b
	} else {
		data = []byte(s)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("--%s の JSON が読めません: %v", name, err)
	}
	return nil
}

var commands []command

func init() {
	commands = []command{
		{name: "info", help: "シートの大きさ・セル・マーク範囲・パレット・アニメ / マップ / 注釈の数", exists: true, run: cmdInfo},
		{name: "new", args: "--width W --height H [--cell-width 32 --cell-height 32] [--force]", help: "空の（透明な）シートを作る", run: cmdNew,
			flags: func(_ *flag.FlagSet, c *ctx) {
				c.str("width", "", "幅")
				c.str("height", "", "高さ")
				c.str("cell-width", "32", "セルの幅")
				c.str("cell-height", "32", "セルの高さ")
				c.flagBool("force", "あっても上書きする")
			}},
		{name: "get-pixels", args: "[--x --y --width --height]", help: "範囲の画素。palette（色の一覧）と rows（各行の palette 番号を空白区切り）。最大 128×128", exists: true, run: cmdGetPixels, flags: regionFlags},
		{name: "set-pixels", args: "(--pixels JSON | --x X --y Y --palette 色,色 --row \"0 1 .\" ...)", help: "画素を置く", exists: true, run: cmdSetPixels,
			flags: func(fs *flag.FlagSet, c *ctx) {
				c.str("pixels", "", `[{"x":0,"y":0,"color":"#ff0000"}]（- で標準入力）`)
				c.str("x", "0", "rows の左上 x")
				c.str("y", "0", "rows の左上 y")
				c.str("palette", "", "rows の色の一覧（カンマ区切り）")
				fs.Var((*listFlag)(&rowsFlag), "row", `1 行分の palette 番号（空白区切り、"." は変えない）。行の数だけ繰り返す`)
			}},
		{name: "draw-shape", args: "--shape line|rect|ellipse --x1 --y1 --x2 --y2 --color C [--filled]", help: "直線・矩形・楕円（両端を含む 2 点）", exists: true, run: cmdDrawShape,
			flags: func(_ *flag.FlagSet, c *ctx) {
				c.str("shape", "", "line / rect / ellipse")
				for _, n := range []string{"x1", "y1", "x2", "y2"} {
					c.str(n, "", n)
				}
				c.str("color", "", "色")
				c.flagBool("filled", "矩形・楕円を塗りつぶす")
			}},
		{name: "fill", args: "--x --y --color C [--region x,y,w,h]", help: "(x, y) とつながった同じ色の範囲を塗りつぶす（4 近傍）", exists: true, run: cmdFill,
			flags: func(_ *flag.FlagSet, c *ctx) {
				c.str("x", "", "x")
				c.str("y", "", "y")
				c.str("color", "", "色")
				c.str("region", "", "塗る範囲を x,y,w,h に限る（省略時はシート全体）")
			}},
		{name: "fill-rect", args: "--x --y --width --height --color C", help: "範囲を 1 色で塗る（transparent で消去）", exists: true, run: cmdFillRect,
			flags: func(fs *flag.FlagSet, c *ctx) {
				regionFlags(fs, c)
				c.str("color", "", "色")
			}},
		{name: "copy-region", args: "--x --y --width --height --dest-x --dest-y [--transform none|flip_h|flip_v|rotate_cw|rotate_ccw] [--skip-transparent]",
			help: "範囲を別の場所に写す（反転・回転してから写せる）", exists: true, run: cmdCopyRegion,
			flags: func(fs *flag.FlagSet, c *ctx) {
				regionFlags(fs, c)
				c.str("dest-x", "", "写し先の左上 x")
				c.str("dest-y", "", "写し先の左上 y")
				c.str("transform", "none", "変形")
				c.flagBool("skip-transparent", "透明な画素は写さない")
			}},
		{name: "replace-color", args: "--from C --to C", help: "シート全体で色を置き換える", exists: true, run: cmdReplaceColor,
			flags: func(_ *flag.FlagSet, c *ctx) {
				c.str("from", "", "元の色")
				c.str("to", "", "新しい色")
			}},
		{name: "export-png", args: "--out 出力.png [--x --y --width --height] [--scale N]", help: "シート（または範囲）を拡大した PNG を書く（見た目の確認用）", exists: true, run: cmdExportPNG,
			flags: func(fs *flag.FlagSet, c *ctx) {
				regionFlags(fs, c)
				c.str("out", "", "書き出す PNG")
				c.str("scale", "1", "拡大率 1〜16")
			}},
		{name: "palette", help: "選んでいるパレット・その色・選べるパレット・スロット", exists: true, run: cmdPalette},
		{name: "set-palette", args: "[--palette 名前] [--slots 色,null,... --start N]", help: "サンプルパレットを選ぶ・スロット（64 個）に色を置く", exists: true, run: cmdSetPalette,
			flags: func(_ *flag.FlagSet, c *ctx) {
				c.str("palette", "", "パレットの名前")
				c.str("slots", "", "start から順に置く色（カンマ区切り。null で空にする）")
				c.str("start", "0", "slots を置き始める番号（0〜63）")
			}},
		{name: "annotations", help: "設定のあるセルの注釈（名前・通行可否・重なり順）", exists: true, run: cmdAnnotations},
		{name: "set-annotation", args: "--col --row [--name] [--passable true|false] [--z N]", help: "セルの注釈を設定（省略した項目はそのまま。すべて既定値にすると消える）", exists: true, run: cmdSetAnnotation,
			flags: func(_ *flag.FlagSet, c *ctx) {
				c.str("col", "", "セルの列")
				c.str("row", "", "セルの行")
				c.str("name", "", "名前")
				c.str("passable", "", "通行できるか（true / false）")
				c.str("z", "", "重なり順（0 が通常、大きいほど手前）")
			}},
		{name: "anims", help: "アニメの一覧（コマの座標を含む）", exists: true, run: cmdAnims},
		{name: "set-anim", args: "--name N [--mode grid|list] [--frame-width ...] [--frames JSON] [--delete]", help: "アニメを作る・変える（name で探し、なければ作る）", exists: true, run: cmdSetAnim,
			flags: func(_ *flag.FlagSet, c *ctx) {
				c.str("name", "", "名前")
				c.str("mode", "", "grid（簡易）か list（登録）")
				for _, n := range []string{"frame-width", "frame-height", "origin-x", "origin-y", "columns", "rows", "count", "interval"} {
					c.str(n, "", n)
				}
				c.str("frames", "", `list のコマ [{"x":0,"y":0,"duration":150}]（- で標準入力）`)
				c.flagBool("delete", "このアニメを消す")
			}},
		{name: "maps", help: "マップの一覧（番号・名前・大きさ・レイヤー名）", exists: true, run: cmdMaps},
		{name: "get-map", args: "[--map 名前か番号]", help: "マップのタイル。各レイヤーの rows は行ごとのセル番号（-1 は空）", exists: true, run: cmdGetMap,
			flags: func(_ *flag.FlagSet, c *ctx) {
				c.str("map", "", "マップの名前か番号（省略時は最初のマップ）")
			}},
		{name: "create-map", args: "--name N --width W --height H [--layers 2]", help: "マップを作る", exists: true, run: cmdCreateMap,
			flags: func(_ *flag.FlagSet, c *ctx) {
				c.str("name", "", "名前")
				c.str("width", "", "横のタイル数")
				c.str("height", "", "縦のタイル数")
				c.str("layers", "2", "レイヤー数")
			}},
		{name: "set-map-tiles", args: "[--map M] [--layer 0] --x --y --tiles '[[0,1],[-1,null]]' [--resize-width W --resize-height H]",
			help: "マップの (x, y) を左上にタイルを置く（-1 で消す、null で変えない）", exists: true, run: cmdSetMapTiles,
			flags: func(_ *flag.FlagSet, c *ctx) {
				c.str("map", "", "マップの名前か番号（省略時は最初のマップ）")
				c.str("layer", "0", "レイヤー番号（0 が一番下）")
				c.str("x", "", "左上 x（タイル単位）")
				c.str("y", "", "左上 y（タイル単位）")
				c.str("tiles", "", "行ごとのセル番号の 2 次元配列（- で標準入力）")
				c.str("resize-width", "", "先にマップの横幅を変える")
				c.str("resize-height", "", "先にマップの縦幅を変える")
			}},
		{name: "export-engine", args: "[--folder DIR]", help: "ゲームエンジン用データ（<名前>.atlas.json と <名前>.<マップ名>.tmj）を書き出す", exists: true, run: cmdExportEngine,
			flags: func(_ *flag.FlagSet, c *ctx) {
				c.str("folder", "", "書き出し先（省略時は PNG と同じフォルダー）")
			}},
	}
}

var rowsFlag []string

type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, "|") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

func usage(w io.Writer) {
	fmt.Fprintln(w, "使い方: nanodot-cli <コマンド> <シート.png> [オプション]")
	fmt.Fprintln(w, "        nanodot-cli --skill   （エージェント向けの使い方を出す）")
	fmt.Fprintln(w, "\n座標はシート左上が (0, 0) のドット単位。色は #rrggbb / #rrggbbaa / transparent。")
	fmt.Fprintln(w, "\nコマンド:")
	for _, c := range commands {
		fmt.Fprintf(w, "  %-15s %s\n", c.name, c.help)
		if c.args != "" {
			fmt.Fprintf(w, "  %-15s   %s\n", "", c.args)
		}
	}
}

func run(args []string, out io.Writer, in io.Reader) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		usage(out)
		return nil
	}
	if args[0] == "--skill" || args[0] == "-skill" {
		_, err := io.WriteString(out, skillText)
		return err
	}
	i := slices.IndexFunc(commands, func(c command) bool { return c.name == args[0] })
	if i < 0 {
		return fmt.Errorf("コマンド %q はありません（nanodot-cli --help）", args[0])
	}
	cmd := commands[i]
	c := &ctx{out: out, in: in, values: map[string]*string{}, bools: map[string]*bool{}}
	c.fs = flag.NewFlagSet(cmd.name, flag.ContinueOnError)
	c.fs.SetOutput(io.Discard)
	rowsFlag = nil
	if cmd.flags != nil {
		cmd.flags(c.fs, c)
	}
	// ファイルはオプションの前でも後でもよい
	rest := args[1:]
	var files []string
	for len(rest) > 0 {
		if err := c.fs.Parse(rest); err != nil {
			return fmt.Errorf("%s: %v（nanodot-cli --help）", cmd.name, err)
		}
		rest = c.fs.Args()
		if len(rest) > 0 {
			files = append(files, rest[0])
			rest = rest[1:]
		}
	}
	if len(files) != 1 {
		return fmt.Errorf("%s: シートの PNG を 1 つ指定してください", cmd.name)
	}
	c.path = files[0]
	if cmd.exists {
		img, meta, err := core.LoadSheet(c.path)
		if err != nil {
			return fmt.Errorf("%s を読めません: %v", c.path, err)
		}
		c.img = img
		c.meta = core.DefaultMeta()
		if meta != nil {
			c.meta = *meta
		}
	}
	if err := cmd.run(c); err != nil {
		return err
	}
	return c.save()
}

// save は変えたものだけ書き戻す。画素だけ変えたときはサイドカーに触らない
func (c *ctx) save() error {
	if c.writePNG {
		if strings.ToLower(filepath.Ext(c.path)) != ".png" {
			return errors.New("書き込めるのは .png だけです")
		}
		data, err := core.EncodePNG(c.img)
		if err != nil {
			return err
		}
		if err := core.WriteFileAtomic(c.path, data); err != nil {
			return err
		}
	}
	if c.writeMeta {
		js, err := core.EncodeMeta(c.meta)
		if err != nil {
			return err
		}
		return core.WriteFileAtomic(core.SidecarPath(c.path), js)
	}
	return nil
}

// MARK: - コマンド

func cmdInfo(c *ctx) error {
	m := c.meta
	_, err := os.Stat(core.SidecarPath(c.path))
	return c.json(map[string]any{
		"file": c.path, "sidecar": core.SidecarPath(c.path), "has_sidecar": err == nil,
		"width": c.img.W, "height": c.img.H,
		"cell_width": m.CellWidth, "cell_height": m.CellHeight,
		"sheet_columns": m.Columns(c.img.W), "sheet_rows": m.Rows(c.img.H),
		"mark":    map[string]int{"x": m.Mark.X, "y": m.Mark.Y, "width": m.LupeWidth, "height": m.LupeHeight},
		"palette": m.Palette,
		"anims":   len(m.Anims), "maps": len(m.Maps), "annotations": len(m.Annotations),
	})
}

func cmdNew(c *ctx) error {
	if err := c.need("width", "height"); err != nil {
		return err
	}
	if _, err := os.Stat(c.path); err == nil && !*c.bools["force"] {
		return fmt.Errorf("%s はもうあります（上書きするなら --force）", c.path)
	}
	w, err := c.int("width")
	if err != nil {
		return err
	}
	h, err := c.int("height")
	if err != nil {
		return err
	}
	if w < 1 || h < 1 || w > 8192 || h > 8192 {
		return errors.New("大きさは 1〜8192 です")
	}
	cw, err := c.int("cell-width")
	if err != nil {
		return err
	}
	ch, err := c.int("cell-height")
	if err != nil {
		return err
	}
	ed := core.NewEditor(w, h)
	ed.NewDocument(w, h, cw, ch)
	c.img, c.meta = ed.Image(), ed.Meta()
	c.writePNG, c.writeMeta = true, true
	return c.printf("%s（%d×%d、セル %d×%d）を作りました", c.path, w, h, max(1, cw), max(1, ch))
}

func cmdGetPixels(c *ctx) error {
	r, err := c.region(128 * 128)
	if err != nil {
		return err
	}
	var palette []string
	index := map[core.RGBA]int{}
	rows := []string{}
	for y := r.Y; y < r.MaxY(); y++ {
		row := make([]string, 0, r.W)
		for x := r.X; x < r.MaxX(); x++ {
			col := c.img.At(x, y)
			i, ok := index[col]
			if !ok {
				i = len(palette)
				index[col] = i
				palette = append(palette, colorString(col))
			}
			row = append(row, strconv.Itoa(i))
		}
		rows = append(rows, strings.Join(row, " "))
	}
	return c.json(map[string]any{"x": r.X, "y": r.Y, "width": r.W, "height": r.H, "palette": palette, "rows": rows})
}

func colorString(col core.RGBA) string {
	if col.A == 0 {
		return "transparent"
	}
	if col.A == 255 {
		return col.Hex()[:7]
	}
	return col.Hex()
}

type pixel struct {
	p   core.Point
	col core.RGBA
}

func cmdSetPixels(c *ctx) error {
	var px []pixel
	switch {
	case c.has("pixels"):
		var list []struct {
			X, Y  *int
			Color string
		}
		if err := c.jsonArg("pixels", &list); err != nil {
			return err
		}
		for i, it := range list {
			if it.X == nil || it.Y == nil {
				return fmt.Errorf("pixels[%d] に x / y がありません", i)
			}
			col, err := parseColor(it.Color)
			if err != nil {
				return fmt.Errorf("pixels[%d]: %v", i, err)
			}
			px = append(px, pixel{core.Pt(*it.X, *it.Y), col})
		}
	case len(rowsFlag) > 0:
		var pal []core.RGBA
		for _, s := range strings.Split(c.get("palette"), ",") {
			if strings.TrimSpace(s) == "" {
				continue
			}
			col, err := parseColor(s)
			if err != nil {
				return err
			}
			pal = append(pal, col)
		}
		ox, err := c.int("x")
		if err != nil {
			return err
		}
		oy, err := c.int("y")
		if err != nil {
			return err
		}
		for dy, row := range rowsFlag {
			for dx, tok := range strings.Fields(row) {
				if tok == "." {
					continue
				}
				i, err := strconv.Atoi(tok)
				if err != nil || i < 0 || i >= len(pal) {
					return fmt.Errorf("row %d の %s は palette にありません", dy, tok)
				}
				px = append(px, pixel{core.Pt(ox+dx, oy+dy), pal[i]})
			}
		}
	default:
		return errors.New("--pixels か --row（と --palette）を指定してください")
	}
	if len(px) > 65536 {
		return errors.New("一度に置けるのは 65536 ドットまでです")
	}
	n := 0
	for _, p := range px {
		if c.img.Contains(p.p.X, p.p.Y) {
			c.img.Set(p.p.X, p.p.Y, p.col)
			n++
		}
	}
	c.writePNG = true
	return c.printf("%d ドットを置きました（シートの外 %d）", n, len(px)-n)
}

func (c *ctx) points(names ...string) ([]int, error) {
	if err := c.need(names...); err != nil {
		return nil, err
	}
	var out []int
	for _, n := range names {
		v, err := c.int(n)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func (c *ctx) plot(pts []core.Point, col core.RGBA) int {
	n := 0
	for _, p := range pts {
		if c.img.Contains(p.X, p.Y) {
			c.img.Set(p.X, p.Y, col)
			n++
		}
	}
	c.writePNG = true
	return n
}

func cmdDrawShape(c *ctx) error {
	v, err := c.points("x1", "y1", "x2", "y2")
	if err != nil {
		return err
	}
	if err := c.need("shape", "color"); err != nil {
		return err
	}
	col, err := c.color("color")
	if err != nil {
		return err
	}
	tools := map[string]core.Tool{"line": core.ToolLine, "rect": core.ToolRect, "ellipse": core.ToolEllipse}
	t, ok := tools[c.get("shape")]
	if !ok {
		return fmt.Errorf("--shape %s は line / rect / ellipse のどれかです", c.get("shape"))
	}
	n := c.plot(core.ShapePoints(t, core.Pt(v[0], v[1]), core.Pt(v[2], v[3]), *c.bools["filled"]), col)
	return c.printf("%d ドット描きました", n)
}

func parseRect(s string) (core.Rect, error) {
	f := strings.Split(s, ",")
	if len(f) != 4 {
		return core.Rect{}, fmt.Errorf("範囲 %q は x,y,w,h で書いてください", s)
	}
	var v [4]int
	for i, t := range f {
		n, err := strconv.Atoi(strings.TrimSpace(t))
		if err != nil {
			return core.Rect{}, fmt.Errorf("範囲 %q は x,y,w,h で書いてください", s)
		}
		v[i] = n
	}
	return core.Rect{X: v[0], Y: v[1], W: v[2], H: v[3]}, nil
}

func cmdFill(c *ctx) error {
	v, err := c.points("x", "y")
	if err != nil {
		return err
	}
	if err := c.need("color"); err != nil {
		return err
	}
	col, err := c.color("color")
	if err != nil {
		return err
	}
	clip := c.img.Bounds()
	if c.has("region") {
		if clip, err = parseRect(c.get("region")); err != nil {
			return err
		}
	}
	pts := core.FloodRegion(c.img, core.Pt(v[0], v[1]), clip)
	if len(pts) == 0 {
		return errors.New("(x, y) が範囲の外です")
	}
	return c.printf("%d ドット塗りました", c.plot(pts, col))
}

func cmdFillRect(c *ctx) error {
	if err := c.need("x", "y", "width", "height", "color"); err != nil {
		return err
	}
	r, err := c.region(1 << 26)
	if err != nil {
		return err
	}
	col, err := c.color("color")
	if err != nil {
		return err
	}
	c.img.Fill(r, col)
	c.writePNG = true
	return c.printf("x=%d y=%d %d×%d を塗りました", r.X, r.Y, r.W, r.H)
}

func cmdCopyRegion(c *ctx) error {
	if err := c.need("x", "y", "width", "height"); err != nil {
		return err
	}
	d, err := c.points("dest-x", "dest-y")
	if err != nil {
		return err
	}
	r, err := c.region(1 << 26)
	if err != nil {
		return err
	}
	buf := c.img.Copy(r)
	switch c.get("transform") {
	case "none", "":
	case "flip_h":
		buf = buf.FlippedH()
	case "flip_v":
		buf = buf.FlippedV()
	case "rotate_cw":
		buf = buf.RotatedCW()
	case "rotate_ccw":
		buf = buf.RotatedCCW()
	default:
		return fmt.Errorf("--transform %s は none / flip_h / flip_v / rotate_cw / rotate_ccw のどれかです", c.get("transform"))
	}
	c.img.Paste(buf, core.Pt(d[0], d[1]), *c.bools["skip-transparent"], nil)
	c.writePNG = true
	return c.printf("%d×%d を (%d, %d) に写しました", buf.W, buf.H, d[0], d[1])
}

func cmdReplaceColor(c *ctx) error {
	if err := c.need("from", "to"); err != nil {
		return err
	}
	from, err := c.color("from")
	if err != nil {
		return err
	}
	to, err := c.color("to")
	if err != nil {
		return err
	}
	n := 0
	for i, p := range c.img.Pix {
		if p.Normalized() == from {
			c.img.Pix[i] = to
			n++
		}
	}
	c.writePNG = n > 0
	return c.printf("%d ドット置き換えました", n)
}

func cmdExportPNG(c *ctx) error {
	if err := c.need("out"); err != nil {
		return err
	}
	r, err := c.region(1 << 24)
	if err != nil {
		return err
	}
	s, err := c.int("scale")
	if err != nil {
		return err
	}
	s = max(1, min(16, s))
	data, err := core.EncodePNG(c.img.Copy(r).Scaled(s))
	if err != nil {
		return err
	}
	if err := os.WriteFile(c.get("out"), data, 0o644); err != nil {
		return err
	}
	return c.printf("%s に書きました（x=%d y=%d %d×%d、%d 倍）", c.get("out"), r.X, r.Y, r.W, r.H, s)
}

func cmdPalette(c *ctx) error {
	var names []string
	for _, p := range core.Palettes {
		names = append(names, p.Name)
	}
	var cols []string
	for _, col := range core.PaletteNamed(c.meta.Palette).Colors {
		cols = append(cols, colorString(col))
	}
	slots := make([]any, core.SlotCount)
	for i, s := range c.meta.Slots {
		if s != nil && i < len(slots) {
			slots[i] = colorString(*s)
		}
	}
	return c.json(map[string]any{"palette": c.meta.Palette, "palette_colors": cols, "available_palettes": names, "slots": slots})
}

func cmdSetPalette(c *ctx) error {
	if !c.has("palette") && !c.has("slots") {
		return errors.New("--palette か --slots を指定してください")
	}
	if c.has("palette") {
		name := core.CurrentPaletteName(c.get("palette"))
		if !slices.ContainsFunc(core.Palettes, func(p core.SamplePalette) bool { return p.Name == name }) {
			return fmt.Errorf("パレット %s はありません（nanodot-cli palette で一覧）", name)
		}
		c.meta.Palette = name
	}
	if c.has("slots") {
		start, err := c.int("start")
		if err != nil {
			return err
		}
		slots := slices.Clone(c.meta.Slots)
		for i, s := range strings.Split(c.get("slots"), ",") {
			k := start + i
			if k < 0 || k >= len(slots) {
				continue
			}
			s = strings.TrimSpace(s)
			if s == "null" || s == "" {
				slots[k] = nil
				continue
			}
			col, err := parseColor(s)
			if err != nil {
				return err
			}
			slots[k] = &col
		}
		c.meta.Slots = slots
	}
	c.writeMeta = true
	return c.printf("更新しました")
}

func cmdAnnotations(c *ctx) error {
	list := c.meta.Annotations
	if list == nil {
		list = []core.CellAnnotation{}
	}
	return c.json(list)
}

func cmdSetAnnotation(c *ctx) error {
	v, err := c.points("col", "row")
	if err != nil {
		return err
	}
	a := c.meta.Annotation(v[0], v[1])
	if c.has("name") {
		a.Name = c.get("name")
	}
	if c.has("passable") {
		b, err := strconv.ParseBool(c.get("passable"))
		if err != nil {
			return errors.New("--passable は true か false です")
		}
		a.Passable = b
	}
	if c.has("z") {
		if a.Z, err = c.int("z"); err != nil {
			return err
		}
	}
	c.meta.SetAnnotation(a)
	c.writeMeta = true
	return c.printf("セル (%d, %d) を更新しました", a.Col, a.Row)
}

func cmdAnims(c *ctx) error {
	out := []any{}
	for _, an := range c.meta.Anims {
		fs := []any{}
		for _, f := range an.ResolvedFrames() {
			fs = append(fs, map[string]int{"x": f.X, "y": f.Y, "duration": f.Duration})
		}
		out = append(out, map[string]any{"name": an.Name, "mode": an.Mode, "frame_width": an.FrameWidth, "frame_height": an.FrameHeight, "frames": fs})
	}
	return c.json(out)
}

func cmdSetAnim(c *ctx) error {
	if err := c.need("name"); err != nil {
		return err
	}
	name := c.get("name")
	i := slices.IndexFunc(c.meta.Anims, func(a core.AnimDef) bool { return a.Name == name })
	c.writeMeta = true
	if *c.bools["delete"] {
		if i < 0 {
			return fmt.Errorf("アニメ %s はありません", name)
		}
		c.meta.Anims = slices.Delete(slices.Clone(c.meta.Anims), i, i+1)
		return c.printf("%s を消しました", name)
	}
	an := core.NewAnimDef(name, c.meta.CellWidth, c.meta.CellHeight)
	if i >= 0 {
		an = c.meta.Anims[i]
	}
	if c.has("mode") {
		switch m := core.AnimMode(c.get("mode")); m {
		case core.AnimGrid, core.AnimList:
			an.Mode = m
		default:
			return errors.New("--mode は grid か list です")
		}
	}
	ints := []struct {
		name string
		dst  *int
		min  int
	}{
		{"frame-width", &an.FrameWidth, 1}, {"frame-height", &an.FrameHeight, 1},
		{"origin-x", &an.OriginX, -1 << 30}, {"origin-y", &an.OriginY, -1 << 30},
		{"columns", &an.Columns, 1}, {"rows", &an.Rows, 1}, {"count", &an.Count, 1}, {"interval", &an.Interval, 10},
	}
	for _, f := range ints {
		if c.has(f.name) {
			v, err := c.int(f.name)
			if err != nil {
				return err
			}
			*f.dst = max(f.min, v)
		}
	}
	if c.has("frames") {
		var list []struct {
			X, Y     *int
			Duration *int
		}
		if err := c.jsonArg("frames", &list); err != nil {
			return err
		}
		an.Frames = []core.AnimFrame{}
		for k, f := range list {
			if f.X == nil || f.Y == nil {
				return fmt.Errorf("frames[%d] に x / y がありません", k)
			}
			d := 150
			if f.Duration != nil {
				d = max(10, *f.Duration)
			}
			an.Frames = append(an.Frames, core.AnimFrame{X: *f.X, Y: *f.Y, Duration: d})
		}
		if !c.has("mode") {
			an.Mode = core.AnimList
		}
	}
	if i >= 0 {
		c.meta.Anims[i] = an
	} else {
		c.meta.Anims = append(c.meta.Anims, an)
	}
	return c.printf("%s: %d コマ", name, len(an.ResolvedFrames()))
}

func cmdMaps(c *ctx) error {
	out := []any{}
	for i, m := range c.meta.Maps {
		var layers []string
		for _, l := range m.Layers {
			layers = append(layers, l.Name)
		}
		out = append(out, map[string]any{"index": i, "name": m.Name, "width": m.Width, "height": m.Height, "layers": layers})
	}
	return c.json(out)
}

func (c *ctx) findMap() (int, error) {
	maps := c.meta.Maps
	if len(maps) == 0 {
		return 0, errors.New("マップがありません。create-map で作ってください")
	}
	if !c.has("map") || c.get("map") == "" {
		return 0, nil
	}
	key := c.get("map")
	if i := slices.IndexFunc(maps, func(m core.TileMapDef) bool { return m.Name == key }); i >= 0 {
		return i, nil
	}
	if i, err := strconv.Atoi(key); err == nil && i >= 0 && i < len(maps) {
		return i, nil
	}
	return 0, fmt.Errorf("マップ %s が見つかりません（名前か番号）", key)
}

func cmdGetMap(c *ctx) error {
	i, err := c.findMap()
	if err != nil {
		return err
	}
	m := c.meta.Maps[i]
	layers := []any{}
	for _, l := range m.Layers {
		rows := make([][]int, m.Height)
		for y := range m.Height {
			rows[y] = l.Tiles[y*m.Width : (y+1)*m.Width]
		}
		layers = append(layers, map[string]any{"name": l.Name, "visible": l.Visible, "rows": rows})
	}
	return c.json(map[string]any{"index": i, "name": m.Name, "width": m.Width, "height": m.Height,
		"sheet_columns": c.meta.Columns(c.img.W), "layers": layers})
}

func cmdCreateMap(c *ctx) error {
	if err := c.need("name"); err != nil {
		return err
	}
	v, err := c.points("width", "height")
	if err != nil {
		return err
	}
	layers, err := c.int("layers")
	if err != nil {
		return err
	}
	m := core.NewTileMap(c.get("name"), min(v[0], core.MaxMapSize), min(v[1], core.MaxMapSize), layers,
		func(n int) string { return "レイヤー " + strconv.Itoa(n) })
	c.meta.Maps = append(c.meta.Maps, m)
	c.writeMeta = true
	return c.printf("マップ %s（%d×%d、レイヤー %d）を作りました。番号は %d", m.Name, m.Width, m.Height, len(m.Layers), len(c.meta.Maps)-1)
}

func cmdSetMapTiles(c *ctx) error {
	i, err := c.findMap()
	if err != nil {
		return err
	}
	m := c.meta.Maps[i].Clone()
	if c.has("resize-width") || c.has("resize-height") {
		w, err := c.intOr("resize-width", m.Width)
		if err != nil {
			return err
		}
		h, err := c.intOr("resize-height", m.Height)
		if err != nil {
			return err
		}
		m.Resize(w, h)
	}
	layer, err := c.int("layer")
	if err != nil {
		return err
	}
	if layer < 0 || layer >= len(m.Layers) {
		return fmt.Errorf("レイヤー %d はありません（0〜%d）", layer, len(m.Layers)-1)
	}
	if !c.has("tiles") {
		if c.has("resize-width") || c.has("resize-height") {
			c.meta.Maps[i] = m
			c.writeMeta = true
			return c.printf("%s を %d×%d にしました", m.Name, m.Width, m.Height)
		}
		return errors.New("--tiles を指定してください")
	}
	o, err := c.points("x", "y")
	if err != nil {
		return err
	}
	var rows [][]*int
	if err := c.jsonArg("tiles", &rows); err != nil {
		return err
	}
	n := 0
	for dy, row := range rows {
		for dx, t := range row {
			if t == nil || !m.Contains(o[0]+dx, o[1]+dy) {
				continue
			}
			m.Set(layer, o[0]+dx, o[1]+dy, max(-1, *t))
			n++
		}
	}
	c.meta.Maps[i] = m
	c.writeMeta = true
	return c.printf("%s のレイヤー %d に %d タイル置きました", m.Name, layer, n)
}

func cmdExportEngine(c *ctx) error {
	dir := filepath.Dir(c.path)
	if c.has("folder") {
		dir = c.get("folder")
	}
	// 書き出し先のフォルダーがなければ作る
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("フォルダー %s を作れません: %v", dir, err)
	}
	names, err := core.WriteEngineFiles(filepath.Base(c.path), c.img.W, c.img.H, c.meta, dir)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		return c.printf("書き出すものがありません（アニメ・名前付きセル・マップがない）")
	}
	return c.printf("%s に書き出しました: %s", dir, strings.Join(names, ", "))
}
