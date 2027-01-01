package activity

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSleepConditions_CanSleep(t *testing.T) {
	t.Parallel()

	// ブロック条件は疲労・気温・安全・乗り物の外。寝具は妨げない
	base := SleepConditions{
		Sleepy:        true,
		TemperatureOK: true,
		AreaSafe:      true,
		OffVehicle:    true,
	}

	t.Run("疲労し適温で安全なら眠れる", func(t *testing.T) {
		t.Parallel()
		assert.False(t, base.TooTired())
		assert.True(t, base.CanSleep())
	})

	t.Run("疲労が眠れる段階に無いと眠れない", func(t *testing.T) {
		t.Parallel()
		sc := base
		sc.Sleepy = false
		assert.True(t, sc.TooTired())
		assert.False(t, sc.CanSleep())
	})

	t.Run("気温が範囲外だと眠れない", func(t *testing.T) {
		t.Parallel()
		sc := base
		sc.TemperatureOK = false
		assert.False(t, sc.CanSleep())
	})

	t.Run("敵が近いと眠れない", func(t *testing.T) {
		t.Parallel()
		sc := base
		sc.AreaSafe = false
		assert.False(t, sc.CanSleep())
	})
	t.Run("乗り物の上だと眠れない", func(t *testing.T) {
		t.Parallel()
		sc := base
		sc.OffVehicle = false
		assert.False(t, sc.CanSleep())
	})
}

func TestEvaluateSleepConditions_疲労と安全を反映する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	// 過労へ追い込む。Current を上限にして GetLevel が Exhausted を返すようにする
	world.Components.Fatigue.Add(actor, &gc.Fatigue{Current: 2000, Max: 2000})

	sc := EvaluateSleepConditions(world, actor)

	assert.True(t, sc.Sleepy, "過労は眠れる段階")
	assert.False(t, sc.TooTired(), "過労は眠れる")
	assert.True(t, sc.AreaSafe, "敵が居なければ安全")
}

func TestEvaluateSleepConditions_乗り物の車体の上では眠れない(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		at   plane.Coord[consts.Tile]
		want bool
	}{
		{"車体のマスでは眠れない", plane.Coord[consts.Tile]{X: 10, Y: 11}, false},
		{"車体の隣なら妨げない", plane.Coord[consts.Tile]{X: 11, Y: 11}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			actor, err := lifecycle.SpawnPlayer(world, tt.at, "ash")
			require.NoError(t, err)
			_, err = lifecycle.SpawnVehicle(world, "bicycle", plane.Coord[consts.Tile]{X: 10, Y: 10})
			require.NoError(t, err)

			assert.Equal(t, tt.want, EvaluateSleepConditions(world, actor).OffVehicle)
		})
	}
}
