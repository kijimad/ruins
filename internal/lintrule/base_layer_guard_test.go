package lintrule_test

import (
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// baseLayer はゲームを知らない基盤の層に入れるパッケージ。下のパッケージも層に入る。
// 設計は docs/design/261130211014.md
var baseLayer = []string{
	"internal/engine",
	"internal/input",
	"internal/inputmapper",
	"internal/hooks",
	"internal/logger",
	"internal/widgets/uicore",
	"internal/colors",
	"internal/widgets/theme",
	"internal/widgets/styled",
	"internal/widgets/pagination",
	"internal/screeneffect",
	"internal/keybind",
	"internal/widgets/uiresource",
	"internal/widgets/menuframe",
	"internal/menuloop",
}

// baseLayerExternal は基盤の層が import してよい外のモジュール。下のパッケージも許す。
// これは層全体の上限で、パッケージごとのさらに狭い許可は .golangci.yml の depguard の規則が持つ
var baseLayerExternal = []string{
	"github.com/hajimehoshi/ebiten/v2",
	"github.com/mlange-42/ark/ecs",
	"github.com/yohamta/furex/v2",
	"github.com/go-text/typesetting",
}

// baseLayerViolations は層の中のテスト以外のファイルから、層の外への import を列挙する。
// 使えない層も列挙し、名前の誤りで検査が黙って空になるのを防ぐ
func baseLayerViolations(root, module string, layer, external []string) ([]string, error) {
	allowed := func(path string) bool {
		first, _, _ := strings.Cut(path, "/")
		if !strings.Contains(first, ".") {
			return true
		}
		for _, p := range external {
			if path == p || strings.HasPrefix(path, p+"/") {
				return true
			}
		}
		for _, p := range layer {
			pkg := module + "/" + p
			if path == pkg || strings.HasPrefix(path, pkg+"/") {
				return true
			}
		}

		return false
	}

	fset := token.NewFileSet()
	var found []string
	for _, dir := range layer {
		abs := filepath.Join(root, filepath.FromSlash(dir))
		info, err := os.Stat(abs)
		if errors.Is(err, fs.ErrNotExist) {
			found = append(found, dir+": ディレクトリが無い")

			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			found = append(found, dir+": ディレクトリでない")

			continue
		}
		files := 0
		err = filepath.WalkDir(abs, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() && d.Name() == "testdata" {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			files++
			f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			for _, spec := range f.Imports {
				imp, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				if allowed(imp) {
					continue
				}
				pos := fset.Position(spec.Pos())
				rel, err := filepath.Rel(root, pos.Filename)
				if err != nil {
					return err
				}
				found = append(found, filepath.ToSlash(rel)+":"+strconv.Itoa(pos.Line)+": "+imp)
			}

			return nil
		})
		if err != nil {
			return nil, err
		}
		if files == 0 {
			found = append(found, dir+": Go のファイルが無い")
		}
	}

	return found, nil
}

func TestBaseLayerViolations_基盤の層は層の外をimportしない(t *testing.T) {
	t.Parallel()

	root := moduleRoot(t)
	found, err := baseLayerViolations(root, modulePath(t, root), baseLayer, baseLayerExternal)
	require.NoError(t, err)
	assert.Empty(t, found, "基盤の層がゲームの側や許していない外のモジュールを import している")
}

func TestBaseLayerViolations_層の外へのimportと使えない層を列挙する(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	dir := filepath.Join(root, "internal", "base")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	src := `package base

import (
	"fmt"

	"example.com/game/internal/base/sub"
	"example.com/game/internal/basex"
	"example.com/game/internal/world"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/other/lib"
)
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.go"), []byte(src), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a_test.go"), []byte("package base\n\nimport _ \"example.com/game/internal/world\"\n"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "testdata"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "testdata", "x.go"), []byte("package x\n\nimport _ \"example.com/game/internal/world\"\n"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "internal", "empty"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "internal", "file.go"), []byte("package internal\n"), 0o600))

	found, err := baseLayerViolations(root, "example.com/game",
		[]string{"internal/base", "internal/missing", "internal/empty", "internal/file.go"},
		[]string{"github.com/hajimehoshi/ebiten/v2"})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"internal/base/a.go:7: example.com/game/internal/basex",
		"internal/base/a.go:8: example.com/game/internal/world",
		"internal/base/a.go:10: github.com/other/lib",
		"internal/missing: ディレクトリが無い",
		"internal/empty: Go のファイルが無い",
		"internal/file.go: ディレクトリでない",
	}, found)
}
