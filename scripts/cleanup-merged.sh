#!/bin/bash
# PR がマージ済みになった worktree を片付ける。post-merge skill の手順を機械で回す。
# 未コミットの変更が残る worktree と、PR の無いブランチには触れない。
# 1つでも片付けたら、本体の main を追随させ、コードの知識グラフを更新する。
# hook から呼ぶので、片付ける物が無ければ何も出さずに終わる。
set -u
set -o pipefail

root=$(git worktree list --porcelain | sed -n '1s/^worktree //p')
[ -n "$root" ] || exit 0
cd "$root" || exit 0
command -v gh >/dev/null 2>&1 || exit 0

removed=0
while read -r path branch; do
	case "$path" in
	"$root"/.claude/worktrees/*) ;;
	*) continue ;;
	esac
	[ -n "$branch" ] || continue
	if [ -n "$(git -C "$path" status --porcelain 2>/dev/null)" ]; then
		continue
	fi
	# マージ後に足したコミットや、同じ名前で切り直したブランチを消さないよう、PR の head と HEAD が一致するものだけにする
	head=$(git -C "$path" rev-parse HEAD) || continue
	pr=$(gh pr list --head "$branch" --state merged --json number,headRefOid \
		--jq ".[] | select(.headRefOid == \"$head\") | .number" 2>/dev/null | head -1) || continue
	[ -n "$pr" ] || continue
	if git worktree remove "$path" && git branch -D "$branch" >/dev/null; then
		echo "cleanup-merged: #$pr の worktree ${path#"$root"/} とブランチ $branch を消した"
		removed=$((removed + 1))
	fi
done < <(git worktree list --porcelain | awk '/^worktree /{p=$2} /^branch /{sub("refs/heads/","",$2); print p, $2}')

[ "$removed" -gt 0 ] || exit 0

if [ "$(git branch --show-current)" = main ]; then
	git pull -q --ff-only || echo "cleanup-merged: main の pull に失敗した" >&2
fi
if command -v graphify >/dev/null 2>&1 && [ -d graphify-out ]; then
	if graphify update internal >/dev/null 2>&1 && [ -f internal/graphify-out/graph.json ]; then
		cp -r internal/graphify-out/. graphify-out/
		echo "cleanup-merged: コードの知識グラフを更新した"
	fi
	rm -rf internal/graphify-out
fi
