#!/bin/bash
# Claude Code の PreToolUse hook。1つのセッションが扱う worktree と PR を1つずつに絞る。
# gh pr create を止めるのは、セッションを起動した worktree と別のブランチから作るときと、
# このセッションにまだ開いている別の PR が結び付いているとき。本体の main で起動したセッションは worktree の照合をしない。
set -u
set -o pipefail

input=$(cat)
command=$(jq -r '.tool_input.command // ""' <<<"$input")
case "$command" in
*"gh pr create"*) ;;
*) exit 0 ;;
esac
session=$(jq -r '.session_id // ""' <<<"$input")
cwd=$(jq -r '.cwd // ""' <<<"$input")
repo="${CLAUDE_PROJECT_DIR:-.}"

deny() {
	jq -n --arg r "$1" '{hookSpecificOutput: {hookEventName: "PreToolUse", permissionDecision: "deny", permissionDecisionReason: $r}}'
	exit 0
}

# hook の cwd はセッションの作業ディレクトリで、コマンドの中の cd は映らないので、--head があればそれを優先する
target=$(grep -oE -- '--head[= ][^ ]+' <<<"$command" | head -1 | sed -E 's/^--head[= ]//')
[ -n "$target" ] || target=$(git -C "${cwd:-$repo}" branch --show-current 2>/dev/null)
own=$(git -C "$repo" branch --show-current 2>/dev/null)
if [ -n "$own" ] && [ "$own" != main ] && [ "$target" != "$own" ]; then
	deny "このセッションは worktree のブランチ $own を受け持つ。$target の PR は作らず、orca worktree create --agent で別の作業場所とセッションに引き継ぐ。"
fi

[ -n "$session" ] || exit 0
bound=$(git -C "$repo" config --get-regexp '^branch\..*\.claudesession$' 2>/dev/null |
	awk -v s="$session" '$2 == s {sub(/^branch\./, "", $1); sub(/\.claudesession$/, "", $1); print $1}')
for b in $bound; do
	[ "$b" != "$target" ] || continue
	n=$(git -C "$repo" config --get "branch.$b.claudePR" 2>/dev/null) || continue
	if [ "$(gh pr view "$n" --json state --jq .state 2>/dev/null)" = OPEN ]; then
		deny "このセッションはすでに #$n を受け持つ。1つのセッションで扱う PR は1つにする。別の作業は orca worktree create --agent で別の作業場所とセッションに引き継ぐ。"
	fi
done
exit 0
