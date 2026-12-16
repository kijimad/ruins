package systems

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestHUDRenderingSystem_Update_nilレシーバは何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())

	var sys *HUDRenderingSystem
	require.NoError(t, sys.Update(world))
}

func TestHUDRenderingSystem_Update_パニックせず完了する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())

	sys := NewHUDRenderingSystem(world)

	require.NoError(t, sys.Update(world))
}

func TestHUDRenderingSystem_Draw_nilレシーバは何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())

	var sys *HUDRenderingSystem
	require.NoError(t, sys.Draw(world, ebiten.NewImage(960, 720)))
}

func TestHUDRenderingSystem_Draw_パニックせず完了する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())

	sys := NewHUDRenderingSystem(world)

	require.NoError(t, sys.Draw(world, ebiten.NewImage(960, 720)))
}
