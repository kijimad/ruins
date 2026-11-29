package overworld

import (
	"slices"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/maptemplate"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlaceFacilityAt_巣の絵を置き区画の中の置物を消す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	require.NoError(t, NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 24, 24, 5, 5), &NewGameParams{RunSeed: 42}).Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	at := world.Components.GridElement.Get(player).Add(consts.Coord[consts.Tile]{X: -10, Y: -40})
	size, anchor, err := FacilityAnchor("nest", 1, "enemy_spawner")
	require.NoError(t, err)
	width, height := size.X, size.Y
	old, err := lifecycle.SpawnProp(world, "barrel", at.X+1, at.Y+1)
	require.NoError(t, err)

	require.NoError(t, PlaceFacilityAt(world, "nest", at.X, at.Y, consts.MinDanger, 1))

	assert.False(t, world.ECS.Alive(old), "区画の中にあった置物は消える")
	got := map[string]int{}
	q := ecs.NewFilter3[gc.Prop, gc.RawID, gc.GridElement](world.ECS).Query()
	for q.Next() {
		_, id, g := q.Get()
		if g.X >= at.X && g.X < at.X+width && g.Y >= at.Y && g.Y < at.Y+height {
			got[id.ID]++
		}
	}
	assert.Equal(t, map[string]int{"enemy_spawner": 1, "ammo_crate": 3, "medicine_cabinet": 1}, got, "スポナーと報酬の収納が置かれる")
	spawnerAt := at.Add(anchor)
	assert.True(t, slices.ContainsFunc(query.GetEntitiesAt(world, spawnerAt.X, spawnerAt.Y), func(e ecs.Entity) bool {
		return world.Components.RawID.Has(e) && world.Components.RawID.Get(e).ID == "enemy_spawner"
	}), "スポナーは絵の中の位置に置かれる")
}

func TestPlaceFacilityAt_プレイヤーのいる区画には置かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	require.NoError(t, NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 24, 24, 5, 5), &NewGameParams{RunSeed: 42}).Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	at := world.Components.GridElement.Get(player).Add(consts.Coord[consts.Tile]{X: -5, Y: -5})

	err = PlaceFacilityAt(world, "nest", at.X, at.Y, consts.MinDanger, 1)

	require.ErrorIs(t, err, errFacilityOverPlayer)
}

func TestKeepGroundTiles_下地のマスに今あるタイルを置き直す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnTile(world, "snow", 0, 0, nil)
	require.NoError(t, err)
	cells := [][]maptemplate.MapCell{{
		{Terrain: maptemplate.GroundTerrain},
		{Terrain: maptemplate.GroundTerrain},
		{Terrain: "wall_rubble_1"},
	}}

	got := keepGroundTiles(world, (&tileIndex{world: world, loX: 0, hiX: 3}).get(), cells, 0, 0)

	assert.Equal(t, []string{"snow", maptemplate.GroundTerrain, "wall_rubble_1"}, []string{got[0][0].Terrain, got[0][1].Terrain, got[0][2].Terrain},
		"今あるタイルを置き直し、タイルが無いマスは下地のまま、下地でないマスは絵のタイルのまま")
	assert.Equal(t, maptemplate.GroundTerrain, cells[0][0].Terrain, "読み込んだ絵は書き換えない")
}
