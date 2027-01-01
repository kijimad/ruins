package query

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
)

func TestDangerLevel(t *testing.T) {
	t.Parallel()

	t.Run("1日目は最小の1", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, consts.Danger(1), DangerLevelForDay(1))
	})

	t.Run("dangerDaysPerLevel-1日目はまだ1段目", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, consts.Danger(1), DangerLevelForDay(dangerDaysPerLevel-1))
	})

	t.Run("dangerDaysPerLevel日目で1段上がる", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, consts.Danger(2), DangerLevelForDay(dangerDaysPerLevel))
	})

	t.Run("dangerDaysPerLevelの3倍の日目で3段上がる", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, consts.Danger(4), DangerLevelForDay(dangerDaysPerLevel*3))
	})
}

func TestDangerLevelAt_worldのゲーム内時間から危険度を求める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	assert.Equal(t, consts.Danger(1), DangerLevelAt(world), "初期状態は1日目で危険度1")

	GetGameTime(world).TotalTurns = gc.StartTurnAt(3, gc.TimeDawn)
	assert.Equal(t, consts.Danger(2), DangerLevelAt(world), "3日目は危険度2")
}
