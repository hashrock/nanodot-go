package core

import "strings"

// SamplePalette は選んで使う固定パレット
type SamplePalette struct {
	Name   string
	Colors []RGBA
}

func newPalette(name, hex string) SamplePalette {
	p := SamplePalette{Name: name}
	for _, h := range strings.Fields(hex) {
		if c, ok := ParseHex(h); ok {
			p.Colors = append(p.Colors, c)
		}
	}
	return p
}

// renamedPalettes は名前を変えたパレットの、古い名前 → 今の名前。古いサイドカーに残っている名前を読むため
var renamedPalettes = map[string]string{
	"ゲームボーイ": "緑の濃淡", // 0.4.0 までの名前
}

// CurrentPaletteName は古い名前なら今の名前にする
func CurrentPaletteName(name string) string {
	if n, ok := renamedPalettes[name]; ok {
		return n
	}
	return name
}

// PaletteNamed は名前のパレット（なければ最初のもの）
func PaletteNamed(name string) SamplePalette {
	name = CurrentPaletteName(name)
	for _, p := range Palettes {
		if p.Name == name {
			return p
		}
	}
	return Palettes[0]
}

// Palettes は同梱のパレット。名前はサイドカー（meta.palette）に保存されるので Swift 版と同じ値にする
var Palettes = []SamplePalette{
	newPalette("PICO-8", "000000 1d2b53 7e2553 008751 ab5236 5f574f c2c3c7 fff1e8 ff004d ffa300 ffec27 00e436 29adff 83769c ff77a8 ffccaa"),
	newPalette("DawnBringer 16", "140c1c 442434 30346d 4e4a4e 854c30 346524 d04648 757161 597dce d27d2c 8595a1 6daa2c d2aa99 6dc2ca dad45e deeed6"),
	newPalette("Sweetie 16", "1a1c2c 5d275d b13e53 ef7d57 ffcd75 a7f070 38b764 257179 29366f 3b5dc9 41a6f6 73eff7 f4f4f4 94b0c2 566c86 333c57"),
	newPalette("DawnBringer 32", "000000 222034 45283c 663931 8f563b df7126 d9a066 eec39a fbf236 99e550 6abe30 37946e 4b692f 524b24 323c39 3f3f74 306082 5b6ee1 639bff 5fcde4 cbdbfc ffffff 9badb7 847e87 696a6a 595652 76428a ac3232 d95763 d77bba 8f974a 8a6f30"),
	newPalette("ENDESGA 32", "be4a2f d77643 ead4aa e4a672 b86f50 733e39 3e2731 a22633 e43b44 f77622 feae34 fee761 63c74d 3e8948 265c42 193c3e 124e89 0099db 2ce8f5 ffffff c0cbdc 8b9bb4 5a6988 3a4466 262b44 181425 ff0044 68386c b55088 f6757a e8b796 c28569"),
	newPalette("緑の濃淡", "0f380f 306230 8bac0f 9bbc0f"),
}
