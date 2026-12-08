---
name: nanodot
description: Nanodot のスプライトシート（PNG と隣の <名前>.nanodot）を nanodot-cli で読み書きする。ドット絵の画素・図形・塗りつぶし・コピー・色の置換、パレットとスロット、セルの注釈、アニメ、マップの仮組み、ゲームエンジン用データ（アトラス・Tiled）の書き出しをするときに使う。キーワード: nanodot, ドット絵, スプライトシート, pixel art, tilemap
---

# nanodot-cli: スプライトシートを直接編集する

Nanodot はスプライトシート（小さな絵が格子状に並んだ PNG）用のドット絵エディター。
シートは素の PNG（RGBA）と、同じフォルダーの `<名前>.nanodot`（サイドカー。中身は JSON）の 2 つ。
`nanodot-cli` はこの 2 つを直接読み書きする。アプリを起動する必要はない。

```sh
nanodot-cli <コマンド> <シート.png> [オプション]
nanodot-cli --help        # コマンドとオプションの一覧
```

## 決まりごと

- **座標**: シート左上が (0, 0) のドット単位。x は右、y は下へ増える。範囲は `--x --y --width --height`
  （省略時は 0, 0 からシートの右端・下端まで）。シートからはみ出した部分は無視される。
- **色**: `#rrggbb`、`#rrggbbaa`（aa は不透明度）、`transparent`。読むときも同じ書き方で返る。
- **セル**: シートは `cell_width × cell_height` のセルで区切られる（既定 32×32）。
  **セル番号** = 行 × `sheet_columns` + 列（`info` で分かる。右端・下端の欠けたセルは数えない）。
  マップのタイルはセル番号で表し、空は -1。
- **サイドカー**（`<名前>.nanodot`）: セルの大きさ・マーク位置・パレット・スロット 64 個・アニメ・注釈・マップを持つ。
  知らないキーもそのまま書き戻すので、Mac / iPad 版のアプリと同じファイルを扱える。
  画素だけ変えるコマンドは PNG だけを書き、サイドカーには触らない。
- 取り消しはない（ファイルを直接書く）。大きく変える前は `cp` で控えを取る。
- アプリで同じシートを開いていて保存していない変更がないとき、アプリは読み直す。保存していない変更があると読み直さずに知らせる。

## 見る

```sh
nanodot-cli info hero.png                                   # 大きさ・セル・列数・アニメ / マップ / 注釈の数
nanodot-cli get-pixels hero.png --x 0 --y 0 --width 16 --height 16
nanodot-cli export-png hero.png --out /tmp/look.png --scale 8 --x 0 --y 0 --width 32 --height 32
```

`get-pixels`（最大 128×128）は `palette`（色の一覧）と `rows`（各行の palette 番号を空白区切り）を返す。
見た目を確かめるときは `export-png` で拡大した PNG を書いて、それを画像として読む（元の PNG をそのまま読んでもよい）。

## 描く

```sh
nanodot-cli new hero.png --width 128 --height 64 --cell-width 16 --cell-height 16
nanodot-cli set-pixels hero.png --pixels '[{"x":3,"y":4,"color":"#ff004d"}]'
nanodot-cli set-pixels hero.png --x 0 --y 0 --palette '#000000,#ffec27' \
  --row '. 0 0 .' --row '0 1 1 0' --row '. 0 0 .'           # "." はその画素を変えない
nanodot-cli draw-shape hero.png --shape rect --x1 0 --y1 0 --x2 15 --y2 15 --color '#1d2b53' --filled
nanodot-cli fill hero.png --x 8 --y 8 --color '#29adff' --region 0,0,16,16
nanodot-cli fill-rect hero.png --x 16 --y 0 --width 16 --height 16 --color transparent
nanodot-cli copy-region hero.png --x 0 --y 0 --width 16 --height 16 --dest-x 16 --dest-y 0 --transform flip_h
nanodot-cli replace-color hero.png --from '#ff004d' --to '#ffa300'
```

- `draw-shape` の 2 点は両端を含む。`--shape` は line / rect / ellipse。
- `copy-region --transform` は none / flip_h / flip_v / rotate_cw / rotate_ccw。`--skip-transparent` で透明は写さない。
- `--pixels` や後述の `--frames` `--tiles` に `-` を渡すと、JSON を標準入力から読む。

## パレット・注釈・アニメ

```sh
nanodot-cli palette hero.png
nanodot-cli set-palette hero.png --palette 'PICO-8' --slots '#000000,#ffffff,null' --start 0
nanodot-cli annotations hero.png
nanodot-cli set-annotation hero.png --col 2 --row 0 --name 宝箱 --passable false --z 1
nanodot-cli anims hero.png
nanodot-cli set-anim hero.png --name 歩き --mode grid --frame-width 16 --frame-height 16 \
  --origin-x 0 --origin-y 16 --columns 4 --rows 1 --count 4 --interval 120
nanodot-cli set-anim hero.png --name 攻撃 --frames '[{"x":0,"y":32,"duration":80},{"x":16,"y":32,"duration":200}]'
nanodot-cli set-anim hero.png --name 攻撃 --delete
```

- 注釈はセル（列・行）ごとの名前・通行可否・重なり順（z。0 が通常、大きいほど手前）。すべて既定値（名前なし・通行可・0）にすると消える。
- アニメの grid は起点から columns × rows に並んだ count コマを interval ミリ秒ずつ、list は frames の順に再生する。

## マップの仮組み

```sh
nanodot-cli create-map hero.png --name 村 --width 20 --height 15 --layers 2
nanodot-cli maps hero.png
nanodot-cli get-map hero.png --map 村
nanodot-cli set-map-tiles hero.png --map 村 --layer 0 --x 0 --y 0 --tiles '[[0,1,1,2],[8,9,9,10]]'
nanodot-cli set-map-tiles hero.png --map 村 --resize-width 30 --resize-height 20
```

`--tiles` は行ごとのセル番号の 2 次元配列。-1 で消し、null はその位置を変えない。レイヤー 0 が一番下。

## ゲームエンジン用データ

```sh
nanodot-cli export-engine hero.png --folder ./game/assets
```

`<名前>.atlas.json`（アニメと名前付きセルのフレーム。Aseprite / TexturePacker の JSON Array 形式）と、
マップごとの `<名前>.<マップ名>.tmj`（Tiled JSON。gid はセル番号 + 1、注釈はタイルのプロパティ）を書く。
中身が変わらないファイルは書き直さない。画像はファイル名（`<名前>.png`）で参照するので、PNG も同じフォルダーに置く。
