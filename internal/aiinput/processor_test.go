package aiinput

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStateMachine_Hostile(t *testing.T) {
	t.Parallel()

	rp := newSoloPlanner(newTestRNG())

	solo := &gc.SoloAI{
		CombatDefault:         rawschema.Attack,
		CombatCurrent:         rawschema.Attack,
		SubState:              gc.AIStateWaiting,
		StartSubStateTurn:     1,
		DurationSubStateTurns: 2,
	}

	// 1ターン目：まだ待機継続
	rp.updateState(solo, false, 2)
	assert.Equal(t, gc.AIStateWaiting, solo.SubState, "1ターン経過時は待機継続")

	// 3ターン目：待機時間終了で移動状態へ
	rp.updateState(solo, false, 3)
	assert.Equal(t, gc.AIStateDriving, solo.SubState, "待機時間終了で移動状態へ遷移")

	// プレイヤー発見で追跡状態へ
	rp.updateState(solo, true, 4)
	assert.Equal(t, gc.AIStateChasing, solo.SubState, "Hostileはプレイヤー発見で追跡状態へ遷移")
}

func TestStateMachine_Neutral(t *testing.T) {
	t.Parallel()

	rp := newSoloPlanner(newTestRNG())

	solo := &gc.SoloAI{
		CombatDefault:         rawschema.Ignore,
		CombatCurrent:         rawschema.Ignore,
		SubState:              gc.AIStateWaiting,
		StartSubStateTurn:     1,
		DurationSubStateTurns: 2,
	}

	// プレイヤーを発見しても追跡しない
	rp.updateState(solo, true, 2)
	assert.Equal(t, gc.AIStateWaiting, solo.SubState, "Neutralはプレイヤーを見ても追跡しない")
}

func TestStateMachine_Cowardly(t *testing.T) {
	t.Parallel()

	rp := newSoloPlanner(newTestRNG())

	solo := &gc.SoloAI{
		CombatDefault:         rawschema.Evade,
		CombatCurrent:         rawschema.Evade,
		SubState:              gc.AIStateDriving,
		StartSubStateTurn:     1,
		DurationSubStateTurns: 5,
	}

	// プレイヤー発見で逃亡状態へ
	rp.updateState(solo, true, 2)
	assert.Equal(t, gc.AIStateFleeing, solo.SubState, "Cowardlyはプレイヤー発見で逃亡状態へ遷移")
}

func TestStateMachine_Fleeing_Recovery(t *testing.T) {
	t.Parallel()

	rp := newSoloPlanner(newTestRNG())

	solo := &gc.SoloAI{
		CombatDefault:         rawschema.Evade,
		CombatCurrent:         rawschema.Evade,
		SubState:              gc.AIStateFleeing,
		StartSubStateTurn:     1,
		DurationSubStateTurns: 3,
	}

	// 逃亡中にプレイヤーが見えている間は逃亡継続
	rp.updateState(solo, true, 2)
	assert.Equal(t, gc.AIStateFleeing, solo.SubState, "プレイヤーが見えている間は逃亡継続")

	// プレイヤーを見失い、逃亡時間終了でデフォルトに復帰
	solo.StartSubStateTurn = 1
	rp.updateState(solo, false, 5)
	assert.Equal(t, gc.AIStateDriving, solo.SubState, "プレイヤーを見失い逃亡時間終了で移動へ")
	assert.Equal(t, rawschema.Evade, solo.CombatCurrent, "デフォルト態度に復帰")
}

func TestStateMachine_NeutralToHostile_StartChasing(t *testing.T) {
	t.Parallel()

	rp := newSoloPlanner(newTestRNG())

	solo := &gc.SoloAI{
		CombatDefault:         rawschema.Ignore,
		CombatCurrent:         rawschema.Ignore,
		SubState:              gc.AIStateDriving,
		StartSubStateTurn:     1,
		DurationSubStateTurns: 5,
	}

	// Neutralはプレイヤーを見ても追跡しない
	rp.updateState(solo, true, 2)
	assert.Equal(t, gc.AIStateDriving, solo.SubState, "Neutralは追跡しない")

	// 被ダメージでCombatCurrentがCombatAttackに変化した（ReactToHostile相当）
	solo.CombatCurrent = rawschema.Attack

	// 次のターンでプレイヤーを見たら追跡を開始する
	rp.updateState(solo, true, 3)
	assert.Equal(t, gc.AIStateChasing, solo.SubState, "Hostile化後はプレイヤー発見で追跡開始")
}

func TestStateMachine_CowardlyToFleeing_StartFleeing(t *testing.T) {
	t.Parallel()

	rp := newSoloPlanner(newTestRNG())

	solo := &gc.SoloAI{
		CombatDefault:         rawschema.Evade,
		CombatCurrent:         rawschema.Evade,
		SubState:              gc.AIStateWaiting,
		StartSubStateTurn:     1,
		DurationSubStateTurns: 5,
	}

	rp.updateState(solo, false, 2)
	assert.Equal(t, gc.AIStateWaiting, solo.SubState, "プレイヤーが見えてなければまだ待機")

	rp.updateState(solo, true, 3)
	assert.Equal(t, gc.AIStateFleeing, solo.SubState, "CombatEvadeはプレイヤー発見で逃亡開始")
}

func TestVisionSystem(t *testing.T) {
	t.Parallel()

	vs := NewVisionSystem()
	assert.NotNil(t, vs, "VisionSystemが作成できること")
}

func TestProcessor(t *testing.T) {
	t.Parallel()

	processor := NewProcessor(newTestRNG())
	assert.NotNil(t, processor, "Processorが作成できること")
	assert.NotNil(t, processor.planner)
}

// containsEntity はスライスにエンティティが含まれるかを返す（テスト用）
func containsEntity(list []ecs.Entity, e ecs.Entity) bool {
	return slices.Contains(list, e)
}

func TestProcessAll_継続行動中のアクターには新しい行動を立てない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	npc, err := lifecycle.SpawnNeutralNPC(world, plane.Coord[consts.Tile]{X: 8, Y: 5}, "merchant")
	require.NoError(t, err)
	require.True(t, world.Components.SoloAI.Has(npc), "AI の手番に入る NPC で確かめる")
	_, err = activity.Execute(activity.NewWaitActivity(5), npc, world)
	require.NoError(t, err)
	require.True(t, world.Components.TurnBased.Has(npc))
	// AP が残っていても、継続行動がターンを使うので計画しない
	world.Components.TurnBased.Get(npc).AP.Current = 10 * consts.StandardActionCost

	require.NoError(t, NewProcessor(newTestRNG()).ProcessAll(world))

	require.True(t, world.Components.Activity.Has(npc), "継続中の待機は中断されない")
	stored := world.Components.Activity.Get(npc)
	assert.Equal(t, gc.BehaviorWait, stored.BehaviorName)
	assert.Equal(t, 1, stored.Progress.Current, "AI の手番では継続行動を進めない")
	assert.Equal(t, 10*consts.StandardActionCost, world.Components.TurnBased.Get(npc).AP.Current, "行動しないので AP を払わない")
}

func TestCullDistantSolo(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t, testutil.WithStageLevel(gc.Level{TileWidth: consts.Tile(80), TileHeight: consts.Tile(80)}))
	const px, py = 5, 5
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: px, Y: py}, "ash")
	require.NoError(t, err)

	// 敵を生成し、状態を設定するヘルパ
	spawn := func(x, y int, state gc.AIStateSubState) ecs.Entity {
		e, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}, "fireball")
		require.NoError(t, err)
		world.Components.SoloAI.Get(e).SubState = state
		return e
	}

	// 距離は activationRadius から導く。視界半径 VisionRadiusTiles に連動するので、
	// 値を変えてもテストが壊れないよう定数を基準にする。プレイヤーは (px, py)
	r := activationRadius
	withinWaiting := spawn(px+5, py, gc.AIStateWaiting)         // 圏内 → 処理
	boundaryWaiting := spawn(px+r, py, gc.AIStateWaiting)       // 境界ちょうど → 処理
	beyondWaiting := spawn(px+r+1, py, gc.AIStateWaiting)       // 圏外 → スキップ
	beyondDriving := spawn(px+r+10, py, gc.AIStateDriving)      // 圏外 → スキップ
	beyondChasing := spawn(px, py+r+20, gc.AIStateChasing)      // 圏外でも追跡中 → 処理
	beyondFleeing := spawn(px+r+20, py+r+20, gc.AIStateFleeing) // 圏外でも逃亡中 → 処理

	targets := []ecs.Entity{withinWaiting, boundaryWaiting, beyondWaiting, beyondDriving, beyondChasing, beyondFleeing}
	kept, err := cullDistantSolo(world, targets)
	require.NoError(t, err)

	assert.True(t, containsEntity(kept, withinWaiting), "圏内の待機敵は処理対象")
	assert.True(t, containsEntity(kept, boundaryWaiting), "境界（=半径ちょうど）の待機敵は処理対象")
	assert.False(t, containsEntity(kept, beyondWaiting), "圏外の待機敵はスキップ")
	assert.False(t, containsEntity(kept, beyondDriving), "圏外の徘徊敵はスキップ")
	assert.True(t, containsEntity(kept, beyondChasing), "圏外でも追跡中は距離無関係に処理")
	assert.True(t, containsEntity(kept, beyondFleeing), "圏外でも逃亡中は距離無関係に処理")
}

func TestCullDistantSolo_PlayerApproachActivates(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t, testutil.WithStageLevel(gc.Level{TileWidth: consts.Tile(80), TileHeight: consts.Tile(80)}))
	const px, py = 5, 5
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: px, Y: py}, "ash")
	require.NoError(t, err)

	r := activationRadius
	enemyX := px + r + 5
	enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: consts.Tile(enemyX), Y: py}, "fireball") // 圏外
	require.NoError(t, err)
	world.Components.SoloAI.Get(enemy).SubState = gc.AIStateWaiting

	targets := []ecs.Entity{enemy}

	got, err := cullDistantSolo(world, targets)
	require.NoError(t, err)
	assert.Empty(t, got, "圏外の待機敵はスキップされる")

	// プレイヤーが敵まで距離5へ近づくと圏内入りして処理対象になる
	playerGrid := world.Components.GridElement.Get(player)
	playerGrid.X = consts.Tile(enemyX - 5)
	got, err = cullDistantSolo(world, targets)
	require.NoError(t, err)
	assert.Len(t, got, 1, "接近後は圏内入りして処理対象になる")
}

func TestCullDistantSolo_NoPlayerReturnsError(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	// プレイヤー不在（GetPlayerEntity が失敗）は異常なのでエラーを返す
	enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 100, Y: 100}, "fireball")
	require.NoError(t, err)

	targets := []ecs.Entity{enemy}
	_, err = cullDistantSolo(world, targets)
	assert.Error(t, err, "プレイヤー不在時はエラーを返す")
}

// TestProcessAll_大規模でpanicしない は多数の敵を配置して数ターン AI 処理を回し、
// panic しないことを確認する L1 ストレスガード。攻撃経路（入れ子の全アクティビティ一括走査）の回帰など、
// 大規模時のみ顕在化するクラッシュを捕捉する。
func TestProcessAll_大規模でpanicしない(t *testing.T) {
	t.Parallel()
	// 敵が重ならず配置でき移動も破綻しないよう大きめのマップにする
	world := testutil.InitTestWorld(t, testutil.WithStageLevel(gc.Level{TileWidth: consts.Tile(100), TileHeight: consts.Tile(100)}))
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 50, Y: 50}, "ash")
	require.NoError(t, err)

	// 固定 seed で全域に敵を配置（プレイヤー近傍は攻撃経路も通る）
	rng := rand.New(rand.NewPCG(1, 2))
	for range 500 {
		_, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: consts.Tile(rng.IntN(100)), Y: consts.Tile(rng.IntN(100))}, "fireball")
		require.NoError(t, err)
	}

	proc := NewProcessor(rand.New(rand.NewPCG(3, 4)))
	// 数ターン回して panic・エラーがないこと
	for range 3 {
		require.NoError(t, proc.ProcessAll(world))
		query.RestoreAllActionPoints(world)
	}
}

// TestProcessAll_AIフェーズで空間インデックスを再構築しない は §8 の増分更新を実際のホット文脈
// （AIフェーズで多数の敵が移動する）で守る L1 ガード。旧実装（per-move 無効化）なら移動数に比例して
// buildSpatialIndex が走るため、BuildCount の増分で再構築チャーンの再発を決定的に検知する。
func TestProcessAll_AIフェーズで空間インデックスを再構築しない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithStageLevel(gc.Level{TileWidth: consts.Tile(60), TileHeight: consts.Tile(60)}))
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 30, Y: 30}, "ash")
	require.NoError(t, err)

	// プレイヤー近傍に敵を多数配置（活性半径内＝毎ターン処理・移動される）
	rng := rand.New(rand.NewPCG(1, 2))
	for range 40 {
		x := 30 + rng.IntN(21) - 10
		y := 30 + rng.IntN(21) - 10
		_, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}, "fireball")
		require.NoError(t, err)
	}

	si := query.GetSpatialIndex(world) // 初回構築
	require.NotNil(t, si)
	before := si.BuildCount

	proc := NewProcessor(rand.New(rand.NewPCG(3, 4)))
	const turns = 3
	for range turns {
		require.NoError(t, proc.ProcessAll(world))
		query.RestoreAllActionPoints(world)
	}

	// AIフェーズでは40体×数ターン分の敵移動が起きるが、増分更新されるため再構築は起きない。
	// 旧実装なら移動数（数十〜百）に比例して BuildCount が増える
	assert.LessOrEqual(t, si.BuildCount-before, turns,
		"AIフェーズの敵移動は増分更新され、再構築が移動数に比例しない（BuildCount増分=%d）", si.BuildCount-before)
}

// TestCullDistantSolo_ScalingInvariant はカリングが処理対象数を活性半径内に制限する不変条件を守る。
// パフォーマンス劣化（カリングの無効化・削除）を壁時計に依存せず決定的に検出する回帰ガード。
// カリングが壊れると processed == total となりこのテストが落ちる。
func TestCullDistantSolo_ScalingInvariant(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t, testutil.WithStageLevel(gc.Level{TileWidth: consts.Tile(50), TileHeight: consts.Tile(50)}))
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 25, Y: 25}, "ash")
	require.NoError(t, err)

	// マップ全域に敵を格子配置する。大半はプレイヤーの活性半径外に位置する
	const (
		gridN   = 20 // 20x20 = 400体
		spacing = 15
		offset  = 3
	)
	total := 0
	for gx := range gridN {
		for gy := range gridN {
			_, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: consts.Tile(offset + gx*spacing), Y: consts.Tile(offset + gy*spacing)}, "fireball")
			require.NoError(t, err)
			total++
		}
	}

	var allSolo []ecs.Entity
	soloQuery := ecs.NewFilter2[gc.SoloAI, gc.GridElement](world.ECS).Query()
	for soloQuery.Next() {
		allSolo = append(allSolo, soloQuery.Entity())
	}
	kept, err := cullDistantSolo(world, allSolo)
	require.NoError(t, err)
	processed := len(kept)

	// カリングが効いていれば処理数は活性半径内の敵のみに絞られ、総数を大きく下回る
	assert.Positive(t, processed, "圏内の敵は処理される")
	assert.Less(t, processed, total/4, "カリングは処理数を活性半径内に制限する（total=%d, processed=%d）", total, processed)
}
