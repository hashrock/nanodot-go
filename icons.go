package main

import (
	"embed"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Lucide のアイコン（ISC ライセンス。icons/lucide/LICENSE）。取り込み直すのは scripts/fetch-lucide.sh。
// SVG の stroke は currentColor なので、ui.Icon で描くと要素の文字色（ダークモードにも追従）になる

//go:embed icons/lucide/*.svg
var lucideFS embed.FS

func lucide(name string) *ui.SVG {
	b, err := lucideFS.ReadFile("icons/lucide/" + name + ".svg")
	if err != nil {
		panic("アイコンがない: " + name)
	}
	return ui.MustParseSVG(b)
}

var (
	icPen         = lucide("pencil")
	icEraser      = lucide("eraser")
	icFill        = lucide("paint-bucket")
	icLine        = lucide("slash")
	icRect        = lucide("square")
	icEllipse     = lucide("circle")
	icSelect      = lucide("square-dashed")
	icFlipH       = lucide("flip-horizontal-2")
	icFlipV       = lucide("flip-vertical-2")
	icRotateCW    = lucide("rotate-cw")
	icRotateCCW   = lucide("rotate-ccw")
	icLeft        = lucide("arrow-left")
	icRight       = lucide("arrow-right")
	icUp          = lucide("arrow-up")
	icDown        = lucide("arrow-down")
	icTrash       = lucide("trash-2")
	icPaint       = lucide("paint-roller")
	icUndo        = lucide("undo-2")
	icRedo        = lucide("redo-2")
	icCheck       = lucide("check")
	icX           = lucide("x")
	icZoomIn      = lucide("zoom-in")
	icZoomOut     = lucide("zoom-out")
	icFitWidth    = lucide("move-horizontal")
	icLupeCell    = lucide("scan")
	icTag         = lucide("tag")
	icMap         = lucide("map")
	icSettings    = lucide("settings")
	icEye         = lucide("eye")
	icEyeOff      = lucide("eye-off")
	icPlus        = lucide("plus")
	icMinus       = lucide("minus")
	icChevronUp   = lucide("chevron-up")
	icChevronDown = lucide("chevron-down")
	icDownload    = lucide("download")
	icPlay        = lucide("play")
	icPause       = lucide("pause")
	icStepBack    = lucide("step-back")
	icStepForward = lucide("step-forward")
	icImage       = lucide("image")
)

// iconStyle はボタンの中のアイコンの大きさ
var iconStyle = s.Of(s.Width(16), s.Height(16))

// iconButton はアイコンだけのボタン。label は読み上げとテストでの名前、tip はツールチップ（どちらも訳した文）
func iconButton[V ui.SVGValue](icon V, label, tip string) ui.Element {
	return ui.Button("").Label(label).Tooltip(tip).Style(smallButton, iconButtonStyle).
		Children(func() { ui.Icon(icon).Style(iconStyle) })
}

// iconTextButton はアイコンと文字のボタン
func iconTextButton(icon *ui.SVG, text, tip string) ui.Element {
	b := ui.Button("").Label(text).Style(smallButton, s.Gap(4)).
		Children(func() {
			ui.Icon(icon).Style(iconStyle)
			ui.Text(text).Style(s.NoWrap(true))
		})
	if tip != "" {
		b.Tooltip(tip)
	}
	return b
}

// iconButtonStyle はアイコンだけのボタン: 枠と地の色をなくし、ポインターが乗ったときと押したときだけ地を出す
var iconButtonStyle = s.Of(s.Padding(3, 5), s.BorderWidth(0), s.Background(s.Transparent),
	s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)))
