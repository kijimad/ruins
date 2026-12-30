package overworld

import (
	"cmp"
	"slices"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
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
	at, ok := query.FindBodySpace(world, gc.InvalidEntity, world.Components.GridElement.Get(player).Add(plane.Coord[consts.Tile]{X: cubeSpawnOffset}), query.DefaultBodyShape(), cubeSpawnReach)
	require.True(t, ok, "前提: 車体の空く場所がある")
	_, err = lifecycle.SpawnCube(world, "cube", at)
	require.NoError(t, err)

	for range 2 {
		before := sb.AbsChunkRow(world.Components.GridElement.Get(player).Y)
		require.NoError(t, s.JumpToDistrict(world, "school"))

		pg := world.Components.GridElement.Get(player)
		row := sb.AbsChunkRow(pg.Y)
		col := consts.Chunk(pg.X / testChunkW)
		assert.Less(t, row, before, "北へ進む")
		r, ok := districtAt(raws, sb.RunSeed, plane.Coord[consts.Chunk]{X: col, Y: row - 1}, cols, sb.SpawnChunkY(), DefaultGenParams(raws).WideArea)
		require.True(t, ok, "プレイヤーのすぐ北が区域")
		assert.Equal(t, plane.Coord[consts.Chunk]{X: r.anchor.X + r.w/2, Y: r.anchor.Y + r.h}, plane.Coord[consts.Chunk]{X: col, Y: row}, "区域の南の端の真ん中の列のすぐ外")
		assert.Equal(t, rows/2, consts.Chunk(pg.Y/testChunkH), "帯の中央の行に留まる")
		assert.Len(t, query.CubeTiles(world), 1, "キューブを連れていく")
	}

	require.ErrorIs(t, s.JumpToDistrict(world, "no_such"), errDistrictNotFound)
}

func TestDriver_JumpToDistrict_キューブが2台あっても重ならず設備と一緒に置く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	// 飛ぶ行と帯の列の数だけチャンクを作るので、墜落現場に近い農場へ狭い7列で飛ぶ
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, 7, 9), &NewGameParams{RunSeed: 5})
	require.NoError(t, s.Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	at, ok := query.FindBodySpace(world, gc.InvalidEntity, world.Components.GridElement.Get(player).Add(plane.Coord[consts.Tile]{X: cubeSpawnOffset}), query.DefaultBodyShape(), cubeSpawnReach)
	require.True(t, ok, "前提: 車体の空く場所がある")
	first, err := lifecycle.SpawnCube(world, "cube", at)
	require.NoError(t, err)
	storage, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, first, storage, at.Add(plane.Coord[consts.Tile]{X: -2, Y: 3}))
	require.NoError(t, err)
	second, err := lifecycle.SpawnCube(world, "cube", at.Add(plane.Coord[consts.Tile]{X: 5}))
	require.NoError(t, err)

	require.NoError(t, s.JumpToDistrict(world, "farm"))

	cubes := []ecs.Entity{first, second}
	bodies := map[plane.Coord[consts.Tile]]int{}
	for _, cube := range cubes {
		for _, c := range query.BodyTiles(world, cube) {
			bodies[c]++
		}
	}
	for c, n := range bodies {
		assert.Equal(t, 1, n, "%v は1台の車体にだけ入る", c)
	}
	for _, cube := range cubes {
		ids := map[string]bool{}
		for _, f := range query.BodyFacilities(world, cube) {
			ids[query.SourceIDOf(world, f)] = true
		}
		assert.True(t, ids["deployable_cube_controls"], "操縦盤は車体と一緒に動く")
	}
	firstIDs := map[string]bool{}
	for _, f := range query.BodyFacilities(world, first) {
		firstIDs[query.SourceIDOf(world, f)] = true
	}
	assert.Equal(t, map[string]bool{"deployable_cube_controls": true, "deployable_storage": true, "cube_frame": true}, firstIDs, "枠と容器も一緒に動く")
}

func TestNearestDistrictNorth_先の種類に重なって出ない区域しか無ければ見つからない(t *testing.T) {
	t.Parallel()

	// 先の種類が帯の全幅で枠の縦をほぼ埋めるので、後の種類の区域は必ず重なって出ない
	raws := rawschema.Raws{Districts: &[]rawschema.District{
		{Id: "wall", Spacing: 3, Separation: 0, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers, Sizes: []rawschema.DistrictSize{{W: 2, H: 3, Weight: 1}}},
		{Id: "town", Spacing: 3, Separation: 0, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers, Sizes: []rawschema.DistrictSize{{W: 1, H: 1, Weight: 1}}},
	}}
	q := newSiteFinder(raws, 1, 2, farSpawnRow, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)
	_, ok := nearestDistrictNorth(q, 1, 0)
	assert.False(t, ok)
	_, ok = nearestDistrictNorth(q, 0, 0)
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
			{Id: "south", MinDanger: 1, MaxDanger: new(3), Weight: 1, Districts: []rawschema.DistrictId{"farm"}},
			{Id: "north", MinDanger: 4, Weight: 1, Districts: []rawschema.DistrictId{"town"}},
		},
	}
	for seed := range uint64(10) {
		r, ok := nearestDistrictNorth(newSiteFinder(raws, seed, 7, 0, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea), 0, 0)
		require.True(t, ok, "seed=%d", seed)
		assert.GreaterOrEqual(t, query.DangerLevelForDepth(consts.NorthDepth(0, r.anchor.Y)), consts.Danger(4), "seed=%d", seed)
	}
}

func TestNearestDistrictNorth_探索は危険度の上限の深さまで届く(t *testing.T) {
	t.Parallel()

	// 危険度の上限は raw のスキーマの #DangerLevel が決める。出る範囲の下限を持つ区域も、浅い所から探して見つかる
	const maxDanger consts.Danger = 100
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	for _, d := range districtsFrom(raws, DefaultGenParams(raws).WideArea) {
		// 起点の行から探すとき、一番北の枠で区域が一番南に置かれた深さが、探して届く一番浅い深さになる
		minH := slices.MinFunc(d.row.Sizes, func(a, b rawschema.DistrictSize) int { return cmp.Compare(a.H, b.H) }).H
		spacing := consts.Chunk(d.row.Spacing)
		depth := (districtJumpSearch-1)*spacing - consts.Chunk(d.row.Spacing-d.row.Separation-minH)
		assert.GreaterOrEqual(t, query.DangerLevelForDepth(depth), maxDanger, d.row.Id)
	}
}
