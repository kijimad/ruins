package lintrule_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// baseLayerLists は base_layer_guard の一覧を、リポジトリ相対のパッケージの集合で返す。
// files は glob から、allow は末尾が $ の行と / の行から別々に取り出す。3つが同じ集合なら、
// 層に入れたパッケージはどれも検査され、層の中から互いに import できる
func baseLayerLists(config []byte, module string) (files, exact, sub []string, err error) {
	var cfg golangciConfig
	if err := yaml.Unmarshal(config, &cfg); err != nil {
		return nil, nil, nil, err
	}
	rule := cfg.Linters.Settings.Depguard.Rules["base_layer_guard"]

	for _, pattern := range rule.Files {
		if strings.HasPrefix(pattern, "!") || strings.HasPrefix(pattern, "$") {
			continue
		}
		files = append(files, strings.TrimSuffix(strings.TrimPrefix(pattern, "**/"), "/**"))
	}
	for _, pkg := range rule.Allow {
		rel, ok := strings.CutPrefix(pkg, module+"/")
		if !ok {
			continue
		}
		if p, ok := strings.CutSuffix(rel, "$"); ok {
			exact = append(exact, p)
		} else if p, ok := strings.CutSuffix(rel, "/"); ok {
			sub = append(sub, p)
		} else {
			// 末尾の無い行は名前の続くパッケージまで許すので、どちらの集合にも入れず不一致にする
			sub = append(sub, rel+" の末尾が $ でも / でもない")
		}
	}
	slices.Sort(files)
	slices.Sort(exact)
	slices.Sort(sub)

	return files, exact, sub, nil
}

func TestBaseLayerLists_filesとallowが同じパッケージを並べる(t *testing.T) {
	t.Parallel()

	root := moduleRoot(t)
	config, err := os.ReadFile(filepath.Join(root, ".golangci.yml"))
	require.NoError(t, err)

	files, exact, sub, err := baseLayerLists(config, modulePath(t, root))
	require.NoError(t, err)
	require.NotEmpty(t, files, "base_layer_guard が見つからない")
	assert.Equal(t, files, exact, "files にあって allow の $ の行に無い、またはその逆のパッケージがある")
	assert.Equal(t, files, sub, "files にあって allow の / の行に無い、またはその逆のパッケージがある")
}

func TestBaseLayerLists_一覧を取り出す(t *testing.T) {
	t.Parallel()

	config := []byte(`
linters:
  settings:
    depguard:
      rules:
        base_layer_guard:
          files:
            - "**/internal/logger/**"
            - "**/internal/input/**"
            - "!$test"
          allow:
            - "$gostd"
            - "github.com/hajimehoshi/ebiten/v2"
            - "github.com/kijimaD/ruins/internal/input$"
            - "github.com/kijimaD/ruins/internal/input/"
            - "github.com/kijimaD/ruins/internal/hooks"
`)

	files, exact, sub, err := baseLayerLists(config, "github.com/kijimaD/ruins")
	require.NoError(t, err)
	assert.Equal(t, []string{"internal/input", "internal/logger"}, files)
	assert.Equal(t, []string{"internal/input"}, exact)
	assert.Equal(t, []string{"internal/hooks の末尾が $ でも / でもない", "internal/input"}, sub)
}
