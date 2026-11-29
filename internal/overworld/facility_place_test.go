package overworld

import (
	"slices"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/geometry"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/maptemplate"
	"github.com/kijimaD/ruins/internal/raw"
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
	size, err := FacilitySize("nest", 1)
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

func TestNestFacility_入口は1つでスポナーと報酬を奥で守る(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	cells, err := facilityCells("nest", 1)
	require.NoError(t, err)
	type cell = consts.Coord[consts.Tile]
	in := func(c cell) bool { return c.Y >= 0 && int(c.Y) < len(cells) && c.X >= 0 && int(c.X) < len(cells[c.Y]) }
	outside := func(c cell) bool { return in(c) && cells[c.Y][c.X].Terrain == maptemplate.GroundTerrain }
	walkable := func(c cell) bool {
		if !in(c) || outside(c) || cells[c.Y][c.X].Prop != "" {
			return false
		}
		tile, err := raw.GetTile(raws, cells[c.Y][c.X].Terrain)
		require.NoError(t, err)
		return tile.Passable != nil
	}
	dirs := []cell{{X: 0, Y: -1}, {X: 0, Y: 1}, {X: -1, Y: 0}, {X: 1, Y: 0}}
	var spawner cell
	var loot, entrances []cell
	for y, row := range cells {
		for x, c := range row {
			at := cell{X: consts.Tile(x), Y: consts.Tile(y)}
			switch c.Prop {
			case "enemy_spawner":
				spawner = at
			case "ammo_crate", "medicine_cabinet":
				loot = append(loot, at)
			}
			if walkable(at) && slices.ContainsFunc(dirs, func(d cell) bool { return outside(at.Add(d)) }) {
				entrances = append(entrances, at)
			}
		}
	}
	// reach は入口から、avoid を通らずに歩いて隣に着ける置物の位置を返す
	reach := func(avoid func(cell) bool) map[cell]bool {
		seen := map[cell]bool{}
		queue := append([]cell{}, entrances...)
		for _, e := range entrances {
			seen[e] = true
		}
		touched := map[cell]bool{}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, d := range dirs {
				next := cur.Add(d)
				if in(next) && cells[next.Y][next.X].Prop != "" {
					touched[next] = true
				}
				if seen[next] || !walkable(next) || avoid(next) {
					continue
				}
				seen[next] = true
				queue = append(queue, next)
			}
		}
		return touched
	}
	crater := func(c cell) bool { return cells[c.Y][c.X].Terrain == "crater_ground" }

	assert.Equal(t, []cell{{X: 2, Y: 3}, {X: 3, Y: 3}}, entrances, "入口は1つだけ")
	all := reach(func(cell) bool { return false })
	assert.True(t, all[spawner], "入口からスポナーへ着ける")
	for _, l := range loot {
		assert.True(t, all[l], "入口から報酬へ着ける: %v", l)
	}
	bypass := reach(crater)
	assert.False(t, bypass[spawner], "スポナーの部屋を通らないとスポナーに着かない")
	for _, l := range loot {
		assert.False(t, bypass[l], "スポナーの部屋を通らないと報酬に着かない: %v", l)
	}
	for y, row := range cells {
		for x := range row {
			at := cell{X: consts.Tile(x), Y: consts.Tile(y)}
			if geometry.ChebyshevDistance(at, spawner) <= int(consts.TerritorialRadius) {
				assert.False(t, outside(at), "縄張りは囲いの内側に収まる: %v", at)
			}
		}
	}
}
