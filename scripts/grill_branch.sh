#!/bin/bash
# ブランチで変更したテストを -race で反復実行し、フレーキーテストをマージ前に炙り出す。
# どのテストを、何回、どの GOMAXPROCS で実行するかは grilltargets サブコマンドが決める。
# 呼び出しは make grill-branch から。xvfb と bwrap は make 側で被せる。
#
# 環境変数:
#   GRILL_BASE        比較の基点。既定 origin/main
#   GRILL_COUNT       パッケージ全体の反復回数。grilltargets が読む
#   GRILL_NAMED_COUNT 名前で選んだテストの反復回数。grilltargets が読む
set -eu

base="${GRILL_BASE:-origin/main}"
plan=$(go run . grilltargets "$base")

if [ -z "$plan" ]; then
	echo "grill-branch: ${base} からの変更にテストは無い"
	exit 0
fi

echo "grill-branch: 次の「回 GOMAXPROCS 引数」を -race -shuffle=on で実行する"
echo "$plan"

# 既定のタイムアウト 10 分は重いパッケージで足りないので外す
while read -r round procs args <&3; do
	echo "grill-branch: ${round} 回目 GOMAXPROCS=${procs} ${args}"
	# shellcheck disable=SC2086
	GOMAXPROCS=$procs go test -race -count=1 -shuffle=on -timeout=0 $args
done 3<<<"$plan"
