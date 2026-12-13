package states_test

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/mapplanner"
	gs "github.com/kijimaD/ruins/internal/states"
	"github.com/kijimaD/ruins/internal/vrt"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/require"
)

// TestGolden_ItemMarker はマーカーが実際のシーンでどう見えるかを固定する。数え方そのものは
// systems.TestItemMarkerTiles が固定するので、こちらは描画と見た目を受け持つ。
func TestGolden_ItemMarker(t *testing.T) {
	t.Parallel()
	world := vrt.InitReplayWorld(t)
	sm, err := es.Init(&gs.DungeonState{Depth: 1, DefinitionName: dungeon.DebugID, BuilderType: mapplanner.LayoutPlannerType("small_room")}, world)
	require.NoError(t, err)
	// プレイヤー生成と視界確定のため数フレーム回す
	for range 5 {
		require.NoError(t, sm.Update(world))
	}

	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	// 最初の松明をマッチで点けて、写す物を照らす
	for _, stack := range query.BackpackStacks(world, player) {
		if query.GetEntityID(stack.Rep, world) == "torch" {
			_, err := activity.Execute(activity.NewToggleActivity(stack.Rep), player, world)
			require.NoError(t, err)
		}
	}
	// 視界は灯りを持ち主へ写す前に回るので、写した灯りで見え方を計算し直すまで1フレーム進める
	require.NoError(t, sm.Update(world))
	pc := world.Components.GridElement.Get(player).Coord

	// プレイヤー右手の開けた床へ、距離2以内で視線方向に3ケースをずらして並べ、対比を一目で読めるようにする。
	// 異なる品種の重なり、同種スタック、中身入り収納の順。SpawnFieldItem の末尾引数は同じ升に生成する個数。
	_, err = lifecycle.SpawnFieldItem(world, "healing_potion", pc.X+2, pc.Y-1, 1)
	require.NoError(t, err)
	_, err = lifecycle.SpawnFieldItem(world, "bread", pc.X+2, pc.Y-1, 1)
	require.NoError(t, err)
	_, err = lifecycle.SpawnFieldItem(world, "healing_potion", pc.X+2, pc.Y, 2)
	require.NoError(t, err)
	closet, err := lifecycle.SpawnProp(world, "closet", pc.X+2, pc.Y+1)
	require.NoError(t, err)
	_, err = lifecycle.SpawnStorageItem(world, "healing_potion", 3, closet)
	require.NoError(t, err)
	// クローゼットは東の壁際にあるので、地図を作るときと同じく西を向かせる
	world.Components.Pose.Add(closet, &gc.Pose{Facing: consts.West, Anchor: gc.AnchorBack})

	// 視界の再計算のため1フレーム進めてから撮る
	require.NoError(t, sm.Update(world))
	vrt.DrawFrame(consts.GameWidth, consts.GameHeight, func(screen *ebiten.Image) {
		require.NoError(t, sm.Draw(world, screen))
	}).AssertGolden(t, "TestGolden_ItemMarker")
}
