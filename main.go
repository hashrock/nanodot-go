// Nanodot（Go 版）: ゲーム用スプライトシートを描くドット絵ツール。MyGo のネイティブ UI で作る
package main

import (
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	// MyGo の部品の文言の日本語訳
	_ "github.com/egoist/mygo/locales/ja"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hashrock/nanodot-go/core"
)

var page = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch))

// view はウィンドウの中身を作る（ウィンドウを開くとき 1 回だけ走る）
func (a *app) view() {
	a.c = ui.Current()
	// スペースを押しているかを知るため、キーの記録を始めておく
	ui.Untrack(func() bool { return a.c.KeyDown(ui.KeySpace) })
	a.settings = settingsForm{
		cellW: ui.NewSignal(0.0), cellH: ui.NewSignal(0.0), lupeW: ui.NewSignal(0.0), lupeH: ui.NewSignal(0.0),
		sheetW: ui.NewSignal(0.0), sheetH: ui.NewSignal(0.0), threshold: ui.NewSignal(1.0),
		gridOn: ui.NewSignal(true), snap: ui.NewSignal(""), lang: ui.NewSignal(""),
	}
	a.shortcuts()
	// 表示言語を変えたら中身を作り直す（文言は作るときに決まるため）
	ui.DynamicOn(a.language.Get, func(string) { a.content() })
}

// content はウィンドウの中身（表示言語を変えるたびに作り直す）
func (a *app) content() {
	// 表示に関わる状態が変わったら、描いている要素を描き直す
	ui.Effect(func() {
		a.rev.Get()
		a.rightTab.Get()
		a.showAnnotations.Get()
		a.onionSkin.Get()
		a.mainEl.Repaint()
		a.stockEl.Repaint()
		a.mapEl.Repaint()
	})
	// 分割の位置は次回も同じにする
	ui.Watch(func() [2]float32 { return [2]float32{a.rightWidth.Get(), a.stockHeight.Get()} }, func(v, prev [2]float32) {
		if v != prev {
			a.savePrefsSoon()
		}
	})
	ui.Column().Style(page).Children(func() {
		a.toolbar()
		ui.Split(a.rightWidth, func() {
			// メインの場所は、シートの編集とマップの仮組みを切り替える
			ui.Show(a.mapMode.Get, a.mapPane, a.mainCanvas)
		}, func() {
			ui.SplitVertical(a.stockHeight, a.stockPane, func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch), s.Background(s.Palette.Background)).Children(func() {
					a.colorPicker()
					ui.Box().Style(s.Width(1), s.Background(s.Palette.Border))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Cache().Children(func() {
						ui.Segmented(a.rightTab, T("パレット"), T("アニメ")).Style(s.FontSize(11), s.Margin(8, 8, 0, 8))
						ui.Show(func() bool { return a.rightTab.Get() == 0 }, a.palettePanel, a.animPanel)
					})
				})
			}).Style(s.Width(s.Fill), s.Height(s.Fill))
		}).Second().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))
		a.statusBar()
	})
	a.settingsDialog()
	a.annotationDialog()
}

// shortcuts はキー操作（SPEC の「ツール」「マーク位置とルーペ」「選択範囲」）
func (a *app) shortcuts() {
	// 1 文字のキーは、文字を打てるところにフォーカスがあるときは効かせない
	key := func(mods ui.Modifiers, k ui.Key, fn func()) {
		ui.Shortcut(mods, k, func() {
			if a.c.FocusTakesText() {
				return
			}
			fn()
		})
	}
	tool := func(t core.Tool) func() { return func() { a.setTool(t) } }
	key(0, ui.KeyB, tool(core.ToolPen))
	key(0, ui.KeyP, tool(core.ToolPen))
	key(0, ui.KeyE, tool(core.ToolEraser))
	key(0, ui.KeyG, tool(core.ToolFill))
	key(0, ui.KeyL, tool(core.ToolLine))
	key(0, ui.KeyR, tool(core.ToolRect))
	key(0, ui.KeyO, tool(core.ToolEllipse))
	key(0, ui.KeyM, tool(core.ToolSelect))
	for _, d := range []struct {
		k      ui.Key
		dx, dy int
	}{{ui.KeyLeft, -1, 0}, {ui.KeyRight, 1, 0}, {ui.KeyUp, 0, -1}, {ui.KeyDown, 0, 1}} {
		key(0, d.k, func() { a.arrow(d.dx, d.dy, false) })
		key(ui.Shift, d.k, func() { a.arrow(d.dx, d.dy, true) })
	}
	key(0, ui.KeyEscape, a.escape)
	key(0, ui.KeyEnter, a.commit)
	key(0, ui.KeyBackspace, func() { a.apply(core.RegionOp{Kind: core.OpClear}) })
	key(0, ui.KeyDelete, func() { a.apply(core.RegionOp{Kind: core.OpClear}) })
	key(ui.Alt, ui.KeyBackspace, func() { a.apply(core.RegionOp{Kind: core.OpFill}) })
	key(ui.Alt, ui.KeyDelete, func() { a.apply(core.RegionOp{Kind: core.OpFill}) })
	key(ui.Cmd, ui.KeyZ, a.undo)
	key(ui.Cmd|ui.Shift, ui.KeyZ, a.redo)
	key(ui.Cmd, ui.KeyC, a.copySelection)
	key(ui.Cmd, ui.KeyX, a.cutSelection)
	key(ui.Cmd, ui.KeyV, a.paste)
	key(ui.Cmd, ui.KeyEnter, func() { a.setSlot(a.selectedSlot, &a.ed.Color) })
	ui.Shortcut(ui.Cmd, ui.KeyS, a.save)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyS, a.saveAs)
	ui.Shortcut(ui.Cmd, ui.KeyO, a.open)
	ui.Shortcut(ui.Cmd, ui.KeyN, a.openSettings)
	ui.Shortcut(ui.Cmd, ui.KeyComma, a.openSettings)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyM, a.toggleMapMode)
	ui.Shortcut(ui.Cmd, ui.KeyE, a.exportEngineAgain)
}

// menu はアプリのメニュー。項目はウィンドウの中の操作を呼ぶだけ（キーは ui.Shortcut が受ける）
func (a *app) menu() *mygo.Menu {
	do := func(fn func()) func(*mygo.MenuItem, *mygo.Window) {
		return func(_ *mygo.MenuItem, w *mygo.Window) {
			if a.win != nil {
				a.win.Update(fn)
			}
		}
	}
	snapItems := []*mygo.MenuItem{}
	for _, sn := range core.SnapChoices {
		snapItems = append(snapItems, &mygo.MenuItem{Label: snapLabel(sn), Click: do(func() { a.setSnap(sn) })})
	}
	// 最近使った項目（見つからない書類には印を付ける）
	recent := []*mygo.MenuItem{}
	for _, p := range a.prefs.Recent {
		label := filepath.Base(p) + " — " + filepath.Dir(p)
		if !fileExists(p) {
			label += " " + T("（見つかりません）")
		}
		recent = append(recent, &mygo.MenuItem{Label: label, Click: do(func() { a.openRecent(p) })})
	}
	if len(recent) > 0 {
		recent = append(recent, mygo.Separator())
	}
	recent = append(recent, &mygo.MenuItem{Label: T("メニューを消去"), Disabled: len(a.prefs.Recent) == 0, Click: do(a.clearRecent)})
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: T("ファイル"), Submenu: []*mygo.MenuItem{
			{Label: T("新規…") + "  ⌘N", Click: do(a.openSettings)},
			{Label: T("開く…") + "  ⌘O", Click: do(a.open)},
			{Label: T("最近使った項目を開く"), Submenu: recent},
			mygo.Separator(),
			{Label: T("保存") + "  ⌘S", Click: do(a.save)},
			{Label: T("別名で保存…") + "  ⇧⌘S", Click: do(a.saveAs)},
			mygo.Separator(),
			{Label: T("ゲームエンジン用データを書き出す…"), Click: do(a.exportEngine)},
			{Label: T("前回の書き出し先にもう一度書き出す") + "  ⌘E", Click: do(a.exportEngineAgain)},
		}},
		{Label: T("編集"), Submenu: []*mygo.MenuItem{
			{Label: T("取り消す") + "  ⌘Z", Click: do(a.undo)},
			{Label: T("やり直す") + "  ⇧⌘Z", Click: do(a.redo)},
			mygo.Separator(),
			{Label: T("切り取り") + "  ⌘X", Click: do(a.cutSelection)},
			{Label: T("コピー") + "  ⌘C", Click: do(a.copySelection)},
			{Label: T("貼り付け（スタンプ）") + "  ⌘V", Click: do(a.paste)},
			{Label: T("消去") + "  ⌫", Click: do(func() { a.apply(core.RegionOp{Kind: core.OpClear}) })},
		}},
		{Label: T("マーク"), Submenu: []*mygo.MenuItem{
			{Label: T("スナップ"), Submenu: snapItems},
			{Label: T("ルーペをセルの大きさに"), Click: do(a.lupeToCell)},
			{Label: T("セルのグリッドを表示"), Click: do(a.toggleGrid)},
			mygo.Separator(),
			{Label: T("設定…") + "  ⌘,", Click: do(a.openSettings)},
		}},
		{Label: T("表示"), Submenu: []*mygo.MenuItem{
			{Label: T("マップの仮組み") + "  ⇧⌘M", Click: do(a.toggleMapMode)},
			{Label: T("注釈を表示"), Click: do(func() { a.showAnnotations.Set(!a.showAnnotations.Peek()); a.savePrefs() })},
		}},
		{Role: mygo.RoleWindowMenu},
	})
}

// updateMenu はメニューを作り直す（最近使った項目・表示言語が変わったとき）
func (a *app) updateMenu() {
	if a.win == nil {
		return
	}
	mygo.App.SetMenu(a.menu())
}

// setLanguage は表示言語を変える（"" はシステムに従う）。中身とメニューを作り直す
func (a *app) setLanguage(v string) {
	lang = resolveLanguage(v, systemLanguages())
	if a.win != nil {
		mygo.App.SetLocale(lang)
	}
	a.language.Set(v)
	a.savePrefs()
	a.updateMenu()
	a.updateTitle()
}

// savePrefsSoon は少し待ってから設定を書く（分割をドラッグしている間に何度も書かない）
func (a *app) savePrefsSoon() {
	if a.prefsTimer != nil {
		a.prefsTimer.Stop()
	}
	a.prefsTimer = time.AfterFunc(500*time.Millisecond, func() {
		if a.win != nil {
			a.win.Update(a.savePrefs)
		}
	})
}

func main() {
	// 日本語と英語で書いてある（MyGo の部品の文言もこれに合わせる）
	mygo.App.SetLanguages("ja", "en")
	a := newApp()
	a.prefsPath = prefsFile()
	a.applyPrefs(loadPrefs(a.prefsPath))
	mygo.App.WhenReady(func() {
		lang = resolveLanguage(a.language.Peek(), systemLanguages())
		mygo.App.SetLocale(lang)
		if len(os.Args) > 1 && fileExists(os.Args[1]) {
			a.openPath(os.Args[1])
		}
		mygo.App.SetMenu(a.menu())
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Nanodot",
			Width:     1280,
			Height:    820,
			MinWidth:  720,
			MinHeight: 480,
			// 前回閉じた位置で開く
			StateKey: "main",
			Content:  ui.View(a.view),
		})
		a.updateTitle()
		a.watchSheet()
		// 保存していない変更があれば、閉じる前に聞く
		closing := false
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if closing || !a.ed.IsDirty() {
				return
			}
			e.PreventDefault()
			a.confirmDiscard(func() {
				closing = true
				a.win.Close()
			})
		})
		// NANODOT_CAPTURE=<ファイル> なら、開いて少ししてから画面を PNG に書いて終わる（見た目の確認用）
		if out := os.Getenv("NANODOT_CAPTURE"); out != "" {
			go func() {
				time.Sleep(3 * time.Second)
				if png, err := a.win.CapturePage(); err == nil {
					_ = os.WriteFile(out, png, 0o644)
				} else {
					log.Print(err)
				}
				mygo.App.Quit()
			}()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
