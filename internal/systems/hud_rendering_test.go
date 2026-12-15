package systems

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHUDRenderingSystem_Update_nilレシーバは何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())

	var sys *HUDRenderingSystem
	assert.NotPanics(t, func() {
		require.NoError(t, sys.Update(world))
	})
}

func TestHUDRenderingSystem_Update_enabledがfalseなら何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())

	sys := NewHUDRenderingSystem(world)
	sys.enabled = false

	assert.NotPanics(t, func() {
		require.NoError(t, sys.Update(world))
	})
}

func TestHUDRenderingSystem_Update_enabledなら各ウィジェットを更新する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())

	sys := NewHUDRenderingSystem(world)

	assert.NotPanics(t, func() {
		require.NoError(t, sys.Update(world))
	})
}

func TestHUDRenderingSystem_Draw_nilレシーバは何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())

	var sys *HUDRenderingSystem
	assert.NotPanics(t, func() {
		require.NoError(t, sys.Draw(world, ebiten.NewImage(320, 240)))
	})
}

func TestHUDRenderingSystem_Draw_enabledがfalseなら描画しない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())

	sys := NewHUDRenderingSystem(world)
	sys.enabled = false

	assert.NotPanics(t, func() {
		require.NoError(t, sys.Draw(world, ebiten.NewImage(320, 240)))
	})
}

func TestHUDRenderingSystem_Draw_enabledならウィジェットを順に描画する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())

	sys := NewHUDRenderingSystem(world)

	assert.NotPanics(t, func() {
		require.NoError(t, sys.Draw(world, ebiten.NewImage(960, 720)))
	})
}
