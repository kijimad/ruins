package systems

import (
	"math"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/kijimaD/ruins/internal/world/stage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerishSystem_間隔のターンでそれまでの劣化を書き込み気温から速さを決め直す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	bread, err := lifecycle.SpawnFieldItem(world, "bread", 5, 5, 1)
	require.NoError(t, err)
	temp, err := query.AmbientTemperatureAt(world, 5, 5)
	require.NoError(t, err)
	spawned := query.GetGameTime(world).TotalTurns
	now := spawned + 3*perishUpdateInterval
	query.GetGameTime(world).TotalTurns = now

	require.NoError(t, (&PerishSystem{}).Update(world))

	p := world.Components.Perishable.Get(bread)
	assert.Equal(t, 3*perishUpdateInterval, p.RotAccrued, "生成からの経過を基準の速さで書き込む")
	assert.Equal(t, now, p.RotUpdatedTurn)
	assert.InDelta(t, query.PerishRateAt(temp), p.Rate, 1e-9)
}

func TestPerishSystem_ダンジョンが無ければ何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	bread, err := lifecycle.SpawnFieldItem(world, "bread", 5, 5, 1)
	require.NoError(t, err)
	world.Components.Dungeon.Remove(world.Resources.SingletonEntity)
	query.GetGameTime(world).TotalTurns += perishUpdateInterval
	before := *world.Components.Perishable.Get(bread)

	require.NoError(t, (&PerishSystem{}).Update(world))

	assert.Equal(t, before, *world.Components.Perishable.Get(bread))
}

func TestPerishSystem_間隔でないターンは何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	bread, err := lifecycle.SpawnFieldItem(world, "bread", 5, 5, 1)
	require.NoError(t, err)
	spawned := query.GetGameTime(world).TotalTurns
	query.GetGameTime(world).TotalTurns = spawned + perishUpdateInterval + 1

	require.NoError(t, (&PerishSystem{}).Update(world))

	p := world.Components.Perishable.Get(bread)
	assert.Equal(t, consts.Turn(0), p.RotAccrued)
	assert.Equal(t, spawned, p.RotUpdatedTurn)
	assert.InDelta(t, 1.0, p.Rate, 1e-9)
}

func TestPerishSystem_速さを変える前の経過は前の速さで書き込む(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	bread, err := lifecycle.SpawnFieldItem(world, "bread", 5, 5, 1)
	require.NoError(t, err)
	world.Components.Perishable.Get(bread).Rate = 0.5
	spawned := query.GetGameTime(world).TotalTurns
	query.GetGameTime(world).TotalTurns = spawned + 2*perishUpdateInterval
	require.NoError(t, (&PerishSystem{}).Update(world))
	rate := world.Components.Perishable.Get(bread).Rate
	require.Greater(t, rate, 0.0, "気温の速さで進むことを確かめるので、凍らない気温のマスに置く")
	query.GetGameTime(world).TotalTurns = spawned + 4*perishUpdateInterval

	require.NoError(t, (&PerishSystem{}).Update(world))

	want := perishUpdateInterval + consts.Turn(math.Round(float64(2*perishUpdateInterval)*rate))
	assert.Equal(t, want, world.Components.Perishable.Get(bread).RotAccrued, "1回目までは0.5、そこから先は気温の速さで進む")
}

func TestPerishSystem_退避中のステージの食料は書き換えない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	bread, err := lifecycle.SpawnFieldItem(world, "bread", 5, 5, 1)
	require.NoError(t, err)
	world.Components.Suspended.Add(bread, &gc.Suspended{})
	query.GetGameTime(world).TotalTurns += perishUpdateInterval
	before := *world.Components.Perishable.Get(bread)

	require.NoError(t, (&PerishSystem{}).Update(world))

	assert.Equal(t, before, *world.Components.Perishable.Get(bread))
}

func TestPerishSystem_拾った食料はステージを移っても置き場所の気温で速さを決め直す(t *testing.T) {
	t.Parallel()
	first, second := gc.NewDungeonStage("テスト遺跡", 1), gc.NewDungeonStage("テスト遺跡", 2)
	world := testutil.InitTestWorld(t, testutil.WithCurrentStage(first))
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	bread, err := lifecycle.SpawnFieldItem(world, "bread", 5, 5, 1)
	require.NoError(t, err)
	require.True(t, world.Components.Perishable.Has(bread))
	world.Components.Perishable.Get(bread).Rate = 0.5
	stage.Bind(world, first)
	require.True(t, world.Components.StageBound.Has(bread))
	require.Equal(t, first, world.Components.StageBound.Get(bread).Key, "拾う前の食料は拾うステージに束縛されている")
	require.NoError(t, lifecycle.MoveToBackpack(world, bread, player))
	require.NoError(t, stage.SwapTo(world, second, func(w.World, gc.StageKey) error { return nil }))
	temp, err := query.AmbientTemperatureAt(world, 5, 5)
	require.NoError(t, err)
	now := query.GetGameTime(world).TotalTurns + perishUpdateInterval
	query.GetGameTime(world).TotalTurns = now

	require.NoError(t, (&PerishSystem{}).Update(world))

	p := world.Components.Perishable.Get(bread)
	assert.Equal(t, now, p.RotUpdatedTurn, "拾ったステージを離れても書き込む")
	assert.InDelta(t, query.PerishRateAt(temp), p.Rate, 1e-9, "持ち主のマスの気温から決め直す")
}

func TestPerishSystem_退避したステージの収納の中の食料は書き換えない(t *testing.T) {
	t.Parallel()
	first, second := gc.NewDungeonStage("テスト遺跡", 1), gc.NewDungeonStage("テスト遺跡", 2)
	world := testutil.InitTestWorld(t, testutil.WithCurrentStage(first))
	chest, err := lifecycle.SpawnProp(world, "wood_chest", 5, 5)
	require.NoError(t, err)
	bread, err := lifecycle.SpawnStorageItem(world, "bread", 1, chest)
	require.NoError(t, err)
	stage.Bind(world, first)
	require.True(t, world.Components.StageBound.Has(chest))
	require.Equal(t, first, world.Components.StageBound.Get(chest).Key, "収納は切り替える前のステージに束縛されている")
	require.NoError(t, stage.SwapTo(world, second, func(w.World, gc.StageKey) error { return nil }))
	query.GetGameTime(world).TotalTurns += perishUpdateInterval
	require.True(t, world.Components.Perishable.Has(bread))
	before := *world.Components.Perishable.Get(bread)

	require.NoError(t, (&PerishSystem{}).Update(world))

	assert.Equal(t, before, *world.Components.Perishable.Get(bread), "退避した収納の中の食料は今のステージの気温で決め直さない")
}
