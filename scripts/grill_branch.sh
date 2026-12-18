#!/bin/bash
# ブランチで変更したテストを反復実行し、フレーキーテストをマージ前に炙り出す。
# どのテストを回すかは grilltargets サブコマンドが決める。
# 呼び出しは make grill-branch から。xvfb と bwrap は make 側で被せる。
#
# 環境変数:
#   GRILL_BASE  比較の基点。既定 origin/main
#   GRILL_COUNT 反復回数。既定 3
set -eu

base="${GRILL_BASE:-origin/main}"
count="${GRILL_COUNT:-3}"

targets=$(go run . grilltargets "$base")

if [ -z "$targets" ]; then
	echo "grill-branch: ${base} からの変更にテストは無い"
	exit 0
fi

echo "grill-branch: 次の引数で -race -shuffle=on を ${count} 回反復する"
echo "$targets"

# -count で1つのプロセスに重ねると、反復ぶん積み上がったメモリで runner が強制終了されるので1回ずつ回す。
# 既定のタイムアウト 10 分は重いパッケージで足りないので外す
i=1
while [ "$i" -le "$count" ]; do
	echo "grill-branch: ${i}/${count} 回目"
	while read -r args <&3; do
		# shellcheck disable=SC2086
		go test -race -count=1 -shuffle=on -timeout=0 $args
	done 3<<<"$targets"
	i=$((i + 1))
done
