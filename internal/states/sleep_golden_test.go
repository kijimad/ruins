package states_test

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/activity"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/mapplanner"
	gs "github.com/kijimaD/ruins/internal/states"
	"github.com/kijimaD/ruins/internal/vrt"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/require"
)

// TestGolden_Sleeping は眠っているあいだの画面を固定する。眠っていることと、疲労が抜けた割合をバーで出す
func TestGolden_Sleeping(t *testing.T) {
	t.Parallel()
	world := vrt.InitReplayWorld(t)
	sm, err := es.Init(&gs.DungeonState{NewFloor: &dungeon.Floor{Name: dungeon.DebugID, Depth: 1, Planner: mapplanner.LayoutPlannerType("small_room")}}, world)
	require.NoError(t, err)
	for range 5 {
		require.NoError(t, sm.Update(world))
	}
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	f := world.Components.Fatigue.Get(player)
	f.Current = f.Max * 3 / 4
	require.NoError(t, query.SetActivity(world, player, activity.NewSleepActivity()))
	vrt.DrawFrame(consts.GameWidth, consts.GameHeight, func(screen *ebiten.Image) {
		require.NoError(t, sm.Draw(world, screen))
	}).AssertGolden(t, "TestGolden_Sleeping")
}
