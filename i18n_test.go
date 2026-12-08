package main

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/hashrock/nanodot-go/core"
)

// コードの T("…") と、表示に使う core の文言（ツール・取り消しの名前・パレット名など）に、すべて英訳がある
func TestEnglishCoversAllStrings(t *testing.T) {
	keys := map[string]bool{}
	re := regexp.MustCompile(`T\("((?:[^"\\]|\\.)*)"`)
	files, _ := os.ReadDir(".")
	for _, f := range files {
		n := f.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") || strings.HasPrefix(n, "i18n") {
			continue
		}
		b, _ := os.ReadFile(n)
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			keys[m[1]] = true
		}
		// 関数に渡してから T にする文言（toolButton・opButton・num・field の引数）
		for _, m := range regexp.MustCompile(`(?:toolButton\(core\.\w+, \w+, |num\(|field\()"([^"]+)"`).FindAllStringSubmatch(string(b), -1) {
			keys[m[1]] = true
		}
		for _, m := range regexp.MustCompile(`opButton\(\w+, "([^"]+)", "([^"]+)"`).FindAllStringSubmatch(string(b), -1) {
			keys[m[1]] = true
			keys[m[2]] = true
		}
	}
	for _, tl := range core.Tools {
		keys[tl.DisplayName()] = true
	}
	for _, mt := range core.MapTools {
		keys[mt.Label()] = true
	}
	for _, l := range languageChoices {
		keys[l.label] = true
	}
	for _, l := range []string{"ペン", "消しゴム", "スタンプ", "色の置換", "切り取り", "塗りつぶし", "入れ替え", "シートサイズ", "直線", "矩形", "楕円",
		"左右反転", "上下反転", "右回転", "左回転", "シフト", "消去", "移動", "複製", "変形", "緑の濃淡"} {
		keys[l] = true
	}
	var missing []string
	for k := range keys {
		if _, ok := enStrings[k]; !ok && regexp.MustCompile(`[\p{Han}\p{Hiragana}\p{Katakana}]`).MatchString(k) {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		t.Errorf("英訳がない: %q", missing)
	}
	// 書式の数がそろっている
	verbs := regexp.MustCompile(`%[dsvg%]`)
	for ja, en := range enStrings {
		if len(verbs.FindAllString(ja, -1)) != len(verbs.FindAllString(en, -1)) {
			t.Errorf("書式が合わない: %q → %q", ja, en)
		}
	}
}

func TestResolveLanguage(t *testing.T) {
	for _, c := range []struct {
		pref   string
		system []string
		want   string
	}{
		{"", []string{"en-US", "ja-JP"}, "en"},
		{"", []string{"fr-FR", "ja"}, "ja"},
		{"", []string{"de"}, "ja"},
		{"en", []string{"ja"}, "en"},
		{"ja", []string{"en"}, "ja"},
	} {
		if got := resolveLanguage(c.pref, c.system); got != c.want {
			t.Errorf("%q %v → %s", c.pref, c.system, got)
		}
	}
}

// 英語に切り替えると、中身を作り直して英語で出る
func TestSwitchToEnglish(t *testing.T) {
	defer func() { lang = "ja" }()
	a, tt := newTester(t)
	find(t, tt, "メイン")
	a.setLanguage("en")
	tt.Frame()
	find(t, tt, "Main")
	find(t, tt, "Stock")
	if _, ok := tt.Find("メイン"); ok {
		t.Error("日本語が残っている")
	}
	if err := tt.Click("Animation"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	find(t, tt, "Add Animation")
	a.addAnim()
	if an, _ := a.currentAnim(); an.Name != "Animation 1" {
		t.Errorf("新しいアニメの名前は作ったときの言語: %q", an.Name)
	}
	// 保存するデータは言語によらない
	if a.ed.Meta().Palette != "PICO-8" {
		t.Error("パレット名")
	}
	a.rightTab.Set(0)
	tt.Frame()
	a.palette.Set("緑の濃淡")
	tt.Frame()
	if _, ok := tt.Find("Green Shades"); !ok {
		t.Errorf("パレット名を訳して出す。texts %q", tt.Texts())
	}
	saveShot(t, tt, "tester-english.png")
	a.setLanguage("ja")
	tt.Frame()
	find(t, tt, "メイン")
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("バインディングの外で読んだ signal: %v", u)
	}
	_ = ui.Point{}
}
