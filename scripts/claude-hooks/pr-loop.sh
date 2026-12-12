#!/bin/bash
# Claude Code の Stop hook。このセッションが作った PR がマージできる状態になるまで、終わろうとする Claude を止めて対応を続けさせる。
# 終わってよいのは、衝突が無く、head への最新のレビューを処理済みで、CI が全て通ったとき。マージは人がする。
# マージ済みの PR を見つけたら cleanup-merged.sh で片付ける。CI を待つ以外の理由で続けて止めた回数が上限を超えたら、
# 結び付けを外して人に返す。
set -u
set -o pipefail

maxBlocks=20
input=$(cat)
session=$(jq -r '.session_id // ""' <<<"$input")
[ -n "$session" ] || exit 0
repo="${CLAUDE_PROJECT_DIR:-.}"
cd "$repo" || exit 0
here=$(dirname "$(realpath "$0")")
cfg() { git -C "$repo" config "$@"; }

branches=$(cfg --get-regexp '^branch\..*\.claudesession$' 2>/dev/null |
	awk -v s="$session" '$2 == s {sub(/^branch\./, "", $1); sub(/\.claudesession$/, "", $1); print $1}')
[ -n "$branches" ] || exit 0

unbind() {
	cfg --unset "branch.$1.claudeSession" 2>/dev/null
	cfg --unset "branch.$1.claudeReviewed" 2>/dev/null
	cfg --unset "branch.$1.claudeLoopBlocks" 2>/dev/null
	true
}

reasons=""
merged=false
for b in $branches; do
	info=$(gh pr view "$b" --json number,state,mergeStateStatus,statusCheckRollup 2>/dev/null) || continue
	n=$(jq -r .number <<<"$info")
	case "$(jq -r .state <<<"$info")" in
	MERGED)
		unbind "$b"
		merged=true
		continue
		;;
	CLOSED)
		unbind "$b"
		continue
		;;
	esac

	count=$(cfg --get "branch.$b.claudeLoopBlocks" 2>/dev/null || true)
	[[ "$count" =~ ^[0-9]+$ ]] || count=0
	if [ "$count" -ge "$maxBlocks" ]; then
		unbind "$b"
		echo "pr-loop: #$n は $maxBlocks 回続けて止めても整わなかったので、人の判断に返す" >&2
		continue
	fi

	checks=$(jq '[(.statusCheckRollup // [])[] | {name: (.name // .context), done: ((.status // "COMPLETED") == "COMPLETED" and (.state // "SUCCESS") != "PENDING"), bad: ((.conclusion // .state // "") | IN("FAILURE", "CANCELLED", "TIMED_OUT", "ACTION_REQUIRED", "ERROR", "STARTUP_FAILURE"))}]' <<<"$info")
	reviewDone=$(jq '[.[] | select(.name == "claude-review" and .done)] | length > 0' <<<"$checks")
	pending=$(jq -r '[.[] | select(.done | not) | .name] | join(", ")' <<<"$checks")
	failed=$(jq -r '[.[] | select(.bad) | .name] | join(", ")' <<<"$checks")
	# レビューは1つのコメントを上書きし続けるので、作った順でなく更新の新しさで選ぶ
	reviewAt=$(gh api "repos/{owner}/{repo}/issues/$n/comments?per_page=100" --paginate --slurp 2>/dev/null |
		jq -r '[.[][] | select(.user.login == "claude[bot]")] | max_by(.updated_at) | .updated_at // ""')
	acked=$(cfg --get "branch.$b.claudeReviewed" 2>/dev/null || true)

	r=""
	next=$((count + 1))
	if [ "$(jq -r .mergeStateStatus <<<"$info")" = DIRTY ]; then
		r="main と衝突している。origin/main を取り込んで解消し、make check を通してから push する。"
	elif [ "$reviewDone" = true ] && [ -n "$reviewAt" ] && [ "$reviewAt" != "$acked" ]; then
		r="head への最新のレビュー (updated_at $reviewAt) が未処理。review-response に従って対応し、処理したら git config branch.$b.claudeReviewed $reviewAt を実行する。"
	elif [ -n "$failed" ]; then
		r="CI が落ちている: $failed。ログを見て、変更から来るなら直す。FAIL も DATA RACE も無い exit 143 なら gh run rerun <id> --failed で走らせ直す。"
	elif [ -n "$pending" ]; then
		# 待つだけの回は対応の失敗ではないので、上限の数に入れない
		next=$count
		r="CI がまだ終わっていない: $pending。gh pr checks $n --watch を Bash の timeout 600000 で前面で待つ。"
	else
		next=0
	fi
	cfg "branch.$b.claudeLoopBlocks" "$next"
	[ -z "$r" ] || reasons="$reasons#$n ($b): $r "
done

if [ "$merged" = true ]; then
	"$here/cleanup-merged.sh" >&2 || true
fi
[ -n "$reasons" ] || exit 0
jq -n --arg r "PR がまだマージできる状態でない。$reasons" '{decision: "block", reason: $r}'
