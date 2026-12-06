package overworld

import (
	"cmp"
	"slices"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	mapplanner "github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDriver_JumpToDistrict_北で一番近い区域の南の門の前へ行く(t *testing.T) {
	t.Parallel()

	const cols, rows consts.Chunk = 7, 9
	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, cols, rows), &NewGameParams{RunSeed: 5})
	require.NoError(t, s.Start(world))
	raws := world.Resources.RawMaster
	sb := query.GetSeamlessBand(world)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)

	for range 2 {
		before := sb.AbsChunkRow(world.Components.GridElement.Get(player).Y)
		require.NoError(t, s.JumpToDistrict(world, "school"))

		pg := world.Components.GridElement.Get(player)
		row := sb.AbsChunkRow(pg.Y)
		col := consts.Chunk(pg.X / testChunkW)
		assert.Less(t, row, before, "北へ進む")
		r, ok := districtAt(raws, sb.RunSeed, consts.Coord[consts.Chunk]{X: col, Y: row - 1}, cols, sb.SpawnChunkY())
		require.True(t, ok, "プレイヤーのすぐ北が区域")
		assert.Equal(t, consts.Coord[consts.Chunk]{X: r.anchor.X + r.w/2, Y: r.anchor.Y + r.h}, consts.Coord[consts.Chunk]{X: col, Y: row}, "区域の南の端の真ん中の列のすぐ外")
		assert.Equal(t, rows/2, consts.Chunk(pg.Y/testChunkH), "帯の中央の行に留まる")
		assert.Len(t, query.CubeTiles(world), 1, "キューブを連れていく")
	}

	require.ErrorIs(t, s.JumpToDistrict(world, "no_such"), errDistrictNotFound)
}

func TestDriver_JumpToDistrict_キューブが2台あっても別々のマスに置く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	// 研究所の敷地は幅7なので、幹線の脇に入る本番と同じ15列にする
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, 15, 9), &NewGameParams{RunSeed: 5})
	require.NoError(t, s.Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	_, err = lifecycle.SpawnCube(world, world.Components.GridElement.Get(player).Add(consts.Coord[consts.Tile]{X: -2}))
	require.NoError(t, err)

	require.NoError(t, s.JumpToDistrict(world, "lab_campus"))

	tiles := map[consts.Coord[consts.Tile]]bool{world.Components.GridElement.Get(player).Coord: true}
	for _, c := range query.CubeTiles(world) {
		tiles[c] = true
	}
	assert.Len(t, tiles, 3, "プレイヤーと2台のキューブがそれぞれ別のマスにいる")

	onField := map[consts.Coord[consts.Tile]]bool{}
	q := query.ActiveFilter2[gc.GridElement, gc.LocationOnField](world).Without(ecs.C[gc.Cube]()).Query()
	for q.Next() {
		onField[world.Components.GridElement.Get(q.Entity()).Coord] = true
	}
	for _, c := range query.CubeTiles(world) {
		assert.False(t, onField[c], "キューブは置物や落ちている物の上に置かない")
	}
}

func TestNearestDistrictNorth_先の種類に重なって出ない区域しか無ければ見つからない(t *testing.T) {
	t.Parallel()

	// 先の種類が帯の全幅で枠の縦をほぼ埋めるので、後の種類の区域は必ず重なって出ない
	raws := rawschema.Raws{Districts: &[]rawschema.District{
		{Id: "wall", Spacing: 3, Separation: 0, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers, Sizes: []rawschema.DistrictSize{{W: 2, H: 3, Weight: 1}}},
		{Id: "town", Spacing: 3, Separation: 0, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers, Sizes: []rawschema.DistrictSize{{W: 1, H: 1, Weight: 1}}},
	}}
	ds := districtsFrom(raws)
	_, ok := nearestDistrictNorth(ds[:1], ds[1], query.RegionPlan{}, 1, 0, 2, farSpawnRow)
	assert.False(t, ok)
	_, ok = nearestDistrictNorth(nil, ds[0], query.RegionPlan{}, 1, 0, 2, farSpawnRow)
	assert.True(t, ok, "先の種類は見つかる")
}

func TestNearestDistrictNorth_リージョンが出さない浅い区域を飛ばす(t *testing.T) {
	t.Parallel()

	// 起点のすぐ北の枠は北の端が深さ7以内で危険度3以下なので、危険度4から出すリージョンの区域は必ず飛ばして探す
	raws := rawschema.Raws{
		Districts: &[]rawschema.District{{
			Id: "town", Spacing: 7, Separation: 2, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers,
			Sizes: []rawschema.DistrictSize{{W: 3, H: 3, Weight: 1}},
		}},
		Regions: &[]rawschema.Region{
			{Id: "south", MinDanger: 1, MaxDanger: new(3), Weight: 1, Districts: []rawschema.EntityID{"farm"}},
			{Id: "north", MinDanger: 4, Weight: 1, Districts: []rawschema.EntityID{"town"}},
		},
	}
	d := districtsFrom(raws)[0]
	for seed := range uint64(10) {
		r, ok := nearestDistrictNorth(nil, d, query.RegionsOf(raws, seed), seed, 0, 7, 0)
		require.True(t, ok, "seed=%d", seed)
		assert.GreaterOrEqual(t, query.DangerLevelForDepth(consts.NorthDepth(0, r.anchor.Y)), consts.Danger(4), "seed=%d", seed)
	}
}

func TestNearestDistrictNorth_探索は危険度の上限の深さまで届く(t *testing.T) {
	t.Parallel()

	// 危険度の上限は raw のスキーマの #DangerLevel が決める。出る範囲の下限を持つ区域も、浅い所から探して見つかる
	const maxDanger consts.Danger = 100
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	for _, d := range districtsFrom(raws) {
		// 起点の行から探すとき、一番北の枠で区域が一番南に置かれた深さが、探して届く一番浅い深さになる
		minH := slices.MinFunc(d.row.Sizes, func(a, b rawschema.DistrictSize) int { return cmp.Compare(a.H, b.H) }).H
		spacing := consts.Chunk(d.row.Spacing)
		depth := (districtJumpSearch-1)*spacing - consts.Chunk(d.row.Spacing-d.row.Separation-minH)
		assert.GreaterOrEqual(t, query.DangerLevelForDepth(depth), maxDanger, d.row.Id)
	}
}
