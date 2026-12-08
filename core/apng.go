package core

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image/png"
	"os"
)

// EncodeAPNG はコマをアニメ PNG（APNG。無限ループ）にする。コマは同じ大きさであること。
// 標準の image/png で 1 コマずつ PNG にし、その IDAT を fcTL / fdAT に組み直す
func EncodeAPNG(frames []ExportFrame) ([]byte, error) {
	if len(frames) == 0 {
		return nil, errors.New("コマがありません")
	}
	w, h := frames[0].Image.W, frames[0].Image.H
	var out bytes.Buffer
	out.WriteString("\x89PNG\r\n\x1a\n")
	seq := uint32(0)
	for i, f := range frames {
		if f.Image.W != w || f.Image.H != h {
			return nil, errors.New("コマの大きさがそろっていません")
		}
		var one bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&one, f.Image.ToNRGBA()); err != nil {
			return nil, err
		}
		chunks, err := pngChunks(one.Bytes())
		if err != nil {
			return nil, err
		}
		if i == 0 {
			// IHDR のあとに acTL（コマ数とループ回数 0 = 無限）
			writeChunk(&out, "IHDR", chunks[0].data)
			actl := make([]byte, 8)
			binary.BigEndian.PutUint32(actl[0:], uint32(len(frames)))
			writeChunk(&out, "acTL", actl)
		}
		fctl := make([]byte, 26)
		binary.BigEndian.PutUint32(fctl[0:], seq)
		seq++
		binary.BigEndian.PutUint32(fctl[4:], uint32(w))
		binary.BigEndian.PutUint32(fctl[8:], uint32(h))
		// 表示時間はミリ秒（分子 / 分母 = 秒）
		binary.BigEndian.PutUint16(fctl[20:], uint16(min(max(1, f.Duration), 65535)))
		binary.BigEndian.PutUint16(fctl[22:], 1000)
		fctl[24] = 1 // dispose: 背景（透明）に戻す
		fctl[25] = 0 // blend: 上書き
		writeChunk(&out, "fcTL", fctl)
		for _, c := range chunks {
			if c.kind != "IDAT" {
				continue
			}
			if i == 0 {
				writeChunk(&out, "IDAT", c.data)
				continue
			}
			d := make([]byte, 4+len(c.data))
			binary.BigEndian.PutUint32(d, seq)
			seq++
			copy(d[4:], c.data)
			writeChunk(&out, "fdAT", d)
		}
	}
	writeChunk(&out, "IEND", nil)
	return out.Bytes(), nil
}

// WriteAPNG は APNG をファイルに書く
func WriteAPNG(frames []ExportFrame, path string) error {
	data, err := EncodeAPNG(frames)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

type pngChunk struct {
	kind string
	data []byte
}

func pngChunks(b []byte) ([]pngChunk, error) {
	if len(b) < 8 {
		return nil, errors.New("PNG が短すぎます")
	}
	b = b[8:]
	var out []pngChunk
	for len(b) >= 12 {
		n := int(binary.BigEndian.Uint32(b))
		if len(b) < 12+n {
			return nil, errors.New("PNG のチャンクが壊れています")
		}
		out = append(out, pngChunk{string(b[4:8]), b[8 : 8+n]})
		b = b[12+n:]
	}
	if len(out) == 0 || out[0].kind != "IHDR" {
		return nil, errors.New("PNG に IHDR がありません")
	}
	return out, nil
}

func writeChunk(w *bytes.Buffer, kind string, data []byte) {
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], uint32(len(data)))
	w.Write(n[:])
	crc := crc32.NewIEEE()
	crc.Write([]byte(kind))
	crc.Write(data)
	w.WriteString(kind)
	w.Write(data)
	binary.BigEndian.PutUint32(n[:], crc.Sum32())
	w.Write(n[:])
}

// DecodeAPNGFrameCount は APNG のコマ数（acTL）を返す（テスト・確認用）
func DecodeAPNGFrameCount(b []byte) int {
	chunks, err := pngChunks(b)
	if err != nil {
		return 0
	}
	for _, c := range chunks {
		if c.kind == "acTL" && len(c.data) >= 4 {
			return int(binary.BigEndian.Uint32(c.data))
		}
	}
	return 0
}
