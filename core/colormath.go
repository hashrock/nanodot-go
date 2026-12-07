package core

import "math"

// HSL は色相・彩度・輝度（H: 0〜360、S・L: 0〜1）
type HSL struct {
	H, S, L float64
}

// ToHSL は RGB から HSL へ
func ToHSL(c RGBA) HSL {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	mx, mn := max(r, g, b), min(r, g, b)
	l := (mx + mn) / 2
	d := mx - mn
	if d <= 0 {
		return HSL{0, 0, l}
	}
	s := d / (1 - math.Abs(2*l-1))
	var h float64
	switch mx {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return HSL{h, s, l}
}

// RGBA は HSL から色を作る
func (c HSL) RGBA(alpha uint8) RGBA {
	ch := (1 - math.Abs(2*c.L-1)) * c.S
	hp := math.Mod(c.H, 360) / 60
	x := ch * (1 - math.Abs(math.Mod(hp, 2)-1))
	var r, g, b float64
	switch {
	case hp < 1:
		r, g, b = ch, x, 0
	case hp < 2:
		r, g, b = x, ch, 0
	case hp < 3:
		r, g, b = 0, ch, x
	case hp < 4:
		r, g, b = 0, x, ch
	case hp < 5:
		r, g, b = x, 0, ch
	default:
		r, g, b = ch, 0, x
	}
	m := c.L - ch/2
	q := func(v float64) uint8 { return uint8(max(0, min(255, math.Round((v+m)*255)))) }
	return RGBA{q(r), q(g), q(b), alpha}
}

// スロット（色の並び。nil は空き）への操作

// SlotGradient は範囲の両端の色の間を補間して埋める（両端が空なら何もしない）
func SlotGradient(slots []*RGBA, a, b int, hsl bool) []*RGBA {
	lo, hi := min(a, b), max(a, b)
	out := append([]*RGBA(nil), slots...)
	if lo < 0 || hi >= len(slots) || hi-lo < 2 || slots[lo] == nil || slots[hi] == nil {
		return out
	}
	ca, cb := *slots[lo], *slots[hi]
	for k := lo + 1; k < hi; k++ {
		t := float64(k-lo) / float64(hi-lo)
		var c RGBA
		if hsl {
			c = LerpHSL(ca, cb, t)
		} else {
			c = LerpRGB(ca, cb, t)
		}
		out[k] = &c
	}
	return out
}

func lerp8(a, b uint8, t float64) uint8 {
	return uint8(max(0, min(255, math.Round(float64(a)+(float64(b)-float64(a))*t))))
}

func LerpRGB(a, b RGBA, t float64) RGBA {
	return RGBA{lerp8(a.R, b.R, t), lerp8(a.G, b.G, t), lerp8(a.B, b.B, t), lerp8(a.A, b.A, t)}
}

// LerpHSL は色相を近い方向に回す。無彩色の側はもう一方の色相を使う
func LerpHSL(a, b RGBA, t float64) RGBA {
	ha, hb := ToHSL(a), ToHSL(b)
	if ha.S < 0.001 {
		ha.H = hb.H
	}
	if hb.S < 0.001 {
		hb.H = ha.H
	}
	dh := hb.H - ha.H
	if dh > 180 {
		dh -= 360
	} else if dh < -180 {
		dh += 360
	}
	h := math.Mod(ha.H+dh*t, 360)
	if h < 0 {
		h += 360
	}
	return HSL{h, ha.S + (hb.S-ha.S)*t, ha.L + (hb.L-ha.L)*t}.RGBA(lerp8(a.A, b.A, t))
}

// SlotReversed は範囲を逆順にする
func SlotReversed(slots []*RGBA, a, b int) []*RGBA {
	lo, hi := min(a, b), max(a, b)
	out := append([]*RGBA(nil), slots...)
	if lo < 0 || hi >= len(slots) {
		return out
	}
	for i, j := lo, hi; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// SlotMove は from のスロットを to へ。copy でなければ入れ替え
func SlotMove(slots []*RGBA, from, to int, copy bool) []*RGBA {
	out := append([]*RGBA(nil), slots...)
	if from == to || from < 0 || to < 0 || from >= len(slots) || to >= len(slots) {
		return out
	}
	if copy {
		out[to] = slots[from]
	} else {
		out[from], out[to] = out[to], out[from]
	}
	return out
}
