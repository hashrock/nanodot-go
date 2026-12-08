package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
)

// 表示言語: 日本語と英語。元の言語は日本語で、訳は i18n_en.go の表（日本語の文 → 英語）。
// 保存するデータ（サイドカー、書き出すデータ、アプリの設定）は表示言語によらない。
// 同梱パレットの名前は日本語のまま保存して、表示のときに訳す

// lang は今の表示言語（"ja" か "en"）
var lang = "ja"

// T は日本語の文を表示言語にする。args があれば fmt.Sprintf の書式として使う
func T(ja string, args ...any) string {
	s := ja
	if lang == "en" {
		if en, ok := enStrings[ja]; ok {
			s = en
		}
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// resolveLanguage は設定（"" はシステムに従う）から表示言語を決める。システムの言語がどちらでもなければ日本語
func resolveLanguage(pref string, system []string) string {
	switch pref {
	case "ja", "en":
		return pref
	}
	for _, l := range system {
		l = strings.ToLower(l)
		switch {
		case strings.HasPrefix(l, "ja"):
			return "ja"
		case strings.HasPrefix(l, "en"):
			return "en"
		}
	}
	return "ja"
}

// systemLanguages はシステムの言語（アプリのないテストでは空）
func systemLanguages() []string {
	// アプリが動いていないと（テスト）メインスレッドを待って止まるので聞かない
	if !mygo.App.IsReady() {
		return nil
	}
	return mygo.App.PreferredLanguages()
}

// languageChoices は設定に並べる選択肢（値と表示名）
var languageChoices = []struct{ value, label string }{
	{"", "システムに従う"}, {"ja", "日本語"}, {"en", "English"},
}
