#!/bin/bash
set -eu

##################################
# PR に review: のラベルを1つだけ付けるスクリプト
#
# 引数は PR の番号とラベル。指定のラベルを付けてから、ほかの review: のラベルを外す。
# 付けてから外すので、途中で止まっても review: のラベルが無い PR は残らない。
# GITHUB_REPOSITORY と GH_TOKEN を環境から読む
##################################

pr=$1
label=$2
labels="review:none review:optional review:required"

case " $labels " in
*" $label "*) ;;
*)
	echo "❌ review: のラベルでない: $label" >&2
	exit 1
	;;
esac

gh api -X POST "repos/$GITHUB_REPOSITORY/issues/$pr/labels" -f "labels[]=$label" --silent

current=$(gh api "repos/$GITHUB_REPOSITORY/issues/$pr/labels" --paginate --jq '.[].name')
for other in $labels; do
	if [ "$other" != "$label" ] && grep -qxF "$other" <<<"$current"; then
		gh api -X DELETE "repos/$GITHUB_REPOSITORY/issues/$pr/labels/$other" --silent
	fi
done

echo "✅ #$pr に $label を付けた"
