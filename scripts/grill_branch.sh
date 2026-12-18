#!/bin/bash
# ブランチで変更したテストを反復実行し、フレーキーテストをマージ前に炙り出す。
# 変えた行が Test・Example・Fuzz 関数の中だけのパッケージは、その関数だけを回す。
# それ以外の行、たとえばヘルパーや TestMain を変えたパッケージは、どのテストに効くか分からないので全体を回す。
# 呼び出しは make grill-branch から。xvfb と bwrap は make 側で被せる。
#
# 環境変数:
#   GRILL_BASE  比較の基点。既定 origin/main
#   GRILL_COUNT 反復回数。既定 3
set -eu

base="${GRILL_BASE:-origin/main}"
count="${GRILL_COUNT:-3}"

# HEAD の版のファイルで、差分の行が入るトップレベルの関数を引く。
# gofumpt 済みなので、関数は列 0 の func で始まり列 0 の } で終わる。
# 出力は1行に「ディレクトリ 関数名」で、関数名が * ならパッケージ全体を回す
select_tests() {
	local f lines
	echo "$1" |
		grep -v -e '^internal/rawschema/gen/' -e '^$' |
		while read -r f; do
			# 消しただけのハンクは +c,0 になる。c は消した位置の直前の行なので、c と c+1 を変えた行とみなす
			lines=$(git diff -U0 "${base}...HEAD" -- "$f" |
				sed -nE 's/^@@ [^+]*\+([0-9]+)(,([0-9]+))? @@.*/\1 \3/p' |
				awk '{ n = ($2 == "") ? 1 : $2; if (n == 0) print $1 "\n" $1 + 1; for (i = 0; i < n; i++) print $1 + i }' |
				tr '\n' ' ')
			[ -n "${lines// /}" ] || continue
			git show "HEAD:$f" | awk -v lines="$lines" -v dir="$(dirname "$f")" '
				BEGIN { n = split(lines, a, " "); for (i = 1; i <= n; i++) want[a[i]] = 1 }
				/^func / {
					name = "*"
					if (match($0, /^func (Test|Example|Fuzz)([^a-z(][^(]*)?\(/)) name = substr($0, 6, RLENGTH - 6)
					if (name == "TestMain") name = "*"
					infunc = 1
				}
				/^import \(/ { inimport = 1 }
				NR in want {
					if (infunc) print dir, name
					else if ($0 ~ /^(package |\/\/go:)/ || $0 ~ /^(import )?[ \t]*_ "/) print dir, "*"
					else if (!inimport && $0 !~ /^(import |\/\/|$)/) print dir, "*"
				}
				inimport && /^\)/ { inimport = 0 }
				/^}/ { infunc = 0 }'
		done | sort -u
}

# 1つ目の選び方から、2つ目のパッケージ全体を回すものを外す
drop_whole() {
	echo "$1" | awk -v whole="$(echo "$2" | tr '\n' ' ')" '
		BEGIN { n = split(whole, a, " "); for (i = 1; i <= n; i++) skip[a[i]] = 1 }
		NF && $2 != "*" && !(("./" $1) in skip)'
}

# 名前は Go の識別子なので正規表現の記号を含まない。別のパッケージで同じ名前に当たっても余分に回るだけになる
run_regex_of() {
	echo "^($(echo "$1" | awk 'NF { print $2 }' | sort -u | paste -sd '|'))\$"
}

# git diff の失敗はパイプで隠れないよう先に取り、set -e でそのまま落とす
changed=$(git diff --name-only --diff-filter=d "${base}...HEAD" -- '*_test.go')
deleted=$(git diff --name-only --diff-filter=D "${base}...HEAD" -- '*_test.go')
selected=$(select_tests "$changed")
# 消したファイルが TestMain や init を持っていたかもしれないので、パッケージが残っていれば全体を回す
whole=$( (
	echo "$selected" | awk '$2 == "*" { print "./" $1 }'
	echo "$deleted" | grep -v -e '^internal/rawschema/gen/' -e '^$' |
		xargs -r -n1 dirname | while read -r d; do [ -d "$d" ] && echo "./$d"; done
) | sort -u)
named=$(drop_whole "$selected" "$whole")

# 引いた名前がパッケージに無ければ、文字列の中の func を関数と取り違えるなど判定を誤っているので全体へ倒す。
# -race を揃えて、本番の実行とビルドのキャッシュを共有する
if [ -n "$named" ]; then
	module=$(go list -m)
	# shellcheck disable=SC2046
	listed=$(go test -race -list "$(run_regex_of "$named")" $(echo "$named" | awk '{ print "./" $1 }' | sort -u))
	missing=$(awk -v module="$module/" '
		FNR == NR && /^ok / {
			split($0, f, "\t"); dir = substr(f[2], length(module) + 1)
			for (k in names) have[dir " " k] = 1
			delete names
			next
		}
		FNR == NR { names[$0] = 1; next }
		NF && !(($1 " " $2) in have) { print "./" $1 }' <(echo "$listed") <(echo "$named") | sort -u)
	if [ -n "$missing" ]; then
		whole=$(printf '%s\n%s\n' "$whole" "$missing" | grep -v '^$' | sort -u)
		named=$(drop_whole "$named" "$whole")
	fi
fi
named_pkgs=$(echo "$named" | awk 'NF { print "./" $1 }' | sort -u)
run_regex=$(run_regex_of "$named")

if [ -z "$whole" ] && [ -z "$named_pkgs" ]; then
	echo "grill-branch: ${base} からの変更にテストは無い"
	exit 0
fi

echo "grill-branch: 次のテストを -race -shuffle=on で ${count} 回反復する"
if [ -n "$whole" ]; then
	echo "パッケージ全体:"
	echo "$whole"
fi
if [ -n "$named_pkgs" ]; then
	echo "変えたテストだけ:"
	echo "$named" | awk 'NF { print "./" $1, $2 }'
fi

# 反復は1回ずつ別のプロセスで回す。-count で1つのプロセスに重ねると、反復ぶん積み上がったメモリが
# runner のメモリを超えて強制終了される。
# シャッフル seed は go test が冒頭に出力する。失敗時は -shuffle=<seed> で再現する。
# パッケージの一覧は語分割させるため意図的にクォートしない
# go test の既定のタイムアウト 10 分は重いパッケージで足りないので外す
i=1
while [ "$i" -le "$count" ]; do
	echo "grill-branch: ${i}/${count} 回目"
	if [ -n "$whole" ]; then
		# shellcheck disable=SC2086
		go test -race -count=1 -shuffle=on -timeout=0 $whole
	fi
	if [ -n "$named_pkgs" ]; then
		# shellcheck disable=SC2086
		go test -race -count=1 -shuffle=on -timeout=0 -run "$run_regex" $named_pkgs
	fi
	i=$((i + 1))
done
