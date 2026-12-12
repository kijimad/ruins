package lifecycle

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// parkedCubeWithPlayer は停めたキューブとプレイヤーを用意する。設備の往復テストの共通準備。
func parkedCubeWithPlayer(t *testing.T) (w.World, ecs.Entity) {
	t.Helper()
	world := testutil.InitTestWorld(t)
	_, err := SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	return world, cube
}

func TestPlaceFacility(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)

	item, err := SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	require.True(t, world.Components.Deployable.Has(item), "装着アイテムは Deployable を持つ")
	require.True(t, world.Components.WeightCapacity.Has(item), "収納設備は容量を持つ")
	query.InvalidateSpatialIndex(world)

	coord := consts.Coord[consts.Tile]{X: 9, Y: 11}
	placed, err := PlaceFacility(world, cube, item, coord)
	require.NoError(t, err)

	assert.Equal(t, item, placed, "実体は削除せず同じものを装着する")
	assert.True(t, world.ECS.Alive(item), "装着しても実体は消えない")
	assert.True(t, world.Components.LocationOnField.Has(item), "設備はフィールドに現れる")
	assert.False(t, world.Components.LocationInBackpack.Has(item), "バックパックからは外れる")
	assert.Equal(t, coord, world.Components.GridElement.Get(item).Coord, "選んだマスに現れる")
	assert.True(t, world.Components.Prop.Has(item), "装着すると造作(Prop)になる")
	assert.False(t, world.Components.Item.Has(item), "フィールドでは Item でない")
	assert.False(t, query.IsPickable(item, world), "造作なので歩いて拾えない")
}

func TestPlaceFacility_装着でないアイテムは装着しない(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)
	item, err := SpawnBackpackItem(world, "wooden_sword", 1)
	require.NoError(t, err)
	_, err = PlaceFacility(world, cube, item, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.Error(t, err, "Deployable でないアイテムは装着できない")
}

func TestPlaceFacility_バックパック以外からは装着しない(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)
	// ロケーションを持たない装着アイテム。バックパック以外からの装着は前提違反で error
	item, err := spawnItemBase(world, "deployable_storage")
	require.NoError(t, err)
	_, err = PlaceFacility(world, cube, item, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.Error(t, err, "バックパック以外の装着は装着できない")
}

func TestRemoveFacility_装着でない実体は戻さない(t *testing.T) {
	t.Parallel()
	world, _ := parkedCubeWithPlayer(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	prop, err := SpawnProp(world, "carpet", 11, 10)
	require.NoError(t, err)
	require.Error(t, RemoveFacility(world, prop, player), "Deployable でない prop は戻せない")
}

func TestPlaceFacility_塞がったマスには装着しない(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)

	// 先に(9,11)へ prop を置いてマスを塞ぐ
	_, err := SpawnProp(world, "carpet", 9, 11)
	require.NoError(t, err)
	item, err := SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)

	_, err = PlaceFacility(world, cube, item, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.Error(t, err, "塞がったマスへは装着できない")
	assert.True(t, world.Components.LocationInBackpack.Has(item), "装着できなければバックパックに残る")
}

func TestFacilityCellFree_車体の外と操縦盤のマスは空きとみなさない(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)

	got := []bool{
		FacilityCellFree(world, cube, consts.Coord[consts.Tile]{X: 8, Y: 13}),
		FacilityCellFree(world, cube, consts.Coord[consts.Tile]{X: 11, Y: 10}),
		FacilityCellFree(world, cube, consts.Coord[consts.Tile]{X: 10, Y: 10}),
	}
	assert.Equal(t, []bool{true, false, false}, got, "車体の角は空き、車体の外は空きでない、中心は操縦盤があるので空きでない")
}

func TestFacilityCellFree_プレイヤー以外のキャラがいるマスには装着できない(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)
	coord := consts.Coord[consts.Tile]{X: 9, Y: 11}
	require.True(t, FacilityCellFree(world, cube, coord), "敵を出す前は空いているはず")

	_, err := SpawnEnemy(world, coord, "fireball")
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)

	assert.False(t, FacilityCellFree(world, cube, coord), "プレイヤー以外のキャラがいるマスは障害物")
}

func TestFacilityCellFree_退避中ステージのpropは障害物にしない(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)
	prop, err := SpawnProp(world, "carpet", 9, 11)
	require.NoError(t, err)
	world.Components.Suspended.Add(prop, &gc.Suspended{})
	query.InvalidateSpatialIndex(world)

	assert.True(t, FacilityCellFree(world, cube, consts.Coord[consts.Tile]{X: 9, Y: 11}))
}

func TestFacilityCellFree_マップの大きさが0だと空きなしとみなす(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithStageLevel(gc.Level{TileWidth: 0, TileHeight: 0}))
	cube, err := SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	require.Nil(t, query.GetSpatialIndex(world))

	assert.False(t, FacilityCellFree(world, cube, consts.Coord[consts.Tile]{X: 9, Y: 11}), "マップの大きさが0のときは安全側に倒して空きなしにする")
}

func TestFacilityCellFree_壁のマスには装着できない(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)
	coord := consts.Coord[consts.Tile]{X: 9, Y: 11}
	require.True(t, FacilityCellFree(world, cube, coord), "壁を置く前は空いているはず")

	_, err := SpawnTile(world, consts.TileNameWall, coord.X, coord.Y, nil)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)

	assert.False(t, FacilityCellFree(world, cube, coord), "壁のマスは空間索引で塞がっている")
}

func TestFacilityCellFree_propは対象マスにあるときだけ塞ぐ(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		prop consts.Coord[consts.Tile]
		want bool
	}{
		{name: "対象マスのpropは塞ぐ", prop: consts.Coord[consts.Tile]{X: 9, Y: 11}, want: false},
		{name: "別マスのpropは塞がない", prop: consts.Coord[consts.Tile]{X: 12, Y: 11}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world, cube := parkedCubeWithPlayer(t)
			_, err := SpawnProp(world, "carpet", tt.prop.X, tt.prop.Y)
			require.NoError(t, err)
			query.InvalidateSpatialIndex(world)

			assert.Equal(t, tt.want, FacilityCellFree(world, cube, consts.Coord[consts.Tile]{X: 9, Y: 11}))
		})
	}
}

func TestRemoveFacility(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)

	item, err := SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)
	placed, err := PlaceFacility(world, cube, item, consts.Coord[consts.Tile]{X: 9, Y: 11})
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
	world, cube := parkedCubeWithPlayer(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)

	item, err := SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)
	coord := consts.Coord[consts.Tile]{X: 9, Y: 11}
	placed, err := PlaceFacility(world, cube, item, coord)
	require.NoError(t, err)
	assert.True(t, world.Components.Searched.Has(placed), "置いた収納は探さずに開ける")

	require.NoError(t, RemoveFacility(world, placed, player))
	assert.True(t, world.Components.Searched.Has(item), "バックパックへ戻しても印は残る")
	query.InvalidateSpatialIndex(world)
	placed, err = PlaceFacility(world, cube, item, coord)
	require.NoError(t, err)
	assert.True(t, world.Components.Searched.Has(placed), "置き直しても印は残る")
}

func TestPlaceFacility_置いた設備のマスは塞がない(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)

	item, err := SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)
	coord := consts.Coord[consts.Tile]{X: 9, Y: 11}
	_, err = PlaceFacility(world, cube, item, coord)
	require.NoError(t, err)

	query.InvalidateSpatialIndex(world)
	assert.False(t, query.GetSpatialIndex(world).IsBlocked(coord))
}

func TestRemoveFacility_中身が残ると撤去しない(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)

	item, err := SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)
	placed, err := PlaceFacility(world, cube, item, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)

	// 設備の収納に1つ入れる
	stored, err := spawnItemBase(world, "wooden_sword")
	require.NoError(t, err)
	require.NoError(t, MoveToStorage(world, stored, placed))

	require.Error(t, RemoveFacility(world, placed, player), "中身が残る収納は撤去できない")
	assert.True(t, world.Components.LocationOnField.Has(placed), "撤去しないのでフィールドに残る")
}

func TestRemoveFacility_操縦盤は戻さない(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	seat, ok := query.FacilityAt(world, world.Components.GridElement.Get(cube).Coord)
	require.True(t, ok)

	require.ErrorIs(t, RemoveFacility(world, seat, player), ErrCubeControlsFixed)
	assert.True(t, world.Components.LocationOnField.Has(seat), "フィールドに残る")
}

func TestMoveFacility(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)
	seat, ok := query.FacilityAt(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.True(t, ok)

	require.NoError(t, MoveFacility(world, cube, seat, consts.Coord[consts.Tile]{X: 8, Y: 12}))
	require.Error(t, MoveFacility(world, cube, seat, consts.Coord[consts.Tile]{X: 12, Y: 11}), "車体の外へは移さない")

	assert.Equal(t, []consts.Coord[consts.Tile]{{X: 8, Y: 12}, {X: 8, Y: 12}}, []consts.Coord[consts.Tile]{world.Components.GridElement.Get(seat).Coord, world.Components.GridElement.Get(cube).Coord}, "キューブの位置も操縦盤に合わせて動く")
}

func TestFrame_置いた枠の上に落とした枠のアイテムは外す対象にも空きにもならない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	at := consts.Coord[consts.Tile]{X: 8, Y: 13}
	dropped, err := SpawnFieldItem(world, "cube_frame", at.X, at.Y, 1)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)

	assert.False(t, FacilityCellFree(world, cube, at), "落ちている物があるマスに設備は置けない")
	require.NoError(t, RemoveFrame(world, cube, at, player))
	assert.Equal(t, []bool{false, true}, []bool{
		query.InCubeBody(world, cube, at),
		world.Components.LocationOnField.Has(dropped),
	}, "外れるのは置いた枠で、落とした枠のアイテムは床に残る")
}

func TestFacility_枠は設備として置くことも移すことも戻すこともできない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	item, err := SpawnItemInBackpack(world, "cube_frame", 1, player)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)
	var placed ecs.Entity
	for _, f := range query.BodyFacilities(world, cube) {
		if query.IsPlacedFrame(world, f) && world.Components.GridElement.Get(f).Coord == (consts.Coord[consts.Tile]{X: 8, Y: 10}) {
			placed = f
		}
	}
	require.True(t, world.ECS.Alive(placed))

	_, placeErr := PlaceFacility(world, cube, item, consts.Coord[consts.Tile]{X: 9, Y: 11})
	moveErr := MoveFacility(world, cube, placed, consts.Coord[consts.Tile]{X: 9, Y: 11})
	removeErr := RemoveFacility(world, placed, player)

	require.ErrorIs(t, placeErr, ErrFrameNotFacility)
	require.ErrorIs(t, moveErr, ErrFrameNotFacility)
	require.ErrorIs(t, removeErr, ErrFrameNotFacility)
}

func TestPlaceFacility_燃料を食う設備は置くと消えたスイッチを持ち外すと手放す(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	lamp, err := SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	carried := world.Components.Switch.Has(lamp)

	_, err = PlaceFacility(world, cube, lamp, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	placed := *world.Components.Switch.Get(lamp)
	require.NoError(t, RemoveFacility(world, lamp, player))

	assert.Equal(t, []any{false, gc.Switch{On: false}, false}, []any{carried, placed, world.Components.Switch.Has(lamp)})
}

func TestRemoveFacility_点けた設備は消して戻す(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	lamp, err := SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	_, err = PlaceFacility(world, cube, lamp, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	world.Components.Switch.Get(lamp).On = true

	query.GetVisionState(world).ConsumePendingUpdate()

	require.NoError(t, RemoveFacility(world, lamp, player))
	assert.False(t, query.LightLit(world, player, lamp), "持ち物の中では照らさない")
	assert.True(t, query.GetVisionState(world).ConsumePendingUpdate(), "灯りが消えたので視界を計算し直す")
}

func TestMoveFacility_点けた灯りを移すと視界を計算し直す(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)
	lamp, err := SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	_, err = PlaceFacility(world, cube, lamp, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	world.Components.Switch.Get(lamp).On = true
	query.GetVisionState(world).ConsumePendingUpdate()

	require.NoError(t, MoveFacility(world, cube, lamp, consts.Coord[consts.Tile]{X: 8, Y: 12}))
	assert.True(t, query.GetVisionState(world).ConsumePendingUpdate())
}

func TestMoveFacility_消えた灯りを移しても視界を計算し直さない(t *testing.T) {
	t.Parallel()
	world, cube := parkedCubeWithPlayer(t)
	lamp, err := SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	_, err = PlaceFacility(world, cube, lamp, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	query.GetVisionState(world).ConsumePendingUpdate()

	require.NoError(t, MoveFacility(world, cube, lamp, consts.Coord[consts.Tile]{X: 8, Y: 12}))
	assert.False(t, query.GetVisionState(world).ConsumePendingUpdate())
}
