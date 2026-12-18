#!/bin/bash
# ブランチで変更したテストを -race で反復実行し、フレーキーテストをマージ前に炙り出す。
# どのテストを実行するかは grilltargets サブコマンドが決める。
# 名前で選んだテストは軽いので、パッケージ全体より多く繰り返し、GOMAXPROCS を全コア・1・2 と巡回させる。
# 呼び出しは make grill-branch から。xvfb と bwrap は make 側で被せる。
#
# 環境変数:
#   GRILL_BASE        比較の基点。既定 origin/main
#   GRILL_COUNT       パッケージ全体の反復回数。既定 3
#   GRILL_NAMED_COUNT 名前で選んだテストの反復回数。既定 30
set -eu

base="${GRILL_BASE:-origin/main}"
count="${GRILL_COUNT:-3}"
named_count="${GRILL_NAMED_COUNT:-30}"

targets=$(go run . grilltargets "$base")

if [ -z "$targets" ]; then
	echo "grill-branch: ${base} からの変更にテストは無い"
	exit 0
fi

echo "grill-branch: 次の引数で -race -shuffle=on を、パッケージ全体は ${count} 回、名前で選んだものは ${named_count} 回反復する"
echo "$targets"

rounds=$((count > named_count ? count : named_count))
# -count で1つのプロセスに重ねると、反復ぶん積み上がったメモリで runner が強制終了されるので1回ずつ実行する。
# 既定のタイムアウト 10 分は重いパッケージで足りないので外す
i=1
while [ "$i" -le "$rounds" ]; do
	echo "grill-branch: ${i}/${rounds} 回目"
	while read -r args <&3; do
		case "$args" in
		-run=*)
			[ "$i" -le "$named_count" ] || continue
			# go の -p も GOMAXPROCS に従うので、パッケージ全体の行に当てると直列になり大きく延びる
			case $((i % 3)) in
			1) procs=$(nproc) ;;
			2) procs=1 ;;
			*) procs=2 ;;
			esac
			;;
		*)
			[ "$i" -le "$count" ] || continue
			procs=$(nproc)
			;;
		esac
		echo "GOMAXPROCS=${procs}"
		# shellcheck disable=SC2086
		GOMAXPROCS=$procs go test -race -count=1 -shuffle=on -timeout=0 $args
	done 3<<<"$targets"
	i=$((i + 1))
done
