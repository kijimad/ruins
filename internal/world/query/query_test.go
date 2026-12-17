package query

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAliveHas(t *testing.T) {
	t.Parallel()

	t.Run("生存しコンポーネントを持つ場合はtrue", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		e := world.ECS.NewEntity()
		world.Components.Name.Add(e, &gc.Name{Name: "テスト"})
		assert.True(t, AliveHas(world, world.Components.Name, e))
	})

	t.Run("生存するがコンポーネントを持たない場合はfalse", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		e := world.ECS.NewEntity()
		assert.False(t, AliveHas(world, world.Components.Name, e))
	})

	t.Run("死亡エンティティはパニックせずfalse", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		e := world.ECS.NewEntity()
		world.Components.Name.Add(e, &gc.Name{Name: "テスト"})
		world.ECS.RemoveEntity(e)
		assert.False(t, AliveHas(world, world.Components.Name, e))
	})
}

func TestPlayer(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// プレイヤーを作成
	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	world.Components.FactionAlly.Add(player, &gc.FactionAlly{})
	world.Components.Name.Add(player, &gc.Name{Name: "プレイヤー"})

	// 敵を作成（除外されることを確認）
	enemy := world.ECS.NewEntity()
	world.Components.FactionEnemy.Add(enemy, &gc.FactionEnemy{})
	world.Components.Name.Add(enemy, &gc.Name{Name: "敵"})

	// クエリを実行
	var foundEntities []ecs.Entity
	Player(world, func(entity ecs.Entity) {
		foundEntities = append(foundEntities, entity)
	})

	// 結果を検証
	assert.Len(t, foundEntities, 1, "プレイヤーが1つだけ見つかるべき")
	assert.Equal(t, player, foundEntities[0], "正しいプレイヤーが見つかるべき")

	// クリーンアップ
	world.ECS.RemoveEntity(player)
	world.ECS.RemoveEntity(enemy)
}

func TestGetPlayerEntity(t *testing.T) {
	t.Parallel()

	t.Run("プレイヤーが1個存在する場合", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})

		entity, err := GetPlayerEntity(world)
		require.NoError(t, err)
		assert.Equal(t, player, entity)

		world.ECS.RemoveEntity(player)
	})

	t.Run("プレイヤーが0個の場合", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		_, err := GetPlayerEntity(world)
		require.ErrorIs(t, err, ErrNoPlayer)
	})

	t.Run("プレイヤーが2個以上の場合", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player1 := world.ECS.NewEntity()
		world.Components.Player.Add(player1, &gc.Player{})

		player2 := world.ECS.NewEntity()
		world.Components.Player.Add(player2, &gc.Player{})

		_, err := GetPlayerEntity(world)
		require.ErrorIs(t, err, ErrMultiplePlayers)

		world.ECS.RemoveEntity(player1)
		world.ECS.RemoveEntity(player2)
	})
}

func TestIsPickable(t *testing.T) {
	t.Parallel()

	t.Run("LocationOnFieldとItemを持つエンティティは拾える", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		world.Components.LocationOnField.Add(entity, &gc.LocationOnField{})
		world.Components.Item.Add(entity, &gc.Item{})

		assert.True(t, IsPickable(entity, world))
	})

	t.Run("Itemを持たないフィールド物は拾えない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		world.Components.LocationOnField.Add(entity, &gc.LocationOnField{})

		assert.False(t, IsPickable(entity, world), "Item を持たない投影タイル等は拾えない")
	})

	t.Run("LocationOnFieldがないエンティティは拾えない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()

		assert.False(t, IsPickable(entity, world))
	})

	t.Run("Propは拾えない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		world.Components.LocationOnField.Add(entity, &gc.LocationOnField{})
		world.Components.Prop.Add(entity, &gc.Prop{})
		world.Components.Passage.Add(entity, &gc.Passage{})
		world.Components.Visibility.Add(entity, &gc.Visibility{})

		assert.False(t, IsPickable(entity, world), "Propは設置物なので拾えない")
	})
}

func TestGetEntitiesAt(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	e1 := world.ECS.NewEntity()
	world.Components.GridElement.Add(e1, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	e2 := world.ECS.NewEntity()
	world.Components.GridElement.Add(e2, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	e3 := world.ECS.NewEntity()
	world.Components.GridElement.Add(e3, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})

	entities := GetEntitiesAt(world, consts.Tile(5), consts.Tile(5))
	assert.Len(t, entities, 2)

	empty := GetEntitiesAt(world, consts.Tile(99), consts.Tile(99))
	assert.Empty(t, empty)
}

func TestPickablesAt_拾得可能なエンティティだけを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	tile := plane.Coord[consts.Tile]{X: 3, Y: 4}

	pickable := world.ECS.NewEntity()
	world.Components.GridElement.Add(pickable, &gc.GridElement{Coord: tile})
	world.Components.LocationOnField.Add(pickable, &gc.LocationOnField{})
	world.Components.Item.Add(pickable, &gc.Item{})

	prop := world.ECS.NewEntity()
	world.Components.GridElement.Add(prop, &gc.GridElement{Coord: tile})
	world.Components.LocationOnField.Add(prop, &gc.LocationOnField{})
	world.Components.Prop.Add(prop, &gc.Prop{})
	world.Components.Passage.Add(prop, &gc.Passage{})
	world.Components.Visibility.Add(prop, &gc.Visibility{})

	otherTile := world.ECS.NewEntity()
	world.Components.GridElement.Add(otherTile, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 9, Y: 9}})
	world.Components.LocationOnField.Add(otherTile, &gc.LocationOnField{})

	result := PickablesAt(world, tile)

	require.Len(t, result, 1, "同タイルの拾得可能な1件だけ")
	assert.Equal(t, pickable, result[0])
}

func TestGetPlayerCamera(t *testing.T) {
	t.Parallel()

	t.Run("カメラが存在すれば返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		camEntity := world.ECS.NewEntity()
		world.Components.Camera.Add(camEntity, &gc.Camera{})

		assert.NotNil(t, GetPlayerCamera(world))
	})

	t.Run("カメラが無ければnil", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		assert.Nil(t, GetPlayerCamera(world))
	})
}
