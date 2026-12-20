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

// skipIfGitEnvOverridden は、リポジトリの場所や設定を差し替える変数が設定されていれば、
// テスト対象のコードが本物のリポジトリを指しうるため飛ばす。gitOutput は呼び出し元の環境を
// 引き継ぐので、ここでは消せない。
func skipIfGitEnvOverridden(t *testing.T) {
	t.Helper()
	out, err := exec.Command("git", "rev-parse", "--local-env-vars").Output()
	require.NoError(t, err)
	for name := range strings.FieldsSeq(string(out)) {
		if _, ok := os.LookupEnv(name); ok {
			t.Skipf("%s が設定されている環境では、テスト対象のコードが本物のリポジトリを指しうるため飛ばす", name)
		}
	}
}

// runRepoGit はテスト用リポジトリの組み立てにだけ使う。dir を作業ディレクトリにして git を実行し、
// 失敗なら即座にテストを止める。署名や hook など手元の設定で組み立てが変わらないよう、
// この git にだけ global と system の設定を読ませない。
func runRepoGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	require.NoErrorf(t, err, "git %s: %s", strings.Join(args, " "), stderr.String())
}

// writeRepoFile はディレクトリを掘りながら dir 配下に path のファイルを書く。
func writeRepoFile(t *testing.T, dir, path, content string) {
	t.Helper()
	full := filepath.Join(dir, path)
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
}

// newGitRepo は既定のブランチを main にした作業用のリポジトリを temp dir に作る。
// core.quotepath は git の既定の true をリポジトリの設定に書き、手元の global の設定より優先させる。
// false のままだと ASCII でないパスが引用符無しで出て、-z を外したときに落ちるテストが通ってしまう。
func newGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runRepoGit(t, dir, "init", "-q", "-b", "main")
	runRepoGit(t, dir, "config", "user.email", "test@example.com")
	runRepoGit(t, dir, "config", "user.name", "test")
	runRepoGit(t, dir, "config", "core.quotepath", "true")
	return dir
}

// gitRunErrorText は args を gitOutput と同じ環境の git にそのまま与えて実行し、gitOutput と同じ書式
// "<exit エラー>: <標準エラー>" で組み立てた文字列を返す。git 自体が出す文言は
// バージョンやロケールや手元の設定で変わるため、期待値はリテラルで固定せず実行結果から作る。
func gitRunErrorText(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	require.Error(t, err)
	return fmt.Sprintf("%s: %s", err, stderr.String())
}

func TestGitOutput_成功時はコマンドの出力を返す(t *testing.T) {
	t.Parallel()
	skipIfGitEnvOverridden(t)

	dir := newGitRepo(t)
	writeRepoFile(t, dir, "a.txt", "hi")
	runRepoGit(t, dir, "add", "-A")
	runRepoGit(t, dir, "commit", "-q", "-m", "init")

	out, err := gitOutput(t.Context(), "-C", dir, "show", "HEAD:a.txt")
	require.NoError(t, err)
	assert.Equal(t, "hi", string(out))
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
	writeRepoFile(t, dir, "a.txt", "hi")
	runRepoGit(t, dir, "add", "-A")
	runRepoGit(t, dir, "commit", "-q", "-m", "init")

	t.Chdir(dir)
	args := []string{"merge-base", "nonexistent-branch", "HEAD"}
	_, err := changedTestFiles(t.Context(), "nonexistent-branch")
	require.Error(t, err)
	want := fmt.Sprintf("git %s: %s", strings.Join(args, " "), gitRunErrorText(t, args...))
	assert.Equal(t, want, err.Error())
}

// 実リポジトリで、main から分岐した feature の *_test.go の変更を変更の種類ごとに確かめる。
// 分岐のあと main も先へ進めるので、比べる相手は main の先端でなく分岐点になる。
//   - internal/p/a_test.go: 両方で変更。分岐点と head の中身を持つ
//   - internal/p/b_test.go: feature で追加。head の中身だけを持つ
//   - internal/p/日本語_test.go: feature で追加。ASCII でないパスもそのまま返す
//   - internal/p/m_test.go: main でだけ変更したので結果に入らない
//   - internal/q/c_test.go: 削除後、ディレクトリに .go ファイルが残らないので結果から除く
//   - internal/p/helper.go: feature で追加したが _test.go でないので結果に入らない
//   - internal/r/d_test.go: 削除後も同ディレクトリに keep.go が残るので、中身無しで結果に含む
//   - internal/r/e_test.go を f_test.go へ中身を変えずに移す: 移動として扱わず、削除と追加に分ける
//   - internal/rawschema/gen/x_test.go: 変更だが除外ディレクトリの配下なので結果から除く
//
// t.Chdir を使うので t.Parallel はしない。testing パッケージが禁じている。
func TestChangedTestFiles_分岐点からHEADまでに変えたテストファイルを中身付きで返す(t *testing.T) {
	skipIfGitEnvOverridden(t)

	dir := newGitRepo(t)
	writeRepoFile(t, dir, "internal/p/keep.go", "package p\n")
	writeRepoFile(t, dir, "internal/p/a_test.go", "package p\n\nfunc TestA(t *testing.T) {}\n")
	writeRepoFile(t, dir, "internal/p/m_test.go", "package p\n\nfunc TestM(t *testing.T) {}\n")
	writeRepoFile(t, dir, "internal/q/c_test.go", "package q\n\nfunc TestC(t *testing.T) {}\n")
	writeRepoFile(t, dir, "internal/r/keep.go", "package r\n")
	writeRepoFile(t, dir, "internal/r/d_test.go", "package r\n\nfunc TestD(t *testing.T) {}\n")
	writeRepoFile(t, dir, "internal/r/e_test.go", "package r\n\nfunc TestE(t *testing.T) {}\n")
	writeRepoFile(t, dir, "internal/rawschema/gen/keep.go", "package gen\n")
	writeRepoFile(t, dir, "internal/rawschema/gen/x_test.go", "package gen\n\nfunc TestGen(t *testing.T) {}\n")
	runRepoGit(t, dir, "add", "-A")
	runRepoGit(t, dir, "commit", "-q", "-m", "fork")

	runRepoGit(t, dir, "switch", "-q", "-c", "feature")
	writeRepoFile(t, dir, "internal/p/a_test.go", "package p\n\nfunc TestA(t *testing.T) { _ = 1 }\n")
	writeRepoFile(t, dir, "internal/p/b_test.go", "package p\n\nfunc TestB(t *testing.T) {}\n")
	writeRepoFile(t, dir, "internal/p/日本語_test.go", "package p\n\nfunc TestJ(t *testing.T) {}\n")
	writeRepoFile(t, dir, "internal/p/helper.go", "package p\n")
	require.NoError(t, os.Remove(filepath.Join(dir, "internal/q/c_test.go")))
	require.NoError(t, os.Remove(filepath.Join(dir, "internal/r/d_test.go")))
	runRepoGit(t, dir, "mv", "internal/r/e_test.go", "internal/r/f_test.go")
	writeRepoFile(t, dir, "internal/rawschema/gen/x_test.go", "package gen\n\nfunc TestGen(t *testing.T) { _ = 1 }\n")
	runRepoGit(t, dir, "add", "-A")
	runRepoGit(t, dir, "commit", "-q", "-m", "head")

	runRepoGit(t, dir, "switch", "-q", "main")
	writeRepoFile(t, dir, "internal/p/a_test.go", "package p\n\nfunc TestA(t *testing.T) { _ = 2 }\n")
	writeRepoFile(t, dir, "internal/p/m_test.go", "package p\n\nfunc TestM(t *testing.T) { _ = 2 }\n")
	runRepoGit(t, dir, "add", "-A")
	runRepoGit(t, dir, "commit", "-q", "-m", "main")
	runRepoGit(t, dir, "switch", "-q", "feature")

	t.Chdir(dir)
	got, err := changedTestFiles(t.Context(), "main")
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
		{
			path: "internal/p/日本語_test.go",
			head: []byte("package p\n\nfunc TestJ(t *testing.T) {}\n"),
		},
		{path: "internal/r/d_test.go"},
		{path: "internal/r/e_test.go"},
		{
			path: "internal/r/f_test.go",
			head: []byte("package r\n\nfunc TestE(t *testing.T) {}\n"),
		},
	}
	assert.Equal(t, want, got)
}
