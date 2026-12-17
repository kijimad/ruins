#!/bin/bash
# check.yml の直近の実行を gh で集め、ジョブの失敗率と失敗の型、テストの失敗を Markdown にまとめる。
# 呼び出しは make flake-report から。集計は flakereport サブコマンドが行う。
#
# 環境変数:
#   FLAKE_DAYS    集計する日数。前半と後半に分けて比べる。既定 14
#   FLAKE_PUBLISH 1 なら固定の Issue の本文を上書きし、Issue が無ければ作る。既定は標準出力に書くだけ
#
# GITHUB_TOKEN の REST は1時間1,000要求までなので、実行ごとのジョブと注記は GraphQL で50実行ずつ引く。
# 1回に引く数を増やすと応答が重くなり 502 が返りやすい。
# REST で引くのは実行の一覧と、テストの失敗を探すログだけにする。
set -euo pipefail

days="${FLAKE_DAYS:-14}"
title="CI のフレーク集計"
repo=$(gh repo view --json nameWithOwner --jq .nameWithOwner)
since=$(date -u -d "${days} days ago" +%Y-%m-%dT%H:%M:%SZ)

dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
mkdir -p "$dir/logs"

# created で絞ると1回の検索は1,000件までになる。14日分はその数に届かない
gh api --paginate -X GET "repos/${repo}/actions/workflows/check.yml/runs" \
	-f created=">=${since}" -f status=completed -f per_page=100 \
	--jq '.workflow_runs[] | {node_id, head_branch}' >"$dir/runs.jsonl"

# PR の実行は checkSuite の branch が空になるので、ブランチは REST の実行一覧から引く。
# checkType: ALL で再実行の前の試行も取る
query='query($ids: [ID!]!) {
  nodes(ids: $ids) {
    ... on WorkflowRun {
      id
      checkSuite {
        all: checkRuns(first: 100, filterBy: {checkType: ALL}) {
          nodes { databaseId name conclusion completedAt url }
        }
        failed: checkRuns(first: 20, filterBy: {checkType: ALL, conclusions: [FAILURE, TIMED_OUT]}) {
          nodes {
            databaseId
            annotations(first: 10) { nodes { message annotationLevel } }
            steps(first: 50) { nodes { name conclusion } }
          }
        }
      }
    }
  }
}'
jq -c -s '. as $r | range(0; length; 50) | [$r[.:. + 50][].node_id]' "$dir/runs.jsonl" |
	while read -r ids; do
		body=$(jq -n --arg q "$query" --argjson ids "$ids" '{query: $q, variables: {ids: $ids}}')
		for attempt in 1 2 3; do
			if echo "$body" | gh api graphql --input -; then
				break
			fi
			[ "$attempt" = 3 ] && exit 1
			sleep 10
		done
	done |
	jq -c --slurpfile runs "$dir/runs.jsonl" '
		($runs | map({key: .node_id, value: .head_branch}) | from_entries) as $branch
		| .data.nodes[]
		| $branch[.id] as $b
		| (.checkSuite.failed.nodes | map({key: (.databaseId | tostring), value: .}) | from_entries) as $failed
		| .checkSuite.all.nodes[]
		| $failed[.databaseId | tostring] as $f
		| {
			id: .databaseId,
			name,
			conclusion: (.conclusion // "" | ascii_downcase),
			completed_at: .completedAt,
			html_url: .url,
			head_branch: $b,
			annotations: [($f.annotations.nodes // [])[] | select(.annotationLevel == "FAILURE") | {message}],
			steps: [($f.steps.nodes // [])[] | {name, conclusion: (.conclusion // "" | ascii_downcase)}]
		}' >"$dir/jobs.jsonl"

# 通信切れと停止で落ちたジョブはテストの出力が残らないので、ログを引かない
jq -r 'select(.conclusion == "failure" or .conclusion == "timed_out")
	| select([.annotations[].message | test("lost communication|shutdown signal|exit code 143")] | any | not)
	| .id' "$dir/jobs.jsonl" | sort -u |
	while read -r job; do
		# 保持期間を過ぎたジョブはログが無い
		gh api --allow-escape-sequences "repos/${repo}/actions/jobs/${job}/logs" >"$dir/logs/${job}.log" 2>/dev/null ||
			rm -f "$dir/logs/${job}.log"
	done

go run . flakereport --days "$days" "$dir" >"$dir/body.md"

if [ "${FLAKE_PUBLISH:-0}" != 1 ]; then
	cat "$dir/body.md"
	exit 0
fi

number=$(gh issue list --repo "$repo" --state open --search "in:title ${title}" --json number,title \
	--jq "map(select(.title == \"${title}\")) | .[0].number // empty")
if [ -z "$number" ]; then
	gh issue create --repo "$repo" --title "$title" --body-file "$dir/body.md"
else
	gh issue edit "$number" --repo "$repo" --body-file "$dir/body.md"
fi
