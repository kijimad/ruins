package systems

import (
	"testing"

	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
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
