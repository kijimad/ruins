package flakereport

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClassify(t *testing.T) {
	t.Parallel()

	lost := "The hosted runner lost communication with the server. Anything in your workflow that terminates the runner process can cause this error."
	tests := []struct {
		name string
		anns []string
		sigs []signature
		want cause
	}{
		{name: "通信切れはログより先に見る", anns: []string{lost}, sigs: []signature{{pkg: "p"}}, want: causeRunnerLost},
		{name: "停止の合図", anns: []string{"The runner has received a shutdown signal."}, want: causeShutdown},
		{name: "exit 143", anns: []string{"Process completed with exit code 143."}, want: causeShutdown},
		{name: "ログにテストの失敗がある", anns: []string{"Process completed with exit code 2."}, sigs: []signature{{pkg: "p"}}, want: causeTest},
		{name: "どれにも当たらない", anns: []string{"Process completed with exit code 100."}, want: causeOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, classify(tt.anns, tt.sigs))
		})
	}
}

func TestWrite_取得結果から3つの表を書く(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	jobs := strings.Join([]string{
		`{"id":1,"name":"race-check","conclusion":"success","completed_at":"2026-12-16T00:00:00Z","html_url":"https://example.com/1","head_branch":"a"}`,
		`{"id":2,"name":"race-check","conclusion":"failure","completed_at":"2026-12-15T00:00:00Z","html_url":"https://example.com/2","head_branch":"a","steps":[{"name":"checkout","conclusion":"success"},{"name":"Flaky check","conclusion":""}],"annotations":[{"message":"The hosted runner lost communication with the server."}]}`,
		`{"id":3,"name":"race-check","conclusion":"failure","completed_at":"2026-12-16T00:00:00Z","html_url":"https://example.com/3","head_branch":"b","steps":[{"name":"Flaky check","conclusion":"failure"}],"annotations":[{"message":"Process completed with exit code 2."}]}`,
		`{"id":3,"name":"race-check","conclusion":"failure","completed_at":"2026-12-16T00:00:00Z","html_url":"https://example.com/3","head_branch":"b"}`,
		`{"id":4,"name":"race-check","conclusion":"success","completed_at":"2026-12-05T00:00:00Z","html_url":"https://example.com/4","head_branch":"a"}`,
		`{"id":5,"name":"test","conclusion":"failure","completed_at":"2026-12-06T00:00:00Z","html_url":"https://example.com/5","head_branch":"c","steps":[{"name":"test","conclusion":"failure"}],"annotations":[{"message":"Request failed\n - @someone a|b ` + "`x`" + `"}]}`,
		`{"id":6,"name":"test","conclusion":"cancelled","completed_at":"2026-12-16T00:00:00Z","html_url":"https://example.com/6","head_branch":"c"}`,
		`{"id":7,"name":"test","conclusion":"success","completed_at":"2026-11-01T00:00:00Z","html_url":"https://example.com/7","head_branch":"c"}`,
		`{"id":8,"name":"lint","conclusion":"timed_out","completed_at":"2026-12-16T00:00:00Z","html_url":"https://example.com/8","head_branch":"a","steps":[{"name":"lint","conclusion":"timed_out"}],"annotations":[{"message":"The job has exceeded the maximum execution time."}]}`,
		`{"id":9,"name":"lint","conclusion":"failure","completed_at":null,"html_url":"https://example.com/9","head_branch":"a"}`,
	}, "\n")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "logs"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "jobs.jsonl"), []byte(jobs), 0o600))
	golden := "--- FAIL: TestGolden_X (1.00s)\nFAIL\tgithub.com/kijimaD/ruins/internal/states\t9.0s\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "logs", "3.log"), []byte(golden), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "logs", "5.log"), []byte(golden), 0o600))

	var b strings.Builder
	now := time.Date(2026, 12, 17, 0, 17, 0, 0, time.UTC)
	require.NoError(t, Write(&b, dir, now, 14))

	want := strings.Join([]string{
		"# CI のフレーク集計",
		"",
		"check.yml の直近 14 日の実行を schedule の workflow が毎日集計し、この本文を上書きする。生成 2026-12-17 00:17 UTC。",
		"",
		"ログを取れなかった失敗が 1 件ある。その分は失敗の型が other になり、テストの失敗の表から漏れる。",
		"",
		"## ジョブの失敗率",
		"",
		"| ジョブ | 直近 7 日 | その前の 7 日 |",
		"|---|---|---|",
		"| `lint` | 1/1 100% | - |",
		"| `race-check` | 2/3 67% | 0/1 0% |",
		"| `test` | - | 1/1 100% |",
		"",
		"## 失敗の型",
		"",
		"| ジョブ | 型 | 失敗した step | 件数 | 注記 | 最後 |",
		"|---|---|---|---|---|---|",
		"| `lint` | other | `lint` | 1 | `The job has exceeded the maximum execution time.` | [12-16](https://example.com/8) |",
		"| `race-check` | runner lost | `Flaky check` | 1 | `The hosted runner lost communication with the server.` | [12-15](https://example.com/2) |",
		"| `race-check` | test | `Flaky check` | 1 | `Process completed with exit code 2.` | [12-16](https://example.com/3) |",
		"| `test` | test | `test` | 1 | `Request failed  - @someone a\\|b 'x'` | [12-06](https://example.com/5) |",
		"",
		"## テストの失敗",
		"",
		"同じ失敗が複数のブランチで出ていればフレークを疑う。",
		"",
		"| パッケージ | テスト | 内容 | 件数 | ブランチ数 | 最後 |",
		"|---|---|---|---|---|---|",
		"| `internal/states` | `TestGolden_X` |  | 2 | 2 | [12-16](https://example.com/3) |",
		"",
	}, "\n")
	assert.Equal(t, want, b.String())
}

func TestWrite_日数が前半と後半に等分できなければエラー(t *testing.T) {
	t.Parallel()

	for _, days := range []int{0, 1, 13} {
		var b strings.Builder
		require.ErrorIs(t, Write(&b, t.TempDir(), time.Now(), days), errInvalidDays)
	}
}

func TestRender_上限を超えたテストの失敗は省いた数を書く(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	records := make([]*record, 0, maxSignatureRows+2)
	for i := range maxSignatureRows + 2 {
		records = append(records, &record{
			job:        job{Name: "test", Conclusion: "failure", CompletedAt: now, HTMLURL: "https://example.com", HeadBranch: "a"},
			failed:     true,
			cause:      causeTest,
			hasLog:     true,
			signatures: []signature{{pkg: "p", test: fmt.Sprintf("Test%02d", i)}},
		})
	}
	var b strings.Builder
	require.NoError(t, render(&b, records, now, 14))

	lines := strings.Split(b.String(), "\n")
	assert.Equal(t, []string{
		"| `p` | `Test49` |  | 1 | 1 | [12-17](https://example.com) |",
		"",
		"ほか 2 行を省いた。",
		"",
	}, lines[len(lines)-4:])
}
