#!/bin/bash
# Claude Code の Stop hook。このセッションが作った PR がマージできる状態になるまで、終わろうとする Claude を止めて対応を続けさせる。
# 終わってよいのは、衝突が無く、head への最新のレビューを処理済みで、CI が全て通ったとき。マージは人がする。
# マージ済みの PR を見つけたら cleanup-merged.sh で片付ける。止める回数が上限を超えたら、結び付けを外して人に返す。
set -u
set -o pipefail

maxBlocks=40
input=$(cat)
session=$(jq -r '.session_id // ""' <<<"$input")
[ -n "$session" ] || exit 0
repo="${CLAUDE_PROJECT_DIR:-.}"
cd "$repo" || exit 0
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
for b in $branches; do
	info=$(gh pr view "$b" --json number,state,mergeStateStatus,statusCheckRollup 2>/dev/null) || continue
	n=$(jq -r .number <<<"$info")
	case "$(jq -r .state <<<"$info")" in
	MERGED)
		unbind "$b"
		"$repo/scripts/cleanup-merged.sh" >&2 || true
		continue
		;;
	CLOSED)
		unbind "$b"
		continue
		;;
	esac

	count=$(cfg --get "branch.$b.claudeLoopBlocks" 2>/dev/null || echo 0)
	if [ "$count" -ge "$maxBlocks" ]; then
		unbind "$b"
		echo "hook-pr-loop: #$n は $maxBlocks 回続けても整わなかったので、人の判断に返す" >&2
		continue
	fi

	checks=$(jq '[.statusCheckRollup[] | {name: (.name // .context), done: ((.status // "COMPLETED") == "COMPLETED" and (.state // "SUCCESS") != "PENDING"), bad: ((.conclusion // .state // "") | IN("FAILURE", "CANCELLED", "TIMED_OUT", "ACTION_REQUIRED", "ERROR", "STARTUP_FAILURE"))}]' <<<"$info")
	reviewDone=$(jq '[.[] | select(.name == "claude-review" and .done)] | length > 0' <<<"$checks")
	pending=$(jq -r '[.[] | select(.done | not) | .name] | join(", ")' <<<"$checks")
	failed=$(jq -r '[.[] | select(.bad) | .name] | join(", ")' <<<"$checks")
	reviewAt=$(gh api "repos/{owner}/{repo}/issues/$n/comments" --paginate \
		--jq '[.[] | select(.user.login == "claude[bot]")] | last | .updated_at // ""' 2>/dev/null | tail -1)
	acked=$(cfg --get "branch.$b.claudeReviewed" 2>/dev/null || true)

	r=""
	if [ "$(jq -r .mergeStateStatus <<<"$info")" = DIRTY ]; then
		r="main と衝突している。origin/main を取り込んで解消し、make check を通してから push する。"
	elif [ "$reviewDone" = true ] && [ -n "$reviewAt" ] && [ "$reviewAt" != "$acked" ]; then
		r="head への最新のレビュー (updated_at $reviewAt) が未処理。review-response に従って対応し、処理したら git config branch.$b.claudeReviewed $reviewAt を実行する。"
	elif [ -n "$failed" ]; then
		r="CI が落ちている: $failed。ログを見て、変更から来るなら直す。FAIL も DATA RACE も無い exit 143 なら gh run rerun <id> --failed で走らせ直す。"
	elif [ -n "$pending" ]; then
		r="CI がまだ終わっていない: $pending。gh pr checks $n --watch を前面で待つ。"
	fi
	if [ -n "$r" ]; then
		cfg "branch.$b.claudeLoopBlocks" $((count + 1))
		reasons="$reasons#$n ($b): $r "
	fi
done

[ -n "$reasons" ] || exit 0
jq -n --arg r "PR がまだマージできる状態でない。$reasons" '{decision: "block", reason: $r}'
