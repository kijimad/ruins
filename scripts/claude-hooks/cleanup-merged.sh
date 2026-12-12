#!/bin/bash
# PR がマージ済みになった worktree を片付ける。post-merge skill の手順を機械で回す。
# 対象は .claude/worktrees の下だけにする。未コミットの変更が残る worktree、PR の head と HEAD が食い違う worktree、
# どれかのプロセスが作業ディレクトリにしている worktree には触れない。
# 1つでも片付けたら、本体の main を追随させ、コードの知識グラフを更新する。--remove-only なら worktree とブランチだけを消す。
# hook から呼ぶので、片付ける物が無ければ何も出さずに終わる。
set -u
set -o pipefail

removeOnly=false
[ "${1:-}" = --remove-only ] && removeOnly=true

root=$(git worktree list --porcelain | sed -n '1s/^worktree //p')
[ -n "$root" ] || exit 0
command -v gh >/dev/null 2>&1 || exit 0
[ -d /proc ] || exit 0
cd "$root" || exit 0
# Orca はエージェントを並べて起動するので、同時に走る片付けが pull やグラフの写しを取り合わないよう1本に絞る
exec 9>"$(realpath "$(git rev-parse --git-common-dir)")/claude-cleanup.lock"
flock -n 9 || exit 0

# 開いているエージェントや端末は worktree を作業ディレクトリにしているので、それで使用中を見分ける。
# セッションとの結び付けで見分けると、セッションが作り直されたときに外れない結び付けが残り、いつまでも消せない
inUse=$(for c in /proc/[0-9]*/cwd; do readlink "$c" 2>/dev/null; done | sort -u)
used() { awk -v p="$1" '$0 == p || index($0, p "/") == 1 {f = 1} END {exit !f}' <<<"$inUse"; }

merged=$(gh pr list --state merged --limit 100 --json number,headRefName,headRefOid 2>/dev/null) || exit 0

removed=0
while IFS=$'\t' read -r path branch; do
	case "$path" in
	"$root"/.claude/worktrees/*) ;;
	*) continue ;;
	esac
	[ -n "$branch" ] || continue
	! used "$(realpath "$path")" || continue
	if [ -n "$(git -C "$path" status --porcelain 2>/dev/null)" ]; then
		continue
	fi
	head=$(git -C "$path" rev-parse HEAD) || continue
	# マージ後に足したコミットや、同じ名前で切り直したブランチを消さないよう、PR の head と HEAD が一致するものだけにする
	pr=$(jq -r --arg b "$branch" --arg h "$head" \
		'[.[] | select(.headRefName == $b and .headRefOid == $h)][0].number // ""' <<<"$merged")
	[ -n "$pr" ] || continue
	if git worktree remove "$path"; then
		removed=$((removed + 1))
		git branch -D "$branch" >/dev/null || echo "cleanup-merged: ブランチ $branch を消せなかった" >&2
		echo "cleanup-merged: #$pr の worktree ${path#"$root"/} とブランチ $branch を消した"
	fi
done < <(git worktree list --porcelain | awk '/^worktree /{sub(/^worktree /, ""); p=$0} /^branch /{sub(/^branch refs\/heads\//, ""); print p "\t" $0}')

[ "$removed" -gt 0 ] || exit 0
[ "$removeOnly" = false ] || exit 0

if [ "$(git branch --show-current)" = main ]; then
	git pull -q --ff-only || echo "cleanup-merged: main の pull に失敗した" >&2
fi
if command -v graphify >/dev/null 2>&1 && [ -d graphify-out ]; then
	# 途中で止まっても半端なグラフを残さないよう、写しを作ってから置き換える
	if graphify update internal >/dev/null 2>&1 && [ -f internal/graphify-out/graph.json ]; then
		rm -rf graphify-out.new
		cp -r graphify-out graphify-out.new && cp -r internal/graphify-out/. graphify-out.new/ &&
			rm -rf graphify-out && mv graphify-out.new graphify-out &&
			echo "cleanup-merged: コードの知識グラフを更新した"
	fi
	rm -rf internal/graphify-out graphify-out.new
fi
