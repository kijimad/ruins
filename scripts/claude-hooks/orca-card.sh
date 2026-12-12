#!/bin/bash
# Orca のカードを PR に合わせる。表示名を PR のタイトルにし、PR の番号を結び付ける。
# 使い方: orca-card.sh <ブランチ> <PR 番号> <PR のタイトル> [orca worktree set に足す引数...]
# 前に合わせたタイトルを git config の branch.<name>.claudeTitle に置き、変わったときだけ Orca を呼ぶ。
# Orca の外で動いているときや、ブランチの worktree が無いときは何もしない。
set -u
set -o pipefail

branch=$1
number=$2
title=$3
shift 3
command -v orca >/dev/null 2>&1 || exit 0
[ "$(git config --get "branch.$branch.claudeTitle" 2>/dev/null)" != "$title" ] || exit 0

path=$(git worktree list --porcelain | awk -v b="refs/heads/$branch" '/^worktree /{sub(/^worktree /, ""); p=$0} $0 == "branch " b {print p}')
[ -n "$path" ] || exit 0
orca worktree set --worktree "path:$path" --display-name "$title" --pr "$number" "$@" --json >/dev/null 2>&1 || exit 0
git config "branch.$branch.claudeTitle" "$title"
