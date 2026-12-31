package states

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestOverworldMapState_乗り物のチャンク位置を出す は大域地図に乗り物のチャンク位置が
// マーカーとして載ることを検証する。現在地と重なる乗り物は隠すので、プレイヤーを別チャンクへ寄せる。
func TestOverworldMapState_乗り物のチャンク位置を出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 1), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	_, err = lifecycle.SpawnVehicle(world, "test_van", world.Components.GridElement.Get(player).Add(plane.Coord[consts.Tile]{X: 4}))
	require.NoError(t, err)

	// プレイヤーを中央の乗り物と別チャンクへ動かす。同じチャンクだと乗り物は向きポインタに隠れる
	world.Components.GridElement.Get(player).X = 5

	st := &OverworldMapState{}
	require.NoError(t, st.OnStart(world))
	assert.NotEmpty(t, st.view.VehicleCells, "現在地と別チャンクの乗り物は大域地図に載る")
}

func TestOverworldMapState_Update_ヘルプキーでキー一覧を開く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return inputmapper.ActionOpenKeyHelp, true }

	st := &OverworldMapState{}
	trans, err := st.Update(world)
	require.NoError(t, err)
	assert.Equal(t, es.TransPush, trans.Type)
	require.Len(t, trans.NewStateFuncs, 1)
	pushed, err := trans.NewStateFuncs[0]()
	require.NoError(t, err)
	assert.IsType(t, &menuloop.KeyHelpState[w.World]{}, pushed)
}
