package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
)

func TestGitOutput_成功時はコマンドの出力を返す(t *testing.T) {
	t.Parallel()

	out, err := gitOutput(t.Context(), "check-ref-format", "--normalize", "refs/heads/x")
	require.NoError(t, err)
	assert.Equal(t, "refs/heads/x\n", string(out))
}

func TestGitOutput_失敗時はgitのコマンドと標準エラーを含むエラーを返す(t *testing.T) {
	t.Parallel()

	args := []string{"check-ref-format", "--no-such-option"}
	_, err := gitOutput(t.Context(), args...)
	require.Error(t, err)

	// git 自体が出す文言はバージョンやロケールで変わるため、期待値はリテラルで固定せず実行結果から作る
	cmd := exec.Command("git", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	require.Error(t, runErr)
	assert.Equal(t, fmt.Sprintf("git %s: %s: %s", strings.Join(args, " "), runErr, stderr.String()), err.Error())
}

func TestChangedTestFiles(t *testing.T) {
	t.Parallel()

	// 偽の git は outputs に書いたコマンドにだけ出力を返し、ほかのコマンドでは errNoOutput を返す。
	errNoOutput := errors.New("出力を用意していない git のコマンド")
	for _, tt := range []struct {
		name      string
		outputs   map[string]string
		wantCalls string
		want      []grillFile
		wantErr   error
	}{
		{
			// a は変更、b は追加、c は削除してディレクトリに .go でない物だけが残る、
			// d は削除して keep.go が残る
			name: "分岐点からHEADまでに変えたテストファイルを中身付きで返す",
			outputs: map[string]string{
				`merge-base main HEAD`: "fork\n",
				`diff -z --no-renames --name-status fork HEAD -- *_test.go`: "M\x00internal/p/a_test.go\x00" +
					"A\x00internal/p/b_test.go\x00" +
					"D\x00internal/q/c_test.go\x00" +
					"D\x00internal/r/d_test.go\x00",
				`show fork:internal/p/a_test.go`:             `a base`,
				`show HEAD:internal/p/a_test.go`:             `a head`,
				`show HEAD:internal/p/b_test.go`:             `b head`,
				`ls-tree -z --name-only HEAD -- internal/q/`: "internal/q/README.md\x00internal/q/testdata\x00",
				`ls-tree -z --name-only HEAD -- internal/r/`: "internal/r/keep.go\x00",
			},
			wantCalls: `merge-base main HEAD
diff -z --no-renames --name-status fork HEAD -- *_test.go
show fork:internal/p/a_test.go
show HEAD:internal/p/a_test.go
show HEAD:internal/p/b_test.go
ls-tree -z --name-only HEAD -- internal/q/
ls-tree -z --name-only HEAD -- internal/r/
`,
			want: []grillFile{
				{path: "internal/p/a_test.go", base: []byte("a base"), head: []byte("a head")},
				{path: "internal/p/b_test.go", head: []byte("b head")},
				{path: "internal/r/d_test.go"},
			},
		},
		{
			name: "テストファイルを変えていなければ空を返す",
			outputs: map[string]string{
				`merge-base main HEAD`: "fork\n",
				`diff -z --no-renames --name-status fork HEAD -- *_test.go`: ``,
			},
			wantCalls: `merge-base main HEAD
diff -z --no-renames --name-status fork HEAD -- *_test.go
`,
		},
		{
			name:    "merge-baseが失敗したらそのエラーを返す",
			outputs: map[string]string{},
			wantCalls: `merge-base main HEAD
`,
			wantErr: errNoOutput,
		},
		{
			name: "diffが失敗したらそのエラーを返す",
			outputs: map[string]string{
				`merge-base main HEAD`: "fork\n",
			},
			wantCalls: `merge-base main HEAD
diff -z --no-renames --name-status fork HEAD -- *_test.go
`,
			wantErr: errNoOutput,
		},
		{
			name: "変更したファイルの分岐点の中身を引けなければそのエラーを返す",
			outputs: map[string]string{
				`merge-base main HEAD`: "fork\n",
				`diff -z --no-renames --name-status fork HEAD -- *_test.go`: "M\x00internal/p/a_test.go\x00",
			},
			wantCalls: `merge-base main HEAD
diff -z --no-renames --name-status fork HEAD -- *_test.go
show fork:internal/p/a_test.go
`,
			wantErr: errNoOutput,
		},
		{
			name: "変更したファイルのHEADの中身を引けなければそのエラーを返す",
			outputs: map[string]string{
				`merge-base main HEAD`: "fork\n",
				`diff -z --no-renames --name-status fork HEAD -- *_test.go`: "M\x00internal/p/a_test.go\x00",
				`show fork:internal/p/a_test.go`:                            `a base`,
			},
			wantCalls: `merge-base main HEAD
diff -z --no-renames --name-status fork HEAD -- *_test.go
show fork:internal/p/a_test.go
show HEAD:internal/p/a_test.go
`,
			wantErr: errNoOutput,
		},
		{
			name: "追加したファイルの中身を引けなければそのエラーを返す",
			outputs: map[string]string{
				`merge-base main HEAD`: "fork\n",
				`diff -z --no-renames --name-status fork HEAD -- *_test.go`: "A\x00internal/p/b_test.go\x00",
			},
			wantCalls: `merge-base main HEAD
diff -z --no-renames --name-status fork HEAD -- *_test.go
show HEAD:internal/p/b_test.go
`,
			wantErr: errNoOutput,
		},
		{
			name: "削除したファイルのディレクトリを引けなければそのエラーを返す",
			outputs: map[string]string{
				`merge-base main HEAD`: "fork\n",
				`diff -z --no-renames --name-status fork HEAD -- *_test.go`: "D\x00internal/q/c_test.go\x00",
			},
			wantCalls: `merge-base main HEAD
diff -z --no-renames --name-status fork HEAD -- *_test.go
ls-tree -z --name-only HEAD -- internal/q/
`,
			wantErr: errNoOutput,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var calls strings.Builder
			git := func(_ context.Context, args ...string) ([]byte, error) {
				cmd := strings.Join(args, " ")
				calls.WriteString(cmd + "\n")
				out, ok := tt.outputs[cmd]
				if !ok {
					return nil, fmt.Errorf("%w: %s", errNoOutput, cmd)
				}
				return []byte(out), nil
			}

			got, err := changedTestFiles(t.Context(), git, "main")
			assert.Equal(t, tt.wantCalls, calls.String())
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// grillTargetsApp は既定の回数を持つ grilltargets のコマンドを返す。cli.Command は Run で状態を持つので、テストごとに作る
func grillTargetsApp(out *bytes.Buffer) *cli.Command {
	return &cli.Command{
		Name:   "grilltargets",
		Writer: out,
		// git の失敗の *exec.ExitError は ExitCode を持つので、既定の処理だと cli がテストのプロセスを終了させる
		ExitErrHandler: func(context.Context, *cli.Command, error) {},
		Flags: []cli.Flag{
			&cli.IntFlag{Name: grillCountFlag, Value: 3},
			&cli.IntFlag{Name: grillNamedCountFlag, Value: 30},
		},
		Action: runGrillTargets,
	}
}

func TestRunGrillTargets_基点がHEADなら変えたテストが無く何も出さない(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	require.NoError(t, grillTargetsApp(&out).Run(t.Context(), []string{"grilltargets", "HEAD"}))
	assert.Empty(t, out.String())
}

func TestRunGrillTargets_存在しない基点はgitの失敗を返す(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	err := grillTargetsApp(&out).Run(t.Context(), []string{"grilltargets", "refs/heads/no-such-branch-for-test"})
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Empty(t, out.String())
}
