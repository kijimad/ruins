package cmd

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// isolatedGitEnv は、手元の ~/.gitconfig や GIT_DIR・GIT_WORK_TREE に
// テスト用リポジトリへの操作が左右されないよう切り離した環境変数を返す。
func isolatedGitEnv() []string {
	env := make([]string, 0, len(os.Environ())+2)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GIT_DIR=") || strings.HasPrefix(kv, "GIT_WORK_TREE=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
}

// skipIfGitEnvOverridden は、テスト対象の gitOutput・changedTestFiles が
// GIT_DIR・GIT_WORK_TREE 越しに本物のリポジトリへ向く環境では、安全側に倒してテストを飛ばす。
// gitOutput 自体はテストの外のコードなので、ここでは呼び出し元の環境を直せない。
func skipIfGitEnvOverridden(t *testing.T) {
	t.Helper()
	if os.Getenv("GIT_DIR") != "" || os.Getenv("GIT_WORK_TREE") != "" {
		t.Skip("GIT_DIR か GIT_WORK_TREE が設定されている環境では、テスト対象のコードが本物のリポジトリを指しうるため飛ばす")
	}
}

// runGit はテスト用リポジトリの組み立てや検証にだけ使う。dir を作業ディレクトリにして
// 手元の git 設定から切り離して git を実行し、失敗なら即座にテストを止める。標準出力を返す。
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = isolatedGitEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	require.NoErrorf(t, err, "git %s: %s", strings.Join(args, " "), stderr.String())
	return stdout.String()
}

// writeFile はディレクトリを掘りながら dir 配下に path のファイルを書く。
func writeFile(t *testing.T, dir, path, content string) {
	t.Helper()
	full := filepath.Join(dir, path)
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
}

// newGitRepo は commit.gpgsign を無効にした作業用のリポジトリを temp dir に作る。
// 無効にしないと、このマシンの ~/.gitconfig の署名設定に左右される。
func newGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "test")
	runGit(t, dir, "config", "commit.gpgsign", "false")
	return dir
}

func TestGitOutput_成功時はコマンドの出力を返す(t *testing.T) {
	t.Parallel()
	skipIfGitEnvOverridden(t)

	dir := newGitRepo(t)
	writeFile(t, dir, "a.txt", "hi")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")

	out, err := gitOutput(t.Context(), "-C", dir, "log", "--format=%s", "-1")
	require.NoError(t, err)
	assert.Equal(t, "init\n", string(out))
}

func TestGitOutput_失敗時はgitのコマンドと標準エラーを含むエラーを返す(t *testing.T) {
	t.Parallel()
	skipIfGitEnvOverridden(t)

	dir := newGitRepo(t)
	args := []string{"-C", dir, "show", "deadbeef:nofile.go"}

	_, err := gitOutput(t.Context(), args...)
	require.Error(t, err)
	want := fmt.Sprintf("git %s: %s", strings.Join(args, " "), gitRunErrorText(t, args...))
	assert.Equal(t, want, err.Error())
}

// t.Chdir を使うので t.Parallel はしない。testing パッケージが禁じている。
func TestChangedTestFiles_失敗時はエラーを返す(t *testing.T) {
	skipIfGitEnvOverridden(t)

	dir := newGitRepo(t)
	writeFile(t, dir, "a.txt", "hi")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")

	t.Chdir(dir)
	args := []string{"merge-base", "nonexistent-branch", "HEAD"}
	_, err := changedTestFiles(t.Context(), "nonexistent-branch")
	require.Error(t, err)
	want := fmt.Sprintf("git %s: %s", strings.Join(args, " "), gitRunErrorText(t, args...))
	assert.Equal(t, want, err.Error())
}

// gitRunErrorText は args を git にそのまま与えて実行し、gitOutput と同じ書式
// "<exit エラー>: <標準エラー>" で組み立てた文字列を返す。git 自体が出す文言は
// バージョンやロケールで変わるため、期待値はリテラルで固定せず実行結果から作る。
func gitRunErrorText(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Env = isolatedGitEnv()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	require.Error(t, err)
	return fmt.Sprintf("%s: %s", err, stderr.String())
}

// 実リポジトリで base から HEAD までの *_test.go の変更を変更の種類ごとに確かめる。
//   - internal/p/a_test.go: 変更。base と head 両方の中身を持つ
//   - internal/p/b_test.go: 新規追加。head の中身だけを持つ
//   - internal/q/c_test.go: 削除後、ディレクトリに .go ファイルが残らないので結果から除く
//   - internal/r/d_test.go: 削除後も同ディレクトリに keep.go が残るので、中身無しで結果に含む
//   - internal/rawschema/gen/x_test.go: 変更だが除外ディレクトリの配下なので結果から除く
//
// t.Chdir を使うので t.Parallel はしない。testing パッケージが禁じている。
func TestChangedTestFiles_base_HEAD間で変えたテストファイルを中身付きで返す(t *testing.T) {
	skipIfGitEnvOverridden(t)

	dir := newGitRepo(t)
	writeFile(t, dir, "internal/p/keep.go", "package p\n")
	writeFile(t, dir, "internal/p/a_test.go", "package p\n\nfunc TestA(t *testing.T) {}\n")
	writeFile(t, dir, "internal/q/c_test.go", "package q\n\nfunc TestC(t *testing.T) {}\n")
	writeFile(t, dir, "internal/r/keep.go", "package r\n")
	writeFile(t, dir, "internal/r/d_test.go", "package r\n\nfunc TestD(t *testing.T) {}\n")
	writeFile(t, dir, "internal/rawschema/gen/keep.go", "package gen\n")
	writeFile(t, dir, "internal/rawschema/gen/x_test.go", "package gen\n\nfunc TestGen(t *testing.T) {}\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "base")
	base := strings.TrimSpace(runGit(t, dir, "rev-parse", "HEAD"))

	writeFile(t, dir, "internal/p/a_test.go", "package p\n\nfunc TestA(t *testing.T) { _ = 1 }\n")
	writeFile(t, dir, "internal/p/b_test.go", "package p\n\nfunc TestB(t *testing.T) {}\n")
	require.NoError(t, os.Remove(filepath.Join(dir, "internal/q/c_test.go")))
	require.NoError(t, os.Remove(filepath.Join(dir, "internal/r/d_test.go")))
	writeFile(t, dir, "internal/rawschema/gen/x_test.go", "package gen\n\nfunc TestGen(t *testing.T) { _ = 1 }\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "head")

	t.Chdir(dir)
	got, err := changedTestFiles(t.Context(), base)
	require.NoError(t, err)

	want := []grillFile{
		{
			path: "internal/p/a_test.go",
			base: []byte("package p\n\nfunc TestA(t *testing.T) {}\n"),
			head: []byte("package p\n\nfunc TestA(t *testing.T) { _ = 1 }\n"),
		},
		{
			path: "internal/p/b_test.go",
			head: []byte("package p\n\nfunc TestB(t *testing.T) {}\n"),
		},
		{path: "internal/r/d_test.go"},
	}
	assert.Equal(t, want, got)
}
