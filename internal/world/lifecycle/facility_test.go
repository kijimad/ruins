package lifecycle

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// parkedVehicleWithPlayer は停めた乗り物とプレイヤーを用意する。設備の往復テストの共通準備。
func parkedVehicleWithPlayer(t *testing.T) (w.World, ecs.Entity) {
	t.Helper()
	world := testutil.InitTestWorld(t)
	_, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	vehicle, err := SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	return world, vehicle
}

func TestPlaceFacility(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)

	item, err := SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	require.True(t, world.Components.Deployable.Has(item), "装着アイテムは Deployable を持つ")
	require.True(t, world.Components.StorageCapacity.Has(item), "収納設備は容量を持つ")
	query.InvalidateSpatialIndex(world)
	spriteKey := world.Components.SpriteRender.Get(item).SpriteKey

	coord := plane.Coord[consts.Tile]{X: 9, Y: 11}
	placed, err := PlaceFacility(world, vehicle, item, coord)
	require.NoError(t, err)

	assert.Equal(t, item, placed, "実体は削除せず同じものを装着する")
	assert.True(t, world.ECS.Alive(item), "装着しても実体は消えない")
	assert.True(t, world.Components.LocationOnField.Has(item), "設備はフィールドに現れる")
	assert.False(t, world.Components.LocationInBackpack.Has(item), "バックパックからは外れる")
	assert.Equal(t, coord, world.Components.GridElement.Get(item).Coord, "選んだマスに現れる")
	assert.True(t, world.Components.Prop.Has(item), "装着すると造作(Prop)になる")
	assert.False(t, world.Components.Item.Has(item), "フィールドでは Item でない")
	assert.False(t, query.IsPickable(item, world), "造作なので歩いて拾えない")
	assert.Equal(t, spriteKey, world.Components.SpriteRender.Get(item).SpriteKey, "置いても持ち物のときの絵のまま")
}

func TestPlaceFacility_装着でないアイテムは装着しない(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)
	item, err := SpawnBackpackItem(world, "wooden_sword", 1)
	require.NoError(t, err)
	_, err = PlaceFacility(world, vehicle, item, plane.Coord[consts.Tile]{X: 9, Y: 11})
	require.Error(t, err, "Deployable でないアイテムは装着できない")
}

func TestPlaceFacility_バックパック以外からは装着しない(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)
	// ロケーションを持たない装着アイテム。バックパック以外からの装着は前提違反で error
	item, err := spawnItemBase(world, "deployable_storage")
	require.NoError(t, err)
	_, err = PlaceFacility(world, vehicle, item, plane.Coord[consts.Tile]{X: 9, Y: 11})
	require.Error(t, err, "バックパック以外の装着は装着できない")
}

func TestRemoveFacility_装着でない実体は戻さない(t *testing.T) {
	t.Parallel()
	world, _ := parkedVehicleWithPlayer(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	prop, err := SpawnProp(world, "carpet", 11, 10)
	require.NoError(t, err)
	require.Error(t, RemoveFacility(world, prop, player), "Deployable でない prop は戻せない")
}

func TestPlaceFacility_塞がったマスには装着しない(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)

	// 先に(9,11)へ prop を置いてマスを塞ぐ
	_, err := SpawnProp(world, "carpet", 9, 11)
	require.NoError(t, err)
	item, err := SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)

	_, err = PlaceFacility(world, vehicle, item, plane.Coord[consts.Tile]{X: 9, Y: 11})
	require.Error(t, err, "塞がったマスへは装着できない")
	assert.True(t, world.Components.LocationInBackpack.Has(item), "装着できなければバックパックに残る")
}

func TestFacilityCellFree_車体の外と操縦盤のマスは空きとみなさない(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)

	got := []bool{
		FacilityCellFree(world, vehicle, plane.Coord[consts.Tile]{X: 8, Y: 13}),
		FacilityCellFree(world, vehicle, plane.Coord[consts.Tile]{X: 11, Y: 10}),
		FacilityCellFree(world, vehicle, plane.Coord[consts.Tile]{X: 10, Y: 10}),
	}
	assert.Equal(t, []bool{true, false, false}, got, "車体の角は空き、車体の外は空きでない、中心は操縦盤があるので空きでない")
}

func TestFacilityCellFree_プレイヤー以外のキャラがいるマスには装着できない(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)
	coord := plane.Coord[consts.Tile]{X: 9, Y: 11}
	require.True(t, FacilityCellFree(world, vehicle, coord), "敵を出す前は空いているはず")

	_, err := SpawnEnemy(world, coord, "fireball")
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)

	assert.False(t, FacilityCellFree(world, vehicle, coord), "プレイヤー以外のキャラがいるマスは障害物")
}

func TestFacilityCellFree_退避中ステージのpropは障害物にしない(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)
	prop, err := SpawnProp(world, "carpet", 9, 11)
	require.NoError(t, err)
	world.Components.Suspended.Add(prop, &gc.Suspended{})
	query.InvalidateSpatialIndex(world)

	assert.True(t, FacilityCellFree(world, vehicle, plane.Coord[consts.Tile]{X: 9, Y: 11}))
}

func TestFacilityCellFree_マップの大きさが0だと空きなしとみなす(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithStageLevel(gc.Level{TileWidth: 0, TileHeight: 0}))
	vehicle, err := SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	require.Nil(t, query.GetSpatialIndex(world))

	assert.False(t, FacilityCellFree(world, vehicle, plane.Coord[consts.Tile]{X: 9, Y: 11}), "マップの大きさが0のときは安全側に倒して空きなしにする")
}

func TestFacilityCellFree_壁のマスには装着できない(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)
	coord := plane.Coord[consts.Tile]{X: 9, Y: 11}
	require.True(t, FacilityCellFree(world, vehicle, coord), "壁を置く前は空いているはず")

	_, err := SpawnTile(world, consts.TileNameWall, coord.X, coord.Y, nil)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)

	assert.False(t, FacilityCellFree(world, vehicle, coord), "壁のマスは空間索引で塞がっている")
}

func TestFacilityCellFree_propは対象マスにあるときだけ塞ぐ(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		prop plane.Coord[consts.Tile]
		want bool
	}{
		{name: "対象マスのpropは塞ぐ", prop: plane.Coord[consts.Tile]{X: 9, Y: 11}, want: false},
		{name: "別マスのpropは塞がない", prop: plane.Coord[consts.Tile]{X: 12, Y: 11}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world, vehicle := parkedVehicleWithPlayer(t)
			_, err := SpawnProp(world, "carpet", tt.prop.X, tt.prop.Y)
			require.NoError(t, err)
			query.InvalidateSpatialIndex(world)

			assert.Equal(t, tt.want, FacilityCellFree(world, vehicle, plane.Coord[consts.Tile]{X: 9, Y: 11}))
		})
	}
}

func TestRemoveFacility(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)

	item, err := SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)
	placed, err := PlaceFacility(world, vehicle, item, plane.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)

	require.NoError(t, RemoveFacility(world, placed, player))
	assert.True(t, world.ECS.Alive(item), "撤去しても実体は消えない")
	assert.True(t, world.Components.LocationInBackpack.Has(item), "撤去でバックパックへ戻る")
	assert.False(t, world.Components.LocationOnField.Has(item), "フィールドからは外れる")
	assert.True(t, world.Components.Item.Has(item), "戻すと携行アイテムに戻る")
	assert.False(t, world.Components.Prop.Has(item), "造作ではなくなる")
}

func TestPlaceFacility_置いた収納は探し終えた印を往復でも保つ(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)

	item, err := SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)
	coord := plane.Coord[consts.Tile]{X: 9, Y: 11}
	placed, err := PlaceFacility(world, vehicle, item, coord)
	require.NoError(t, err)
	assert.True(t, world.Components.Searched.Has(placed), "置いた収納は探さずに開ける")

	require.NoError(t, RemoveFacility(world, placed, player))
	assert.True(t, world.Components.Searched.Has(item), "バックパックへ戻しても印は残る")
	query.InvalidateSpatialIndex(world)
	placed, err = PlaceFacility(world, vehicle, item, coord)
	require.NoError(t, err)
	assert.True(t, world.Components.Searched.Has(placed), "置き直しても印は残る")
}

func TestPlaceFacility_置いた設備のマスは塞がない(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)

	item, err := SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)
	coord := plane.Coord[consts.Tile]{X: 9, Y: 11}
	_, err = PlaceFacility(world, vehicle, item, coord)
	require.NoError(t, err)

	query.InvalidateSpatialIndex(world)
	assert.False(t, query.GetSpatialIndex(world).IsBlocked(coord))
}

func TestRemoveFacility_中身が残ると撤去しない(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)

	item, err := SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)
	placed, err := PlaceFacility(world, vehicle, item, plane.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)

	// 設備の収納に1つ入れる
	stored, err := spawnItemBase(world, "wooden_sword")
	require.NoError(t, err)
	require.NoError(t, MoveToStorage(world, stored, placed))

	require.Error(t, RemoveFacility(world, placed, player), "中身が残る収納は撤去できない")
	assert.True(t, world.Components.LocationOnField.Has(placed), "撤去しないのでフィールドに残る")
}

func TestRemoveFacility_操縦盤を外すと運転できず位置はそのまま(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	at := world.Components.GridElement.Get(vehicle).Coord
	seat, ok := query.FacilityAt(world, at)
	require.True(t, ok)

	require.NoError(t, RemoveFacility(world, seat, player))

	_, hasControls := query.VehicleControlsOf(world, vehicle)
	assert.Equal(t, []any{true, false, at}, []any{world.Components.LocationInBackpack.Has(seat), hasControls, world.Components.GridElement.Get(vehicle).Coord})
}

func TestPlaceFacility_操縦盤を置き直すと乗り物の位置がそのマスへ移る(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	at := world.Components.GridElement.Get(vehicle).Coord
	seat, ok := query.FacilityAt(world, at)
	require.True(t, ok)
	require.NoError(t, RemoveFacility(world, seat, player))

	to := at.Add(plane.Coord[consts.Tile]{X: -1})
	_, err = PlaceFacility(world, vehicle, seat, to)
	require.NoError(t, err)

	got, ok := query.VehicleControlsOf(world, vehicle)
	assert.Equal(t, []any{seat, true, to}, []any{got, ok, world.Components.GridElement.Get(vehicle).Coord})
}

func TestPlaceFacility_操縦盤を置き直すと元のマスの枠を外せる(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	at := world.Components.GridElement.Get(vehicle).Coord
	seat, ok := query.FacilityAt(world, at)
	require.True(t, ok)
	require.NoError(t, RemoveFacility(world, seat, player))
	before := query.CanRemoveFrame(world, vehicle, at)

	_, err = PlaceFacility(world, vehicle, seat, at.Add(plane.Coord[consts.Tile]{X: -1}))
	require.NoError(t, err)
	after := query.CanRemoveFrame(world, vehicle, at)
	tiles := len(query.BodyTiles(world, vehicle))
	require.NoError(t, RemoveFrame(world, vehicle, at, player))

	assert.Equal(t, []any{false, true, tiles - 1}, []any{before, after, len(query.BodyTiles(world, vehicle))},
		"乗り物の位置のマスの枠は外せず、操縦盤を置き直して位置が移ると外せ、外しても車体は分かれない")
}

func TestPlaceFacility_操縦盤のある車体へ2つ目の操縦盤は置けない(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)
	second, err := SpawnBackpackItem(world, "deployable_cube_controls", 1)
	require.NoError(t, err)

	at := world.Components.GridElement.Get(vehicle).Coord
	_, err = PlaceFacility(world, vehicle, second, at.Add(plane.Coord[consts.Tile]{X: -1}))
	require.ErrorIs(t, err, ErrVehicleHasControls)
}

func TestMoveFacility(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)
	seat, ok := query.FacilityAt(world, plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.True(t, ok)

	require.NoError(t, MoveFacility(world, vehicle, seat, plane.Coord[consts.Tile]{X: 8, Y: 12}))
	require.Error(t, MoveFacility(world, vehicle, seat, plane.Coord[consts.Tile]{X: 12, Y: 11}), "車体の外へは移さない")

	assert.Equal(t, []plane.Coord[consts.Tile]{{X: 8, Y: 12}, {X: 8, Y: 12}}, []plane.Coord[consts.Tile]{world.Components.GridElement.Get(seat).Coord, world.Components.GridElement.Get(vehicle).Coord}, "乗り物の位置も操縦盤に合わせて動く")
}

func TestFrame_置いた枠の上に落とした枠のアイテムは外す対象にも空きにもならない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	vehicle, err := SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	at := plane.Coord[consts.Tile]{X: 8, Y: 13}
	dropped, err := SpawnFieldItem(world, "cube_frame", at.X, at.Y, 1)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)

	assert.False(t, FacilityCellFree(world, vehicle, at), "落ちている物があるマスに設備は置けない")
	require.NoError(t, RemoveFrame(world, vehicle, at, player))
	assert.Equal(t, []bool{false, true}, []bool{
		query.InVehicleBody(world, vehicle, at),
		world.Components.LocationOnField.Has(dropped),
	}, "外れるのは置いた枠で、落とした枠のアイテムは床に残る")
}

func TestFacility_枠は設備として置くことも移すことも戻すこともできない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	vehicle, err := SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	item, err := SpawnItemInBackpack(world, "cube_frame", 1, player)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)
	var placed ecs.Entity
	for _, f := range query.BodyFacilities(world, vehicle) {
		if query.IsPlacedFrame(world, f) && world.Components.GridElement.Get(f).Coord == (plane.Coord[consts.Tile]{X: 8, Y: 10}) {
			placed = f
		}
	}
	require.True(t, world.ECS.Alive(placed))

	_, placeErr := PlaceFacility(world, vehicle, item, plane.Coord[consts.Tile]{X: 9, Y: 11})
	moveErr := MoveFacility(world, vehicle, placed, plane.Coord[consts.Tile]{X: 9, Y: 11})
	removeErr := RemoveFacility(world, placed, player)

	require.ErrorIs(t, placeErr, ErrFrameNotFacility)
	require.ErrorIs(t, moveErr, ErrFrameNotFacility)
	require.ErrorIs(t, removeErr, ErrFrameNotFacility)
}

func TestPlaceFacility_燃料を使う設備は持ち物の間もスイッチを持ち装着しても消えたまま(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)
	lamp, err := SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	carried := *world.Components.Switch.Get(lamp)

	_, err = PlaceFacility(world, vehicle, lamp, plane.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)

	assert.Equal(t, []gc.Switch{{On: false}, {On: false}}, []gc.Switch{carried, *world.Components.Switch.Get(lamp)})
}

func TestRemoveFacility_点けた設備は消して戻す(t *testing.T) {
	t.Parallel()
	world, vehicle := parkedVehicleWithPlayer(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	lamp, err := SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	_, err = PlaceFacility(world, vehicle, lamp, plane.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	world.Components.Switch.Get(lamp).On = true

	require.NoError(t, RemoveFacility(world, lamp, player))
	assert.False(t, query.LightLit(world, lamp), "持ち物の中では照らさない")
}

// frameFixture は停めた乗り物と、枠のアイテムを1つバックパックに持つプレイヤーの組。
type frameFixture struct {
	world   w.World
	vehicle ecs.Entity
	frame   ecs.Entity
	player  ecs.Entity
}

func newFrameFixture(t *testing.T) frameFixture {
	t.Helper()
	world := testutil.InitTestWorld(t)
	player, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	vehicle, err := SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	frame, err := SpawnItemInBackpack(world, "cube_frame", 1, player)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)
	require.ElementsMatch(t, []plane.Coord[consts.Tile]{
		{X: 8, Y: 10}, {X: 9, Y: 10}, {X: 10, Y: 10},
		{X: 8, Y: 11}, {X: 9, Y: 11}, {X: 10, Y: 11},
		{X: 8, Y: 12}, {X: 9, Y: 12}, {X: 10, Y: 12},
		{X: 8, Y: 13}, {X: 9, Y: 13}, {X: 10, Y: 13},
	}, query.BodyTiles(world, vehicle), "各テストが選ぶマスは、この車体の形を前提にする")
	return frameFixture{world: world, vehicle: vehicle, frame: frame, player: player}
}

func TestPlaceFrame_車体の隣へ置いた枠は車体の床になる(t *testing.T) {
	t.Parallel()
	f := newFrameFixture(t)
	world, vehicle, frame := f.world, f.vehicle, f.frame
	tiles := len(query.BodyTiles(world, vehicle))
	at := plane.Coord[consts.Tile]{X: 11, Y: 10}

	require.NoError(t, PlaceFrame(world, vehicle, frame, at))

	require.True(t, world.Components.GridElement.Has(frame))
	assert.Equal(t, at, world.Components.GridElement.Get(frame).Coord)
	assert.Equal(t, []bool{true, false, true, false, true, true}, []bool{
		world.Components.Prop.Has(frame),
		world.Components.Item.Has(frame),
		world.Components.LocationOnField.Has(frame),
		world.Components.LocationInBackpack.Has(frame),
		query.IsPlacedFrame(world, frame),
		query.InVehicleBody(world, vehicle, at),
	}, "置いた枠は Item を外して Prop になり、フィールドへ移って車体のマスに加わる")
	assert.Len(t, query.BodyTiles(world, vehicle), tiles+1, "車体が1マス広がる")
}

func TestPlaceFrame_置けないマスには置かずバックパックに残す(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		coord plane.Coord[consts.Tile]
	}{
		{name: "車体に接しないマス", coord: plane.Coord[consts.Tile]{X: 13, Y: 10}},
		{name: "すでに車体のマス", coord: plane.Coord[consts.Tile]{X: 9, Y: 11}},
		{name: "斜めにだけ接するマス", coord: plane.Coord[consts.Tile]{X: 11, Y: 9}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFrameFixture(t)
			world, vehicle, frame, player := f.world, f.vehicle, f.frame, f.player
			tiles := len(query.BodyTiles(world, vehicle))

			err := PlaceFrame(world, vehicle, frame, tt.coord)

			require.ErrorIs(t, err, ErrFrameNotPlaceable)
			require.True(t, world.Components.LocationInBackpack.Has(frame), "置けなければバックパックに残る")
			assert.Equal(t, player, world.Components.LocationInBackpack.Get(frame).Owner)
			assert.True(t, world.Components.Item.Has(frame), "アイテムのまま")
			assert.Len(t, query.BodyTiles(world, vehicle), tiles, "車体は変わらない")
		})
	}
}

func TestPlaceFrame_枠でないアイテムやバックパックの外の枠は置かない(t *testing.T) {
	t.Parallel()
	at := plane.Coord[consts.Tile]{X: 11, Y: 10}

	t.Run("枠でないアイテム", func(t *testing.T) {
		t.Parallel()
		f := newFrameFixture(t)
		world, vehicle, player := f.world, f.vehicle, f.player
		sword, err := SpawnBackpackItem(world, "wooden_sword", 1)
		require.NoError(t, err)
		tiles := len(query.BodyTiles(world, vehicle))

		err = PlaceFrame(world, vehicle, sword, at)

		require.Error(t, err)
		require.NotErrorIs(t, err, ErrFrameNotPlaceable, "枠でないアイテムは、置けるマスでも断る")
		require.Equal(t, []bool{true, false}, []bool{
			world.Components.LocationInBackpack.Has(sword),
			world.Components.Prop.Has(sword),
		}, "バックパックに残り、造作にならない")
		assert.Equal(t, player, world.Components.LocationInBackpack.Get(sword).Owner)
		assert.Len(t, query.BodyTiles(world, vehicle), tiles)
	})

	t.Run("床に落ちている枠", func(t *testing.T) {
		t.Parallel()
		f := newFrameFixture(t)
		world, vehicle := f.world, f.vehicle
		dropped, err := SpawnFieldItem(world, "cube_frame", 3, 3, 1)
		require.NoError(t, err)
		query.InvalidateSpatialIndex(world)
		tiles := len(query.BodyTiles(world, vehicle))

		err = PlaceFrame(world, vehicle, dropped, at)

		require.Error(t, err)
		require.NotErrorIs(t, err, ErrFrameNotPlaceable, "バックパックの外の枠は、置けるマスでも断る")
		require.True(t, world.Components.GridElement.Has(dropped))
		assert.Equal(t, plane.Coord[consts.Tile]{X: 3, Y: 3}, world.Components.GridElement.Get(dropped).Coord, "落ちていた場所に残る")
		assert.Equal(t, []bool{true, true, false}, []bool{
			world.Components.LocationOnField.Has(dropped),
			world.Components.Item.Has(dropped),
			query.IsPlacedFrame(world, dropped),
		}, "フィールドのアイテムのままで、車体の枠にならない")
		assert.Len(t, query.BodyTiles(world, vehicle), tiles)
	})
}

func TestRemoveFrame_外せないマスの枠は外さない(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		coord plane.Coord[consts.Tile]
	}{
		{name: "乗り物の位置のマス", coord: plane.Coord[consts.Tile]{X: 10, Y: 10}},
		{name: "車体の外のマス", coord: plane.Coord[consts.Tile]{X: 12, Y: 10}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFrameFixture(t)
			world, vehicle, player := f.world, f.vehicle, f.player
			tiles := len(query.BodyTiles(world, vehicle))

			err := RemoveFrame(world, vehicle, tt.coord, player)

			require.ErrorIs(t, err, ErrFrameNotRemovable)
			assert.Len(t, query.BodyTiles(world, vehicle), tiles, "車体は変わらない")
		})
	}
}

func TestRemoveFrame_外すと車体が分かれる枠は外さない(t *testing.T) {
	t.Parallel()
	f := newFrameFixture(t)
	world, vehicle, frame, player := f.world, f.vehicle, f.frame, f.player
	bridge := plane.Coord[consts.Tile]{X: 11, Y: 10}
	tip := plane.Coord[consts.Tile]{X: 12, Y: 10}
	require.NoError(t, PlaceFrame(world, vehicle, frame, bridge))
	second, err := SpawnItemInBackpack(world, "cube_frame", 1, player)
	require.NoError(t, err)
	require.NoError(t, PlaceFrame(world, vehicle, second, tip))
	tiles := len(query.BodyTiles(world, vehicle))

	err = RemoveFrame(world, vehicle, bridge, player)

	require.ErrorIs(t, err, ErrFrameNotRemovable)
	assert.Equal(t, []bool{true, false, true, true, true}, []bool{
		query.IsPlacedFrame(world, frame),
		world.Components.LocationInBackpack.Has(frame),
		query.IsPlacedFrame(world, second),
		query.InVehicleBody(world, vehicle, bridge),
		query.InVehicleBody(world, vehicle, tip),
	}, "つなぎの枠は置かれたまま残り、先の枠も車体から離れない")
	assert.Len(t, query.BodyTiles(world, vehicle), tiles, "車体は変わらない")
}

func TestRemoveFrame_置き足した枠を外すとアイテムに戻ってバックパックへ入る(t *testing.T) {
	t.Parallel()
	f := newFrameFixture(t)
	world, vehicle, frame, player := f.world, f.vehicle, f.frame, f.player
	tiles := len(query.BodyTiles(world, vehicle))
	at := plane.Coord[consts.Tile]{X: 11, Y: 10}
	require.NoError(t, PlaceFrame(world, vehicle, frame, at))

	require.NoError(t, RemoveFrame(world, vehicle, at, player))

	assert.Equal(t, []bool{false, true, false, false}, []bool{
		world.Components.Prop.Has(frame),
		world.Components.Item.Has(frame),
		world.Components.LocationOnField.Has(frame),
		world.Components.GridElement.Has(frame),
	}, "Prop を外して Item に戻り、フィールドから消える")
	require.True(t, world.Components.LocationInBackpack.Has(frame))
	assert.Equal(t, player, world.Components.LocationInBackpack.Get(frame).Owner, "外した人のバックパックへ入る")
	assert.Len(t, query.BodyTiles(world, vehicle), tiles, "車体は置き足す前の広さへ戻る")
	assert.False(t, query.InVehicleBody(world, vehicle, at))
}
