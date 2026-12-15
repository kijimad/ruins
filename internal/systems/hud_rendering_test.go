package systems

import (
	"os"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/require"
)

// TestMain はebitenグラフィックスコンテキスト内で全テストを実行する。
// screen.At によるピクセル読み取りが ebiten の実行状態に依存するため必要
func TestMain(m *testing.M) {
	os.Exit(testutil.RunTestMain(m))
}

func TestHUDRenderingSystem_Update_nilレシーバは何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())

	var sys *HUDRenderingSystem
	require.NoError(t, sys.Update(world))
}

func TestHUDRenderingSystem_Update_enabledがfalseなら何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())

	sys := NewHUDRenderingSystem(world)
	sys.enabled = false

	require.NoError(t, sys.Update(world))
}

func TestHUDRenderingSystem_Update_enabledなら各ウィジェットを更新する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())

	sys := NewHUDRenderingSystem(world)

	require.NoError(t, sys.Update(world))
}

func TestHUDRenderingSystem_Draw_nilレシーバは何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())

	var sys *HUDRenderingSystem
	require.NoError(t, sys.Draw(world, ebiten.NewImage(320, 240)))
}

func TestHUDRenderingSystem_Draw_enabledがfalseなら描画しない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())

	sys := NewHUDRenderingSystem(world)
	sys.enabled = false

	screen := ebiten.NewImage(960, 720)
	require.NoError(t, sys.Draw(world, screen))

	// HPゲージの枠線はenabledなら必ず描く。その位置のアルファが0のままなら、
	// 何も描いていないと言える
	_, _, _, a := screen.At(10, 17).RGBA()
	require.Zero(t, a, "enabledがfalseなら描画しない")
}

func TestHUDRenderingSystem_Draw_enabledならウィジェットを順に描画する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())

	sys := NewHUDRenderingSystem(world)

	screen := ebiten.NewImage(960, 720)
	require.NoError(t, sys.Draw(world, screen))

	// HPゲージの枠線は(gaugeBaseX, gaugeBaseY)を起点に描かれる。枠線が不透明なら、
	// ウィジェットが実際に描画されたと言える
	_, _, _, a := screen.At(10, 17).RGBA()
	require.NotZero(t, a, "enabledならウィジェットを描画する")
}
