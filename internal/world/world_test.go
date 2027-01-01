package world

import (
	"fmt"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestConfig は既定値で初期化したテスト用 config を返す。
func newTestConfig() *config.Config {
	c := &config.Config{Profile: config.ProfileDevelopment}
	c.ApplyProfileDefaults()
	return c
}

func TestInitWorld(t *testing.T) {
	t.Parallel()
	t.Run("InitWorldが動作する", func(t *testing.T) {
		t.Parallel()
		gameComponents := &gc.Components{}

		world, err := InitWorld(gameComponents, newTestConfig())

		require.NoError(t, err)
		assert.NotNil(t, world.ECS)
		assert.NotNil(t, world.Components)
		assert.NotNil(t, world.Resources)
		assert.NotNil(t, world.Components)
	})
}

func TestWorld_GetWorld(t *testing.T) {
	t.Parallel()
	gameComponents := &gc.Components{}
	w, err := InitWorld(gameComponents, newTestConfig())
	require.NoError(t, err)

	assert.Equal(t, w.ECS, w.GetWorld())
}

func TestWorld_Components(t *testing.T) {
	t.Parallel()
	gameComponents := &gc.Components{}
	w, err := InitWorld(gameComponents, newTestConfig())
	require.NoError(t, err)

	assert.Equal(t, gameComponents, w.Components)
}

func TestInitWorld_SingletonEntity(t *testing.T) {
	t.Parallel()
	gameComponents := &gc.Components{}
	w, err := InitWorld(gameComponents, newTestConfig())
	require.NoError(t, err)

	// SingletonEntityが設定されていることを確認
	singleton := w.Resources.SingletonEntity
	assert.True(t, w.Components.GameLog.Has(singleton))
	assert.True(t, w.Components.Dungeon.Has(singleton))
	assert.True(t, w.Components.TurnState.Has(singleton))
	assert.True(t, w.Components.SpatialIndex.Has(singleton))
}

// TestWorld_ResetForNewGame は新しいゲームを始める前の後片付けを固定する。
// 前のゲームの実体が消え、シングルトンが作り直されて参照が新しい実体を指す
func TestWorld_ResetForNewGame(t *testing.T) {
	t.Parallel()
	gameComponents := &gc.Components{}
	w, err := InitWorld(gameComponents, newTestConfig())
	require.NoError(t, err)
	oldSingleton := w.Resources.SingletonEntity
	leftover := w.ECS.NewEntity()

	w.ResetForNewGame()

	assert.False(t, w.ECS.Alive(leftover), "前のゲームの実体は消える")
	assert.False(t, w.ECS.Alive(oldSingleton), "古いシングルトンも消える")
	singleton := w.Resources.SingletonEntity
	require.True(t, w.ECS.Alive(singleton), "シングルトンは作り直される")
	assert.True(t, w.Components.GameLog.Has(singleton), "シングルトンの構成が揃っている")
}

func TestInitWorld_設定をリソースに置き言語をシングルトンの種にする(t *testing.T) {
	t.Parallel()
	cfg := newTestConfig()
	cfg.User.Language = "ja"
	w, err := InitWorld(&gc.Components{}, cfg)
	require.NoError(t, err)

	assert.Same(t, cfg, w.Resources.Config)
	settings := w.Components.UserSettings.Get(w.Resources.SingletonEntity)
	require.NotNil(t, settings)
	assert.Equal(t, "ja", settings.Language)
}

// トレースの区切りは段の名前を前置きにするので、定義した段どうしで名前が重なると区切りが混ざる。
// 段は iota の連番で、exhaustive が String の case の漏れを落とすので、既定の書式が出るまで数えれば全段を拾える。
func TestPass_String_定義した段は互いに異なる名前を持つ(t *testing.T) {
	t.Parallel()
	names := map[string]Pass{}
	count := 0
	for p := Pass(0); p.String() != fmt.Sprintf("Pass(%d)", int(p)); p++ {
		names[p.String()] = p
		count++
	}
	assert.Len(t, names, count)
}

func TestPass_String_未定義の値は番号付きの書式になる(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "Pass(99)", Pass(99).String())
	assert.Equal(t, "Pass(-1)", Pass(-1).String())
}

func TestDrawPass_String_定義した段は互いに異なる名前を持つ(t *testing.T) {
	t.Parallel()
	names := map[string]DrawPass{}
	count := 0
	for p := DrawPass(0); p.String() != fmt.Sprintf("DrawPass(%d)", int(p)); p++ {
		names[p.String()] = p
		count++
	}
	assert.Len(t, names, count)
}

func TestDrawPass_String_未定義の値は番号付きの書式になる(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "DrawPass(99)", DrawPass(99).String())
	assert.Equal(t, "DrawPass(-1)", DrawPass(-1).String())
}
