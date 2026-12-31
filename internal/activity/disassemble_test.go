package activity

import (
	"testing"

	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/rawschema"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func itemCount(t *testing.T, world w.World, owner ecs.Entity, id string) int {
	t.Helper()
	e, ok := query.FindStackInInventory(world, owner, rawschema.ItemId(id))
	if !ok {
		return 0
	}
	return query.GetEntityCount(world, e)
}

func TestDisassembleBehavior_重さ1kgごとに1ターンかけて材質の素材に戻す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	hammer, err := lifecycle.SpawnBackpackItem(world, "hammer", 1)
	require.NoError(t, err)
	before := itemCount(t, world, player, "scrap_iron")

	b := &DisassembleBehavior{}
	comp := NewDisassembleActivity(hammer, world)
	assert.Equal(t, 4, comp.Progress.Max)
	require.NoError(t, b.Validate(comp, player, world))
	require.NoError(t, b.Start(comp, player, world))
	for range comp.Progress.Max {
		require.NoError(t, b.DoTurn(comp, player, world))
	}
	assert.Equal(t, gc.ActivityStateCompleted, comp.State)
	require.NoError(t, b.Finish(comp, player, world))

	assert.False(t, world.ECS.Alive(hammer))
	assert.Equal(t, before+4, itemCount(t, world, player, "scrap_iron"))
}

func TestDisassembleBehavior_Validate(t *testing.T) {
	t.Parallel()

	t.Run("戻し先の素材そのものは分解できない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		scrap, err := lifecycle.SpawnBackpackItem(world, "scrap_iron", 1)
		require.NoError(t, err)

		var ue *UserError
		require.ErrorAs(t, (&DisassembleBehavior{}).Validate(NewDisassembleActivity(scrap, world), player, world), &ue)
		assert.Equal(t, query.T(world, "this item cannot be disassembled"), ue.Msg)
	})

	t.Run("所持品に無いアイテムは分解できない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		onField, err := lifecycle.SpawnFieldItem(world, "hammer", 11, 10, 1)
		require.NoError(t, err)

		var ue *UserError
		require.ErrorAs(t, (&DisassembleBehavior{}).Validate(NewDisassembleActivity(onField, world), player, world), &ue)
		assert.Equal(t, query.T(world, "the item is not in your inventory"), ue.Msg)
	})
}

func TestDisassembleBehavior_DoTurn_途中でアイテムが無くなると中断する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	hammer, err := lifecycle.SpawnBackpackItem(world, "hammer", 1)
	require.NoError(t, err)

	b := &DisassembleBehavior{}
	comp := NewDisassembleActivity(hammer, world)
	require.NoError(t, b.Validate(comp, player, world))
	require.NoError(t, b.Start(comp, player, world))
	require.NoError(t, b.DoTurn(comp, player, world))
	require.NoError(t, lifecycle.ChangeItemCount(world, hammer, -1))
	require.NoError(t, b.DoTurn(comp, player, world))

	assert.Equal(t, gc.ActivityStateCanceled, comp.State)
}

func TestDisassembleBehavior_DoTurn_途中で敵が近づくと中断する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	hammer, err := lifecycle.SpawnBackpackItem(world, "hammer", 1)
	require.NoError(t, err)

	b := &DisassembleBehavior{}
	comp := NewDisassembleActivity(hammer, world)
	require.NoError(t, b.Validate(comp, player, world))
	require.NoError(t, b.Start(comp, player, world))
	require.NoError(t, b.DoTurn(comp, player, world))
	require.Equal(t, gc.ActivityStateRunning, comp.State)

	_, err = lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 10, Y: 11}, "fireball")
	require.NoError(t, err)
	require.NoError(t, b.DoTurn(comp, player, world))

	assert.Equal(t, gc.ActivityStateCanceled, comp.State)
	assert.Equal(t, i18n.Msgid("disassembly interrupted because enemies are nearby"), comp.CancelReason)
	assert.True(t, world.ECS.Alive(hammer))
}

func TestDisassembleBehavior_Canceled(t *testing.T) {
	t.Parallel()

	t.Run("対象が残っていれば名前を出す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		hammer, err := lifecycle.SpawnBackpackItem(world, "hammer", 1)
		require.NoError(t, err)

		require.NoError(t, (&DisassembleBehavior{}).Canceled(NewDisassembleActivity(hammer, world), player, world))

		assert.Equal(t, []string{query.T(world, "interrupted disassembling %s", query.GetEntityName(hammer, world))}, query.GetGameLog(world).GetRecent(1))
	})

	t.Run("対象が消えていれば名前を出さない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		hammer, err := lifecycle.SpawnBackpackItem(world, "hammer", 1)
		require.NoError(t, err)
		comp := NewDisassembleActivity(hammer, world)
		require.NoError(t, lifecycle.ChangeItemCount(world, hammer, -1))

		require.NoError(t, (&DisassembleBehavior{}).Canceled(comp, player, world))

		assert.Equal(t, []string{query.T(world, "interrupted disassembling")}, query.GetGameLog(world).GetRecent(1))
	})
}

func TestDisassembleBehavior_Paramsの型が違うとエラー(t *testing.T) {
	t.Parallel()
	b := &DisassembleBehavior{}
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
			comp := &gc.Activity{BehaviorName: gc.BehaviorDisassemble}

			assert.ErrorIs(t, tc.call(comp, player, world), ErrParamsTypeMismatch)
		})
	}
}

func TestDisassembleBehavior_Validate_敵が近いと分解できない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	hammer, err := lifecycle.SpawnBackpackItem(world, "hammer", 1)
	require.NoError(t, err)
	_, err = lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 11, Y: 11}, "fireball")
	require.NoError(t, err)

	var ue *UserError
	require.ErrorAs(t, (&DisassembleBehavior{}).Validate(NewDisassembleActivity(hammer, world), player, world), &ue)
	assert.Equal(t, query.T(world, "cannot disassemble because enemies are nearby"), ue.Msg)
}

func TestDisassembleBehavior_Start_分解を始めたことをログに出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	hammer, err := lifecycle.SpawnBackpackItem(world, "hammer", 1)
	require.NoError(t, err)

	require.NoError(t, (&DisassembleBehavior{}).Start(NewDisassembleActivity(hammer, world), player, world))

	assert.Equal(t, []string{query.T(world, "started disassembling %s", query.GetEntityName(hammer, world))}, query.GetGameLog(world).GetRecent(1))
}

func TestDisassembleBehavior_Finish_戻した素材と数をログに出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	hammer, err := lifecycle.SpawnBackpackItem(world, "hammer", 1)
	require.NoError(t, err)
	id, count, ok := query.ItemDisassemblyYield(world, hammer)
	require.True(t, ok)
	before := itemCount(t, world, player, string(id))

	require.NoError(t, (&DisassembleBehavior{}).Finish(NewDisassembleActivity(hammer, world), player, world))

	material, ok := query.FindStackInInventory(world, player, id)
	require.True(t, ok)
	assert.Equal(t, before+count, itemCount(t, world, player, string(id)))
	assert.Equal(t, []string{query.T(world, "disassembled into %s x%d", query.GetEntityName(material, world), count)}, query.GetGameLog(world).GetRecent(1))
}

func TestDisassembleBehavior_Finish_所持品に無い物は消さず素材も出さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	hammer, err := lifecycle.SpawnBackpackItem(world, "hammer", 1)
	require.NoError(t, err)
	comp := NewDisassembleActivity(hammer, world)
	lifecycle.MoveToField(world, hammer, &player)
	require.False(t, world.Components.LocationInBackpack.Has(hammer))
	id, _, ok := query.ItemDisassemblyYield(world, hammer)
	require.True(t, ok)
	before := itemCount(t, world, player, string(id))

	require.NoError(t, (&DisassembleBehavior{}).Finish(comp, player, world))

	assert.True(t, world.ECS.Alive(hammer))
	assert.Equal(t, before, itemCount(t, world, player, string(id)))
}

func TestDisassembleBehavior_Finish_ほかの者の所持品にある物は消さず素材も出さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 20, Y: 20}, "fireball")
	require.NoError(t, err)
	hammer, err := lifecycle.SpawnItemInBackpack(world, "hammer", 1, enemy)
	require.NoError(t, err)
	require.True(t, world.Components.LocationInBackpack.Has(hammer))
	require.Equal(t, enemy, world.Components.LocationInBackpack.Get(hammer).Owner)
	id, _, ok := query.ItemDisassemblyYield(world, hammer)
	require.True(t, ok)
	before := itemCount(t, world, player, string(id))

	require.NoError(t, (&DisassembleBehavior{}).Finish(NewDisassembleActivity(hammer, world), player, world))

	assert.True(t, world.ECS.Alive(hammer))
	assert.Equal(t, before, itemCount(t, world, player, string(id)))
}

func TestDisassembleBehavior_Finish_分解できない物は消さず素材も出さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	scrap, err := lifecycle.SpawnBackpackItem(world, "scrap_iron", 1)
	require.NoError(t, err)
	_, _, ok := query.ItemDisassemblyYield(world, scrap)
	require.False(t, ok)
	before := itemCount(t, world, player, "scrap_iron")

	require.NoError(t, (&DisassembleBehavior{}).Finish(NewDisassembleActivity(scrap, world), player, world))

	assert.True(t, world.ECS.Alive(scrap))
	assert.Equal(t, before, itemCount(t, world, player, "scrap_iron"))
}

func TestDisassembleBehavior_Canceled_Paramsの型が違っても既定の文言で中断を伝える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	comp := &gc.Activity{BehaviorName: gc.BehaviorDisassemble}

	require.NoError(t, (&DisassembleBehavior{}).Canceled(comp, player, world))

	assert.Equal(t, []string{query.T(world, "interrupted disassembling")}, query.GetGameLog(world).GetRecent(1))
}

func TestDisassembleBehavior_Canceled_プレイヤー以外の中断はログに出さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "fireball")
	require.NoError(t, err)
	hammer, err := lifecycle.SpawnItemInBackpack(world, "hammer", 1, enemy)
	require.NoError(t, err)
	before := query.GetGameLog(world).Version()

	require.NoError(t, (&DisassembleBehavior{}).Canceled(NewDisassembleActivity(hammer, world), enemy, world))

	assert.Equal(t, before, query.GetGameLog(world).Version())
}
