// Package core は Nanodot の UI に依存しないエンジン（Swift 版の NanodotCore の移植）。
package core

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// RGBA は非乗算アルファの 8bit RGBA。完全透明（A == 0）は RGB を問わず同じ色として扱う。
type RGBA struct {
	R, G, B, A uint8
}

var (
	Clear = RGBA{}
	Black = RGBA{0, 0, 0, 255}
	White = RGBA{255, 255, 255, 255}
)

// RGB は不透明な色
func RGB(r, g, b uint8) RGBA { return RGBA{r, g, b, 255} }

func (c RGBA) IsTransparent() bool { return c.A == 0 }

// Normalized は透明なら RGB を 0 にそろえる
func (c RGBA) Normalized() RGBA {
	if c.A == 0 {
		return Clear
	}
	return c
}

// Hex は "#rrggbbaa"
func (c RGBA) Hex() string { return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A) }

// ParseHex は "#rrggbb" または "#rrggbbaa" を読む
func ParseHex(s string) (RGBA, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 && len(s) != 8 {
		return RGBA{}, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return RGBA{}, false
	}
	if len(s) == 6 {
		return RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}, true
	}
	return RGBA{uint8(v >> 24), uint8(v >> 16), uint8(v >> 8), uint8(v)}, true
}

// SortKey は並べ替え用のキー（無彩色 → 色相 12 区分 → 明度）
func (c RGBA) SortKey() [3]int {
	if c.A == 0 {
		return [3]int{-2, 0, 0}
	}
	rf, gf, bf := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	mx, mn := max(rf, gf, bf), min(rf, gf, bf)
	lum := int((0.299*rf + 0.587*gf + 0.114*bf) * 1000)
	d := mx - mn
	if d < 0.08 {
		return [3]int{-1, lum, int(c.A)}
	}
	var h float64
	switch mx {
	case rf:
		h = (gf - bf) / d
	case gf:
		h = (bf-rf)/d + 2
	default:
		h = (rf-gf)/d + 4
	}
	h = math.Mod(h*60, 360)
	if h < 0 {
		h += 360
	}
	return [3]int{int(h / 30), lum, int(c.A)}
}

// Point はドット単位の点
type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

func Pt(x, y int) Point { return Point{x, y} }

func (a Point) Add(b Point) Point { return Point{a.X + b.X, a.Y + b.Y} }
func (a Point) Sub(b Point) Point { return Point{a.X - b.X, a.Y - b.Y} }

// Rect はドット単位の矩形
type Rect struct {
	X, Y, W, H int
}

// RectCorner は 2 点を対角とする矩形（両端を含む）
func RectCorner(a, b Point) Rect {
	return Rect{min(a.X, b.X), min(a.Y, b.Y), absInt(a.X-b.X) + 1, absInt(a.Y-b.Y) + 1}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (r Rect) Origin() Point  { return Point{r.X, r.Y} }
func (r Rect) MaxX() int      { return r.X + r.W }
func (r Rect) MaxY() int      { return r.Y + r.H }
func (r Rect) IsEmpty() bool  { return r.W <= 0 || r.H <= 0 }
func (r Rect) String() string { return fmt.Sprintf("(%d,%d %dx%d)", r.X, r.Y, r.W, r.H) }

func (r Rect) Contains(p Point) bool {
	return p.X >= r.X && p.Y >= r.Y && p.X < r.MaxX() && p.Y < r.MaxY()
}

func (r Rect) Intersect(o Rect) Rect {
	nx, ny := max(r.X, o.X), max(r.Y, o.Y)
	mx, my := min(r.MaxX(), o.MaxX()), min(r.MaxY(), o.MaxY())
	if mx > nx && my > ny {
		return Rect{nx, ny, mx - nx, my - ny}
	}
	return Rect{}
}

func (r Rect) Union(o Rect) Rect {
	if r.IsEmpty() {
		return o
	}
	if o.IsEmpty() {
		return r
	}
	nx, ny := min(r.X, o.X), min(r.Y, o.Y)
	return Rect{nx, ny, max(r.MaxX(), o.MaxX()) - nx, max(r.MaxY(), o.MaxY()) - ny}
}

func (r Rect) UnionPoint(p Point) Rect { return r.Union(Rect{p.X, p.Y, 1, 1}) }

func (r Rect) Offset(dx, dy int) Rect { return Rect{r.X + dx, r.Y + dy, r.W, r.H} }

// Buffer は RGBA の画素バッファ（左上原点、行優先）
type Buffer struct {
	W, H int
	Pix  []RGBA
}

// NewBuffer は fill で埋めたバッファを作る
func NewBuffer(w, h int, fill ...RGBA) *Buffer {
	w, h = max(0, w), max(0, h)
	b := &Buffer{W: w, H: h, Pix: make([]RGBA, w*h)}
	if len(fill) > 0 {
		c := fill[0].Normalized()
		if c != Clear {
			for i := range b.Pix {
				b.Pix[i] = c
			}
		}
	}
	return b
}

// BufferOf は画素の並びからバッファを作る（透明はそろえる）
func BufferOf(w, h int, px []RGBA) *Buffer {
	if len(px) != w*h {
		panic("core: 画素数が大きさと合わない")
	}
	b := &Buffer{W: w, H: h, Pix: make([]RGBA, len(px))}
	for i, c := range px {
		b.Pix[i] = c.Normalized()
	}
	return b
}

func (b *Buffer) Clone() *Buffer {
	return &Buffer{W: b.W, H: b.H, Pix: append([]RGBA(nil), b.Pix...)}
}

func (b *Buffer) Bounds() Rect { return Rect{0, 0, b.W, b.H} }

func (b *Buffer) Contains(x, y int) bool { return x >= 0 && y >= 0 && x < b.W && y < b.H }

// At は範囲外なら透明
func (b *Buffer) At(x, y int) RGBA {
	if !b.Contains(x, y) {
		return Clear
	}
	return b.Pix[y*b.W+x]
}

// Set は範囲外なら何もしない
func (b *Buffer) Set(x, y int, c RGBA) {
	if b.Contains(x, y) {
		b.Pix[y*b.W+x] = c.Normalized()
	}
}

// Equal は大きさと画素が同じか
func (b *Buffer) Equal(o *Buffer) bool {
	if b == nil || o == nil {
		return b == o
	}
	if b.W != o.W || b.H != o.H {
		return false
	}
	for i := range b.Pix {
		if b.Pix[i] != o.Pix[i] {
			return false
		}
	}
	return true
}

// Copy は矩形を切り出す（はみ出た部分は透明）
func (b *Buffer) Copy(r Rect) *Buffer {
	out := NewBuffer(r.W, r.H)
	src := r.Intersect(b.Bounds())
	if src.IsEmpty() {
		return out
	}
	for y := src.Y; y < src.MaxY(); y++ {
		so := y * b.W
		doff := (y-r.Y)*out.W - r.X
		copy(out.Pix[doff+src.X:doff+src.MaxX()], b.Pix[so+src.X:so+src.MaxX()])
	}
	return out
}

// Paste は別のバッファを貼る。skipTransparent なら透明画素は下を残す。clip があればその外には書かない。
// 戻り値は実際に書いた範囲
func (b *Buffer) Paste(src *Buffer, p Point, skipTransparent bool, clip *Rect) Rect {
	dst := Rect{p.X, p.Y, src.W, src.H}.Intersect(b.Bounds())
	if clip != nil {
		dst = dst.Intersect(*clip)
	}
	if dst.IsEmpty() {
		return Rect{}
	}
	for y := dst.Y; y < dst.MaxY(); y++ {
		so := (y-p.Y)*src.W - p.X
		doff := y * b.W
		for x := dst.X; x < dst.MaxX(); x++ {
			c := src.Pix[so+x]
			if skipTransparent && c.A == 0 {
				continue
			}
			b.Pix[doff+x] = c
		}
	}
	return dst
}

func (b *Buffer) Fill(r Rect, c RGBA) {
	d := r.Intersect(b.Bounds())
	if d.IsEmpty() {
		return
	}
	c = c.Normalized()
	for y := d.Y; y < d.MaxY(); y++ {
		for x := d.X; x < d.MaxX(); x++ {
			b.Pix[y*b.W+x] = c
		}
	}
}

func (b *Buffer) FlippedH() *Buffer {
	o := b.Clone()
	for y := 0; y < b.H; y++ {
		for x := 0; x < b.W; x++ {
			o.Pix[y*b.W+x] = b.Pix[y*b.W+(b.W-1-x)]
		}
	}
	return o
}

func (b *Buffer) FlippedV() *Buffer {
	o := b.Clone()
	for y := 0; y < b.H; y++ {
		copy(o.Pix[y*b.W:(y+1)*b.W], b.Pix[(b.H-1-y)*b.W:(b.H-y)*b.W])
	}
	return o
}

// RotatedCW は時計回りに 90° 回転（幅と高さが入れ替わる）
func (b *Buffer) RotatedCW() *Buffer {
	o := NewBuffer(b.H, b.W)
	for y := 0; y < b.H; y++ {
		for x := 0; x < b.W; x++ {
			o.Pix[x*o.W+(b.H-1-y)] = b.Pix[y*b.W+x]
		}
	}
	return o
}

func (b *Buffer) RotatedCCW() *Buffer {
	o := NewBuffer(b.H, b.W)
	for y := 0; y < b.H; y++ {
		for x := 0; x < b.W; x++ {
			o.Pix[(b.W-1-x)*o.W+y] = b.Pix[y*b.W+x]
		}
	}
	return o
}

// Shifted は回り込みありで平行移動
func (b *Buffer) Shifted(dx, dy int) *Buffer {
	if b.W <= 0 || b.H <= 0 {
		return b.Clone()
	}
	o := b.Clone()
	for y := 0; y < b.H; y++ {
		sy := ((y-dy)%b.H + b.H) % b.H
		for x := 0; x < b.W; x++ {
			sx := ((x-dx)%b.W + b.W) % b.W
			o.Pix[y*b.W+x] = b.Pix[sy*b.W+sx]
		}
	}
	return o
}

// Scaled は整数倍に拡大（最近傍）
func (b *Buffer) Scaled(s int) *Buffer {
	if s <= 1 {
		return b.Clone()
	}
	o := NewBuffer(b.W*s, b.H*s)
	for y := 0; y < o.H; y++ {
		for x := 0; x < o.W; x++ {
			o.Pix[y*o.W+x] = b.Pix[(y/s)*b.W+x/s]
		}
	}
	return o
}

// DiffBounds は 2 つのバッファで異なる画素を含む最小の矩形（同じ大きさであること）。within があればその中だけ見る
func (b *Buffer) DiffBounds(o *Buffer, within *Rect) Rect {
	if b.W != o.W || b.H != o.H {
		panic("core: 大きさの違うバッファは比べられない")
	}
	area := b.Bounds()
	if within != nil {
		area = within.Intersect(area)
	}
	if area.IsEmpty() {
		return Rect{}
	}
	minX, minY, maxX, maxY := math.MaxInt, math.MaxInt, -1, -1
	for y := area.Y; y < area.MaxY(); y++ {
		off := y * b.W
		for x := area.X; x < area.MaxX(); x++ {
			if b.Pix[off+x] != o.Pix[off+x] {
				minX, maxX = min(minX, x), max(maxX, x)
				minY, maxY = min(minY, y), max(maxY, y)
			}
		}
	}
	if maxX < 0 {
		return Rect{}
	}
	return Rect{minX, minY, maxX - minX + 1, maxY - minY + 1}
}
