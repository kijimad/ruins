#!/bin/bash
# Claude Code の PostToolUse hook。Bash で gh pr create が PR を作ったら、そのブランチを作ったセッションに結び付ける。
# 結び付けは git config の branch.<name>.claudeSession に置き、Stop hook の pr-loop.sh が読む。
set -u
set -o pipefail

input=$(cat)
case "$(jq -r '.tool_input.command // ""' <<<"$input")" in
*"gh pr create"*) ;;
*) exit 0 ;;
esac
number=$(jq -r '.tool_response | tostring' <<<"$input" | grep -oE 'github\.com/[^/]+/[^/]+/pull/[0-9]+' | head -1 | sed 's#.*/##')
[ -n "$number" ] || exit 0
branch=$(gh pr view "$number" --json headRefName --jq .headRefName 2>/dev/null) || exit 0
session=$(jq -r '.session_id // ""' <<<"$input")
[ -n "$branch" ] && [ -n "$session" ] || exit 0
git -C "${CLAUDE_PROJECT_DIR:-.}" config "branch.$branch.claudeSession" "$session"
git -C "${CLAUDE_PROJECT_DIR:-.}" config --unset "branch.$branch.claudeReviewed" 2>/dev/null
git -C "${CLAUDE_PROJECT_DIR:-.}" config "branch.$branch.claudePR" "$number"
git -C "${CLAUDE_PROJECT_DIR:-.}" config "branch.$branch.claudeLoopBlocks" 0
git -C "${CLAUDE_PROJECT_DIR:-.}" config "branch.$branch.claudeLoopWaits" 0
exit 0
