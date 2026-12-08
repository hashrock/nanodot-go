package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

// ErrUnreadable は画像を読めなかったとき
var ErrUnreadable = errors.New("画像を読み込めませんでした")

// SidecarExtension はサイドカーの拡張子
const SidecarExtension = "nanodot"

// SidecarPath は foo.png → foo.nanodot。名前が書類と同じで拡張子が 1 段だけ違うこと（Swift 版の App Sandbox の関連ファイルの条件）
func SidecarPath(path string) string {
	return strings.TrimSuffix(path, filepath.Ext(path)) + "." + SidecarExtension
}

// LegacySidecarPath は古い名前のサイドカー: foo.png → foo.nanodot.json（読むだけ）
func LegacySidecarPath(path string) string {
	return strings.TrimSuffix(path, filepath.Ext(path)) + ".nanodot.json"
}

// LoadSheet は画像と設定を読む。設定は <名前>.nanodot を優先し、なければ古い <名前>.nanodot.json。
// どちらも読めなければ meta は nil（素の画像として開く）
func LoadSheet(path string) (*Buffer, *SheetMeta, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrUnreadable, err)
	}
	img, ok := DecodeImage(data)
	if !ok {
		return nil, nil, ErrUnreadable
	}
	for _, p := range []string{SidecarPath(path), LegacySidecarPath(path)} {
		if js, err := os.ReadFile(p); err == nil {
			if m, ok := DecodeMeta(js); ok {
				return img, m, nil
			}
		}
	}
	return img, nil, nil
}

// DecodeMeta はサイドカーの JSON を読む（壊れていれば false）
func DecodeMeta(js []byte) (*SheetMeta, bool) {
	var m SheetMeta
	if err := json.Unmarshal(js, &m); err != nil {
		return nil, false
	}
	return &m, true
}

// EncodeMeta はサイドカーの JSON を作る
func EncodeMeta(m SheetMeta) ([]byte, error) { return json.Marshal(m) }

// SaveSheet は PNG と隣のサイドカー（<名前>.nanodot）を書く。古い名前のサイドカーには触らない
func SaveSheet(img *Buffer, meta SheetMeta, path string) error {
	pngData, err := EncodePNG(img)
	if err != nil {
		return err
	}
	js, err := EncodeMeta(meta)
	if err != nil {
		return err
	}
	if err := writeAtomic(path, pngData); err != nil {
		return err
	}
	return writeAtomic(SidecarPath(path), js)
}

// writeAtomic は一時ファイルに書いてから置き換える。一時ファイルを置けないときは直接書く
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".nanodot-*")
	if err != nil {
		return os.WriteFile(path, data, 0o644)
	}
	tmp := f.Name()
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr == nil && cerr == nil {
		_ = os.Chmod(tmp, 0o644)
		if err := os.Rename(tmp, path); err == nil {
			return nil
		}
	}
	os.Remove(tmp)
	return os.WriteFile(path, data, 0o644)
}

// ToNRGBA は非乗算 RGBA の image.NRGBA を作る
func (b *Buffer) ToNRGBA() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, b.W, b.H))
	for i, c := range b.Pix {
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = c.R, c.G, c.B, c.A
	}
	return img
}

// FromImage は任意の画像をバッファにする。8bit の非乗算 RGBA ならそのままの値を読む（乗算による誤差を避ける）
func FromImage(img image.Image) *Buffer {
	r := img.Bounds()
	b := NewBuffer(r.Dx(), r.Dy())
	if n, ok := img.(*image.NRGBA); ok {
		for y := 0; y < b.H; y++ {
			row := n.Pix[(y)*n.Stride:]
			for x := 0; x < b.W; x++ {
				o := x * 4
				b.Pix[y*b.W+x] = RGBA{row[o], row[o+1], row[o+2], row[o+3]}.Normalized()
			}
		}
		return b
	}
	for y := 0; y < b.H; y++ {
		for x := 0; x < b.W; x++ {
			c := color.NRGBAModel.Convert(img.At(r.Min.X+x, r.Min.Y+y)).(color.NRGBA)
			b.Pix[y*b.W+x] = RGBA{c.R, c.G, c.B, c.A}.Normalized()
		}
	}
	return b
}

// DecodeImage は PNG・GIF・JPEG を読む
func DecodeImage(data []byte) (*Buffer, bool) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, false
	}
	return FromImage(img), true
}

// EncodePNG は素の PNG（RGBA）にする
func EncodePNG(b *Buffer) ([]byte, error) {
	if b.W <= 0 || b.H <= 0 {
		return nil, errors.New("画像を書き出せませんでした")
	}
	var w bytes.Buffer
	if err := png.Encode(&w, b.ToNRGBA()); err != nil {
		return nil, err
	}
	return w.Bytes(), nil
}

// ExportFrame は書き出すアニメのコマ（画像と表示時間ミリ秒）
type ExportFrame struct {
	Image    *Buffer
	Duration int
}

// AnimFramesOf はアニメのコマを拡大して切り出す
func AnimFramesOf(a AnimDef, img *Buffer, scale int) []ExportFrame {
	var out []ExportFrame
	for _, f := range a.ResolvedFrames() {
		out = append(out, ExportFrame{img.Copy(a.RectOf(f)).Scaled(max(1, scale)), f.Duration})
	}
	return out
}

// WriteGIF はアニメ GIF を書く（色が 255 を超えるコマは近い色に寄せる）
func WriteGIF(frames []ExportFrame, path string) error {
	if len(frames) == 0 {
		return errors.New("コマがありません")
	}
	g := &gif.GIF{LoopCount: 0}
	for _, f := range frames {
		pal := color.Palette{color.NRGBA{}}
		index := map[RGBA]uint8{Clear: 0}
		for _, c := range f.Image.Pix {
			if c.A == 0 {
				continue
			}
			o := RGBA{c.R, c.G, c.B, 255}
			if _, ok := index[o]; !ok && len(pal) < 256 {
				index[o] = uint8(len(pal))
				pal = append(pal, color.NRGBA{c.R, c.G, c.B, 255})
			}
		}
		pm := image.NewPaletted(image.Rect(0, 0, f.Image.W, f.Image.H), pal)
		for i, c := range f.Image.Pix {
			if c.A == 0 {
				continue
			}
			if k, ok := index[RGBA{c.R, c.G, c.B, 255}]; ok {
				pm.Pix[i] = k
			} else {
				pm.Pix[i] = uint8(pal.Index(color.NRGBA{c.R, c.G, c.B, 255}))
			}
		}
		g.Image = append(g.Image, pm)
		g.Delay = append(g.Delay, max(1, (f.Duration+5)/10))
		g.Disposal = append(g.Disposal, gif.DisposalBackground)
	}
	var w bytes.Buffer
	if err := gif.EncodeAll(&w, g); err != nil {
		return err
	}
	return os.WriteFile(path, w.Bytes(), 0o644)
}

// WritePNGSequence は dir/base_000.png, ... を書き出し、書いたファイルを返す
func WritePNGSequence(frames []ExportFrame, dir, base string) ([]string, error) {
	digits := max(3, len(fmt.Sprint(len(frames)-1)))
	var out []string
	for i, f := range frames {
		data, err := EncodePNG(f.Image)
		if err != nil {
			return out, err
		}
		p := filepath.Join(dir, fmt.Sprintf("%s_%0*d.png", base, digits, i))
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return out, err
		}
		out = append(out, p)
	}
	return out, nil
}

// WriteFileAtomic は一時ファイルに書いてから置き換える（CLI など外から使う）
func WriteFileAtomic(path string, data []byte) error { return writeAtomic(path, data) }
