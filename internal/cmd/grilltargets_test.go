package cmd

import (
	"bytes"
	"context"
	"go/scanner"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
)

func TestGrillTargets(t *testing.T) {
	t.Parallel()

	const head = "package p\n\nimport \"testing\"\n\n"
	const base = head + `func helper() int {
	x := 0
	x++
	return x
}

// TestA は helper を呼ぶ
func TestA(t *testing.T) {
	_ = helper()
	_ = 1
}

func TestB(t *testing.T) {}

var src = ` + "`" + `
func TestX(t T) {
	body
}
` + "`" + `
`

	tests := []struct {
		name  string
		files []grillFile
		want  grillTargetSet
	}{
		{
			name:  "Test関数の中の変更はその名前だけを選ぶ",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(base), head: []byte(strings.Replace(base, "_ = 1", "_ = 2", 1))}},
			want:  grillTargetSet{run: `^(TestA)$`, named: []string{"./internal/p"}},
		},
		{
			name:  "Test関数の中の1行を消すとその名前を選ぶ",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(base), head: []byte(strings.Replace(base, "\t_ = 1\n", "", 1))}},
			want:  grillTargetSet{run: `^(TestA)$`, named: []string{"./internal/p"}},
		},
		{
			name:  "Test関数を足すとその名前を選ぶ",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(base), head: []byte(base + "\nfunc TestC(t *testing.T) {}\n")}},
			want:  grillTargetSet{run: `^(TestC)$`, named: []string{"./internal/p"}},
		},
		{
			name:  "Test関数を消しただけなら何も実行しない",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(base), head: []byte(strings.Replace(base, "func TestB(t *testing.T) {}\n", "", 1))}},
			want:  grillTargetSet{},
		},
		{
			name:  "docコメントだけの変更は何も実行しない",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(base), head: []byte(strings.Replace(base, "helper を呼ぶ", "helper の値を捨てる", 1))}},
			want:  grillTargetSet{},
		},
		{
			name:  "ヘルパーの本文のコメント行を消しても何も実行しない",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(strings.Replace(base, "\tx++\n", "\t// note\n\tx++\n", 1)), head: []byte(base)}},
			want:  grillTargetSet{},
		},
		{
			name:  "ヘルパーの本文に空行を足しても何も実行しない",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(base), head: []byte(strings.Replace(base, "\tx++\n", "\n\tx++\n", 1))}},
			want:  grillTargetSet{},
		},
		{
			name:  "ヘルパーの1行を消すとパッケージ全体を実行する",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(base), head: []byte(strings.Replace(base, "\tx++\n", "", 1))}},
			want:  grillTargetSet{whole: []string{"./internal/p"}},
		},
		{
			name:  "文字列の中のfuncの下を変えるとパッケージ全体を実行する",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(base), head: []byte(strings.Replace(base, "\tbody\n", "\tbody2\n", 1))}},
			want:  grillTargetSet{whole: []string{"./internal/p"}},
		},
		{
			name:  "TestMainの変更はパッケージ全体を実行する",
			files: []grillFile{{path: "internal/p/main_test.go", base: []byte(head + "func TestMain(m *testing.M) { m.Run() }\n"), head: []byte(head + "func TestMain(m *testing.M) { _ = m.Run() }\n")}},
			want:  grillTargetSet{whole: []string{"./internal/p"}},
		},
		{
			name:  "接頭辞の直後が小文字の関数はヘルパーとしてパッケージ全体を実行する",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(base), head: []byte(base + "\nfunc Testdata() int { return 1 }\n")}},
			want:  grillTargetSet{whole: []string{"./internal/p"}},
		},
		{
			name:  "メソッドの変更はパッケージ全体を実行する",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(base), head: []byte(base + "\ntype s struct{}\n\nfunc (s) TestM() {}\n")}},
			want:  grillTargetSet{whole: []string{"./internal/p"}},
		},
		{
			name:  "ビルド条件の変更はパッケージ全体を実行する",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(base), head: []byte("//go:build linux\n\n" + base)}},
			want:  grillTargetSet{whole: []string{"./internal/p"}},
		},
		{
			name:  "副作用のimportを足すとパッケージ全体を実行する",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(base), head: []byte(strings.Replace(base, "import \"testing\"", "import (\n\t_ \"embed\"\n\t\"testing\"\n)", 1))}},
			want:  grillTargetSet{whole: []string{"./internal/p"}},
		},
		{
			name: "名前付きでないimportを足してもTest関数だけを選ぶ",
			files: []grillFile{{
				path: "internal/p/a_test.go",
				base: []byte(base),
				head: []byte(strings.Replace(base, "import \"testing\"", "import (\n\t\"strings\"\n\t\"testing\"\n)", 1) + "\nfunc TestC(t *testing.T) { _ = strings.ToUpper(\"a\") }\n"),
			}},
			want: grillTargetSet{run: `^(TestC)$`, named: []string{"./internal/p"}},
		},
		{
			name: "importのパスを同じ名前の別のパッケージへ差し替えるとパッケージ全体を実行する",
			files: []grillFile{{
				path: "internal/p/a_test.go",
				base: []byte("package p\n\nimport \"github.com/a/assert\"\n\nfunc TestA(t *testing.T) { assert.True(t, true) }\n"),
				head: []byte("package p\n\nimport \"github.com/b/assert\"\n\nfunc TestA(t *testing.T) { assert.True(t, true) }\n"),
			}},
			want: grillTargetSet{whole: []string{"./internal/p"}},
		},
		{
			name: "importの別名の付け替えはパッケージ全体を実行する",
			files: []grillFile{{
				path: "internal/p/a_test.go",
				base: []byte("package p\n\nimport (\n\ta \"x\"\n\tb \"y\"\n)\n\nfunc TestA(t *testing.T) { a.F(); b.F() }\n"),
				head: []byte("package p\n\nimport (\n\ta \"y\"\n\tb \"x\"\n)\n\nfunc TestA(t *testing.T) { a.F(); b.F() }\n"),
			}},
			want: grillTargetSet{whole: []string{"./internal/p"}},
		},
		{
			name:  "Exampleの出力のコメントの変更はその名前を選ぶ",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(head + "func ExampleA() {\n\tprintln(1)\n\t// Output: 1\n}\n"), head: []byte(head + "func ExampleA() {\n\tprintln(1)\n\t// Output: 2\n}\n")}},
			want:  grillTargetSet{run: `^(ExampleA)$`, named: []string{"./internal/p"}},
		},
		{
			name:  "go:embedの変更はパッケージ全体を実行する",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(head + "//go:embed a.txt\nvar data string\n"), head: []byte(head + "//go:embed b.txt\nvar data string\n")}},
			want:  grillTargetSet{whole: []string{"./internal/p"}},
		},
		{
			name:  "Fuzz関数の変更はその名前を選ぶ",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(head + "func FuzzA(f *testing.F) {}\n"), head: []byte(head + "func FuzzA(f *testing.F) { f.Add(1) }\n")}},
			want:  grillTargetSet{run: `^(FuzzA)$`, named: []string{"./internal/p"}},
		},
		{
			name:  "まとめたvarの中のgo:embedの変更はパッケージ全体を実行する",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(head + "var (\n\t//go:embed a.txt\n\tdata string\n)\n"), head: []byte(head + "var (\n\t//go:embed b.txt\n\tdata string\n)\n")}},
			want:  grillTargetSet{whole: []string{"./internal/p"}},
		},
		{
			name:  "ベンチの変更は何も実行しない",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(head + "func BenchmarkA(b *testing.B) {}\n"), head: []byte(head + "func BenchmarkA(b *testing.B) { b.Loop() }\n")}},
			want:  grillTargetSet{},
		},
		{
			name:  "パッケージ名の切り替えはパッケージ全体を実行する",
			files: []grillFile{{path: "internal/p/a_test.go", base: []byte(base), head: []byte(strings.Replace(base, "package p", "package p_test", 1))}},
			want:  grillTargetSet{whole: []string{"./internal/p"}},
		},
		{
			name:  "Test関数だけの新しいファイルはその名前を選ぶ",
			files: []grillFile{{path: "internal/p/new_test.go", head: []byte(head + "func TestN(t *testing.T) {}\n")}},
			want:  grillTargetSet{run: `^(TestN)$`, named: []string{"./internal/p"}},
		},
		{
			name:  "ヘルパーを持つ新しいファイルはパッケージ全体を実行する",
			files: []grillFile{{path: "internal/p/new_test.go", head: []byte(head + "func newHelper() {}\n\nfunc TestN(t *testing.T) { newHelper() }\n")}},
			want:  grillTargetSet{whole: []string{"./internal/p"}},
		},
		{
			name:  "ファイルを消すとパッケージ全体を実行する",
			files: []grillFile{{path: "internal/p/main_test.go", base: []byte(head + "func TestMain(m *testing.M) { m.Run() }\n")}},
			want:  grillTargetSet{whole: []string{"./internal/p"}},
		},
		{
			name: "全体を実行するパッケージと名前で選ぶパッケージを分けて並べる",
			files: []grillFile{
				{path: "internal/q/a_test.go", base: []byte(base), head: []byte(strings.Replace(base, "_ = 1", "_ = 2", 1))},
				{path: "internal/p/a_test.go", base: []byte(base), head: []byte(strings.Replace(base, "x++", "x += 2", 1))},
				{path: "internal/p/b_test.go", base: []byte(base), head: []byte(strings.Replace(base, "_ = 1", "_ = 2", 1))},
				{path: "internal/r/a_test.go", base: []byte(base), head: []byte(base + "\nfunc TestC(t *testing.T) {}\n")},
			},
			want: grillTargetSet{whole: []string{"./internal/p"}, run: `^(TestA|TestC)$`, named: []string{"./internal/q", "./internal/r"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := grillTargets(tt.files)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestGrillTargets_パースできないファイルはエラーを返す(t *testing.T) {
	t.Parallel()

	_, err := grillTargets([]grillFile{{path: "internal/p/a_test.go", head: []byte("package p\n\nfunc {")}})
	var syntaxErr scanner.ErrorList
	require.ErrorAs(t, err, &syntaxErr)
}

func TestGrillTargets_baseの版だけパースできなければエラーを返す(t *testing.T) {
	t.Parallel()

	_, err := grillTargets([]grillFile{{
		path: "internal/p/a_test.go",
		base: []byte("package p\n\nfunc {"),
		head: []byte("package p\n"),
	}})
	var syntaxErr scanner.ErrorList
	require.ErrorAs(t, err, &syntaxErr)
}

// grillTargetsApp は既定の回数を持つ grilltargets のコマンドを返す。cli.Command は Run で状態を持つので、テストごとに作る
func grillTargetsApp(out *bytes.Buffer) *cli.Command {
	return &cli.Command{
		Name:   "grilltargets",
		Writer: out,
		// git の失敗の *exec.ExitError は ExitCode を持つので、既定の処理だと cli がテストのプロセスを終了させる
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
		// 本体の CmdGrillTargets と同じ既定の回数を写す。GRILL_COUNT などの環境変数で既定が変わらないよう Sources は付けない
		Flags: []cli.Flag{
			&cli.IntFlag{Name: grillCountFlag, Value: 3},
			&cli.IntFlag{Name: grillNamedCountFlag, Value: 30},
		},
		Action: runGrillTargets,
	}
}

func TestRunGrillTargets_使い方のエラーを返す(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{name: "基点が無い", args: []string{"grilltargets"}},
		{name: "回数が0", args: []string{"grilltargets", "--count", "0", "origin/main"}},
		{name: "名前で選ぶ回数が負", args: []string{"grilltargets", "--named-count", "-1", "origin/main"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.ErrorIs(t, grillTargetsApp(&bytes.Buffer{}).Run(t.Context(), tt.args), errGrillTargetsUsage)
		})
	}
}

func TestGrillPlan(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		targets grillTargetSet
		want    []string
	}{
		{
			name:    "パッケージ全体は全コアで count 回、名前で選んだものは GOMAXPROCS を巡回させて namedCount 回",
			targets: grillTargetSet{whole: []string{"./a", "./b"}, run: "^(TestX)$", named: []string{"./c"}},
			want: []string{
				"1 8 ./a ./b", "1 8 -p=8 -parallel=8 -run=^(TestX)$ ./c",
				"2 8 ./a ./b", "2 1 -p=8 -parallel=8 -run=^(TestX)$ ./c",
				"3 2 -p=8 -parallel=8 -run=^(TestX)$ ./c",
				"4 8 -p=8 -parallel=8 -run=^(TestX)$ ./c",
			},
		},
		{
			name:    "パッケージ全体だけなら count 回で終わる",
			targets: grillTargetSet{whole: []string{"./a"}},
			want:    []string{"1 8 ./a", "2 8 ./a"},
		},
		{
			name:    "実行するものが無ければ空",
			targets: grillTargetSet{},
			want:    nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, grillPlan(tt.targets, 2, 4, 8))
		})
	}
}
