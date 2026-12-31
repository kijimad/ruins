package overworld

import (
	"fmt"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/kijimaD/ruins/internal/worldstream"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDriver_Regenerate_今の帯を新しい値で最初から生成したのと同じにする(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 3), &NewGameParams{RunSeed: 5})
	require.NoError(t, s.Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	cubeRow, err := raw.GetVehicle(world.Resources.RawMaster, "test_van")
	require.NoError(t, err)
	at, ok := query.FindBodySpace(world, gc.InvalidEntity, world.Components.GridElement.Get(player).Add(plane.Coord[consts.Tile]{X: query.BodySpawnOffset}), raw.VehicleBodyShape(cubeRow), query.BodySpawnReach)
	require.True(t, ok)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", at)
	require.NoError(t, err)
	kept := map[ecs.Entity]bool{player: true, vehicle: true}
	for _, f := range query.BodyFacilities(world, vehicle) {
		kept[f] = true
	}
	// 実体の ID は world ごとに振られるので、残す物は world の側でだけ除く
	placed := func(world w.World, skip map[ecs.Entity]bool) []string {
		var out []string
		q := query.ActiveFilter2[gc.GridElement, gc.Name](world).Query()
		for q.Next() {
			if skip[q.Entity()] {
				continue
			}
			g, n := q.Get()
			out = append(out, fmt.Sprintf("%v %s", g.Coord, n.Name))
		}
		return out
	}
	before := placed(world, kept)
	query.GetCurrentStageField(world).ExploredTiles[gc.GridElement{}] = true

	p := DefaultGenParams(world.Resources.RawMaster)
	p.WideArea.LootMultiplier, p.WideArea.ForestCell, p.Facility.LootMultiplier = 4, 2, 0
	require.NoError(t, s.Regenerate(world, p))

	sb := *query.GetSeamlessBand(world)
	want := testutil.InitTestWorld(t)
	query.GetDungeon(want).CurrentStage = gc.NewOverworldStage()
	*query.EnsureSeamlessBand(want) = sb
	fresh := &Driver{planner: mapplanner.PlannerTypeOverworldField, band: worldstream.NewBand(sb.ChunkW, sb.ChunkH, sb.Cols, sb.Rows, sb.NorthIndex)}
	fresh.gen = NewChunkGen(want, sb.RunSeed, sb.ChunkW, sb.ChunkH, sb.Cols, fresh.planner, p)
	require.NoError(t, fresh.generateBandChunks(want, sb.ChunkW, sb.ChunkH))

	got := placed(world, kept)
	assert.ElementsMatch(t, placed(want, nil), got, "残す物のほかは新しい値で生成した帯と同じ")
	assert.NotElementsMatch(t, before, got, "値を変えると帯が変わる")
	assert.Equal(t, p, sb.GenParams)
	assert.Equal(t, map[gc.GridElement]bool{}, query.GetCurrentStageField(world).ExploredTiles, "探索履歴を消す")
	for e := range kept {
		assert.True(t, world.ECS.Alive(e), "プレイヤーと乗り物と設備は残す")
	}
}

func TestDriver_Regenerate_運転しているならプレイヤーは乗り物の位置に立ったまま(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 3), &NewGameParams{RunSeed: 5})
	require.NoError(t, s.Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	cubeRow, err := raw.GetVehicle(world.Resources.RawMaster, "test_van")
	require.NoError(t, err)
	at, ok := query.FindBodySpace(world, gc.InvalidEntity, world.Components.GridElement.Get(player).Add(plane.Coord[consts.Tile]{X: query.BodySpawnOffset}), raw.VehicleBodyShape(cubeRow), query.BodySpawnReach)
	require.True(t, ok)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", at)
	require.NoError(t, err)
	require.NoError(t, lifecycle.MovePlayerToPosition(world, world.Components.GridElement.Get(vehicle).Coord))
	lifecycle.StartDriving(world, vehicle)

	p := DefaultGenParams(world.Resources.RawMaster)
	p.WideArea.ForestCell = 2
	require.NoError(t, s.Regenerate(world, p))

	assert.False(t, world.Components.Deployed.Has(vehicle), "運転したまま")
	assert.Equal(t, world.Components.GridElement.Get(vehicle).Coord, world.Components.GridElement.Get(player).Coord)
}

func TestDriver_Regenerate_使えない値なら帯を変えない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 1, 3), &NewGameParams{RunSeed: 5})
	require.NoError(t, s.Start(world))

	require.ErrorIs(t, s.Regenerate(world, gc.GenParams{}), errInvalidGenParams)
	assert.Equal(t, DefaultGenParams(world.Resources.RawMaster), query.GetSeamlessBand(world).GenParams)
}
