package lifecycle_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpawnCube_追従中で燃料満タンの随伴者として生成される(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 7, Y: 8})
	require.NoError(t, err)

	assert.True(t, world.Components.Cube.Has(cube), "移動拠点の印を持つ")
	assert.True(t, world.Components.Prop.Has(cube), "設置物である")
	require.True(t, world.Components.Charge.Has(cube))
	assert.Equal(t, gc.Charge{Max: int(consts.CubeFuelCapacityBase), Current: int(consts.CubeFuelCapacityBase)}, *world.Components.Charge.Get(cube), "基準容量で満タン")
	require.True(t, world.Components.SoloAI.Has(cube), "NPC AI で動く")
	assert.Equal(t, rawschema.Follow, world.Components.SoloAI.Get(cube).Movement, "生成直後から追従する")
	assert.True(t, world.Components.FactionAlly.Has(cube), "味方の陣営に属し、敵から狙われる")
	assert.Equal(t, rawschema.Passive, world.Components.SoloAI.Get(cube).CombatDefault, "戦わない")
	category, ok := world.Components.CategoryOf(gc.FieldLookCategoryKey, cube)
	require.True(t, ok)
	assert.Equal(t, gc.CategoryNPC, category, "見回しでは随伴する NPC として出る")
	require.True(t, world.Components.TurnBased.Has(cube), "AP ループで行動する")
	assert.Equal(t, gc.IntPool{Current: 100, Max: 100}, world.Components.TurnBased.Get(cube).AP, "能力値を持たないので基準 AP")
	require.True(t, world.Components.HP.Has(cube), "prop 標準の耐久度を持つ")
	assert.Positive(t, world.Components.HP.Get(cube).Max, "HP 上限は正")
	assert.Equal(t, world.Components.HP.Get(cube).Max, world.Components.HP.Get(cube).Current, "生成直後は満タン")
	assert.True(t, world.Components.WeightCapacity.Has(cube), "収納容量を持つ")
	require.True(t, world.Components.Interactable.Has(cube), "相互作用を持つ")
	assert.Equal(t, []gc.InteractionKind{gc.InteractionOpenCubeMenu, gc.InteractionSwap}, world.Components.Interactable.Get(cube).Interactions, "隣接でメニューを開き、歩き込むと入れ替わる")
	require.True(t, world.Components.GridElement.Has(cube))
	assert.Equal(t, consts.Coord[consts.Tile]{X: 7, Y: 8}, world.Components.GridElement.Get(cube).Coord)
	require.True(t, world.Components.StageBound.Has(cube), "帯へ束縛される")
	assert.Equal(t, gc.NewOverworldStage(), world.Components.StageBound.Get(cube).Key)
}

// TestSpawnDungeonEntrance_ダンジョンポータルと同じアニメフレームを持つ は、オーバーワールドの
// 遺跡入口がダンジョン内の階段ポータルと同じ回転アニメを持つことを固定する。入口はコードで
// 組むため、以前はアニメフレーム AnimKeys が抜けて静止していた。raw の warp_next を流用して揃える。
func TestSpawnDungeonEntrance_ダンジョンポータルと同じアニメフレームを持つ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e, err := lifecycle.SpawnDungeonEntrance(world, 5, 5, "亡者の森")
	require.NoError(t, err)

	require.True(t, world.Components.SpriteRender.Has(e), "スプライトを持つ")
	assert.NotEmpty(t, world.Components.SpriteRender.Get(e).AnimKeys, "入口はアニメフレームを持ちアニメーションする")

	// 相互作用は遺跡進入で、warp_next 由来の次階ポータルではない
	require.True(t, world.Components.Interactable.Has(e), "相互作用を持つ")
	assert.Contains(t, world.Components.Interactable.Get(e).Interactions, gc.InteractionDungeonEnter, "遺跡進入の相互作用")

	// オーバーワールドの地物として帯へ束縛される
	require.True(t, world.Components.StageBound.Has(e), "ステージへ束縛される")
	assert.Equal(t, gc.NewOverworldStage(), world.Components.StageBound.Get(e).Key, "オーバーワールド帯へ束縛される")

	// 遺跡定義名を運ぶ
	require.True(t, world.Components.DungeonEntrance.Has(e), "遺跡入口コンポーネントを持つ")
	assert.Equal(t, "亡者の森", world.Components.DungeonEntrance.Get(e).DefinitionName, "進入先の遺跡定義名を運ぶ")
}

func TestOpenDoor_開くと通行と視界を遮らなくなる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	door, err := lifecycle.SpawnDoor(world, consts.Coord[consts.Tile]{X: 3, Y: 4}, gc.DoorOrientationHorizontal)
	require.NoError(t, err)
	require.False(t, world.Components.Passage.Get(door).Passable, "生成直後は通行不可")
	require.False(t, world.Components.Visibility.Get(door).SeeThrough, "生成直後は視界を遮る")

	require.NoError(t, lifecycle.OpenDoor(world, door))

	assert.True(t, world.Components.Door.Get(door).IsOpen, "開いた状態になる")
	assert.True(t, world.Components.Passage.Get(door).Passable, "通行可能になる")
	assert.True(t, world.Components.Visibility.Get(door).SeeThrough, "視界を遮らなくなる")
	assert.Equal(t, "door_vertical_closed", world.Components.SpriteRender.Get(door).SpriteKey)
}

func TestOpenDoor_縦向きの扉は縦向きのスプライトになる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	door, err := lifecycle.SpawnDoor(world, consts.Coord[consts.Tile]{X: 3, Y: 4}, gc.DoorOrientationVertical)
	require.NoError(t, err)

	require.NoError(t, lifecycle.OpenDoor(world, door))

	assert.Equal(t, "door_vertical_closed", world.Components.SpriteRender.Get(door).SpriteKey)
}

func TestOpenDoor_扉でないエンティティはエラーになる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	notDoor := world.ECS.NewEntity()

	err := lifecycle.OpenDoor(world, notDoor)

	require.ErrorIs(t, err, lifecycle.ErrNotDoor)
}

func TestCloseDoor_閉じると通行不可と視界遮断に戻る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	door, err := lifecycle.SpawnDoor(world, consts.Coord[consts.Tile]{X: 3, Y: 4}, gc.DoorOrientationHorizontal)
	require.NoError(t, err)
	require.NoError(t, lifecycle.OpenDoor(world, door))

	require.NoError(t, lifecycle.CloseDoor(world, door))

	assert.False(t, world.Components.Door.Get(door).IsOpen, "閉じた状態になる")
	assert.False(t, world.Components.Passage.Get(door).Passable, "通行不可に戻る")
	assert.False(t, world.Components.Visibility.Get(door).SeeThrough, "視界を遮るようになる")
	assert.Equal(t, "door_vertical_closed", world.Components.SpriteRender.Get(door).SpriteKey)
}

func TestCloseDoor_扉でないエンティティはエラーになる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	notDoor := world.ECS.NewEntity()

	err := lifecycle.CloseDoor(world, notDoor)

	require.ErrorIs(t, err, lifecycle.ErrNotDoor)
}

func TestSpawnDoor_扉は殴って壊せる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	door, err := lifecycle.SpawnDoor(world, consts.Coord[consts.Tile]{X: 3, Y: 4}, gc.DoorOrientationHorizontal)
	require.NoError(t, err)

	require.True(t, world.Components.HP.Has(door), "扉は HP を持ち破壊できる")
	assert.Positive(t, world.Components.HP.Get(door).Max)
	require.True(t, world.Components.Interactable.Has(door))
	assert.Contains(t, world.Components.Interactable.Get(door).Interactions, gc.InteractionMelee, "扉は殴る対象になる")
}

func TestSpawnDoor_扉のHPはrawのdoor定義と一致する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	door, err := lifecycle.SpawnDoor(world, consts.Coord[consts.Tile]{X: 3, Y: 4}, gc.DoorOrientationHorizontal)
	require.NoError(t, err)

	// bespoke な SpawnDoor の doorHP が raw の door prop から乖離したら失敗する。
	// raw と bespoke の二重管理を人手のコメントでなくテストで担保する
	rawSpec, err := raw.NewPropSpec(world.Resources.RawMaster, "door")
	require.NoError(t, err)
	require.NotNil(t, rawSpec.HP)
	assert.Equal(t, rawSpec.HP.Max, world.Components.HP.Get(door).Max, "SpawnDoor の扉 HP は raw の door 定義と一致すべき")
}

func TestOpenDoor_扉を開け閉めしても床の囲われは変わらない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	pos := consts.Coord[consts.Tile]{X: 3, Y: 4}
	floor, err := lifecycle.SpawnTile(world, consts.TileNameFloor, pos.X, pos.Y, new(0))
	require.NoError(t, err)
	outside, err := lifecycle.SpawnTile(world, consts.TileNameRoad, pos.X, pos.Y+1, new(0))
	require.NoError(t, err)
	door, err := lifecycle.SpawnDoor(world, pos, gc.DoorOrientationHorizontal)
	require.NoError(t, err)

	shelters := func() []rawschema.Shelter {
		return []rawschema.Shelter{
			world.Components.TileEnvironment.Get(floor).Shelter,
			world.Components.TileEnvironment.Get(outside).Shelter,
		}
	}
	want := []rawschema.Shelter{rawschema.Indoor, rawschema.Outdoor}

	require.NoError(t, lifecycle.OpenDoor(world, door))
	assert.Equal(t, want, shelters(), "開けても変わらない")

	require.NoError(t, lifecycle.CloseDoor(world, door))
	assert.Equal(t, want, shelters(), "閉じても変わらない")
}

func TestSpawnProp_存在しないpropはエラーになる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, err := lifecycle.SpawnProp(world, "存在しないprop", 0, 0)

	var keyErr raw.KeyNotFoundError
	require.ErrorAs(t, err, &keyErr)
	assert.Equal(t, "存在しないprop", keyErr.Key)
	assert.Equal(t, "Props", keyErr.Collection)
}

func TestSpawnDecor_存在しないidはエラーになる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, err := lifecycle.SpawnDecor(world, "存在しないdecor", 0, 0)

	var keyErr raw.KeyNotFoundError
	require.ErrorAs(t, err, &keyErr)
	assert.Equal(t, "存在しないdecor", keyErr.Key)
	assert.Equal(t, "Decors", keyErr.Collection)
}

func TestStripEmptyStorage(t *testing.T) {
	t.Parallel()

	t.Run("空の収納は収納の相互作用だけを外す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		closet, err := lifecycle.SpawnProp(world, "closet", 0, 0)
		require.NoError(t, err)
		require.Equal(t, []gc.InteractionKind{gc.InteractionMelee, gc.InteractionStorage}, world.Components.Interactable.Get(closet).Interactions, "前提: 押入れは殴れる収納")

		lifecycle.StripEmptyStorage(world, closet)

		assert.Equal(t, []gc.InteractionKind{gc.InteractionMelee}, world.Components.Interactable.Get(closet).Interactions)
	})

	t.Run("中身のある収納は残す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		closet, err := lifecycle.SpawnProp(world, "closet", 0, 0)
		require.NoError(t, err)
		_, err = lifecycle.SpawnStorageItem(world, "healing_potion", 1, closet)
		require.NoError(t, err)

		lifecycle.StripEmptyStorage(world, closet)

		assert.Equal(t, []gc.InteractionKind{gc.InteractionMelee, gc.InteractionStorage}, world.Components.Interactable.Get(closet).Interactions)
	})

	t.Run("収納の相互作用しか無ければ Interactable ごと外す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		closet, err := lifecycle.SpawnProp(world, "closet", 0, 0)
		require.NoError(t, err)
		world.Components.Interactable.Get(closet).Interactions = []gc.InteractionKind{gc.InteractionStorage}

		lifecycle.StripEmptyStorage(world, closet)

		assert.False(t, world.Components.Interactable.Has(closet))
	})
}
