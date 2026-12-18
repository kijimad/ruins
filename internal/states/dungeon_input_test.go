package states

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDungeonState_DoAction_拾得は継続アクティビティ中に中断しない は ActionPickup が
// ターンと継続アクティビティのゲートを通ることを固定する。拾得はターンを消費しうる実ゲーム
// アクションなので、継続アクティビティ中は HasActivity で塞がれ、既存アクティビティを
// 中断してはいけない
func TestDungeonState_DoAction_拾得は継続アクティビティ中に中断しない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	query.GetTurnState(world).Phase = gc.TurnPhasePlayer

	// 読書や休息に相当する継続アクティビティを実行中にする
	world.Components.Activity.Add(player, &gc.Activity{BehaviorName: gc.BehaviorRest, State: gc.ActivityStateRunning})
	require.True(t, query.CanPlayerAct(world), "前提: プレイヤーは行動可能なターン")
	require.True(t, query.HasActivity(world, player), "前提: 継続アクティビティ中")

	st := &DungeonState{}
	tr, err := st.DoAction(world, ActionPickup)
	require.NoError(t, err)

	assert.Equal(t, es.TransNone, tr.Type)
	assert.True(t, query.HasActivity(world, player), "拾得は継続アクティビティを中断しない")
}

func TestDungeonState_DoAction_ShiftGは品物が1つでも拾うメニューを開く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	query.GetTurnState(world).Phase = gc.TurnPhasePlayer
	_, err = lifecycle.SpawnFieldItem(world, "healing_potion", 5, 5, 3)
	require.NoError(t, err)
	st := &DungeonState{}

	tr, err := st.DoAction(world, ActionPickupMenu)
	require.NoError(t, err)

	assert.Equal(t, es.TransPush, tr.Type, "すぐ拾わずにメニューを開く")
	assert.Len(t, query.PickablesAt(world, plane.Coord[consts.Tile]{X: 5, Y: 5}), 3, "まだ拾わない")
}

func TestDungeonState_DoAction_数字キーで手持ち欄を選び装備中の武器名を出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	bat, err := lifecycle.SpawnBackpackItem(world, "nail_bat", 1)
	require.NoError(t, err)
	lifecycle.MoveToEquip(world, bat, player, gc.SlotHand1)
	st := &DungeonState{}

	_, err = st.DoAction(world, ActionSwitchHandSlot2)
	require.NoError(t, err)
	assert.Equal(t, gc.SlotHand2, query.GetHandSelection(world).Slot)
	assert.Equal(t, []string{}, query.GetGameLog(world).GetHistory(), "空きスロットでは何も出さない")

	_, err = st.DoAction(world, ActionSwitchHandSlot1)
	require.NoError(t, err)
	assert.Equal(t, gc.SlotHand1, query.GetHandSelection(world).Slot)
	assert.Equal(t, []string{"Readied Nail Bat."}, query.GetGameLog(world).GetHistory(), "装備した釘バットを構える")
}

func TestDungeonState_sleepConfirmChoices_オートセーブを切っていれば眠ったあと元の画面へ戻る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Resources.Config.SaveLoadEnabled = true
	world.Resources.Config.DisableAutoSave = true
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	f := world.Components.Fatigue.Get(player)
	f.Current = f.Max * 3 / 4
	query.GetGameTime(world).TotalTurns = 0
	query.EnsureStageField(world, query.GetDungeon(world).CurrentStage).BaseTemp = 10

	_, choices := (&DungeonState{}).sleepConfirmChoices(world)
	trans, err := choices[0].Run(world)
	require.NoError(t, err)
	assert.Equal(t, es.Transition[w.World]{Type: es.TransPop}, trans)
	assert.True(t, world.Components.Sleeping.Has(player))
}
