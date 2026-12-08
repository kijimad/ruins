package states

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/save"
	"github.com/kijimaD/ruins/internal/vrt"
	"github.com/stretchr/testify/require"
)

// TestGolden_Dungeon_Saving は続く作業が無く保存だけを待つ画面を固定する。新規開始の直後に当たり、右上にセーブ中とスピナーを出す
func TestGolden_Dungeon_Saving(t *testing.T) {
	t.Parallel()
	world := vrt.InitReplayWorld(t)
	st := &DungeonState{Depth: 1, DefinitionName: dungeon.DebugID, BuilderType: mapplanner.LayoutPlannerType("small_room")}
	sm, err := es.Init(st, world)
	require.NoError(t, err)
	for range 5 {
		require.NoError(t, sm.Update(world))
	}
	saveManager, err := save.NewSerializationManager(save.WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	st.saveJob = saveManager.SaveJob(world, "slot1")
	vrt.DrawFrame(consts.GameWidth, consts.GameHeight, func(screen *ebiten.Image) {
		require.NoError(t, sm.Draw(world, screen))
	}).AssertGolden(t, "TestGolden_Dungeon_Saving")
}
