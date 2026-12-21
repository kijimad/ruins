package activity

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSleepBehavior_Validate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		setup   func(t *testing.T, world w.World, player ecs.Entity)
		wantMsg i18n.Msgid
	}{
		{name: "疲れていなければ疲労を理由に断る", setup: func(_ *testing.T, world w.World, player ecs.Entity) {
			makeSleepableWarm(world)
			world.Components.Fatigue.Get(player).Current = 0
		}, wantMsg: "Not tired enough to sleep."},
		{name: "寒すぎれば気温を理由に断る", setup: func(_ *testing.T, world w.World, _ ecs.Entity) {
			query.GetGameTime(world).TotalTurns = 0
			query.EnsureStageField(world, query.GetDungeon(world).CurrentStage).BaseTemp = -60
		}, wantMsg: "Too cold or hot to sleep."},
		{name: "寒くて疲れてもいなければ疲労を先に理由にする", setup: func(_ *testing.T, world w.World, player ecs.Entity) {
			query.GetGameTime(world).TotalTurns = 0
			query.EnsureStageField(world, query.GetDungeon(world).CurrentStage).BaseTemp = -60
			world.Components.Fatigue.Get(player).Current = 0
		}, wantMsg: "Not tired enough to sleep."},
		{name: "敵が近ければ安全を理由に断る", setup: func(t *testing.T, world w.World, _ ecs.Entity) {
			t.Helper()
			makeSleepableWarm(world)
			_, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, "fireball")
			require.NoError(t, err)
		}, wantMsg: "Cannot sleep because enemies are nearby."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
			require.NoError(t, err)
			world.Components.Fatigue.Get(player).Current = 1200
			tt.setup(t, world, player)

			err = (&SleepBehavior{}).Validate(NewSleepActivity(), player, world)
			var userErr *UserError
			require.ErrorAs(t, err, &userErr, "理由は UserError で返す")
			assert.Equal(t, query.T(world, tt.wantMsg), userErr.Msg)
		})
	}
}

func TestSleepBehavior_Validate_疲れていて適温で安全なら眠れる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	world.Components.Fatigue.Get(player).Current = 1200
	makeSleepableWarm(world)

	assert.NoError(t, (&SleepBehavior{}).Validate(NewSleepActivity(), player, world))
}

func TestRestedRatio(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		fatigue *gc.Fatigue
		want    float64
	}{
		{name: "疲労を持たない者は0", fatigue: nil, want: 0},
		{name: "上限が0なら疲労が無いものとして1", fatigue: &gc.Fatigue{Current: 0, Max: 0}, want: 1},
		{name: "疲労が無ければ1", fatigue: &gc.Fatigue{Current: 0, Max: 2000}, want: 1},
		{name: "疲労が上限の4分の1なら0.75", fatigue: &gc.Fatigue{Current: 500, Max: 2000}, want: 0.75},
		{name: "疲労が上限に達していれば0", fatigue: &gc.Fatigue{Current: 2000, Max: 2000}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			actor := world.ECS.NewEntity()
			if tt.fatigue != nil {
				world.Components.Fatigue.Add(actor, tt.fatigue)
			}
			assert.InDelta(t, tt.want, restedRatio(actor, world), 1e-9)
		})
	}
}
