package main

// enStrings は日本語の文 → 英語の訳。英語は Mac の標準の言い回しに合わせ、
// アプリ固有の用語は マーク = Mark、マーク範囲 = marked area、ルーペ = Loupe、ストック = Stock、
// スロット = Slots、スタンプ = Stamp、描画色 = drawing color、コマ = frame、注釈 = Annotations にする
var enStrings = map[string]string{
	// メニュー
	"ファイル": "File", "編集": "Edit", "マーク": "Mark", "表示": "View",
	"新規…": "New…", "開く…": "Open…", "最近使った項目を開く": "Open Recent", "メニューを消去": "Clear Menu",
	"（見つかりません）": "(Not Found)",
	"保存":        "Save", "別名で保存…": "Save As…", "別名で保存": "Save As",
	"ゲームエンジン用データを書き出す…": "Export Game Engine Data…", "前回の書き出し先にもう一度書き出す": "Export Again to the Last Folder",
	"取り消す": "Undo", "やり直す": "Redo", "切り取り": "Cut", "コピー": "Copy", "貼り付け（スタンプ）": "Paste (Stamp)",
	"消去": "Clear", "スナップ": "Snap", "ルーペをセルの大きさに": "Fit Loupe to Cell", "セルのグリッドを表示": "Show Cell Grid",
	"設定…": "Settings…", "マップの仮組み": "Map Mockup", "注釈を表示": "Show Annotations",

	// ツールバー
	"ツールバー": "Toolbar",
	"ペン":    "Pen", "消しゴム": "Eraser", "塗りつぶし": "Fill", "直線": "Line", "矩形": "Rectangle", "楕円": "Ellipse", "選択": "Select",
	"ペン (B)": "Pen (B)", "消しゴム (E)": "Eraser (E)", "塗りつぶし (G)": "Fill (G)", "直線 (L)": "Line (L)",
	"矩形 (R)": "Rectangle (R)", "楕円 (O)": "Ellipse (O)", "選択 (M)": "Select (M)",
	"塗り": "Filled", "ペンの太さ": "Pen Size", "ペンと消しゴムの太さ": "Size of the pen and eraser",
	"左右反転": "Flip Horizontal", "上下反転": "Flip Vertical", "右に 90° 回転": "Rotate 90° Right", "左に 90° 回転": "Rotate 90° Left",
	"1px 左へシフト": "Shift 1 px Left", "1px 右へシフト": "Shift 1 px Right", "1px 上へシフト": "Shift 1 px Up", "1px 下へシフト": "Shift 1 px Down",
	"消去 (Delete)": "Clear (Delete)", "塗る": "Fill", "描画色で塗りつぶし (⌥Delete)": "Fill with the drawing color (⌥Delete)",
	"取り消す (⌘Z)": "Undo (⌘Z)", "やり直す (⇧⌘Z)": "Redo (⇧⌘Z)",
	"確定 (Return)": "Done (Return)", "キャンセル (Esc)": "Cancel (Esc)",
	"ルーペ=セル": "Loupe = Cell", "設定": "Settings",

	// 取り消しの名前
	"取り消し: %s": "Undo: %s", "スタンプ": "Stamp", "色の置換": "Replace Color", "入れ替え": "Swap", "シートサイズ": "Sheet Size",
	"シフト": "Shift", "移動": "Move", "右回転": "Rotate Right", "左回転": "Rotate Left", "複製": "Duplicate", "変形": "Transform",

	// 画面
	"メイン": "Main", "ストック": "Stock", "マップ": "Map",
	"マーク (%d, %d)  ルーペ %d×%d  シート %d×%d  セル %d×%d  スナップ %s%s": "Mark (%d, %d)  Loupe %d×%d  Sheet %d×%d  Cell %d×%d  Snap %s%s",
	"%d ドット": "%d dots", "セル": "Cell", "セルの 1/%d": "1/%d of a cell",
	"スタンプ: クリックで押す（⌥ で透明部分を抜く）。Esc か右クリックで抜ける": "Stamp: click to stamp (⌥ skips transparent pixels). Esc or right-click to leave",
	"ストックを縮小": "Zoom Out Stock", "ストックを拡大": "Zoom In Stock", "縮小": "Zoom Out", "拡大": "Zoom In",
	"幅に合わせる": "Fit Width", "シートの幅に合わせる": "Fit the sheet's width",
	"注釈": "Annotations", "通行不可（×）・重なり順（★）・名前をストックとマップに表示": "Show impassable (×), stacking order (★) and names in the Stock and the map",
	"マーク範囲のセルの注釈を編集": "Edit the annotations of the cells in the marked area",

	// 色
	"描画色": "Drawing Color", "ドラッグでスロットへ置ける": "Drag to put it in a slot", "16 進数": "Hex",
	"%s のスライダー": "%s slider", "右クリック: スポイト / 右ドラッグ: コピーしてスタンプ": "Right-click: eyedropper / Right-drag: copy and stamp",
	"パレット": "Palette", "スロット": "Slots", "%s %d": "%s %d", "緑の濃淡": "Green Shades",
	"描画色で上書き": "Overwrite with Drawing Color", "パレットの色をスロットに追加": "Add Palette Colors to Slots", "すべて消去": "Clear All",
	"スロットに登録": "Add to Slot", "選んでいるスロットに描画色を置く (⌘↩)": "Put the drawing color in the selected slot (⌘↩)",
	"グラデーション RGB": "Gradient RGB", "反転": "Reverse",
	"使っている場所を点滅": "Flash Where Used", "この色を描画色に置換（シート全体）": "Replace This Color with Drawing Color (Whole Sheet)",
	"この色を描画色に置換（マーク範囲）": "Replace This Color with Drawing Color (Marked Area)",
	"この色はシートで使われていません":  "This color is not used in the sheet", "%d ドットで使われています": "Used in %d dots",

	// アニメ
	"アニメ": "Animation", "アニメ %d": "Animation %d", "アニメを追加": "Add Animation", "アニメを削除": "Delete Animation",
	"マーク位置を起点にアニメを足す": "Add an animation starting at the mark", "アニメを消す": "Delete the animation",
	"アニメのプレビュー": "Animation Preview", "オニオンスキン": "Onion Skin",
	"マーク位置がコマと同じとき、メインに前のコマ（赤）と次のコマ（青）を重ねる": "When the mark is on a frame, show the previous (red) and next (blue) frames under the Main view",
	"名前": "Name", "アニメの名前": "Animation Name", "コマ幅": "Frame W", "コマ高さ": "Frame H", "起点 X": "Origin X", "起点 Y": "Origin Y",
	"列数": "Columns", "行数": "Rows", "枚数": "Count", "間隔 ms": "Interval ms", "起点をマーク位置に": "Origin at Mark",
	"マーク位置を追加": "Add Mark Position", "今のマーク位置をコマとして追加（登録アニメにする）": "Add the mark position as a frame (makes it a frame list)",
	"登録アニメ: %d コマ": "Frame list: %d frames", "%d. (%d, %d)": "%d. (%d, %d)", "%d ms": "%d ms",
	"マーク位置をこのコマに": "Move the mark to this frame", "前へ": "Earlier", "後ろへ": "Later", "このコマを消す": "Delete this frame",
	"コマ %d を前へ": "Move frame %d earlier", "コマ %d を後ろへ": "Move frame %d later", "コマ %d を消す": "Delete frame %d",
	"拡大率": "Scale", "倍で": "×", "アニメ GIF を書き出す": "Export Animated GIF", "アニメ PNG（APNG）を書き出す": "Export Animated PNG (APNG)",
	"APNG を書き出す": "Export APNG", "連番 PNG": "PNG Sequence", "フォルダーを選んで連番 PNG を書き出す": "Choose a folder and export a PNG sequence",
	"連番 PNG の書き出し先": "Folder for the PNG Sequence", "%d 枚書き出しました: %s": "Exported %d images: %s",

	// 注釈
	"セル (%d, %d)": "Cell (%d, %d)", "%d セル（マーク範囲）": "%d cells (marked area)", "通行できる": "Passable", "重なり順": "Stacking Order",
	"重なり順 0 が通常、大きいほど手前": "Stacking order 0 is normal; higher is in front", "クリア": "Clear", "適用": "Apply", "キャンセル": "Cancel",
	"マーク範囲がシートの外です": "The marked area is outside the sheet",

	// マップ
	"マップ %d": "Map %d", "レイヤー %d": "Layer %d", "（無題）": "(Untitled)", "マップの選択": "Choose Map",
	"マップを追加": "Add Map", "マップを削除": "Delete Map", "マップの名前": "Map Name", "マップの幅": "Map Width", "マップの高さ": "Map Height",
	"変更": "Change", "マップの大きさを変える（左上を基準）": "Change the map's size (anchored at the top left)",
	"通行不可のタイルに × を表示（ストックの「注釈」と共通）": "Show × on impassable tiles (shared with the Stock's Annotations)",
	"マップを縮小": "Zoom Out Map", "マップを拡大": "Zoom In Map", "マップの取り消し (⌘Z)": "Undo in the map (⌘Z)", "マップのやり直し (⇧⌘Z)": "Redo in the map (⇧⌘Z)",
	"シートに戻る": "Back to Sheet", "メインをシートの編集に戻す (⇧⌘M)": "Show the sheet in the Main view again (⇧⌘M)",
	"マーク範囲": "marked area", "マップから拾った": "picked from the map", "ブラシ %d×%d（%s）": "Brush %d×%d (%s)", "タイル %d×%d": "Tile %d×%d",
	"ストックでセルを選んで置く・右クリックで拾う・右ドラッグで範囲を拾う": "Choose cells in the Stock to place them · right-click picks a tile · right-drag picks an area",
	"マップがありません": "No Maps", "表示・非表示": "Show or Hide", "レイヤー: %s": "Layer: %s", "レイヤーの名前": "Layer Name",
	"レイヤーを追加": "Add Layer", "レイヤーを削除": "Delete Layer", "上へ": "Up", "下へ": "Down",

	// 設定
	"セルの幅": "Cell Width", "セルの高さ": "Cell Height", "ルーペの幅": "Loupe Width", "ルーペの高さ": "Loupe Height",
	"シートの幅": "Sheet Width", "シートの高さ": "Sheet Height", "右ドラッグのしきい値": "Right-Drag Threshold",
	"表示言語": "Language", "システムに従う": "System", "日本語": "日本語", "English": "English",
	"シートの大きさを変えると左上を基準に切り詰め・広げます（取り消せます）。": "Changing the sheet size crops or extends it from the top left (can be undone).",
	"この大きさで新規": "New with This Size",

	// ファイル
	"無題": "Untitled", "開く": "Open", "画像": "Images", "開きました: %s": "Opened: %s", "開けませんでした": "Couldn't Open",
	"保存しました: %s": "Saved: %s", "保存できませんでした": "Couldn't Save",
	"「%s」の変更を保存しますか？": "Do you want to save the changes to “%s”?", "保存しないと変更は失われます。": "Your changes will be lost if you don't save them.",
	"保存しない":        "Don't Save",
	"「%s」が見つかりません": "“%s” can't be found", "移動したか、削除された可能性があります。": "It may have been moved or deleted.",
	"「%s」がほかのアプリで書き換えられました":                              "“%s” was changed by another app",
	"「%s」がほかのアプリで書き換えられました。保存していない変更があるので読み直していません":      "“%s” was changed by another app. It wasn't reloaded because you have unsaved changes",
	"保存していない変更があるので、読み直していません。保存すると、ほかのアプリでの変更は上書きされます。": "It wasn't reloaded because you have unsaved changes. Saving overwrites the other app's changes.",
	"ほかのアプリでの変更を読み直しました: %s":                             "Reloaded changes from another app: %s",
	"書き出しました: %s": "Exported: %s", "書き出せませんでした": "Couldn't Export",
	"書き出すものがありません": "Nothing to Export", "アニメ・名前付きセル・マップがありません。": "There are no animations, named cells or maps.",
	"書き出すものがありません（アニメ・名前付きセル・マップがない）": "Nothing to export (no animations, named cells or maps)",
	"ゲームエンジン用データの書き出し先":               "Folder for the Game Engine Data", "%s に書き出しました: %s": "Exported to %s: %s",

	// アイコンのボタン（読み上げの名前とツールチップ）
	"注釈を編集": "Edit Annotations", "設定 (⌘,)": "Settings (⌘,)", "確定": "Done",
	"描画色で塗りつぶし":               "Fill with Drawing Color",
	"メインの場所をマップの仮組みにする (⇧⌘M)": "Show the map mockup in the Main view (⇧⌘M)",
	"マップの取り消し":                "Undo in Map", "マップのやり直し": "Redo in Map",
	"レイヤーを上へ": "Move Layer Up", "レイヤーを下へ": "Move Layer Down",
	"%s を表示・非表示（%s）": "Show or hide %s (%s)", "表示中": "shown", "非表示": "hidden",
	"前のコマ": "Previous Frame", "次のコマ": "Next Frame", "再生・一時停止": "Play or Pause",
	"止めて 1 コマ戻す": "Pause and go back one frame", "止めて 1 コマ進める": "Pause and go forward one frame",
	"プレビューの再生・一時停止": "Play or pause the preview",
}
