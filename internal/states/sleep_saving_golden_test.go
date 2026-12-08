package states

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/activity"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/save"
	"github.com/kijimaD/ruins/internal/vrt"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/require"
)

// TestGolden_Sleeping_Saving は眠りに入って保存を進めているあいだの画面を固定する。中央に眠りのバーを、右上にセーブ中とスピナーを分けて出す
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
	f := world.Components.Fatigue.Get(player)
	f.Current = f.Max * 3 / 4
	require.NoError(t, query.SetActivity(world, player, activity.NewSleepActivity()))
	saveManager, err := save.NewSerializationManager(save.WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	st.saveJob = saveManager.SaveJob(world, "slot1")
	vrt.DrawFrame(consts.GameWidth, consts.GameHeight, func(screen *ebiten.Image) {
		require.NoError(t, sm.Draw(world, screen))
	}).AssertGolden(t, "TestGolden_Sleeping_Saving")
}
