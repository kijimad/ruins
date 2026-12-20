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

	// main から分岐した HEAD で次のように変えたときに git が返す出力。
	//   - internal/p/a_test.go: 変更
	//   - internal/p/b_test.go: 追加
	//   - internal/q/c_test.go: 削除し、ディレクトリに .go ファイルが残らない
	//   - internal/r/d_test.go: 削除し、同じディレクトリに keep.go が残る
	//   - internal/rawschema/gen/x_test.go: 除外ディレクトリの配下で変更
	outputs := map[string]string{
		`merge-base main HEAD`: "fork\n",
		`diff -z --no-renames --name-status fork HEAD -- *_test.go`: "M\x00internal/p/a_test.go\x00" +
			"A\x00internal/p/b_test.go\x00" +
			"D\x00internal/q/c_test.go\x00" +
			"D\x00internal/r/d_test.go\x00" +
			"M\x00internal/rawschema/gen/x_test.go\x00",
		`show fork:internal/p/a_test.go`:             `a base`,
		`show HEAD:internal/p/a_test.go`:             `a head`,
		`show HEAD:internal/p/b_test.go`:             `b head`,
		`ls-tree -z --name-only HEAD -- internal/q/`: ``,
		`ls-tree -z --name-only HEAD -- internal/r/`: "internal/r/keep.go\x00",
	}

	t.Run("分岐点からHEADまでに変えたテストファイルを中身付きで返す", func(t *testing.T) {
		t.Parallel()

		var calls []string
		git := func(_ context.Context, args ...string) ([]byte, error) {
			cmd := strings.Join(args, " ")
			calls = append(calls, cmd)
			out, ok := outputs[cmd]
			if !ok {
				return nil, fmt.Errorf("想定外の git のコマンド: %s", cmd)
			}
			return []byte(out), nil
		}

		got, err := changedTestFiles(t.Context(), git, "main")
		require.NoError(t, err)

		assert.Equal(t, `merge-base main HEAD
diff -z --no-renames --name-status fork HEAD -- *_test.go
show fork:internal/p/a_test.go
show HEAD:internal/p/a_test.go
show HEAD:internal/p/b_test.go
ls-tree -z --name-only HEAD -- internal/q/
ls-tree -z --name-only HEAD -- internal/r/
`, strings.Join(calls, "\n")+"\n")
		assert.Equal(t, []grillFile{
			{path: "internal/p/a_test.go", base: []byte("a base"), head: []byte("a head")},
			{path: "internal/p/b_test.go", head: []byte("b head")},
			{path: "internal/r/d_test.go"},
		}, got)
	})

	for _, failing := range []string{
		`merge-base main HEAD`,
		`diff -z --no-renames --name-status fork HEAD -- *_test.go`,
		`show fork:internal/p/a_test.go`,
		`show HEAD:internal/p/a_test.go`,
		`show HEAD:internal/p/b_test.go`,
		`ls-tree -z --name-only HEAD -- internal/q/`,
	} {
		t.Run("gitが失敗したらそのエラーを返す/"+failing, func(t *testing.T) {
			t.Parallel()

			errGit := errors.New("git failed")
			git := func(_ context.Context, args ...string) ([]byte, error) {
				cmd := strings.Join(args, " ")
				if cmd == failing {
					return nil, errGit
				}
				return []byte(outputs[cmd]), nil
			}

			got, err := changedTestFiles(t.Context(), git, "main")
			require.ErrorIs(t, err, errGit)
			assert.Nil(t, got)
		})
	}
}
