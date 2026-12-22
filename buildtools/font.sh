#!/bin/sh
# 可选步骤，仅在修改界面文案、需要新字形时运行。依赖 fontTools 与 Noto Sans CJK。
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
cat ./*.go assets/strings.tsv buildtools/captions.txt >"$tmp"
pyftsubset "${1:-/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc}" --font-number=2 --text-file="$tmp" --unicodes=U+0020-007E,U+00A9,U+00B7,U+00D7,U+2014,U+3040-30FF,U+4E00-9FFF,U+AC00-D7A3,U+FF00-FFEF --output-file=assets/CJK.new.otf --no-hinting --layout-features='' --name-IDs='*'
mv assets/CJK.new.otf assets/CJK.otf
