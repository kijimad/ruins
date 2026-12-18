package systems

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewSchedule_段ごとの並び(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t, testutil.WithUI())
	updates, _, err := NewSchedule(world)
	require.NoError(t, err)

	names := func(pass w.Pass) []string {
		systems := updates.Systems(pass)
		got := make([]string, 0, len(systems))
		for _, s := range systems {
			got = append(got, s.String())
		}
		return got
	}
	assert.Equal(t, []string{
		"AnimationSystem", "TurnSystem", "DeadCleanupSystem", "DebugInvincibleSystem", "VisionSystem",
		"CameraSystem", "HUDRenderingSystem", "StatsChangedSystem", "WeightDirtySystem", "VisualEffectSystem",
	}, names(w.PassFrame))
	assert.Equal(t, []string{
		"AutoInteractionSystem", "WeatherSystem", "WetnessSystem", "TemperatureSystem", "PerishSystem",
		"HealthRegenSystem", "ConditionSystem", "CubeControlsSystem", "EnergyUseSystem", "EnemySpawnerSystem",
		"RaidSystem", "DeadCleanupSystem", "DebugInvincibleSystem", "AreaEntrySystem",
	}, names(w.PassTurnEnd))
	assert.Equal(t, []string{"StatsChangedSystem", "WeightDirtySystem"}, names(w.PassDerive))
	assert.Equal(t, []string{"VisionSystem", "CameraSystem"}, names(w.PassRefocus))
}

func TestNewSchedule_同じ実体を複数の段に並べる(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t, testutil.WithUI())
	updates, _, err := NewSchedule(world)
	require.NoError(t, err)

	frame := updates.Systems(w.PassFrame)
	refocus := updates.Systems(w.PassRefocus)
	assert.Same(t, frame[4], refocus[0], "視界は毎フレームと合わせ直しで同じ実体を回す")
	assert.Same(t, frame[5], refocus[1], "カメラも同じ実体")
}

func TestPassFrame_HUDは同じフレームで作り直した重さを描く(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t, testutil.WithUI())
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	world.Schedule, world.Drawing, err = NewSchedule(world)
	require.NoError(t, err)
	require.NoError(t, world.Schedule.Run(world, w.PassFrame))
	before := ExtractHUDData(world).GameInfo.PlayerWeight

	item, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	require.Positive(t, world.Components.Weight.Get(item).Milligram)
	require.Equal(t, before, ExtractHUDData(world).GameInfo.PlayerWeight, "派生を作り直す前は古い重さのまま")

	// Ebiten は1フレームの Update を終えてから Draw を呼び、HUD は Draw で値を引き直す
	require.NoError(t, world.Schedule.Run(world, w.PassFrame))
	assert.Equal(t, before+world.Components.Weight.Get(item).Milligram, ExtractHUDData(world).GameInfo.PlayerWeight)
}
