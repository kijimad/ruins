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

// depguard はパターンがどのパッケージにもマッチしなくても黙って通す。リネームや移動で
// 設定のパスが実体から外れると、違反コードが残ったまま検査だけが消える。設定が指す
// パスの実在を確かめて、追随漏れをテスト赤にする
type golangciConfig struct {
	Linters struct {
		Settings struct {
			Depguard struct {
				Rules map[string]struct {
					Files []string `yaml:"files"`
					Allow []string `yaml:"allow"`
					Deny  []struct {
						Pkg string `yaml:"pkg"`
					} `yaml:"deny"`
				} `yaml:"rules"`
			} `yaml:"depguard"`
		} `yaml:"settings"`
	} `yaml:"linters"`
}

// staleDepguardPaths は設定が指すパスのうち実在しないものを列挙する。
// exists はリポジトリ相対パスの実在判定で、テストから差し替える
func staleDepguardPaths(config []byte, module string, exists func(string) bool) ([]string, error) {
	var cfg golangciConfig
	if err := yaml.Unmarshal(config, &cfg); err != nil {
		return nil, err
	}

	var stale []string
	for name, rule := range cfg.Linters.Settings.Depguard.Rules {
		for _, pattern := range rule.Files {
			// 先頭の ! は除外指定、前後の ** は任意階層のワイルドカード。実在確認にかける
			// リポジトリ相対パスだけを取り出す。$all・$test・$gostd は golangci の特殊トークン
			rel := strings.TrimPrefix(pattern, "!")
			if strings.HasPrefix(rel, "$") {
				continue
			}
			rel = strings.TrimSuffix(strings.TrimPrefix(rel, "**/"), "/**")
			if !exists(rel) {
				stale = append(stale, name+".files: "+pattern)
			}
		}

		// 他モジュールと $gostd は自リポジトリに実体が無いので確認できない。
		// 末尾の $ は正規表現のアンカーなので外す
		checkPkg := func(pkg string) {
			if !strings.HasPrefix(pkg, module) {
				return
			}
			rel := strings.Trim(strings.TrimPrefix(strings.TrimSuffix(pkg, "$"), module), "/")
			if rel != "" && !exists(rel) {
				stale = append(stale, name+".pkg: "+pkg)
			}
		}
		for _, pkg := range rule.Allow {
			checkPkg(pkg)
		}
		for _, deny := range rule.Deny {
			checkPkg(deny.Pkg)
		}
	}

	slices.Sort(stale)

	return stale, nil
}

// bareAllowPaths は allow のうち、自リポジトリのパッケージを末尾の $ も / も無しに書いた行を列挙する。
// allow は前方一致で照合するので、末尾が無いと internal/input が internal/inputmapper まで許す
func bareAllowPaths(config []byte, module string) ([]string, error) {
	var cfg golangciConfig
	if err := yaml.Unmarshal(config, &cfg); err != nil {
		return nil, err
	}

	var bare []string
	for name, rule := range cfg.Linters.Settings.Depguard.Rules {
		for _, pkg := range rule.Allow {
			if strings.HasPrefix(pkg, module+"/") && !strings.HasSuffix(pkg, "$") && !strings.HasSuffix(pkg, "/") {
				bare = append(bare, name+": "+pkg)
			}
		}
	}

	slices.Sort(bare)

	return bare, nil
}

// modulePath は go.mod の module 行からモジュールパスを読む
func modulePath(t *testing.T, root string) string {
	t.Helper()

	body, err := os.ReadFile(filepath.Join(root, "go.mod"))
	require.NoError(t, err)
	for line := range strings.Lines(string(body)) {
		if after, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.TrimSpace(after)
		}
	}
	require.Fail(t, "go.mod に module 行が無い")

	return ""
}

func TestStaleDepguardPaths_設定が指すパスがすべて実在する(t *testing.T) {
	t.Parallel()

	root := moduleRoot(t)
	config, err := os.ReadFile(filepath.Join(root, ".golangci.yml"))
	require.NoError(t, err)

	stale, err := staleDepguardPaths(config, modulePath(t, root), func(rel string) bool {
		_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))

		return err == nil
	})
	require.NoError(t, err)
	assert.Empty(t, stale, "depguard が実在しないパスを指している。リネームや移動への追随漏れを疑う")
}

func TestStaleDepguardPaths_実在しないパスを列挙する(t *testing.T) {
	t.Parallel()

	config := []byte(`
linters:
  settings:
    depguard:
      rules:
        typo_guard:
          files:
            - "$all"
            - "!**/internal/widgets/uicoer/**"
          allow:
            - "$gostd"
            - "github.com/hajimehoshi/ebiten/v2"
          deny:
            - pkg: "github.com/kijimaD/ruins/internal/widgets/uicoer$"
            - pkg: "github.com/kijimaD/ruins/internal/widgets/uicore"
`)
	exists := func(rel string) bool { return rel == "internal/widgets/uicore" }

	stale, err := staleDepguardPaths(config, "github.com/kijimaD/ruins", exists)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{
		"typo_guard.files: !**/internal/widgets/uicoer/**",
		"typo_guard.pkg: github.com/kijimaD/ruins/internal/widgets/uicoer$",
	}, stale)
}

func TestBareAllowPaths_設定のallowは末尾を区切る(t *testing.T) {
	t.Parallel()

	root := moduleRoot(t)
	config, err := os.ReadFile(filepath.Join(root, ".golangci.yml"))
	require.NoError(t, err)

	bare, err := bareAllowPaths(config, modulePath(t, root))
	require.NoError(t, err)
	assert.Empty(t, bare, "allow の自リポジトリのパッケージは pkg$ と pkg/ の2行で書く")
}

func TestBareAllowPaths_末尾の無い行を列挙する(t *testing.T) {
	t.Parallel()

	config := []byte(`
linters:
  settings:
    depguard:
      rules:
        some_guard:
          allow:
            - "$gostd"
            - "github.com/yohamta/furex"
            - "github.com/kijimaD/ruins/internal/consts$"
            - "github.com/kijimaD/ruins/internal/consts/"
            - "github.com/kijimaD/ruins/internal/input"
`)

	bare, err := bareAllowPaths(config, "github.com/kijimaD/ruins")
	require.NoError(t, err)
	assert.Equal(t, []string{"some_guard: github.com/kijimaD/ruins/internal/input"}, bare)
}
