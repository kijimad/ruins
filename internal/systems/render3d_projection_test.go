package systems

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/tileview"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildScene_世界描画と重ねる側が同じ投影を使う(t *testing.T) {
	t.Parallel()

	// 世界レイヤの床と、その上へ重ねるカーソルが同じ場所に来ることを固定する。
	// 投影の組み立てが2箇所に分かれると、片方だけ直して片方が取り残される
	world := testutil.InitTestWorld(t)
	world.Resources.SetScreenDimensions(960, 720)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 25, Y: 25}, "ash")
	require.NoError(t, err)

	camera := query.GetPlayerCamera(world)
	require.NotNil(t, camera)
	camera.Orient = 3
	camera.Pitch = 0.9

	sys := &Render3DSystem{UseFOV: false}
	_, projector, _, err := sys.buildScene(world)
	require.NoError(t, err)

	fromWorld, err := tileview.WorldPerspectiveProjector(world)
	require.NoError(t, err)
	assert.Equal(t, fromWorld, projector, "世界描画とオーバーレイが同じ投影を使う")
}
