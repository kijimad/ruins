package overworld

import (
	"slices"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/maptemplate"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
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
	require.NoError(t, NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 5), &NewGameParams{RunSeed: 42}).Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	at := world.Components.GridElement.Get(player).Add(plane.Coord[consts.Tile]{X: -10, Y: -40})
	size, err := FacilitySize("nest", 1)
	require.NoError(t, err)
	width, height := size.X, size.Y
	old, err := lifecycle.SpawnProp(world, "barrel", at.X+1, at.Y+1)
	require.NoError(t, err)

	require.NoError(t, PlaceFacilityAt(world, "nest", at.X, at.Y, consts.MinDanger, 1, DefaultGenParams(world.Resources.RawMaster).Facility))

	assert.False(t, world.ECS.Alive(old), "区画の中にあった置物は消える")
	got := map[string]int{}
	q := ecs.NewFilter3[gc.Prop, gc.PropSource, gc.GridElement](world.ECS).Query()
	for q.Next() {
		_, id, g := q.Get()
		if g.X >= at.X && g.X < at.X+width && g.Y >= at.Y && g.Y < at.Y+height {
			got[string(id.ID)]++
		}
	}
	assert.Equal(t, map[string]int{"enemy_spawner": 1, "ammo_crate": 3, "medicine_cabinet": 1}, got, "スポナーと報酬の収納が置かれる")
}

func TestPlaceFacilityAt_プレイヤーのいる区画には置かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	require.NoError(t, NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 5), &NewGameParams{RunSeed: 42}).Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	at := world.Components.GridElement.Get(player).Add(plane.Coord[consts.Tile]{X: -5, Y: -5})

	err = PlaceFacilityAt(world, "nest", at.X, at.Y, consts.MinDanger, 1, DefaultGenParams(world.Resources.RawMaster).Facility)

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

// nestGrid は巣の絵のマスを、ゲームと同じく8方向で、縦横の隣がどちらも塞がった斜めは抜けない決まりで歩く
type nestGrid struct {
	t     *testing.T
	raws  rawschema.Raws
	cells [][]maptemplate.MapCell
}

var (
	nestSides = []plane.Coord[consts.Tile]{{X: 0, Y: -1}, {X: 0, Y: 1}, {X: -1, Y: 0}, {X: 1, Y: 0}}
	nestDirs  = append([]plane.Coord[consts.Tile]{{X: -1, Y: -1}, {X: 1, Y: -1}, {X: -1, Y: 1}, {X: 1, Y: 1}}, nestSides...)
)

func (g nestGrid) in(c plane.Coord[consts.Tile]) bool {
	return c.Y >= 0 && int(c.Y) < len(g.cells) && c.X >= 0 && int(c.X) < len(g.cells[c.Y])
}

func (g nestGrid) at(c plane.Coord[consts.Tile]) maptemplate.MapCell { return g.cells[c.Y][c.X] }

func (g nestGrid) outside(c plane.Coord[consts.Tile]) bool {
	return g.in(c) && g.at(c).Terrain == maptemplate.GroundTerrain
}

func (g nestGrid) walkable(c plane.Coord[consts.Tile]) bool {
	if !g.in(c) || g.outside(c) || g.at(c).Prop != "" {
		return false
	}
	tile, err := raw.GetTile(g.raws, rawschema.TileId(g.at(c).Terrain))
	require.NoError(g.t, err)
	return tile.Passable != nil
}

func (g nestGrid) step(from, d plane.Coord[consts.Tile]) bool {
	if d.X != 0 && d.Y != 0 && !g.walkable(from.Add(plane.Coord[consts.Tile]{X: d.X})) && !g.walkable(from.Add(plane.Coord[consts.Tile]{Y: d.Y})) {
		return false
	}
	return g.walkable(from.Add(d))
}

// reach は starts から avoid を通らずに歩いて、隣に着ける置物の位置を返す
func (g nestGrid) reach(starts []plane.Coord[consts.Tile], avoid func(plane.Coord[consts.Tile]) bool) map[plane.Coord[consts.Tile]]bool {
	touched, _ := g.walk(starts, avoid)
	return touched
}

// walk は starts から avoid を通らずに歩いて、隣に着ける置物の位置と、歩けたマスを返す
func (g nestGrid) walk(starts []plane.Coord[consts.Tile], avoid func(plane.Coord[consts.Tile]) bool) (map[plane.Coord[consts.Tile]]bool, map[plane.Coord[consts.Tile]]bool) {
	seen := map[plane.Coord[consts.Tile]]bool{}
	for _, s := range starts {
		seen[s] = true
	}
	queue := append([]plane.Coord[consts.Tile]{}, starts...)
	touched := map[plane.Coord[consts.Tile]]bool{}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, d := range nestDirs {
			next := cur.Add(d)
			if g.in(next) && g.at(next).Prop != "" {
				touched[next] = true
			}
			if !seen[next] && g.step(cur, d) && !avoid(next) {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	return touched, seen
}

// TestNestFacility_入口は1つでスポナーと報酬を奥で守る は、スポナーの縦横の隣がクレーターである前提で、スポナーの部屋を
// 避けて歩いた時にスポナーにも報酬にも着かないことを確かめる
func TestNestFacility_入口は1つでスポナーと報酬を奥で守る(t *testing.T) {
	t.Parallel()
	cells, err := facilityCells("nest", 1)
	require.NoError(t, err)
	g := nestGrid{t: t, raws: testutil.InitTestWorld(t).Resources.RawMaster, cells: cells}
	var spawner plane.Coord[consts.Tile]
	var loot, entrances []plane.Coord[consts.Tile]
	for y, row := range cells {
		for x, c := range row {
			at := plane.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}
			if c.Prop == "enemy_spawner" {
				spawner = at
			} else if c.Prop != "" {
				loot = append(loot, at)
			}
			if g.walkable(at) && slices.ContainsFunc(nestDirs, func(d plane.Coord[consts.Tile]) bool { return g.outside(at.Add(d)) }) {
				entrances = append(entrances, at)
			}
		}
	}
	require.NotEmpty(t, entrances)
	crater := func(c plane.Coord[consts.Tile]) bool { return g.at(c).Terrain == "crater_ground" }
	all := g.reach(entrances, func(plane.Coord[consts.Tile]) bool { return false })
	bypass := g.reach(entrances, crater)

	assert.Len(t, entrances, 2, "入口は2マスの1か所だけ")
	assert.Equal(t, entrances[0].Add(plane.Coord[consts.Tile]{X: 1}), entrances[1], "入口のマスは並んで1つの塊になる")
	assert.True(t, all[spawner] && !bypass[spawner], "スポナーには、スポナーの部屋を通らないと着かない")
	for _, l := range loot {
		assert.True(t, all[l] && !bypass[l], "報酬には、スポナーの部屋を通らないと着かない: %v", l)
	}
	// 報酬の小部屋の出入口は、スポナーの部屋を避けて歩けない床に隣り合うクレーター
	_, open := g.walk(entrances, crater)
	doorways := map[bool]int{}
	for y, row := range cells {
		for x := range row {
			at := plane.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}
			inTerritory := plane.Chebyshev(at, spawner) <= int(consts.TerritorialRadius)
			assert.False(t, inTerritory && g.outside(at), "縄張りは囲いの内側に収まる: %v", at)
			if inTerritory && crater(at) && slices.ContainsFunc(nestSides, func(d plane.Coord[consts.Tile]) bool {
				n := at.Add(d)
				return g.walkable(n) && !crater(n) && !open[n]
			}) {
				doorways[at.X < spawner.X]++
			}
		}
	}
	assert.Equal(t, map[bool]int{true: 1, false: 1}, doorways, "縄張りに入る報酬の小部屋の出入口は左右に1つずつ")
}

// TestIsWastelandChunk_帯が無ければfalse は、現ステージが帯データを持たない間は
// 荒れ地判定を試みないことを固定する。
func TestIsWastelandChunk_帯が無ければfalse(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	assert.False(t, IsWastelandChunk(world, 0, 0))
}

// TestIsWastelandChunk_chunkTypeAtの荒れ地判定と一致する は、帯のNorthIndexを踏まえた絶対チャンク座標への
// 変換後、chunkTypeAtを直接呼んだ荒れ地判定と常に一致することを固定する。
func TestIsWastelandChunk_chunkTypeAtの荒れ地判定と一致する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	sb := query.EnsureSeamlessBand(world)
	sb.RunSeed = 12345
	sb.Cols = 7
	sb.NorthIndex = 3
	sb.Rows = 9
	sb.GenParams = DefaultGenParams(world.Resources.RawMaster)

	raws := world.Resources.RawMaster
	var sawWasteland, sawOther bool
	for row := consts.Chunk(-80); row < 10; row++ {
		for col := range sb.Cols {
			c := plane.Coord[consts.Chunk]{X: col, Y: row - sb.NorthIndex}
			want := chunkTypeAt(raws, sb.RunSeed, c, sb.Cols, sb.SpawnChunkY(), DefaultGenParams(raws).WideArea) == chunkWasteland
			if want {
				sawWasteland = true
			} else {
				sawOther = true
			}
			assert.Equal(t, want, IsWastelandChunk(world, col, row), "col=%d row=%d", col, row)
		}
	}
	require.True(t, sawWasteland, "荒れ地のチャンクがある")
	require.True(t, sawOther, "荒れ地以外のチャンクもある")
}
