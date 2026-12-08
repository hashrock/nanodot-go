package main

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/nanodot-go/core"
)

// hoverInfo はカーソルの下のドット（ステータスバーに出す）
type hoverInfo struct {
	X, Y int
	OK   bool
}

// app はウィンドウが見せる状態。エディターは signal ではないので、変えたら changed で rev を進める
type app struct {
	ed *core.Editor
	// rev は表示に関わる状態が変わるたびに増える（テキストや再描画が追う）
	rev   *ui.Signal[int]
	hover *ui.Signal[hoverInfo]

	c   *ui.Context
	win *mygo.Window

	// シートの画像（GPU に送る、乗算済みの RGBA のタイル）。変わった範囲のタイルだけ作り直す
	tiles sheetTiles
	// mainTiles は市松模様を焼き込んだ不透明のタイル（メインの表示用）
	mainTiles sheetTiles
	// gridCache はメインのグリッド線を焼いた画像
	gridCache  gridCache
	bmpVersion int
	checker    *ui.Bitmap
	// クリップボードの画像（スタンプの影）
	clipBmp *ui.Bitmap
	clipSrc *core.Buffer

	mainEl ui.Element
	// mainOrigin はメインの要素の左上（描くときの座標）
	mainOrigin ui.Point
	// mainSize はメインの大きさ（倍率の表示が追う）
	mainSize ui.Reader[ui.Size]
	stockEl  ui.Element

	main  mainView
	stock stockView

	// 色
	colorMode *ui.Signal[int] // 0 RGB、1 HSL
	hsl       core.HSL        // HSL で動かしている間の値（無彩色でも色相を保つ）
	hexText   *ui.Signal[string]
	palette   *ui.Signal[string]
	// selectedSlot は選んでいるスロット（-1 はなし）
	selectedSlot int

	// 分割の位置
	rightWidth  *ui.Signal[float32]
	stockHeight *ui.Signal[float32]

	// 設定
	settingsOpen *ui.Signal[bool]
	settings     settingsForm
	// rightTab は右下のパネル（0 パレット、1 アニメ）
	rightTab      *ui.Signal[int]
	anim          animForm
	dragThreshold int
	status        *ui.Signal[string]

	// アプリの設定（prefs.go）。prefsPath が空なら読み書きしない（テスト）
	prefs     prefs
	prefsPath string
	// showAnnotations はストックとマップに注釈を出すか
	showAnnotations *ui.Signal[bool]
	// onionSkin はアニメのタブを開いているとき、メインに前後のコマを重ねるか
	onionSkin *ui.Signal[bool]
	// animPaused はアニメのプレビューを止めているか。止めている間は animStep 番目のコマを見せる
	animPaused *ui.Signal[bool]
	animStep   int
	// language は表示言語の設定（"" はシステムに従う）
	language *ui.Signal[string]
	// ann は注釈の編集ダイアログ
	ann annForm
	// flash は「使っている場所を点滅」の状態
	flash flashState
	// onion はオニオンスキンの画像のキャッシュ
	onion onionCache

	// マップの仮組み（メインの場所をマップに切り替える）
	maps    *core.MapSession
	mapMode *ui.Signal[bool]
	mapEl   ui.Element
	mapView mapView
	mapForm mapForm
	// sheetWatch はアプリの外で開いているシートが書き換えられたのを見張る
	sheetWatch *sheetWatcher
	prefsTimer *time.Timer
}

func newApp() *app {
	a := &app{
		ed:              core.NewEditor(256, 256),
		mainTiles:       sheetTiles{checker: true},
		rev:             ui.NewSignal(0),
		hover:           ui.NewSignal(hoverInfo{}),
		colorMode:       ui.NewSignal(0),
		hexText:         ui.NewSignal(""),
		palette:         ui.NewSignal(core.Palettes[0].Name),
		selectedSlot:    -1,
		rightWidth:      ui.NewSignal[float32](420),
		stockHeight:     ui.NewSignal[float32](380),
		settingsOpen:    ui.NewSignal(false),
		status:          ui.NewSignal(""),
		dragThreshold:   1,
		showAnnotations: ui.NewSignal(true),
		onionSkin:       ui.NewSignal(false),
		animPaused:      ui.NewSignal(false),
		language:        ui.NewSignal(""),
		mapMode:         ui.NewSignal(false),
	}
	a.stock.zoom = 2
	a.rightTab = ui.NewSignal(0)
	f0 := func() *ui.Signal[float64] { return ui.NewSignal(0.0) }
	a.anim = animForm{sel: ui.NewSignal(""), originX: f0(), originY: f0(), frameW: f0(), frameH: f0(), cols: f0(), rows: f0(),
		count: f0(), iv: f0(), name: ui.NewSignal(""), scale: ui.NewSignal("2")}
	a.ed.NewDocument(256, 256, 32, 32)
	a.maps = core.NewMapSession(a.ed)
	a.maps.LayerName = func(n int) string { return T("レイヤー %d", n) }
	a.mapView.zoom = 2
	a.mapForm = mapForm{sel: ui.NewSignal(""), name: ui.NewSignal(""), w: ui.NewSignal(20.0), h: ui.NewSignal(15.0), tool: ui.NewSignal(0), layerName: ui.NewSignal("")}
	a.ann = annForm{open: ui.NewSignal(false), title: ui.NewSignal(""), name: ui.NewSignal(""), passable: ui.NewSignal(true), z: ui.NewSignal(0.0)}
	a.checker = makeChecker()
	a.updateBitmap()
	a.syncColor()
	return a
}

// changed はエディターを変えたあとに呼ぶ。画像が変わっていれば GPU の画像を作り直し、表示を追わせる
func (a *app) changed() {
	if a.ed.PixelVersion != a.bmpVersion {
		a.updateBitmap()
	}
	if cb := a.ed.Clipboard(); cb != a.clipSrc {
		a.clipSrc = cb
		a.clipBmp = nil
		if cb != nil {
			a.clipBmp = ui.NewBitmap(toPremultiplied(cb)).Pixelated()
		}
	}
	// ストックでマーク位置を選び直したら、マップで拾ったブラシをやめてマーク範囲のセルに戻す
	if m := a.ed.Meta(); true {
		key := fmt.Sprint(m.Mark, m.LupeWidth, m.LupeHeight)
		if key != a.mapForm.lastMarkID {
			a.mapForm.lastMarkID = key
			a.maps.BrushOverride = nil
		}
	}
	if p := a.ed.Meta().Palette; p != a.palette.Peek() {
		a.palette.Set(p)
	}
	a.rev.Set(a.rev.Peek() + 1)
	a.updateTitle()
}

// strokeChanged は描いている途中（ペン・スタンプでなぞっている間）に呼ぶ。画素だけが変わるので、
// シートの画像を作り直してメインとストックだけを描き直す。changed と違って rev を進めないので、
// ツールバーやパネルなど rev を読む要素は描き直さない（iPad で 1 フレームを軽くする）。
// 描き終わったら changed を呼んで、取り消しのボタンやタイトルなどを追わせる
func (a *app) strokeChanged() {
	if a.ed.PixelVersion != a.bmpVersion {
		a.updateBitmap()
	}
	a.mainEl.Repaint()
	a.stockEl.Repaint()
}

func (a *app) updateBitmap() {
	a.bmpVersion = a.ed.PixelVersion
	dirty := a.ed.TakeDirty()
	a.tiles.update(a.ed.Image(), dirty)
	a.mainTiles.update(a.ed.Image(), dirty)
}

// makeChecker は透明の下に敷く市松模様（1 ピクセルが 1 マス。拡大して使う）
func makeChecker() *ui.Bitmap {
	const n = 512
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			v := uint8(0xff)
			if (x+y)%2 == 1 {
				v = 0xd6
			}
			o := (y*n + x) * 4
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = v, v, v, 255
		}
	}
	return ui.NewBitmap(img).Pixelated()
}

func (a *app) updateTitle() {
	if a.win == nil {
		return
	}
	a.win.SetTitle(a.documentName() + " — Nanodot")
	a.win.SetDocumentEdited(a.ed.IsDirty())
	if a.ed.FilePath != "" {
		a.win.SetRepresentedFile(a.ed.FilePath)
	}
}

func (a *app) documentName() string {
	if a.ed.FilePath == "" {
		return T("無題") + ".png"
	}
	return filepath.Base(a.ed.FilePath)
}

func (a *app) say(msg string) { a.status.Set(msg) }

// MARK: - 色

// setColor は描画色を変える（スライダー以外から。HSL の値も合わせる）
func (a *app) setColor(c core.RGBA) {
	a.ed.Color = c
	a.syncColor()
	a.changed()
}

func (a *app) syncColor() {
	c := a.ed.Color
	h := core.ToHSL(c)
	// 無彩色なら色相、黒・白なら彩度も前の値を残す
	if h.S < 0.0001 {
		h.H = a.hsl.H
		if h.L <= 0 || h.L >= 1 {
			h.S = a.hsl.S
		}
	}
	a.hsl = h
	a.hexText.Set(strings.TrimPrefix(c.Hex(), "#"))
}

// setHSL は HSL のスライダーから色を変える
func (a *app) setHSL(h core.HSL) {
	a.hsl = h
	a.ed.Color = h.RGBA(a.ed.Color.A)
	a.hexText.Set(strings.TrimPrefix(a.ed.Color.Hex(), "#"))
	a.changed()
}

func (a *app) applyHex() {
	if c, ok := core.ParseHex(a.hexText.Peek()); ok {
		a.setColor(c)
	} else {
		a.syncColor()
	}
}

// MARK: - 操作

func (a *app) setTool(t core.Tool) {
	a.ed.SetTool(t)
	a.ed.StampActive = false
	a.changed()
}

func (a *app) apply(op core.RegionOp) {
	if a.ed.IsEditing() {
		return
	}
	a.ed.Apply(op)
	a.changed()
}

// undo は取り消し。マップを出しているときはマップの取り消し（シートとは別の履歴）
func (a *app) undo() {
	if a.mapMode.Peek() {
		a.maps.Undo()
		a.mapChanged()
		return
	}
	a.main.reset(a)
	a.ed.Undo()
	a.changed()
}

func (a *app) redo() {
	if a.mapMode.Peek() {
		a.maps.Redo()
		a.mapChanged()
		return
	}
	a.main.reset(a)
	a.ed.Redo()
	a.changed()
}

// copySelection は選択範囲（なければマーク範囲）をコピーする
func (a *app) copySelection() {
	if b := a.ed.Copy(a.ed.TargetRect()); b != nil {
		a.setClipboard(b)
	}
	a.changed()
}

func (a *app) cutSelection() {
	if a.ed.IsEditing() {
		return
	}
	if b := a.ed.Cut(a.ed.TargetRect()); b != nil {
		a.setClipboard(b)
	}
	a.changed()
}

// setClipboard は内部のクリップボードに持ち、システムのクリップボードにも PNG で書く
func (a *app) setClipboard(b *core.Buffer) {
	a.ed.SetClipboard(b)
	if a.win == nil {
		return // テストなど、アプリのないとき
	}
	data, err := core.EncodePNG(b)
	if err != nil {
		return
	}
	go func() {
		_ = mygo.Clipboard.Write(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, data))))
	}()
}

// paste は ⌘V: 他のアプリでコピーされた画像があればそれを使い、スタンプモードに入る
func (a *app) paste() {
	own := a.ed.Clipboard()
	c := a.c
	if a.win == nil {
		a.enterStamp()
		return
	}
	go func() {
		data, err := mygo.Clipboard.ReadFormat(transfer.PNG)
		c.Post(func() {
			if err == nil && len(data) > 0 {
				if b, ok := core.DecodeImage(data); ok && (own == nil || !b.Equal(own)) {
					a.ed.SetClipboard(b)
				}
			}
			a.enterStamp()
		})
	}()
}

func (a *app) enterStamp() {
	if a.ed.Clipboard() != nil {
		a.ed.StampActive = true
		a.say(T("スタンプ: クリックで押す（⌥ で透明部分を抜く）。Esc か右クリックで抜ける"))
	}
	a.changed()
}

// escape は描きかけをやめる。スタンプモードなら抜け、中身を浮かせていればキャンセル、そうでなければ選択を解除する
func (a *app) escape() {
	a.main.cancel(a)
	switch {
	case a.ed.StampActive:
		a.ed.StampActive = false
	case a.ed.IsFloating():
		a.ed.CancelSelection()
	default:
		a.ed.SetSelection(nil)
	}
	a.changed()
}

func (a *app) commit() {
	a.ed.CommitSelection()
	a.changed()
}

// arrow は矢印キー: 選択範囲があれば中身を 1 ドット（Shift で 8）、なければマーク位置をスナップ単位（Shift でルーペサイズ）動かす
func (a *app) arrow(dx, dy int, shift bool) {
	if a.ed.IsEditing() {
		return
	}
	if a.ed.Tool() == core.ToolSelect && a.ed.Selection() != nil {
		n := 1
		if shift {
			n = 8
		}
		a.ed.NudgeSelection(dx*n, dy*n)
	} else if shift {
		m := a.ed.Meta()
		a.ed.SetMark(m.Mark.Add(core.Pt(dx*m.LupeWidth, dy*m.LupeHeight)))
		a.stock.scrollMarkToVisible(a)
	} else {
		a.ed.MoveMark(dx, dy)
		a.stock.scrollMarkToVisible(a)
	}
	a.changed()
}

func (a *app) lupeToCell() {
	m := a.ed.Meta()
	a.ed.SetLupe(m.CellWidth, m.CellHeight)
	a.ed.SetMark(m.Snapped(m.Mark))
	a.changed()
}

func (a *app) setSnap(s core.Snap) {
	a.ed.UpdateMeta(func(m *core.SheetMeta) { m.Snap = s })
	a.changed()
}

func (a *app) toggleGrid() {
	a.ed.UpdateMeta(func(m *core.SheetMeta) { m.ShowCellGrid = !m.ShowCellGrid })
	a.changed()
}

// MARK: - ファイル

func (a *app) newDocument(w, h, cw, ch int) {
	a.main.reset(a)
	a.ed.NewDocument(w, h, cw, ch)
	a.maps.SheetReplaced()
	a.stopWatch()
	a.stock.fitted = false
	a.syncColor()
	a.changed()
	a.selectAnim(-1)
}

func (a *app) openPath(path string) {
	img, meta, err := core.LoadSheet(path)
	if err != nil {
		a.alert(T("開けませんでした"), fmt.Sprintf("%s\n%v", filepath.Base(path), err))
		return
	}
	m := core.DefaultMeta()
	if meta != nil {
		m = *meta
	} else {
		// 素の画像: スロットは引き継ぐ
		m.Slots = append([]*core.RGBA(nil), a.ed.Meta().Slots...)
	}
	a.main.reset(a)
	a.ed.Load(img, m, path)
	a.maps.SheetReplaced()
	a.stock.fitted = false
	a.changed()
	a.selectAnim(0)
	a.addRecent(path)
	a.watchSheet()
	a.say(T("開きました: %s", path))
}

// confirmDiscard は保存していない変更があれば保存するか聞いてから fn を呼ぶ（キャンセルなら呼ばない）
func (a *app) confirmDiscard(fn func()) {
	if !a.ed.IsDirty() || a.win == nil {
		fn()
		return
	}
	go func() {
		res, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: a.win, Type: mygo.MessageWarning,
			Message: T("「%s」の変更を保存しますか？", a.documentName()),
			Detail:  T("保存しないと変更は失われます。"),
			Buttons: []string{T("保存"), T("保存しない"), T("キャンセル")}, DefaultButton: 0, CancelButton: 2, DestructiveButtons: []int{1},
		})
		if err != nil || res.Button == 2 {
			return
		}
		a.win.Update(func() {
			if res.Button == 0 {
				a.save()
				if a.ed.IsDirty() {
					return // 別名で保存のダイアログを出した、または保存できなかった
				}
			}
			fn()
		})
	}()
}

func (a *app) open() {
	c := a.c
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:  a.win,
			Title:   T("開く"),
			Filters: []mygo.FileFilter{{Name: T("画像"), Extensions: []string{"png", "gif", "jpg", "jpeg"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		c.Post(func() { a.confirmDiscard(func() { a.openPath(paths[0]) }) })
	}()
}

func (a *app) save() {
	if a.ed.FilePath == "" {
		a.saveAs()
		return
	}
	a.saveTo(a.ed.FilePath)
}

func (a *app) saveAs() {
	c := a.c
	name := a.documentName()
	dir := ""
	if a.ed.FilePath != "" {
		dir = filepath.Dir(a.ed.FilePath)
	}
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       T("別名で保存"),
			DefaultPath: filepath.Join(dir, name),
			Filters:     []mygo.FileFilter{{Name: "PNG", Extensions: []string{"png"}}},
		})
		if err != nil || path == "" {
			return
		}
		if !strings.EqualFold(filepath.Ext(path), ".png") {
			path += ".png"
		}
		c.Post(func() { a.saveTo(path) })
	}()
}

func (a *app) saveTo(path string) {
	// 保存するときは浮かせた中身を確定する
	a.ed.CommitSelection()
	if err := core.SaveSheet(a.ed.Image(), a.ed.Meta(), path); err != nil {
		a.alert(T("保存できませんでした"), err.Error())
		return
	}
	a.ed.MarkSaved(path)
	a.changed()
	a.addRecent(path)
	a.watchSheet()
	a.say(T("保存しました: %s", path))
}

// exportAnim は選んだアニメをアニメ GIF か APNG（format は "gif" / "png"）に書き出す
func (a *app) exportAnim(anim core.AnimDef, scale int, format string) {
	c := a.c
	frames := core.AnimFramesOf(anim, a.ed.Image(), scale)
	base := strings.TrimSuffix(a.documentName(), filepath.Ext(a.documentName()))
	title, filter := T("アニメ GIF を書き出す"), mygo.FileFilter{Name: "GIF", Extensions: []string{"gif"}}
	if format == "png" {
		title, filter = T("APNG を書き出す"), mygo.FileFilter{Name: "APNG", Extensions: []string{"png"}}
	}
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       title,
			DefaultPath: base + "-" + anim.Name + "." + format,
			Filters:     []mygo.FileFilter{filter},
		})
		if err != nil || path == "" {
			return
		}
		if format == "png" {
			err = core.WriteAPNG(frames, path)
		} else {
			err = core.WriteGIF(frames, path)
		}
		c.Post(func() {
			if err != nil {
				a.alert(T("書き出せませんでした"), err.Error())
			} else {
				a.say(T("書き出しました: %s", path))
			}
		})
	}()
}

func (a *app) alert(title, detail string) {
	if a.win == nil {
		a.say(title) // テストなど、アプリのないとき
		return
	}
	go func() {
		_, _ = mygo.Dialog.Message(mygo.MessageOptions{Parent: a.win, Type: mygo.MessageWarning, Message: title, Detail: detail})
	}()
}

// fileExists は開くときの確認用
func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
