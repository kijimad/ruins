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

func TestSearchBehavior_容量10kgごとに1ターンかけて探し終えると収納を開く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	crate, err := lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
	require.NoError(t, err)
	require.False(t, world.Components.Searched.Has(crate), "前提: 生成した収納はまだ探していない")

	b := &SearchBehavior{}
	comp := NewSearchActivity(crate, world)
	assert.Equal(t, 2, comp.Progress.Max, "20kg の木箱は2ターン")
	require.NoError(t, b.Validate(comp, player, world))
	require.NoError(t, b.Start(comp, player, world))
	for range comp.Progress.Max {
		require.NoError(t, b.DoTurn(comp, player, world))
	}
	assert.Equal(t, gc.ActivityStateCompleted, comp.State)
	require.NoError(t, b.Finish(comp, player, world))

	assert.True(t, world.Components.Searched.Has(crate))
	req := lifecycle.ConsumeStateChange(world)
	require.NotNil(t, req)
	assert.Equal(t, gc.OpenStorage{StorageEntity: crate}, req.Payload)
}

func TestSearchBehavior_Validate_探し終えた収納は探せない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	crate, err := lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
	require.NoError(t, err)
	world.Components.Searched.Add(crate, &gc.Searched{})

	var ue *UserError
	require.ErrorAs(t, (&SearchBehavior{}).Validate(NewSearchActivity(crate, world), player, world), &ue)
}

func TestSearchBehavior_Validate_収納でない対象は探せない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	chair, err := lifecycle.SpawnProp(world, "chair", 10, 9)
	require.NoError(t, err)

	var ue *UserError
	require.ErrorAs(t, (&SearchBehavior{}).Validate(NewSearchActivity(chair, world), player, world), &ue)
	assert.Equal(t, "there is nothing to search", ue.Msg)
}

func TestExecuteInteraction_まだ探していない収納は探すアクティビティを始める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	crate, err := lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
	require.NoError(t, err)

	result, err := ExecuteInteraction(player, crate, gc.InteractionStorage, world)
	require.NoError(t, err)

	assert.Equal(t, gc.BehaviorSearch, result.ActivityName)
	assert.Nil(t, lifecycle.ConsumeStateChange(world), "探し終えるまで収納画面は開かない")
	assert.False(t, world.Components.Searched.Has(crate))
}

func TestSearchBehavior_Validate_敵が近いと探せない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	crate, err := lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
	require.NoError(t, err)
	_, err = lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, "fireball")
	require.NoError(t, err)

	var ue *UserError
	require.ErrorAs(t, (&SearchBehavior{}).Validate(NewSearchActivity(crate, world), player, world), &ue)
	assert.Equal(t, "cannot search because enemies are nearby", ue.Msg)
}

func TestSearchBehavior_DoTurn_敵が近づくと中断し収納はまだ探していないまま残る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	crate, err := lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
	require.NoError(t, err)

	b := &SearchBehavior{}
	comp := NewSearchActivity(crate, world)
	require.NoError(t, b.Validate(comp, player, world))
	require.NoError(t, b.Start(comp, player, world))
	_, err = lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, "fireball")
	require.NoError(t, err)
	require.NoError(t, b.DoTurn(comp, player, world))

	assert.Equal(t, gc.ActivityStateCanceled, comp.State)
	assert.Equal(t, i18n.Msgid("searching interrupted because enemies are nearby"), comp.CancelReason)
	assert.False(t, world.Components.Searched.Has(crate), "中断すると探し直しになる")
}

func TestSearchBehavior_DoTurn_収納が消えると中断する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	crate, err := lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
	require.NoError(t, err)

	b := &SearchBehavior{}
	comp := NewSearchActivity(crate, world)
	world.ECS.RemoveEntity(crate)
	require.NoError(t, b.DoTurn(comp, player, world))

	assert.Equal(t, gc.ActivityStateCanceled, comp.State)
	assert.Equal(t, i18n.Msgid("interrupted because the container is gone"), comp.CancelReason)
}

func TestSearchBehavior_Canceled(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		remove bool
		want   string
	}{
		{"収納が残れば名前を出す", false, "interrupted searching Wooden Crate"},
		{"収納が消えていれば名前を出さない", true, "interrupted searching"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
			require.NoError(t, err)
			crate, err := lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
			require.NoError(t, err)
			comp := NewSearchActivity(crate, world)
			if tc.remove {
				world.ECS.RemoveEntity(crate)
			}

			require.NoError(t, (&SearchBehavior{}).Canceled(comp, player, world))
			assert.Equal(t, []string{tc.want}, query.GetGameLog(world).GetRecent(1))
		})
	}
}

func TestExecuteInteraction_1ターンで探し終える収納はその場で開く要求を出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	crate, err := lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
	require.NoError(t, err)
	world.Components.StorageCapacity.Get(crate).Max = 5 * consts.MilligramPerKg

	result, err := ExecuteInteraction(player, crate, gc.InteractionStorage, world)
	require.NoError(t, err)

	assert.Equal(t, gc.ActivityStateCompleted, result.State)
	assert.True(t, world.Components.Searched.Has(crate))
	req := lifecycle.ConsumeStateChange(world)
	require.NotNil(t, req)
	assert.Equal(t, gc.OpenStorage{StorageEntity: crate}, req.Payload)
}

func TestExecuteInteraction_複数ターンかけて探し終えると開く要求を出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	crate, err := lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
	require.NoError(t, err)

	result, err := ExecuteInteraction(player, crate, gc.InteractionStorage, world)
	require.NoError(t, err)
	require.Equal(t, gc.ActivityStateRunning, result.State, "20kg の木箱は1ターンで終わらない")
	require.Nil(t, lifecycle.ConsumeStateChange(world))

	require.NoError(t, ProcessContinuousActivities(world))

	assert.True(t, world.Components.Searched.Has(crate))
	req := lifecycle.ConsumeStateChange(world)
	require.NotNil(t, req)
	assert.Equal(t, gc.OpenStorage{StorageEntity: crate}, req.Payload)
}

func TestSearchBehavior_Paramsの型が違うとエラー(t *testing.T) {
	t.Parallel()
	b := &SearchBehavior{}
	for _, tc := range []struct {
		name string
		call func(*gc.Activity, ecs.Entity, w.World) error
	}{
		{"Validate", b.Validate},
		{"Start", b.Start},
		{"DoTurn", b.DoTurn},
		{"Finish", b.Finish},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
			require.NoError(t, err)
			comp := &gc.Activity{BehaviorName: gc.BehaviorSearch}

			assert.ErrorIs(t, tc.call(comp, player, world), ErrParamsTypeMismatch)
		})
	}
}

func TestSearchBehavior_Finish_収納が消えていれば画面を開く要求を出さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	crate, err := lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
	require.NoError(t, err)
	comp := NewSearchActivity(crate, world)
	world.ECS.RemoveEntity(crate)

	require.NoError(t, (&SearchBehavior{}).Finish(comp, player, world))

	assert.Nil(t, lifecycle.ConsumeStateChange(world))
}

func TestSearchBehavior_Canceled_Paramsの型が違っても既定の文言で中断を伝える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	comp := &gc.Activity{BehaviorName: gc.BehaviorSearch}

	require.NoError(t, (&SearchBehavior{}).Canceled(comp, player, world))

	assert.Equal(t, []string{query.T(world, "interrupted searching")}, query.GetGameLog(world).GetRecent(1))
}

func TestSearchBehavior_Canceled_プレイヤー以外の中断はログに出さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "fireball")
	require.NoError(t, err)
	crate, err := lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
	require.NoError(t, err)
	before := query.GetGameLog(world).Version()

	require.NoError(t, (&SearchBehavior{}).Canceled(NewSearchActivity(crate, world), enemy, world))

	assert.Equal(t, before, query.GetGameLog(world).Version())
}
