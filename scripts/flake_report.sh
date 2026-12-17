#!/bin/bash
# check.yml の直近の実行を gh で集め、ジョブの失敗率と失敗の型、テストの失敗を Markdown にまとめる。
# 呼び出しは make flake-report から。集計は flakereport サブコマンドが行う。
#
# 環境変数:
#   FLAKE_DAYS    集計する日数。前半と後半に分けて比べる。既定 14
#   FLAKE_PUBLISH 1 なら固定の Issue の本文を上書きし、Issue が無ければ作る。既定は標準出力に書くだけ
set -euo pipefail

days="${FLAKE_DAYS:-14}"
title="CI のフレーク集計"
repo=$(gh repo view --json nameWithOwner --jq .nameWithOwner)
now=$(date -u +%s)

dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
mkdir -p "$dir/logs"

# created で絞ると1回に1,000件までしか返らないので、1日ずつ引く
for i in $(seq "$days" -1 1); do
	from=$(date -u -d "@$((now - i * 86400))" +%Y-%m-%dT%H:%M:%SZ)
	to=$(date -u -d "@$((now - (i - 1) * 86400))" +%Y-%m-%dT%H:%M:%SZ)
	gh api --paginate -X GET "repos/${repo}/actions/workflows/check.yml/runs" \
		-f created="${from}..${to}" -f status=completed -f per_page=100 \
		--jq '.workflow_runs[] | {node_id, head_branch}'
done | sort -u >"$dir/runs.jsonl"

# REST は1時間1,000要求までなので、ジョブと注記は GraphQL で引く。50件より多く渡すと 502 が返りやすい。
# PR の実行は checkSuite の branch が空になるので、ブランチは REST の実行一覧から引く
jq -c -s '. as $r | range(0; length; 50) | [$r[.:. + 50][].node_id]' "$dir/runs.jsonl" |
	while read -r ids; do
		body=$(jq -n --rawfile q scripts/flake_report.graphql --argjson ids "$ids" '{query: $q, variables: {ids: $ids}}')
		# 消された実行があると errors 付きで非0を返すが、data は使える
		for attempt in 1 2 3; do
			out=$(echo "$body" | gh api graphql --input - 2>/dev/null) || true
			if jq -e '.data.nodes' <<<"$out" >/dev/null 2>&1; then
				printf '%s\n' "$out"
				break
			fi
			[ "$attempt" = 3 ] && exit 1
			sleep 10
		done
	done |
	jq -c --slurpfile runs "$dir/runs.jsonl" '
		($runs | map({key: .node_id, value: .head_branch}) | from_entries) as $branch
		| .data.nodes[] | select(. != null)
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

# 通信切れと停止はテストの出力が残らない
jq -r 'select(.conclusion == "failure" or .conclusion == "timed_out")
	| select([.annotations[].message | test("lost communication with the server|received a shutdown signal|exit code 143")] | any | not)
	| .id' "$dir/jobs.jsonl" | sort -u |
	while read -r job; do
		gh api --allow-escape-sequences "repos/${repo}/actions/jobs/${job}/logs" >"$dir/logs/${job}.log" 2>/dev/null ||
			rm -f "$dir/logs/${job}.log"
	done

go run . flakereport --days "$days" "$dir" >"$dir/body.md"

if [ "${FLAKE_PUBLISH:-0}" != 1 ]; then
	cat "$dir/body.md"
	exit 0
fi

# 検索はインデックスが遅れて直前に作った Issue を見落とすので、一覧から探す
number=$(gh issue list --repo "$repo" --state open --limit 1000 --json number,title \
	--jq "map(select(.title == \"${title}\")) | .[0].number // empty")
if [ -z "$number" ]; then
	gh issue create --repo "$repo" --title "$title" --body-file "$dir/body.md"
else
	gh issue edit "$number" --repo "$repo" --body-file "$dir/body.md"
fi
