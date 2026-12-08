package main

import (
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/hashrock/nanodot-go/core"
)

// ゲームエンジン用データ（<名前>.atlas.json と <名前>.<マップ名>.tmj）を、選んだフォルダーへ書き出す。
// 保存のたびには書かない。書き出し先はシートのパスごとにアプリの設定へ覚え、⌘E で同じ所へ書く

// imageName はデータから参照する PNG の名前
func (a *app) imageName() string {
	if a.ed.FilePath == "" {
		return strings.TrimSuffix(T("無題"), ".png") + ".png"
	}
	return filepath.Base(a.ed.FilePath)
}

func (a *app) exportEngine() {
	if len(core.EngineFiles(a.imageName(), a.ed.Image().W, a.ed.Image().H, a.ed.Meta())) == 0 {
		a.alert(T("書き出すものがありません"), T("アニメ・名前付きセル・マップがありません。"))
		return
	}
	c := a.c
	start := a.exportFolder()
	if start == "" && a.ed.FilePath != "" {
		start = filepath.Dir(a.ed.FilePath)
	}
	go func() {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: a.win, Title: T("ゲームエンジン用データの書き出し先"), DefaultPath: start, Directory: true, CreateDirectories: true,
		})
		if err != nil || len(dirs) == 0 {
			return
		}
		c.Post(func() { a.exportEngineTo(dirs[0]) })
	}()
}

// exportEngineAgain は前回の書き出し先にもう一度書き出す（なければフォルダーを選ぶ）
func (a *app) exportEngineAgain() {
	dir := a.exportFolder()
	if dir == "" || !fileExists(dir) {
		a.exportEngine()
		return
	}
	a.exportEngineTo(dir)
}

func (a *app) exportEngineTo(dir string) {
	names, err := core.WriteEngineFiles(a.imageName(), a.ed.Image().W, a.ed.Image().H, a.ed.Meta(), dir)
	if err != nil {
		a.alert(T("書き出せませんでした"), err.Error())
		return
	}
	if len(names) == 0 {
		a.say(T("書き出すものがありません（アニメ・名前付きセル・マップがない）"))
		return
	}
	a.setExportFolder(dir)
	a.say(T("%s に書き出しました: %s", dir, strings.Join(names, ", ")))
}
