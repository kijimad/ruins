#!/bin/bash
set -eu

##################################
# GitHub Actions の workflow を actionlint で検査するスクリプト
#
# actionlint は shellcheck が見つからないと run の検査を黙って飛ばし成功を返すため、
# 固定した版の shellcheck が無ければここで止める。pyflakes も PATH から拾うので、
# 環境で検査の中身が変わらないよう無効にしておく。
# composite action は workflow から uses で呼ばれたときにメタデータと入力だけが検査され、
# steps の中は検査されない
##################################

cd "$(dirname "$0")"
cd ../

SHELLCHECK=.cache/bin/shellcheck
if [ ! -x "$SHELLCHECK" ]; then
	echo "❌ $SHELLCHECK が無い。make toolsinstall を実行する" >&2
	exit 1
fi

go tool actionlint -shellcheck="$SHELLCHECK" -pyflakes=
