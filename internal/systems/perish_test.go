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

func TestPerishSystem_拾った食料は拾ったステージを離れても持ち主の気温で決め直す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	first, second := gc.NewDungeonStage("テスト遺跡", 1), gc.NewDungeonStage("テスト遺跡", 2)
	query.GetDungeon(world).CurrentStage = first
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	bread, err := lifecycle.SpawnFieldItem(world, "bread", 5, 5, 1)
	require.NoError(t, err)
	stage.Bind(world, first)
	require.NoError(t, lifecycle.MoveToBackpack(world, bread, player))
	require.NoError(t, stage.SwapTo(world, second, func(w.World, gc.StageKey) error { return nil }))
	require.True(t, world.Components.Suspended.Has(bread), "持ち物が拾ったステージと一緒に退避された状態で確かめる")
	query.GetGameTime(world).TotalTurns = perishUpdateInterval
	temp, err := query.AmbientTemperatureAt(world, 5, 5)
	require.NoError(t, err)
	const stale = 9.0
	require.NotEqual(t, stale, query.PerishRateAt(temp), "決め直したかを速さの違いで見分ける")
	require.True(t, world.Components.Perishable.Has(bread))
	world.Components.Perishable.Get(bread).Rate = stale

	require.NoError(t, (&PerishSystem{}).Update(world))
	assert.InDelta(t, query.PerishRateAt(temp), world.Components.Perishable.Get(bread).Rate, 1e-9)
}

func TestPerishSystem_別のステージの収納の食料は書き換えない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	first, second := gc.NewDungeonStage("テスト遺跡", 1), gc.NewDungeonStage("テスト遺跡", 2)
	query.GetDungeon(world).CurrentStage = first
	chest, err := lifecycle.SpawnProp(world, "wood_chest", 3, 3)
	require.NoError(t, err)
	bread, err := lifecycle.SpawnStorageItem(world, "bread", 1, chest)
	require.NoError(t, err)
	stage.Bind(world, first)
	require.NoError(t, stage.SwapTo(world, second, func(w.World, gc.StageKey) error { return nil }))
	require.False(t, world.Components.Suspended.Has(bread), "収納の中身は自分では退避されない状態で確かめる")
	require.True(t, world.Components.Perishable.Has(bread))
	world.Components.Perishable.Get(bread).Rate = 9
	query.GetGameTime(world).TotalTurns = perishUpdateInterval
	before := *world.Components.Perishable.Get(bread)

	require.NoError(t, (&PerishSystem{}).Update(world))
	assert.Equal(t, before, *world.Components.Perishable.Get(bread))
}
