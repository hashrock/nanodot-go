# Nanodot（Go 版）

ゲーム用スプライトシート（歩行キャラチップ、マップチップなど）を描くドット絵ツール Nanodot を、
Go と [MyGo](https://mygo.run/)（v1.0.0-beta.8）のネイティブ UI（`github.com/egoist/mygo/ui`。Go だけで書き、GPU で描く）に移したもの。
元は Swift の macOS 版・iPad 版（別リポジトリ `nanodot`）で、仕様はそちらの `SPEC.md` に従う。まず macOS で動かす。

## 動かし方

Go 1.27 以降。MyGo の CLI はモジュールの tool として入っているので、別に入れなくてよい。

```sh
go tool mygo dev            # 開発用に起動（保存で作り直す）
go run . path/to/sheet.png  # PNG を開いて起動
go test ./...               # エンジンと画面のテスト（ウィンドウなしで動く）
go tool mygo vet .          # MyGo のネイティブ UI の書き方の検査
go tool mygo build          # build/darwin-arm64/ に Nanodot.app と .dmg を作る
```

`NANODOT_CAPTURE=<ファイル名.png>` を付けて起動すると、開いて 3 秒後に画面を PNG に書いて終わる（見た目の確認用）。
`NANODOT_SHOT=<フォルダー>` を付けて `go test .` すると、テストの画面（CPU で描いたもの）をそのフォルダーに書く。

## 構成

| 場所 | 中身 |
|---|---|
| `core/` | UI に依存しないエンジン（Swift 版の `NanodotCore` の移植）。画素（非乗算 RGBA、置き換えだけの描画）、図形のラスタライズ、`Editor`（マーク位置・ルーペ・スナップ、ペン・直線・矩形・楕円・塗りつぶし・スポイト、選択範囲と浮かせた中身、コピー・スタンプ・入れ替え、マーク範囲の操作、取り消し・やり直し 60 段）、HSL とスロットの操作、同梱パレット、PNG とサイドカーの読み書き、アニメの書き出し（GIF・連番 PNG） |
| `main.go` | ウィンドウ、メニュー、キー操作 |
| `app.go` | 画面の状態（エディターと signal のつなぎ）、ファイル・クリップボードの操作 |
| `maincanvas.go` | メイン（マーク範囲を拡大して描く） |
| `stock.go` | ストック（シート全体） |
| `panels.go` | ツールバー、ステータスバー、色（RGB / HSL）、パレットとスロット、設定 |
| `anim.go` | アニメのパネル（コマの並べ替え、オニオンスキンの切り替え、GIF・APNG・連番 PNG の書き出し） |
| `stockpane.go` | ストックの下のバー、スクロールバー、注釈の表示と編集 |
| `mappane.go` | マップの仮組み（メインの場所に出す。編集状態と取り消し履歴は `core.MapSession`） |
| `flash.go` | 使っている場所の点滅、オニオンスキン |
| `prefs.go` / `watch.go` / `export.go` | アプリの設定と最近使った項目、外での書き換えの見張り、ゲームエンジン用データの書き出し |
| `icons.go` / `icons/lucide/` | ボタンのアイコン（Lucide の SVG を go:embed。`scripts/fetch-lucide.sh` で取り込み直す） |
| `i18n.go` / `i18n_en.go` | 表示言語（日本語の文をキーにした `T()` と英訳の表） |
| `cmd/nanodot-cli/` | PNG とサイドカーを直接読み書きする CLI（cgo なし。`--skill` でエージェント用の説明） |

`core.Editor` は signal を持たない。画面は操作のあとに `app.changed()` を呼び、`rev`（signal）を進めて表示を追わせる。
キャンバスは `Element.Draw` で描き、シートは 128×128 ドットのタイルに分けた乗算済み RGBA の `ui.Bitmap`（`Pixelated`）にして `Painter.ImageRegion` で拡大する。
画素が変わると `core.Editor.TakeDirty` で変わった範囲を受け取り、そこにかかるタイルだけ変換して `Update` する（`sheettiles.go`）。読み込み・サイズ変更・取り消しのキャンセルなど画像を差し替えたときは全体。

## ファイルの互換性

Swift 版と同じ形で読み書きするので、同じ PNG を両方のアプリで開ける。

- 画像は素の PNG（RGBA、非乗算）。開くのは PNG・GIF・JPEG。
- 設定は隣の `<名前>.nanodot`（JSON）。なければ古い名前の `<名前>.nanodot.json` を読む（書くのは新しい名前だけ）。サイドカーがない・壊れているときは素の画像として開く。
- スナップは数（ドット）か `"cell"` / `"cell/2"`、スロットは `"#rrggbbaa"` か `null`、パレットの古い名前「ゲームボーイ」は「緑の濃淡」として読む。
- `annotations`（注釈: `col` `row` `name` `passable` `z`）と `maps`（マップ: `name` `width` `height` `layers[{name, visible, tiles}]`、タイルはセル番号で空は -1）は Swift 版と同じ形で読み書きする。知らないキーは読んだ JSON をそのまま書き戻す。
- アプリの設定（分割位置・表示の切り替え・表示言語・最近使った項目・書き出し先）はシートではなく、ユーザーのアプリ用フォルダーの `settings.json` に持つ。

## 入っている機能

- 画面: ツールバー / メイン｜（ストック / 色・パレット・アニメ）/ ステータスバー。分割は動かせる。
- マーク位置とルーペ: ストックのクリック（ドラッグで追従）、スナップ（セル・1/2・1/4・1〜32 ドット）、マーク範囲の右下のつまみでルーペサイズ、矢印キー（Shift でルーペサイズ単位）、メインのスペース + ドラッグ（セルの 1/8 単位）、メインのホイールでルーペサイズを 1/2・2 倍、「ルーペ=セル」。
- メイン: 左で描く、右クリックでスポイト、右ドラッグで範囲をコピーしてスタンプモード（左で押す、⌥ で透明部分を抜く、Esc か右クリックで抜ける）。マーク範囲の外は暗くして表示し、描くのは範囲の中だけ。
- ストック: マークの中からドラッグで入れ替え、右クリック・右ドラッグでマークの大きさ単位のコピー、ダブルクリックで貼り付け（⌥ で透明部分を抜く）、ホイール・⌘ + スクロール・ピンチで拡大縮小（1/8〜16 倍）、トラックパッドの 2 本指とスペース + ドラッグで移動、セルのグリッド、貼る位置の目安。
- ツール: ペン（B / P、太さ 1〜63）、消しゴム（E）、塗りつぶし（G、4 近傍・範囲内）、直線（L、Shift で 45°）、矩形（R）・楕円（O）（Shift で正方形・正円、「塗り」の切り替え）、選択（M）。描画色が透明ならペンは消しゴムとして働く。
- 選択範囲: ドラッグで選ぶ（Shift で正方形）、中からドラッグで持ち上げて動かす（⌥ で複製）、矢印で 1 ドット（Shift で 8）、浮かせている間の反転・回転、Return / ✓ で確定、Esc / ✕ でキャンセル、⌘Z はキャンセル。
- マーク範囲（選択中はその範囲）へのワンクリック操作: 左右反転・上下反転・90° 回転・1px シフト・消去（Delete）・塗りつぶし（⌥Delete）。
- 取り消し・やり直し（⌘Z / ⇧⌘Z、60 段、変更範囲の差分だけ持つ）。
- コピー・切り取り・貼り付け（⌘C / ⌘X / ⌘V）。コピーはシステムのクリップボードにも PNG で書き、⌘V はほかのアプリでコピーした画像があればそれを使う。
- 色: RGB / HSL のグラデーション付きスライダーと A、16 進数の入力。
- パレット: 同梱の 6 つから選ぶ（名前はサイドカーに保存）。色を押すと描画色、右クリックで「この色を描画色に置換（シート全体／マーク範囲）」。
- スロット: 64 個。押すと選んで描画色に、「スロットに登録」（⌘↩）、Shift クリックで範囲を選んでグラデーション（RGB / HSL）・反転・消去、右クリックで上書き・消去・置換・パレットの色を追加・すべて消去。
- アニメ（右下の「アニメ」タブ）: 簡易アニメ（起点・コマの大きさ・列数・行数・枚数・間隔）の追加・編集・削除、「マーク位置を追加」で登録アニメ、登録アニメのコマの一覧（押すとマーク位置をそこへ、間隔の表示、前へ・後ろへ・削除で並べ替え）、常時再生のプレビュー（描いた内容がすぐ反映。一時停止と 1 コマずつの送り・戻しもできる）、再生中のコマをストックに枠で示す、アニメ GIF・APNG・連番 PNG の書き出し（拡大率 1〜8 倍）。
- オニオンスキン（アニメのタブで切り替え）: マーク位置が選んでいるアニメのコマと同じとき、メインに前のコマを赤、次のコマを青の影として重ねる。
- 色の右クリックの「使っている場所を点滅」: シートでその色のドットをメインとストックで 2 秒ほど点滅させ、数をステータスバーに出す。
- ドラッグでスロットへ置く: パレットの色・描画色のプレビュー・スロットをスロットへドラッグ。スロット同士は入れ替え、⌥ でコピー。
- ストック: 縦横のスクロールバー（ドラッグ・押した位置へ移動）、下のバーで倍率（−・＋・幅に合わせる）。
- 注釈: ストックの下のバーの「注釈」で表示を切り替え（通行不可は赤い ×、重なり順 ★数字、名前）。🏷 でマーク範囲にかかるセルの注釈（名前・通行できる・重なり順）を編集し、変えた項目だけを書く。
- マップの仮組み（表示 > マップの仮組み、⇧⌘M）: アプリは 1 ウィンドウのまま、メインの場所をマップに切り替える（iPad 版と同じ形）。マップの追加・削除・名前・大きさ（左上基準、最大 512）、レイヤーの追加・削除・並べ替え・表示切り替え・名前、ペン・消しゴム・塗りつぶし。ブラシはストックのマーク範囲（セルにそろえる）、右クリックでマップのタイルを拾い、右ドラッグで範囲を拾う。スペース + ドラッグ・ホイールで移動、⌘ + ホイールで拡大縮小。上のレイヤーは薄く、通行不可は × で出す。取り消しはマップごとの履歴（`core.MapSession`）。
- ゲームエンジン用データの書き出し（ファイル > ゲームエンジン用データを書き出す…、⌘E でもう一度）: 選んだフォルダーに、Aseprite 形式のアトラス JSON（`frames` と `meta.frameTags` にアニメ）、マップごとの Tiled の `.tmj`（gid = セル番号 + 1、注釈はタイルのプロパティ）を書く。画像は同じフォルダーのシートの PNG（同じ名前）を指す。中身の変わらないファイルは書き直さない。
- ファイル: 新規（設定の大きさで）、開く（⌘O）、保存（⌘S）、別名で保存（⇧⌘S）、最近使った項目を開く（10 件、見つからない書類に印、メニューを消去）、未保存の変更があれば閉じる・開く・新規の前に確認、タイトルに名前と編集中の印。
- 外での書き換え: 開いているシートの PNG・サイドカーを nanodot-cli などが書き換えたら、保存していない変更がなければ読み直す（マップ・レイヤー・アニメの選択は保つ）。あれば読み直さずに知らせる。
- 設定（⌘, / 「設定」）: セル・ルーペ・シートの大きさ（シートの大きさの変更は取り消せる）、スナップ、セルのグリッド、右ドラッグのしきい値、表示言語（システムに従う・日本語・English）。分割位置・表示の切り替え・オニオンスキン・マップ表示も次回まで覚える。

## アイコン

ボタンのアイコンは [Lucide](https://lucide.dev/)（ISC ライセンス、`icons/lucide/LICENSE`）。npm パッケージ `lucide-static` の 1.89.0 から、使う 40 個の SVG だけを `icons/lucide/` に取り込み、`go:embed` で埋め込む。
SVG の線は `currentColor` なので、`ui.Icon` で描くとボタンの文字色になり、ダークモードや選んでいるツールの強調にも追従する。
アイコンだけのボタンは `Label`（読み上げ・テストでの名前）と `Tooltip` を日本語・英語の両方で持つ。

使うアイコンを増やす・版を上げるときは、`scripts/fetch-lucide.sh` の `ICONS` / `VERSION` を変えて実行し、`icons.go` に変数を足す。

アプリのアイコンは Swift 版と同じドット絵のロゴから作る。
- `resources/icon.png`: iPad 版と同じ 1024×1024 の正方形（角丸なし）。iOS・Windows・Linux はこれを使う。
- `assets/macos/AppIcon.icns`: Mac 用（角丸・余白・影つき）。`mygo.json` の `macos.icon` で、`icon.png` から作る `.icns` の代わりに使う。`resources/` に置くと、`mygo build` がアプリ自身の `AppIcon.icns` と名前がぶつかると言って止まるので、別の場所に置く。
  ロゴを変えたら Swift 版のリポジトリで作り直す: `swift scripts/make-icon.swift Resources/Logo.png <nanodot-go>/assets/macos/AppIcon.icns`

## nanodot-cli

アプリを起動せずに、PNG とサイドカーを直接読み書きする（Swift 版で書いたサイドカーの知らないキーや注釈・マップも保つ）。
MCP サーバーの代わり。エージェントには `nanodot-cli --skill` の出力（Agent Skill の Markdown）を渡す。

```sh
go install ./cmd/nanodot-cli
nanodot-cli --skill > ~/.claude/skills/nanodot/SKILL.md   # エージェント用の説明

nanodot-cli new hero.png --width 128 --height 64 --cell-width 16 --cell-height 16
nanodot-cli info hero.png
nanodot-cli draw-shape hero.png --shape rect --x1 0 --y1 0 --x2 15 --y2 15 --color '#1d2b53' --filled
nanodot-cli set-pixels hero.png --x 0 --y 0 --palette '#000000,#ffec27' --row '. 0 0 .' --row '0 1 1 0'
nanodot-cli export-png hero.png --out look.png --scale 8      # 見た目を確かめる
nanodot-cli set-annotation hero.png --col 1 --row 0 --name 木 --passable false
nanodot-cli create-map hero.png --name 村 --width 20 --height 15
nanodot-cli set-map-tiles hero.png --map 村 --layer 0 --x 0 --y 0 --tiles '[[0,1,1],[null,2,-1]]'
nanodot-cli export-engine hero.png --folder out/
```

コマンド: `info` `new` `get-pixels` `set-pixels` `draw-shape` `fill` `fill-rect` `copy-region` `replace-color` `export-png`
`palette` `set-palette` `annotations` `set-annotation` `anims` `set-anim` `maps` `get-map` `create-map` `set-map-tiles` `export-engine`。
出力は JSON。取り消し・やり直しとテキストの描画はない。画素が変わったときだけ PNG を、設定が変わったときだけサイドカーを書く。

## まだ入れていないもの

- テキストツール（T）。フォントを読んでドットに描く仕組みがない（MyGo のテキスト描画はアンチエイリアスありの画面用で、画素として取り出す API を探していない）。
- MCP サーバー。代わりに nanodot-cli（上）を使う。
- アニメを別ウィンドウにすること（今はメインウィンドウの右下のタブ）。
- iPad 版の操作（指・ペンの操作）。
- 大きなシートを縮小して全体を見せると、タイルの数だけ `ImageRegion` を出す（2048×2048 で 256 枚）。

## MyGo へのパッチ

iPad で描画を 60 fps にするため、MyGo v1.0.0-beta.8 にパッチを 1 つ当てて使っている（MyGo にはまだ報告していない）。
- Metal の専用パイプライン（四角形・画像・文字など種類ごとの描き方）を、Mac2 ファミリーの GPU だけでなく、A11 以降の Apple GPU（`MTLGPUFamilyApple4`）でも使う。当てないと iPad ではすべてが汎用のパイプラインで描かれ、iPad Pro（A12X）で 30 fps に落ちる。

Apple Pencil を筆圧つきのペンとして届けるパッチ（egoist/mygo#3132）は、beta.8 に入った（egoist/mygo#3134）ので外した。

`go.mod` の `replace github.com/egoist/mygo => ../mygo-patched` で、隣のフォルダーに置いたパッチ済みの MyGo を使う。手元では `../mygo` の worktree（ブランチ `hashrock/v1.0.0-beta.8`。iOS の Metal 描画のパッチ egoist/mygo#3133 も載っているが、Nanodot は `plugins/render` を使わないので関係しない）。一から用意するには:

```sh
git clone --branch v1.0.0-beta.8 https://github.com/egoist/mygo.git ../mygo-patched
git -C ../mygo-patched switch -c hashrock/v1.0.0-beta.8
git -C ../mygo-patched am "$PWD/patches/mygo-apple-gpu.patch"
```

`replace` の `../mygo-patched` はこのリポジトリのフォルダーから見た位置。`.claude/worktrees/` の下などで作業するときは、そこから見た `../mygo-patched` がないので、`go.mod` を書き換えずに `go.work` で指す（`GOWORK=<go.work のパス>`。中身は `use <作業ツリー>` と `replace github.com/egoist/mygo => /絶対パス/mygo-patched`）。

MyGo の次の版で直っていたら、`replace` と `patches/` を消して版を上げる。

## MyGo で気づいたこと

- メニュー項目の `Accelerator` は付けていない。ネイティブのメニューのキーがウィンドウの `ui.Shortcut`（文字入力欄にフォーカスがあるときは入力欄が先に受ける）と取り合うのを避けるため、キーはすべて `ui.Shortcut` で受け、メニューはラベルにキーを書いて操作を呼ぶだけにした。
- `Dialog.Open` / `Save` / `Message` は結果を待つ（メインスレッドで呼ぶと止まる）ので、goroutine で呼んで `Context.Post` / `Window.Update` で戻す。
- `Bitmap.Update` に渡した `*image.RGBA` は次の `Update` まで書き換えてはいけないので、タイルごとに 2 枚を交互に使う。中身は乗算済み RGBA。一部だけ書き換える API はないので、タイルを小さくして差分更新の代わりにしている。
- タイルの境目は装置のピクセルに丸めた同じ座標を両側で使い、半端な拡大率でも隙間や重なりが出ないようにしている。
- `Element.Draw` は signal を追わないので、`rev` を読む `ui.Effect` から `Repaint` する。ステータスバーの倍率のようにキャンバスの大きさで変わる値は `Element.Size()` を読む。
- 画面の確認に macOS の `screencapture` を使えない環境（画面収録の許可がない）でも、`Window.CapturePage` でネイティブ UI の画面を PNG にできた（`NANODOT_CAPTURE`）。
- 色見本のドラッグの影は要素そのものの絵になるので、パレットとスロットは 1 色ずつ要素にした（1 枚の `Draw` で描くと、ドラッグで全体が付いてくる）。
- `App.RecentDocuments` は見つからない書類を落とすので、「見つからない」印を出すために最近使った項目は自分で `settings.json` に持ち、Dock には `AddRecentDocument` でも載せる。
- 表示言語は MyGo の ARB カタログ（コード生成）ではなく、日本語の文をキーにした実行時の `T()` にした。ビューは一度しか走らないので、言語の signal を `ui.DynamicOn` で読んで中身ごと作り直す。MyGo 自身の文言（ダイアログのボタンなど）は `App.SetLocale` と `locales/ja` で切り替わる。
- `App.PreferredLanguages` はアプリが動く前に呼ぶとメインスレッドを待って止まるので、`WhenReady` の中で聞く（テストでは聞かない）。
- 枠線を一辺だけ付ける書き方は `s.BorderWidth(上, 右, 下, 左)` と `s.BorderColor`。`Painter.Line` は水平・垂直だけで、斜めの線（注釈の ×）は `StrokePolyline`。
- `WatchFiles` はフォルダーを見張るので、PNG とサイドカーの名前で絞り、自分で書いたときの大きさと更新時刻を覚えて区別する。
