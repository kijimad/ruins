#!/bin/bash
set -eu

##################################
# PR で変えたファイルのパスから、読む必要の下限のラベルを1つ出すスクリプト
#
# 標準入力に1行1パスで受け、review:none・review:optional・review:required のうち
# いちばん重いものを出す。決まりに当たらないパスは required に倒す。
# 誤って軽く付けるほうが危ないため、知らない場所は読む側に寄せる
##################################

level=0
count=0
while IFS= read -r path; do
	[ -n "$path" ] || continue
	count=$((count + 1))
	case "$path" in
	go.mod | go.sum | README.md | *_gen.go | */testdata/*.png)
		file=0
		;;
	*_test.go | *.md | docs/* | scripts/* | */testdata/* | .github/* | .claude/* | Makefile | .*)
		file=1
		;;
	*)
		file=2
		;;
	esac
	if [ "$file" -gt "$level" ]; then
		level=$file
	fi
done

if [ "$count" -eq 0 ]; then
	level=2
fi

case "$level" in
0) echo "review:none" ;;
1) echo "review:optional" ;;
*) echo "review:required" ;;
esac
