package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/kijimaD/ruins/internal/world/stage"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// spawnTestVehicle はプレイヤーを離れた所に置き、操縦盤を seat に置いた乗り物を作る
func spawnTestVehicle(t *testing.T, world w.World, seat plane.Coord[consts.Tile]) ecs.Entity {
	t.Helper()
	vehicle, err := lifecycle.SpawnVehicle(world, "cube", seat)
	require.NoError(t, err)
	return vehicle
}

func at(x, y int) plane.Coord[consts.Tile] {
	return plane.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}
}

func TestBodyTiles_操縦盤からつながる枠のマスが車体になる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle := spawnTestVehicle(t, world, at(10, 10))
	_, err := lifecycle.SpawnProp(world, "carpet", 20, 20)
	require.NoError(t, err)

	assert.ElementsMatch(t, []plane.Coord[consts.Tile]{
		at(8, 10), at(9, 10), at(10, 10),
		at(8, 11), at(9, 11), at(10, 11),
		at(8, 12), at(9, 12), at(10, 12),
		at(8, 13), at(9, 13), at(10, 13),
	}, query.BodyTiles(world, vehicle), "幅3×長さ4で、操縦盤は前の列の右端")
}

func TestBodySpaceFree(t *testing.T) {
	t.Parallel()
	east := at(1, 0)
	tests := []struct {
		name  string
		setup func(t *testing.T, world w.World)
		dir   plane.Coord[consts.Tile]
		want  bool
	}{
		{"空きなら走れる", func(*testing.T, w.World) {}, east, true},
		{"行き先が壁なら走れない", func(t *testing.T, world w.World) {
			t.Helper()
			_, err := lifecycle.SpawnTile(world, consts.TileNameWall, 11, 12, nil)
			require.NoError(t, err)
		}, east, false},
		{"行き先に敵がいれば走れない", func(t *testing.T, world w.World) {
			t.Helper()
			_, err := lifecycle.SpawnEnemy(world, at(11, 12), "fireball")
			require.NoError(t, err)
		}, east, false},
		{"他の乗り物の車体に入る向きへは走れない", func(t *testing.T, world w.World) {
			t.Helper()
			spawnTestVehicle(t, world, at(13, 10))
		}, east, false},
		{"他の乗り物の車体の隣へは走れない", func(t *testing.T, world w.World) {
			t.Helper()
			spawnTestVehicle(t, world, at(14, 10))
		}, east, false},
		{"他の乗り物の車体と1マス離れていれば走れる", func(t *testing.T, world w.World) {
			t.Helper()
			spawnTestVehicle(t, world, at(15, 10))
		}, east, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, at(10, 10), "ash")
			require.NoError(t, err)
			vehicle := spawnTestVehicle(t, world, at(10, 10))
			tt.setup(t, world)
			query.InvalidateSpatialIndex(world)

			assert.Equal(t, tt.want, query.BodySpaceFree(world, vehicle, query.BodyTiles(world, vehicle), tt.dir))
		})
	}
}

func TestFindBodySpace(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnFieldItem(world, "iron", 10, 10, 1)
	require.NoError(t, err)
	shape := query.DefaultBodyShape()

	got, ok := query.FindBodySpace(world, gc.InvalidEntity, at(10, 10), shape, 3)
	require.True(t, ok)
	assert.Equal(t, at(9, 9), got, "落ちている物が車体に入らない、一番近い輪の最初の操縦盤の位置")

	_, ok = query.FindBodySpace(world, gc.InvalidEntity, at(10, 10), shape, 0)
	assert.False(t, ok, "輪の数の内に無ければ見つからない")
}

func TestCanAddFrame_CanRemoveFrame(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
	require.NoError(t, err)
	vehicle := spawnTestVehicle(t, world, at(10, 10))
	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, vehicle, item, at(8, 13))
	require.NoError(t, err)

	add := []bool{
		query.CanAddFrame(world, vehicle, at(11, 10)),
		query.CanAddFrame(world, vehicle, at(12, 10)),
		query.CanAddFrame(world, vehicle, at(10, 11)),
	}
	assert.Equal(t, []bool{true, false, false}, add, "隣なら置ける。離れたマスと車体のマスには置けない")

	remove := []bool{
		query.CanRemoveFrame(world, vehicle, at(9, 13)),
		query.CanRemoveFrame(world, vehicle, at(10, 10)),
		query.CanRemoveFrame(world, vehicle, at(8, 13)),
		query.CanRemoveFrame(world, vehicle, at(9, 11)),
	}
	assert.Equal(t, []bool{true, false, false, true}, remove, "操縦盤と設備のマスは外せない。外しても車体がつながっていれば外せる")
}

func TestTurnSweep_回り終えたマスと回る途中に通るマスを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle := spawnTestVehicle(t, world, at(10, 10))

	assert.ElementsMatch(t, []plane.Coord[consts.Tile]{
		at(7, 8), at(8, 8), at(9, 8), at(10, 8),
		at(7, 9), at(8, 9), at(9, 9), at(10, 9),
		at(6, 10), at(7, 10), at(8, 10), at(9, 10), at(10, 10),
		at(6, 11), at(7, 11), at(8, 11), at(9, 11), at(10, 11),
		at(7, 12), at(8, 12), at(9, 12),
		at(8, 13), at(9, 13),
	}, query.TurnSweep(world, vehicle, at(1, 0)), "東を向くと、後ろへ伸びた車体が西へ伸び、後ろの左の角は西の外側を掃く")
}

func TestTurnSweep_後ろへ長い車体の遠い角が通るマスを飛ばさない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, at(10, 10), "ash")
	require.NoError(t, err)
	vehicle := spawnTestVehicle(t, world, at(10, 10))
	for y := 14; y <= 22; y++ {
		item, err := lifecycle.SpawnBackpackItem(world, "cube_frame", 1)
		require.NoError(t, err)
		require.NoError(t, lifecycle.PlaceFrame(world, vehicle, item, at(10, y)))
	}

	assert.Contains(t, query.TurnSweep(world, vehicle, at(1, 0)), at(8, 22), "操縦盤から12マス後ろの端が、回り始めてすぐに通るマス")
}

func TestCanRemoveFrame_外すと車体が分かれる枠は外せない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
	require.NoError(t, err)
	vehicle := spawnTestVehicle(t, world, at(10, 10))
	// 2列目の両端を外すと、真ん中のマスだけが前と後ろをつなぐ
	for _, c := range []plane.Coord[consts.Tile]{at(8, 11), at(10, 11)} {
		require.NoError(t, lifecycle.RemoveFrame(world, vehicle, c, player))
	}

	assert.False(t, query.CanRemoveFrame(world, vehicle, at(9, 11)))
}

func TestCanAddFrame_枠の数の上限で止まる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
	require.NoError(t, err)
	vehicle := spawnTestVehicle(t, world, at(10, 10))
	for i := len(query.BodyTiles(world, vehicle)); i < query.VehicleFrameMax; i++ {
		item, err := lifecycle.SpawnBackpackItem(world, "cube_frame", 1)
		require.NoError(t, err)
		require.NoError(t, lifecycle.PlaceFrame(world, vehicle, item, at(11+i-12, 10)))
	}
	require.Len(t, query.BodyTiles(world, vehicle), query.VehicleFrameMax)

	assert.False(t, query.CanAddFrame(world, vehicle, at(11, 11)), "隣でも上限に届いたら置けない")
}

func TestCanAddFrame_落ちている物のあるマスには置けない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
	require.NoError(t, err)
	vehicle := spawnTestVehicle(t, world, at(10, 10))
	_, err = lifecycle.SpawnFieldItem(world, "cube_frame", 11, 11, 1)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)

	assert.Equal(t, []bool{false, true}, []bool{
		query.CanAddFrame(world, vehicle, at(11, 11)),
		query.CanAddFrame(world, vehicle, at(11, 12)),
	}, "物のあるマスは置けず、隣の空いたマスは置ける")
}

func TestIsInstalledFacility(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	vehicle := spawnTestVehicle(t, world, plane.Coord[consts.Tile]{X: 10, Y: 10})
	installed, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, vehicle, installed, plane.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	carried, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	dropped, err := lifecycle.SpawnFieldItem(world, "deployable_lamp", 9, 12, 1)
	require.NoError(t, err)
	outside, err := lifecycle.SpawnProp(world, "lantern", 30, 30)
	require.NoError(t, err)

	assert.Equal(t, []bool{true, false, false, false}, []bool{
		query.IsInstalledFacility(world, installed),
		query.IsInstalledFacility(world, carried),
		query.IsInstalledFacility(world, dropped),
		query.IsInstalledFacility(world, outside),
	}, "装着した設備、持ち物、車体のマスに落ちたアイテム、車体の外の置物")
}

func TestBodySets_乗り物ごとに車体のマスを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	// 車体は a が X=8..10、b が X=12..14 を占め、X=11 の1マスだけ空く
	a := spawnTestVehicle(t, world, at(10, 10))
	b := spawnTestVehicle(t, world, at(14, 10))
	noCoord := world.ECS.NewEntity()

	got := query.BodySets(world, []ecs.Entity{a, b, noCoord})

	assert.Equal(t, map[ecs.Entity]query.TileSet{
		a:       query.BodySet(world, a),
		b:       query.BodySet(world, b),
		noCoord: {},
	}, got, "1台ずつ求めた車体と同じで、位置の無い実体は空")
	assert.Len(t, got[a], len(query.DefaultBodyShape()), "各乗り物の車体が隣の車体と混ざらない")
}

func TestBodyShape_乗り物の位置からの相対位置を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle := spawnTestVehicle(t, world, at(10, 10))

	assert.ElementsMatch(t, query.DefaultBodyShape(), query.BodyShape(world, vehicle))
}

func TestBodyBounds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		setup  func(t *testing.T, world w.World) ecs.Entity
		lo, hi plane.Coord[consts.Tile]
	}{
		{"最初の車体を囲む", func(t *testing.T, world w.World) ecs.Entity {
			t.Helper()
			return spawnTestVehicle(t, world, at(10, 10))
		}, at(8, 10), at(10, 13)},
		{"下に置き足した枠まで右下が広がる", func(t *testing.T, world w.World) ecs.Entity {
			t.Helper()
			_, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
			require.NoError(t, err)
			vehicle := spawnTestVehicle(t, world, at(10, 10))
			item, err := lifecycle.SpawnBackpackItem(world, "cube_frame", 1)
			require.NoError(t, err)
			require.NoError(t, lifecycle.PlaceFrame(world, vehicle, item, at(10, 14)))
			return vehicle
		}, at(8, 10), at(10, 14)},
		{"左に置き足した枠まで左上が広がる", func(t *testing.T, world w.World) ecs.Entity {
			t.Helper()
			_, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
			require.NoError(t, err)
			vehicle := spawnTestVehicle(t, world, at(10, 10))
			item, err := lifecycle.SpawnBackpackItem(world, "cube_frame", 1)
			require.NoError(t, err)
			require.NoError(t, lifecycle.PlaceFrame(world, vehicle, item, at(7, 10)))
			return vehicle
		}, at(7, 10), at(10, 13)},
		{"車体の無い位置だけの実体はその1マスを返す", func(_ *testing.T, world w.World) ecs.Entity {
			e := world.ECS.NewEntity()
			world.Components.GridElement.Add(e, &gc.GridElement{Coord: at(3, 4)})
			return e
		}, at(3, 4), at(3, 4)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			vehicle := tt.setup(t, world)

			lo, hi := query.BodyBounds(world, vehicle)
			assert.Equal(t, tt.lo, lo, "左上")
			assert.Equal(t, tt.hi, hi, "右下")
		})
	}
}

func TestBodyView_InBody_FacilityAt_車体のマスの設備だけ引く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
	require.NoError(t, err)
	vehicle := spawnTestVehicle(t, world, at(10, 10))
	other := spawnTestVehicle(t, world, at(20, 10))
	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	storage, err := lifecycle.PlaceFacility(world, vehicle, item, at(8, 13))
	require.NoError(t, err)
	controls, ok := query.VehicleControlsOf(world, vehicle)
	require.True(t, ok)
	otherControls, ok := query.VehicleControlsOf(world, other)
	require.True(t, ok)
	require.NotEqual(t, controls, otherControls)

	v := query.NewBodyView(world, vehicle)

	assert.Equal(t, []bool{true, true, false, false},
		[]bool{v.InBody(at(8, 13)), v.InBody(at(10, 10)), v.InBody(at(11, 10)), v.InBody(at(20, 10))},
		"車体の外と他の乗り物の車体は車体のマスでない")

	got, ok := v.FacilityAt(at(8, 13))
	require.True(t, ok)
	assert.Equal(t, storage, got)
	got, ok = v.FacilityAt(at(10, 10))
	require.True(t, ok)
	assert.Equal(t, controls, got, "操縦盤も設備として引く")
	_, ok = v.FacilityAt(at(9, 12))
	assert.False(t, ok, "枠だけのマスは設備を返さない")
	_, ok = v.FacilityAt(at(20, 10))
	assert.False(t, ok, "他の乗り物の操縦盤は車体の外なので引かない")
}

func TestVehicleBodyOverlapsRect(t *testing.T) {
	t.Parallel()
	// 乗り物の車体は (8,10) から (10,13) までを占める
	tests := []struct {
		name                  string
		ox, oy, width, height consts.Tile
		want                  bool
	}{
		{"車体の左上の1マスに重なる", 8, 10, 1, 1, true},
		{"車体の右下の1マスに重なる", 10, 13, 1, 1, true},
		{"車体の右隣は重ならない", 11, 10, 1, 1, false},
		{"車体の下隣は重ならない", 8, 14, 3, 1, false},
		{"左から伸びて車体の左端で止まる幅は重ならない", 5, 10, 3, 1, false},
		{"左から伸びて車体の左端に届く幅は重なる", 5, 10, 4, 1, true},
		{"車体を包む矩形は重なる", 0, 0, 30, 30, true},
		{"上から伸びて車体の上端で止まる高さは重ならない", 8, 7, 1, 3, false},
		{"上から伸びて車体の上端に届く高さは重なる", 8, 7, 1, 4, true},
		{"幅が0なら重ならない", 8, 10, 0, 1, false},
		{"高さが0なら重ならない", 8, 10, 1, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			spawnTestVehicle(t, world, at(10, 10))

			assert.Equal(t, tt.want, query.VehicleBodyOverlapsRect(world, tt.ox, tt.oy, tt.width, tt.height))
		})
	}
}

func TestVehicleBodyOverlapsRect_乗り物が無ければ重ならない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	assert.False(t, query.VehicleBodyOverlapsRect(world, 0, 0, 30, 30))
}

func TestVehicleBodyOverlapsRect_稼働中の乗り物すべての車体と比べる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	// 車体は1台目が X=8..10、2台目が X=18..20 を占める
	spawnTestVehicle(t, world, at(10, 10))
	spawnTestVehicle(t, world, at(20, 10))
	assert.True(t, query.VehicleBodyOverlapsRect(world, 18, 10, 3, 4), "2台目の車体にも重なる")

	require.NoError(t, stage.SwapTo(world, gc.NewDungeonStage("テスト遺跡", 1), func(w.World, gc.StageKey) error { return nil }))

	assert.False(t, query.VehicleBodyOverlapsRect(world, 18, 10, 3, 4), "遺跡へ移ると地上の乗り物は枠ごと退避して重ならない")
}
