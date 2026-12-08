package states

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/activity"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/vrt"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/require"
)

// TestGolden_Sleeping_Saving は眠りを始めて保存を待つフレームの画面を固定する。眠っている表示に代えてセーブ中と出す
func TestGolden_Sleeping_Saving(t *testing.T) {
	t.Parallel()
	world := vrt.InitReplayWorld(t)
	st := &DungeonState{Depth: 1, DefinitionName: dungeon.DebugID, BuilderType: mapplanner.LayoutPlannerType("small_room")}
	sm, err := es.Init(st, world)
	require.NoError(t, err)
	for range 5 {
		require.NoError(t, sm.Update(world))
	}
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	require.NoError(t, query.SetActivity(world, player, activity.NewSleepActivity()))
	st.pendingSave = true
	vrt.DrawFrame(consts.GameWidth, consts.GameHeight, func(screen *ebiten.Image) {
		require.NoError(t, sm.Draw(world, screen))
	}).AssertGolden(t, "TestGolden_Sleeping_Saving")
}
