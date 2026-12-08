package main

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/hashrock/nanodot-go/core"
)

// 開いているシート（PNG とサイドカー）が、アプリの外（nanodot-cli など）で書き換えられたのを見張る。
// 保存していない変更がなければ読み直し、あれば上書きせずに知らせる

// fileSig はファイルの大きさと更新時刻（自分で書いたのか、外で変わったのかを見分ける）
type fileSig struct {
	size int64
	mod  time.Time
	ok   bool
}

func sigOf(path string) fileSig {
	st, err := os.Stat(path)
	if err != nil {
		return fileSig{}
	}
	return fileSig{st.Size(), st.ModTime(), true}
}

type sheetSig struct{ png, side fileSig }

func sheetSigOf(path string) sheetSig {
	return sheetSig{sigOf(path), sigOf(core.SidecarPath(path))}
}

type sheetWatcher struct {
	path   string
	cancel context.CancelFunc
	// known は最後に読んだ・書いたときの状態
	known sheetSig
	// warned は保存していない変更があって読み直さなかった状態（同じ変更で何度も知らせない）
	warned sheetSig
}

// watchSheet は今のファイルを見張り直す（読んだ・保存したあとに呼ぶ）
func (a *app) watchSheet() {
	path := a.ed.FilePath
	if a.win == nil || path == "" {
		a.stopWatch()
		return
	}
	if w := a.sheetWatch; w != nil && w.path == path {
		w.known = sheetSigOf(path)
		return
	}
	a.stopWatch()
	ctx, cancel := context.WithCancel(context.Background())
	sw := &sheetWatcher{path: path, cancel: cancel, known: sheetSigOf(path)}
	a.sheetWatch = sw
	dir, png, side := filepath.Dir(path), filepath.Base(path), filepath.Base(core.SidecarPath(path))
	go func() {
		w, err := mygo.WatchFiles(ctx, dir, mygo.FileWatchOptions{Debounce: 200 * time.Millisecond})
		if err != nil {
			return
		}
		defer w.Close()
		for {
			events, err := w.Next(ctx)
			if err != nil {
				return
			}
			hit := false
			for _, e := range events {
				if e.Path == png || e.Path == side {
					hit = true
				}
			}
			if hit {
				a.win.Update(func() { a.sheetChangedOutside(sw) })
			}
		}
	}()
}

func (a *app) stopWatch() {
	if a.sheetWatch != nil {
		a.sheetWatch.cancel()
		a.sheetWatch = nil
	}
}

// sheetChangedOutside は見張っているファイルが変わったとき（メインスレッドで）
func (a *app) sheetChangedOutside(sw *sheetWatcher) {
	if a.sheetWatch != sw || a.ed.FilePath != sw.path {
		return
	}
	now := sheetSigOf(sw.path)
	if now == sw.known || !now.png.ok {
		return
	}
	if a.ed.IsDirty() || a.ed.IsEditing() || a.ed.IsFloating() {
		if now != sw.warned {
			sw.warned = now
			a.say(T("「%s」がほかのアプリで書き換えられました。保存していない変更があるので読み直していません", filepath.Base(sw.path)))
			a.alert(T("「%s」がほかのアプリで書き換えられました", filepath.Base(sw.path)),
				T("保存していない変更があるので、読み直していません。保存すると、ほかのアプリでの変更は上書きされます。"))
		}
		return
	}
	a.reloadSheet()
	a.say(T("ほかのアプリでの変更を読み直しました: %s", filepath.Base(sw.path)))
}

// reloadSheet は今のファイルを読み直す（表示の位置は保つ）
func (a *app) reloadSheet() {
	path := a.ed.FilePath
	img, meta, err := core.LoadSheet(path)
	if err != nil {
		return
	}
	m := a.ed.Meta()
	if meta != nil {
		m = *meta
	}
	mapIndex, layer := a.maps.Index(), a.maps.Layer
	animSel := a.animIndex()
	a.main.reset(a)
	a.ed.Load(img, m, path)
	a.maps.SheetReplaced()
	// 読み直してもマップとレイヤーの選択はなるべく保つ（ID は読み直しで変わるので番号で）
	if maps := a.ed.Meta().Maps; mapIndex >= 0 && mapIndex < len(maps) {
		a.maps.Select(maps[mapIndex].ID)
		a.maps.Layer = layer
		a.maps.EnsureSelection()
	}
	a.changed()
	a.selectAnim(animSel)
	if a.sheetWatch != nil {
		a.sheetWatch.known = sheetSigOf(path)
	}
}
