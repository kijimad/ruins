package query_test

import (
	"testing"

	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// spawnCharacterAt はグリッド上に素の非プレイヤーキャラを置く。索引テストの2体目に使う
func spawnCharacterAt(world w.World, x, y consts.Tile) ecs.Entity {
	e := world.ECS.NewEntity()
	world.Components.SoloAI.Add(e, &gc.SoloAI{})
	world.Components.GridElement.Add(e, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: x, Y: y}})
	return e
}

func TestGetSpatialIndex_キャラクターは通れないマスに含まれない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)

	other := spawnCharacterAt(world, 11, 10)

	query.InvalidateSpatialIndex(world)
	si := query.GetSpatialIndex(world)
	require.NotNil(t, si)

	otherGrid := world.Components.GridElement.Get(other)
	playerGrid := world.Components.GridElement.Get(player)

	assert.False(t, si.Blocked[*playerGrid], "プレイヤーは通れないマスに含まれない")
	assert.False(t, si.Blocked[*otherGrid], "他キャラは通れないマスに含まれない")

	_, playerInChars := si.Characters[*playerGrid]
	assert.True(t, playerInChars, "プレイヤーはCharactersに含まれる")

	_, otherInChars := si.Characters[*otherGrid]
	assert.True(t, otherInChars, "他キャラはCharactersに含まれる")
}

func TestBuildSpatialIndex_退避中エンティティは索引に含まれない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// 現ステージの敵。索引に載るべき
	activePos := plane.Coord[consts.Tile]{X: 5, Y: 5}
	active := world.ECS.NewEntity()
	world.Components.GridElement.Add(active, &gc.GridElement{Coord: activePos})
	world.Components.SoloAI.Add(active, &gc.SoloAI{})

	// 退避中ステージの敵。索引に載らないべき
	suspendedPos := plane.Coord[consts.Tile]{X: 6, Y: 6}
	suspendedChar := world.ECS.NewEntity()
	world.Components.GridElement.Add(suspendedChar, &gc.GridElement{Coord: suspendedPos})
	world.Components.SoloAI.Add(suspendedChar, &gc.SoloAI{})
	world.Components.Suspended.Add(suspendedChar, &gc.Suspended{})

	// 退避中の障害物。通れないマスの索引に載らないべき
	wallPos := plane.Coord[consts.Tile]{X: 7, Y: 7}
	wall := world.ECS.NewEntity()
	world.Components.GridElement.Add(wall, &gc.GridElement{Coord: wallPos})
	world.Components.Tile.Add(wall, &gc.Tile{})
	world.Components.Passage.Add(wall, &gc.Passage{})
	world.Components.Visibility.Add(wall, &gc.Visibility{})
	world.Components.Suspended.Add(wall, &gc.Suspended{})

	query.InvalidateSpatialIndex(world)
	si := query.GetSpatialIndex(world)
	require.NotNil(t, si)

	_, activeIn := si.Characters[gc.GridElement{Coord: activePos}]
	assert.True(t, activeIn, "現ステージの敵は索引に含まれる")
	_, suspendedIn := si.Characters[gc.GridElement{Coord: suspendedPos}]
	assert.False(t, suspendedIn, "退避中の敵は索引に含まれない")
	assert.False(t, si.Blocked[gc.GridElement{Coord: wallPos}], "退避中の障害物は通れないマスに含まれない")
}

func TestBuildSpatialIndex_障害物とDeadの除外(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	wallPos := plane.Coord[consts.Tile]{X: 3, Y: 3}
	wall := world.ECS.NewEntity()
	world.Components.GridElement.Add(wall, &gc.GridElement{Coord: wallPos})
	world.Components.Tile.Add(wall, &gc.Tile{})
	world.Components.Passage.Add(wall, &gc.Passage{})
	world.Components.Visibility.Add(wall, &gc.Visibility{})

	deadWallPos := plane.Coord[consts.Tile]{X: 4, Y: 4}
	deadWall := world.ECS.NewEntity()
	world.Components.GridElement.Add(deadWall, &gc.GridElement{Coord: deadWallPos})
	world.Components.Tile.Add(deadWall, &gc.Tile{})
	world.Components.Passage.Add(deadWall, &gc.Passage{})
	world.Components.Visibility.Add(deadWall, &gc.Visibility{})
	world.Components.Dead.Add(deadWall, &gc.Dead{})

	deadCharPos := plane.Coord[consts.Tile]{X: 5, Y: 5}
	deadChar := spawnCharacterAt(world, deadCharPos.X, deadCharPos.Y)
	world.Components.Dead.Add(deadChar, &gc.Dead{})

	query.InvalidateSpatialIndex(world)
	si := query.GetSpatialIndex(world)
	require.NotNil(t, si)

	assert.True(t, si.Blocked[gc.GridElement{Coord: wallPos}], "生存中の障害物は通れないマスに入る")
	assert.False(t, si.Blocked[gc.GridElement{Coord: deadWallPos}], "Deadの障害物は通れないマスに入らない")
	_, deadCharIn := si.Characters[gc.GridElement{Coord: deadCharPos}]
	assert.False(t, deadCharIn, "Deadのキャラクターは索引に入らない")
}

func TestUpdateCharacterPositionInIndex_増分更新でBuiltを保つ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)

	si := query.GetSpatialIndex(world)
	require.NotNil(t, si)
	require.True(t, si.Built)

	// (10,10) -> (11,10) へ増分更新する（無効化しない）
	query.UpdateCharacterPositionInIndex(world, player, plane.Coord[consts.Tile]{X: 10, Y: 10}, plane.Coord[consts.Tile]{X: 11, Y: 10})

	assert.True(t, si.Built, "増分更新は再構築を起こさずBuiltを保つ")
	_, oldOccupied := si.CharacterAt(plane.Coord[consts.Tile]{X: 10, Y: 10})
	assert.False(t, oldOccupied, "旧タイルは空になる")
	got, newOccupied := si.CharacterAt(plane.Coord[consts.Tile]{X: 11, Y: 10})
	assert.True(t, newOccupied, "新タイルにキャラがいる")
	assert.Equal(t, player, got, "新タイルは移動したエンティティ")
}

func TestUpdateCharacterPositionInIndex_入れ替えは順序非依存(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	other := spawnCharacterAt(world, 12, 10)

	si := query.GetSpatialIndex(world)
	require.NotNil(t, si)

	pg := world.Components.GridElement.Get(player)
	mg := world.Components.GridElement.Get(other)
	pPos := pg.Coord
	mPos := mg.Coord
	require.NotEqual(t, pPos, mPos, "2体目は別タイルにいる")

	// 位置入れ替え：player を other タイルへ、other を player タイルへ（actor 先で更新）。
	// MoveCharacter が「from が自分自身のときだけ削除」するため、順序に関わらず最終状態が正しくなる
	query.UpdateCharacterPositionInIndex(world, player, pPos, mPos)
	query.UpdateCharacterPositionInIndex(world, other, mPos, pPos)

	gotAtMemberTile, ok1 := si.CharacterAt(mPos)
	assert.True(t, ok1, "元otherタイルは埋まっている")
	assert.Equal(t, player, gotAtMemberTile, "元otherタイルにplayerが入る")
	gotAtPlayerTile, ok2 := si.CharacterAt(pPos)
	assert.True(t, ok2, "元playerタイルは埋まっている")
	assert.Equal(t, other, gotAtPlayerTile, "元playerタイルにotherが入る")
}

func TestSpatialIndex_移動で再構築チャーンが起きない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)

	si := query.GetSpatialIndex(world)
	require.NotNil(t, si)
	buildsAfterInit := si.BuildCount
	require.Positive(t, buildsAfterInit, "初回アクセスで1回は構築される")

	// プレイヤーを数回移動する。増分更新されるべきで、再構築（チャーン）は起きない
	const steps = 5
	for range steps {
		grid := world.Components.GridElement.Get(player)
		dest := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: grid.X + 1, Y: grid.Y}}
		_, err := activity.Execute(activity.NewMoveActivity(dest), player, world)
		require.NoError(t, err)
	}

	assert.Equal(t, buildsAfterInit, si.BuildCount,
		"移動は増分更新され、空間インデックスの再構築チャーンを起こさない（旧実装なら移動数だけ増える）")

	// 位置もインデックスに正しく反映されている
	got, ok := si.CharacterAt(plane.Coord[consts.Tile]{X: 15, Y: 10})
	assert.True(t, ok, "移動後の位置がインデックスに反映されている")
	assert.Equal(t, player, got, "移動先タイルはプレイヤー")
}

func TestInvalidateSpatialIndex_全マップがクリアされる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)

	_ = spawnCharacterAt(world, 11, 10)

	si := query.GetSpatialIndex(world)
	require.NotNil(t, si)
	assert.True(t, si.Built)
	assert.NotNil(t, si.Characters)

	query.InvalidateSpatialIndex(world)

	si2 := query.GetSingleton[gc.SpatialIndex](world, world.Components.SpatialIndex)
	assert.False(t, si2.Built)
	assert.Nil(t, si2.Characters)
	assert.Nil(t, si2.Blocked)
	assert.Nil(t, si2.PlayerEntity)
}
