package flakereport

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseLog(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		log  string
		want []signature
	}{
		{
			name: "親と子が落ちたら子の名前だけを返す",
			log: "2026-12-12T20:38:04.1Z === RUN   TestA\n" +
				"2026-12-12T20:38:04.1Z     --- FAIL: TestA/sub (0.00s)\n" +
				"2026-12-12T20:38:04.1Z --- FAIL: TestA (0.00s)\n" +
				"2026-12-12T20:38:04.1Z --- FAIL: TestB (0.00s)\n" +
				"2026-12-12T20:38:04.1Z FAIL\n" +
				"2026-12-12T20:38:04.1Z FAIL\tgithub.com/kijimaD/ruins/internal/x\t1.0s\n",
			want: []signature{
				{pkg: "internal/x", test: "TestA/sub"},
				{pkg: "internal/x", test: "TestB"},
			},
		},
		{
			name: "テストの名前が無いまま落ちたら最後に動いたテストとクラッシュの1行目を返す",
			log: "=== RUN   TestOK\n" +
				"--- PASS: TestOK (0.00s)\n" +
				"ok  \tgithub.com/kijimaD/ruins/internal/ok\t1.0s\n" +
				"=== CONT  TestEnsureFrame/同じサイズなら作り直さない\n" +
				"SIGSEGV: segmentation violation\n" +
				"PC=0x7f9054c95f2c m=5 sigcode=1\n" +
				"FAIL\tgithub.com/kijimaD/ruins/internal/maingame\t54.808s\n",
			want: []signature{
				{pkg: "internal/maingame", test: "TestEnsureFrame/同じサイズなら作り直さない", detail: "SIGSEGV: segmentation violation"},
			},
		},
		{
			name: "クラッシュの1行目のアドレスは伏せる",
			log: "=== RUN   TestP\n" +
				"--- FAIL: TestP (0.00s)\n" +
				"panic: runtime error: invalid memory address [signal SIGSEGV addr=0x18 pc=0xc01d]\n" +
				"FAIL\tgithub.com/kijimaD/ruins/internal/p\t1.0s\n",
			want: []signature{
				{pkg: "internal/p", test: "TestP", detail: "panic: runtime error: invalid memory address [signal SIGSEGV addr=0x? pc=0x?]"},
			},
		},
		{
			name: "色付けの制御文字を除いて読む",
			log:  "\x1b[31m--- FAIL: TestC (0.00s)\x1b[0m\nFAIL\tgithub.com/kijimaD/ruins/internal/c\t1.0s",
			want: []signature{{pkg: "internal/c", test: "TestC"}},
		},
		{
			name: "時間切れは最後に動いたテストでなく止まったテストの名前を返す",
			log: "=== RUN   TestHang\n" +
				"=== RUN   TestLater\n" +
				"panic: test timed out after 1h0m0s\n" +
				"\trunning tests:\n" +
				"\t\tTestHang (59m43s)\n" +
				"FAIL\tgithub.com/kijimaD/ruins/internal/t\t3600.1s\n",
			want: []signature{{pkg: "internal/t", test: "TestHang", detail: "panic: test timed out after 1h0m0s"}},
		},
		{
			name: "running tests: の次がテストの名前でなければほかの行として読む",
			log: "=== RUN   TestE\n" +
				"\trunning tests:\n" +
				"--- FAIL: TestE (0.00s)\n" +
				"FAIL\tgithub.com/kijimaD/ruins/internal/e\t1.0s\n",
			want: []signature{{pkg: "internal/e", test: "TestE"}},
		},
		{
			name: "ビルドに失敗したパッケージはその旨を内容に入れる",
			log:  "FAIL\tgithub.com/kijimaD/ruins/internal/b [build failed]\n",
			want: []signature{{pkg: "internal/b", detail: "build failed"}},
		},
		{
			name: "パッケージの区切りまで届かずに切れた出力は返さない",
			log:  "=== RUN   TestD\n--- FAIL: TestD (0.00s)\n",
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseLog(strings.NewReader(tt.log))
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
