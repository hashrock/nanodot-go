package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"github.com/egoist/mygo"
	"github.com/hashrock/nanodot-go/core"
)

// アプリの設定（シートによらないもの）。マシンごとのものなのでサイドカーには入れず、
// ユーザーのアプリ用フォルダーの settings.json に持つ。ウィンドウの位置と大きさは MyGo の StateKey が覚える

// maxRecent は最近使った項目の数
const maxRecent = 10

type prefs struct {
	RightWidth      float32 `json:"rightWidth,omitempty"`
	StockHeight     float32 `json:"stockHeight,omitempty"`
	DragThreshold   int     `json:"dragThreshold,omitempty"`
	ShowAnnotations *bool   `json:"showAnnotations,omitempty"`
	OnionSkin       bool    `json:"onionSkin"`
	// Language は表示言語（"" はシステムに従う、"ja"、"en"）
	Language string `json:"language,omitempty"`
	// MapMode はメインの場所にマップを出しているか
	MapMode bool `json:"mapMode"`
	// Recent は最近使った項目（新しい順）
	Recent []string `json:"recent,omitempty"`
	// ExportFolders はシートのパスごとの、前回のゲームエンジン用データの書き出し先
	ExportFolders map[string]string `json:"exportFolders,omitempty"`
}

// prefsFile は設定ファイルの場所（テストでは空 = 読み書きしない）
func prefsFile() string {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "settings.json")
}

func loadPrefs(path string) prefs {
	var p prefs
	if path == "" {
		return p
	}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &p)
	}
	return p
}

// applyPrefs は読んだ設定を画面の状態に写す
func (a *app) applyPrefs(p prefs) {
	a.prefs = p
	if p.RightWidth >= 200 {
		a.rightWidth.Set(p.RightWidth)
	}
	if p.StockHeight >= 80 {
		a.stockHeight.Set(p.StockHeight)
	}
	if p.DragThreshold >= 1 {
		a.dragThreshold = p.DragThreshold
	}
	if p.ShowAnnotations != nil {
		a.showAnnotations.Set(*p.ShowAnnotations)
	}
	a.onionSkin.Set(p.OnionSkin)
	a.mapMode.Set(p.MapMode)
	a.language.Set(p.Language)
}

// savePrefs は今の状態を設定ファイルに書く
func (a *app) savePrefs() {
	p := &a.prefs
	p.RightWidth = a.rightWidth.Peek()
	p.StockHeight = a.stockHeight.Peek()
	p.DragThreshold = a.dragThreshold
	ann := a.showAnnotations.Peek()
	p.ShowAnnotations = &ann
	p.OnionSkin = a.onionSkin.Peek()
	p.MapMode = a.mapMode.Peek()
	p.Language = a.language.Peek()
	if a.prefsPath == "" {
		return
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(a.prefsPath), 0o755)
	_ = core.WriteFileAtomic(a.prefsPath, b)
}

// addRecent は開いた・保存したファイルを最近使った項目の先頭に置く
func (a *app) addRecent(path string) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return
	}
	r := slices.DeleteFunc(slices.Clone(a.prefs.Recent), func(p string) bool { return p == abs })
	r = slices.Insert(r, 0, abs)
	if len(r) > maxRecent {
		r = r[:maxRecent]
	}
	a.prefs.Recent = r
	a.savePrefs()
	a.updateMenu()
	if a.win != nil {
		// Dock のメニューにも載せる
		go func() { _ = mygo.App.AddRecentDocument(abs) }()
	}
}

func (a *app) clearRecent() {
	a.prefs.Recent = nil
	a.savePrefs()
	a.updateMenu()
	if a.win != nil {
		go func() { _ = mygo.App.ClearRecentDocuments() }()
	}
}

// openRecent は最近使った項目を開く。見つからなければ知らせる
func (a *app) openRecent(path string) {
	if !fileExists(path) {
		a.alert(T("「%s」が見つかりません", filepath.Base(path)), T("移動したか、削除された可能性があります。")+"\n"+path)
		return
	}
	a.confirmDiscard(func() { a.openPath(path) })
}

// exportFolder はシートの前回の書き出し先（なければ ""）
func (a *app) exportFolder() string {
	if a.ed.FilePath == "" {
		return ""
	}
	return a.prefs.ExportFolders[a.ed.FilePath]
}

func (a *app) setExportFolder(dir string) {
	if a.ed.FilePath == "" {
		return
	}
	if a.prefs.ExportFolders == nil {
		a.prefs.ExportFolders = map[string]string{}
	}
	a.prefs.ExportFolders[a.ed.FilePath] = dir
	a.savePrefs()
}
