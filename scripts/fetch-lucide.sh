#!/bin/sh
# Lucide のアイコン（lucide-static の固定した版）から、使うものだけを icons/lucide/ に取り込み直す。
# 使うアイコンを増やすときは ICONS に名前を足して実行し、icons.go に変数を足す。
set -eu
VERSION=1.89.0
ICONS="pencil eraser paint-bucket slash square circle square-dashed
flip-horizontal-2 flip-vertical-2 rotate-cw rotate-ccw arrow-left arrow-right arrow-up arrow-down
trash-2 paint-roller undo-2 redo-2 check x zoom-in zoom-out move-horizontal scan
tag map settings eye eye-off plus minus chevron-up chevron-down
download play pause step-back step-forward image"

root=$(cd "$(dirname "$0")/.." && pwd)
dest="$root/icons/lucide"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL "https://registry.npmjs.org/lucide-static/-/lucide-static-$VERSION.tgz" | tar xz -C "$tmp"
rm -f "$dest"/*.svg
mkdir -p "$dest"
for n in $ICONS; do
	cp "$tmp/package/icons/$n.svg" "$dest/$n.svg"
done
cp "$tmp/package/LICENSE" "$dest/LICENSE"
echo "$VERSION" > "$dest/VERSION"
echo "lucide-static $VERSION から $(echo $ICONS | wc -w | tr -d ' ') 個を取り込みました"
