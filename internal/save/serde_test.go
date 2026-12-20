package save

import (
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

// TestSerdeWholeWorldRoundtrip は代表的なエンティティ（プレイヤー・敵・アイテム・扉・置物）を
// 配置し、production の SaveWorld/LoadWorld 経由で丸ごと保存・復元されることを検証する。
func TestSerdeWholeWorldRoundtrip(t *testing.T) {
	t.Parallel()
	testDir := t.TempDir()
	manager, err := NewSerializationManager(WithSaveDir(testDir))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)

	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 8, Y: 8}, "fireball")
	require.NoError(t, err)
	// 回復薬は平坦化された ProvidesHealing を持つ。serde 往復で保存されることを確認する
	_, err = lifecycle.SpawnFieldItem(world, "healing_potion", 3, 3, 2)
	require.NoError(t, err)
	_, err = lifecycle.SpawnDoor(world, "door", plane.Coord[consts.Tile]{X: 4, Y: 4}, gc.DoorOrientationHorizontal)
	require.NoError(t, err)
	_, err = lifecycle.SpawnProp(world, "wooden_crate", 6, 6)
	require.NoError(t, err)

	require.NoError(t, manager.SaveWorld(world, "roundtrip"))

	newWorld := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(newWorld, "roundtrip"))

	// プレイヤーが復元される
	playerCount := 0
	pq := ecs.NewFilter1[gc.Player](newWorld.ECS).Query()
	for pq.Next() {
		playerCount++
	}
	assert.Equal(t, 1, playerCount, "プレイヤーが1体復元される")

	// 敵（丸ごと保存のため復元される）
	enemyCount := 0
	eq := ecs.NewFilter1[gc.SoloAI](newWorld.ECS).Query()
	for eq.Next() {
		enemyCount++
	}
	assert.GreaterOrEqual(t, enemyCount, 1, "敵が復元される")

	// 扉（地形も丸ごと保存される）。Interactableも復元され、復帰後に操作できる
	doorCount := 0
	doorHasInteraction := false
	dq := ecs.NewFilter1[gc.Door](newWorld.ECS).Query()
	for dq.Next() {
		doorCount++
		e := dq.Entity()
		if newWorld.Components.Interactable.Has(e) {
			for _, in := range newWorld.Components.Interactable.Get(e).Interactions {
				if in == gc.InteractionDoor {
					doorHasInteraction = true
				}
			}
		}
	}
	assert.Equal(t, 1, doorCount, "扉が復元される")
	assert.True(t, doorHasInteraction, "扉のInteractionが復元され、復帰後に開閉できる")

	// ProvidesHealing が復元される（平坦化により serde 可能になった）
	healingFound := false
	hq := ecs.NewFilter1[gc.ProvidesHealing](newWorld.ECS).Query()
	for hq.Next() {
		healingFound = true
	}
	assert.True(t, healingFound, "回復効果コンポーネントが復元される")
}

// TestSerde_DungeonLocationPersists は現在地（Dungeonの階層・定義名）が保存・復元されることを検証する。
// ロード時の復帰先ステート再構築はこの2フィールドに依存する。
func TestSerde_DungeonLocationPersists(t *testing.T) {
	t.Parallel()
	testDir := t.TempDir()
	manager, err := NewSerializationManager(WithSaveDir(testDir))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	dungeonState := query.GetDungeon(world)
	// ダンジョン定義名は現ステージのキーが持つ。名前付きキーで現在地を確定する
	dungeonState.CurrentStage = gc.NewDungeonStage("遺跡", 3)
	// 現ステージの StageField を用意する。実ゲームでは階生成時に作られる
	query.EnsureStageField(world, dungeonState.CurrentStage)

	require.NoError(t, manager.SaveWorld(world, "location"))

	newWorld := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(newWorld, "location"))

	restored := query.GetDungeon(newWorld)
	require.NotNil(t, restored)
	assert.Equal(t, 3, restored.CurrentStage.Depth, "階層が復元される")
	assert.Equal(t, "遺跡", restored.CurrentStage.Name, "ダンジョン定義名が現ステージのキーとして復元される")

	// 探索履歴・視界マップは json:"-" で除外されるが、reestablishSingleton が空mapで初期化する。
	// nilのままだと視界処理で書き込み時にpanicするため非nilであること
	assert.NotNil(t, query.GetCurrentStageField(newWorld).ExploredTiles, "探索済みマップが空mapで初期化される")
	assert.NotNil(t, query.GetVisionState(newWorld).VisibleTiles, "可視マップが空mapで初期化される")
}

// TestSerde_StageBoundとSuspendedが往復する は共存方式の永続状態が
// セーブ・ロードで復元されることを検証する。退避中ステージのエンティティは StageBound と
// Suspended を持ったまま world に残るため、これらが serde 対象で、ロード後も稼働/非稼働の
// 別が保たれる必要がある。CurrentStage も含めて往復を確認する。
func TestSerde_StageBoundとSuspendedが往復する(t *testing.T) {
	t.Parallel()
	testDir := t.TempDir()
	manager, err := NewSerializationManager(WithSaveDir(testDir))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	key := gc.NewDungeonStage("テスト遺跡", 2)
	query.GetDungeon(world).CurrentStage = key

	// 退避中ステージのエンティティ相当。StageBound を持ち Suspended で退避されている
	e := world.ECS.NewEntity()
	world.Components.StageBound.Add(e, &gc.StageBound{Key: key})
	world.Components.Suspended.Add(e, &gc.Suspended{})

	require.NoError(t, manager.SaveWorld(world, "stage"))

	newWorld := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(newWorld, "stage"))

	assert.Equal(t, key, query.GetDungeon(newWorld).CurrentStage, "現ステージが復元される")

	var restored []ecs.Entity
	q := ecs.NewFilter1[gc.StageBound](newWorld.ECS).Query()
	for q.Next() {
		// StageField はステージ基盤エンティティで最小の world にも含まれるため、対象外にする
		if newWorld.Components.StageField.Has(q.Entity()) {
			continue
		}
		restored = append(restored, q.Entity())
	}
	require.Len(t, restored, 1, "StageBound を持つエンティティが1つ復元される")
	assert.Equal(t, key, newWorld.Components.StageBound.Get(restored[0]).Key, "所属ステージが復元される")
	assert.True(t, newWorld.Components.Suspended.Has(restored[0]), "退避状態が復元される")
}

// TestSerde_SoloAITargetEntityRemaps は SoloAI.TargetEntity（*ecs.Entity）が
// セーブ・ロード往復でエンティティ参照として整合することを検証する。
// ark-serde はエンティティプール（ID・世代）ごと保存・再構築し、参照を再マッピングするため、
// 保存前後でエンティティIDが変わっても相互参照の整合性が保たれる。
// 戦闘中（TargetEntity が非nil）のセーブ→ロードで参照が壊れないことを保証する。
func TestSerde_SoloAITargetEntityRemaps(t *testing.T) {
	t.Parallel()
	testDir := t.TempDir()
	manager, err := NewSerializationManager(WithSaveDir(testDir))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 8, Y: 8}, "fireball")
	require.NoError(t, err)

	// 敵のSoloAIがプレイヤーを標的にしている戦闘中状態を作る
	require.True(t, world.Components.SoloAI.Has(enemy), "敵がSoloAIを持つ")
	world.Components.SoloAI.Get(enemy).TargetEntity = &player

	require.NoError(t, manager.SaveWorld(world, "aitarget"))

	newWorld := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(newWorld, "aitarget"))

	// 復元後のプレイヤーと敵を特定する
	var restoredPlayer ecs.Entity
	pq := ecs.NewFilter1[gc.Player](newWorld.ECS).Query()
	for pq.Next() {
		restoredPlayer = pq.Entity()
	}
	var restoredEnemy ecs.Entity
	eq := ecs.NewFilter1[gc.SoloAI](newWorld.ECS).Query()
	for eq.Next() {
		restoredEnemy = eq.Entity()
	}

	// TargetEntity が復元され、生存する復元後プレイヤーを指す
	ai := newWorld.Components.SoloAI.Get(restoredEnemy)
	require.NotNil(t, ai.TargetEntity, "TargetEntityが復元される")
	require.True(t, newWorld.ECS.Alive(*ai.TargetEntity), "TargetEntityが生存エンティティを指す")
	assert.Equal(t, restoredPlayer, *ai.TargetEntity, "TargetEntityが復元後プレイヤーへ整合する")
}

// TestSerde_HandSelectionPersists は選択中の手持ち欄がセーブ・ロードで復元されることを
// 検証する。Dungeon から分離した後もシングルトンとして serde され永続する。
func TestSerde_HandSelectionPersists(t *testing.T) {
	t.Parallel()
	testDir := t.TempDir()
	manager, err := NewSerializationManager(WithSaveDir(testDir))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	query.GetHandSelection(world).Slot = gc.SlotHand4

	require.NoError(t, manager.SaveWorld(world, "hand"))

	newWorld := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(newWorld, "hand"))

	assert.Equal(t, gc.SlotHand4, query.GetHandSelection(newWorld).Slot, "選択中の手持ち欄が復元される")
}

func TestSerde_睡眠中にセーブしてもロード後は眠っていない(t *testing.T) {
	t.Parallel()
	testDir := t.TempDir()
	manager, err := NewSerializationManager(WithSaveDir(testDir))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	comp := activity.NewSleepActivity()
	world.Components.Activity.Add(player, comp)
	require.NoError(t, (&activity.SleepBehavior{}).Start(comp, player, world))
	require.True(t, world.Components.Sleeping.Has(player))

	require.NoError(t, manager.SaveWorld(world, "sleeping"))

	newWorld := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(newWorld, "sleeping"))
	restored, err := query.GetPlayerEntity(newWorld)
	require.NoError(t, err)

	assert.Nil(t, query.GetActivity(newWorld, restored), "実行中の睡眠は保存しない")
	assert.False(t, newWorld.Components.Sleeping.Has(restored), "睡眠の印も睡眠と一緒に消える")
}

// TestSerde_GameTimePersists はゲーム内時間がセーブ・ロードで復元されることを検証する。
// TotalTurns は昼夜を決定的に導出する元なので、往復で保たれる必要がある。
func TestSerde_GameTimePersists(t *testing.T) {
	t.Parallel()
	testDir := t.TempDir()
	manager, err := NewSerializationManager(WithSaveDir(testDir))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	query.GetGameTime(world).TotalTurns = 1234

	require.NoError(t, manager.SaveWorld(world, "gametime"))

	newWorld := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(newWorld, "gametime"))

	assert.Equal(t, consts.Turn(1234), query.GetGameTime(newWorld).TotalTurns, "総ターン数が復元される")
}

// TestSerde_Weatherが往復する は世界天候がセーブ・ロードで復元されることを検証する。
// 天候は遷移の記憶とスペルの残りを持つステートフルなので、往復で保たれる必要がある。
func TestSerde_Weatherが往復する(t *testing.T) {
	t.Parallel()
	testDir := t.TempDir()
	manager, err := NewSerializationManager(WithSaveDir(testDir))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	weather := query.GetWeather(world)
	weather.Current = gc.WeatherBlizzard
	weather.UntilTurn = consts.Turn(4321)

	require.NoError(t, manager.SaveWorld(world, "weather"))

	newWorld := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(newWorld, "weather"))

	restored := query.GetWeather(newWorld)
	assert.Equal(t, gc.WeatherBlizzard, restored.Current, "天候の種類が復元される")
	assert.Equal(t, consts.Turn(4321), restored.UntilTurn, "スペルの残り終端が復元される")
}

func TestSerde_Searchedが往復する(t *testing.T) {
	t.Parallel()
	testDir := t.TempDir()
	manager, err := NewSerializationManager(WithSaveDir(testDir))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnProp(world, "wooden_crate", 3, 3)
	require.NoError(t, err)
	searched, err := lifecycle.SpawnProp(world, "wooden_crate", 4, 3)
	require.NoError(t, err)
	world.Components.Searched.Add(searched, &gc.Searched{})

	require.NoError(t, manager.SaveWorld(world, "searched"))
	newWorld := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(newWorld, "searched"))

	got := map[plane.Coord[consts.Tile]]bool{}
	q := ecs.NewFilter2[gc.PropSource, gc.GridElement](newWorld.ECS).Query()
	for q.Next() {
		e := q.Entity()
		if newWorld.Components.PropSource.Get(e).ID == "wooden_crate" {
			got[newWorld.Components.GridElement.Get(e).Coord] = newWorld.Components.Searched.Has(e)
		}
	}
	assert.Equal(t, map[plane.Coord[consts.Tile]]bool{{X: 3, Y: 3}: false, {X: 4, Y: 3}: true}, got)
}

func TestSerde_PassageとVisibilityが往復する(t *testing.T) {
	t.Parallel()
	testDir := t.TempDir()
	manager, err := NewSerializationManager(WithSaveDir(testDir))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	for i, id := range []string{"moving_stone", "fence", "bookshelf"} {
		_, err = lifecycle.SpawnProp(world, rawschema.PropId(id), consts.Tile(3+i), 3)
		require.NoError(t, err)
	}

	require.NoError(t, manager.SaveWorld(world, "passable"))
	newWorld := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(newWorld, "passable"))

	type marks struct {
		passage    gc.Passage
		visibility gc.Visibility
	}
	got := map[string]marks{}
	q := ecs.NewFilter3[gc.PropSource, gc.Passage, gc.Visibility](newWorld.ECS).With(ecs.C[gc.Prop]()).Query()
	for q.Next() {
		_, passage, visibility := q.Get()
		got[string(newWorld.Components.PropSource.Get(q.Entity()).ID)] = marks{*passage, *visibility}
	}
	assert.Equal(t, map[string]marks{
		"moving_stone": {gc.Passage{Passable: true, Cost: 50}, gc.Visibility{SeeThrough: true}},
		"fence":        {gc.Passage{}, gc.Visibility{SeeThrough: true}},
		"bookshelf":    {gc.Passage{}, gc.Visibility{}},
	}, got)
}

func TestSerde_EnemySpawnerが往復する(t *testing.T) {
	t.Parallel()
	testDir := t.TempDir()
	manager, err := NewSerializationManager(WithSaveDir(testDir))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	query.GetGameTime(world).TotalTurns = gc.StartTurnAt(5, gc.TimeDawn)
	spawner, err := lifecycle.SpawnProp(world, "enemy_spawner", 3, 3)
	require.NoError(t, err)
	want := gc.EnemySpawner{Radius: 7, NextSpawn: gc.StartTurnAt(5, gc.TimeMorning), NextRaid: gc.StartTurnAt(7, gc.TimeNight)}
	*world.Components.EnemySpawner.Get(spawner) = want

	require.NoError(t, manager.SaveWorld(world, "spawner"))
	newWorld := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(newWorld, "spawner"))

	var got []gc.EnemySpawner
	q := ecs.NewFilter1[gc.EnemySpawner](newWorld.ECS).Query()
	for q.Next() {
		got = append(got, *q.Get())
	}
	assert.Equal(t, []gc.EnemySpawner{want}, got)
}

// TestSerde_Perishableが往復する は腐敗食の鮮度がセーブ・ロードで保たれることを検証する。
// RotAccrued と RotUpdatedTurn が失われると復元後に鮮度が狂うため、往復で保たれる必要がある。
func TestSerde_Perishableが往復する(t *testing.T) {
	t.Parallel()
	testDir := t.TempDir()
	manager, err := NewSerializationManager(WithSaveDir(testDir))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	query.GetGameTime(world).TotalTurns = 700
	bread, err := lifecycle.SpawnFieldItem(world, "bread", 5, 5, 1)
	require.NoError(t, err)
	require.NoError(t, lifecycle.MoveToBackpack(world, bread, player))

	// 往復の検証は保存前の実値を基準にする。raw の stageLength を直に埋めると値変更で壊れる
	original := *world.Components.Perishable.Get(bread)

	require.NoError(t, manager.SaveWorld(world, "perishable"))

	newWorld := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(newWorld, "perishable"))

	var restored *gc.Perishable
	q := ecs.NewFilter2[gc.Perishable, gc.ItemSource](newWorld.ECS).Query()
	for q.Next() {
		e := q.Entity()
		if newWorld.Components.ItemSource.Get(e).ID == "bread" {
			restored = newWorld.Components.Perishable.Get(e)
		}
	}

	require.NotNil(t, restored, "bread の Perishable が復元される")
	assert.Equal(t, original, *restored, "保存前と同じ RotAccrued・StageLength・RotUpdatedTurn が復元される")
	assert.Equal(t, consts.Turn(700), restored.RotUpdatedTurn, "劣化の起点時刻は生成ターンで刻まれる")
}

func TestSerde_不調と治療アイテムが往復する(t *testing.T) {
	t.Parallel()
	testDir := t.TempDir()
	manager, err := NewSerializationManager(WithSaveDir(testDir))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	// 治療の質を持つ切り傷を付ける。TendQuality が保存経路を通るか確かめる
	world.Components.HealthStatus.Get(player).Parts[gc.BodyPartArms].SetCondition(
		gc.HealthCondition{Type: gc.ConditionType("laceration"), Timer: 60, Severity: gc.SeverityMedium, TendQuality: 120},
	)
	// 治療アイテムを持たせる。Remedy コンポーネントが保存経路を通るか確かめる
	splint, err := lifecycle.SpawnFieldItem(world, "splint", 5, 5, 1)
	require.NoError(t, err)
	require.NoError(t, lifecycle.MoveToBackpack(world, splint, player))

	original := *world.Components.HealthStatus.Get(player)

	require.NoError(t, manager.SaveWorld(world, "injury"))

	newWorld := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(newWorld, "injury"))

	var restoredHS *gc.HealthStatus
	pq := ecs.NewFilter1[gc.Player](newWorld.ECS).Query()
	for pq.Next() {
		restoredHS = newWorld.Components.HealthStatus.Get(pq.Entity())
	}
	require.NotNil(t, restoredHS, "プレイヤーの HealthStatus が復元される")
	assert.Equal(t, original, *restoredHS, "不調が丸ごと復元される")
	lac := restoredHS.Parts[gc.BodyPartArms].GetCondition(gc.ConditionType("laceration"))
	require.NotNil(t, lac)
	assert.Equal(t, consts.Percent(120), lac.TendQuality, "治療の質が復元される")

	var restoredRemedy *gc.Remedy
	iq := ecs.NewFilter2[gc.Remedy, gc.ItemSource](newWorld.ECS).Query()
	for iq.Next() {
		e := iq.Entity()
		if newWorld.Components.ItemSource.Get(e).ID == "splint" {
			restoredRemedy = newWorld.Components.Remedy.Get(e)
		}
	}
	require.NotNil(t, restoredRemedy, "治療アイテムの Remedy が復元される")
	assert.Contains(t, restoredRemedy.Treats, gc.ConditionType("fracture"), "治療対象が復元される")
	assert.Equal(t, consts.Percent(100), restoredRemedy.Potency, "治療の質が復元される")
}
