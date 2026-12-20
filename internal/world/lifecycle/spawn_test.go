package lifecycle

import (
	"math/rand/v2"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/widgets/uiresource"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/font/basicfont"
)

// breadID はテストで多用する腐敗食の同定キー
const breadID = "bread"

func TestSpawnPlayer_初期治療キットを持つ(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	player, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	counts := map[string]int{}
	q := ecs.NewFilter1[gc.LocationInBackpack](world.ECS).Query()
	for q.Next() {
		e := q.Entity()
		if world.Components.LocationInBackpack.Get(e).Owner == player {
			counts[string(world.Components.ItemSource.Get(e).ID)]++
		}
	}
	assert.Equal(t, 2, counts["bandage"], "切り傷用の包帯を2つ持つ")
	assert.Equal(t, 1, counts["splint"], "骨折用の添え木を1つ持つ")
}

func TestSpawnPlayer_初期の松明は点いて渡る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	var torchOn []bool
	q := ecs.NewFilter1[gc.LocationInBackpack](world.ECS).Query()
	for q.Next() {
		e := q.Entity()
		if world.Components.LocationInBackpack.Get(e).Owner == player && world.Components.ItemSource.Get(e).ID == "torch" {
			torchOn = append(torchOn, world.Components.Switch.Get(e).On)
		}
	}
	assert.Equal(t, []bool{true}, torchOn)
}

func TestSetMaxStats(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		vitality    int
		strength    int
		sensation   int
		dexterity   int
		agility     int
		expectedHP  int
		description string
	}{
		{
			name:        "基本ステータス",
			vitality:    10,
			strength:    8,
			sensation:   7,
			dexterity:   6,
			agility:     9,
			expectedHP:  30 + 10*8 + 8 + 7, // 30 + 95 = 125
			description: "基本的なHP計算",
		},
		{
			name:        "中ステータス",
			vitality:    15,
			strength:    12,
			sensation:   10,
			dexterity:   8,
			agility:     11,
			expectedHP:  30 + 15*8 + 12 + 10, // 30 + 142 = 172
			description: "中ステータスでのHP計算",
		},
		{
			name:        "高ステータス",
			vitality:    20,
			strength:    18,
			sensation:   15,
			dexterity:   14,
			agility:     16,
			expectedHP:  30 + 20*8 + 18 + 15, // 30 + 193 = 223
			description: "高ステータスでのHP計算",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)

			entity := world.ECS.NewEntity()
			world.Components.Abilities.Add(entity, &gc.Abilities{
				Vitality:  gc.Ability{Base: tt.vitality},
				Strength:  gc.Ability{Base: tt.strength},
				Sensation: gc.Ability{Base: tt.sensation},
				Dexterity: gc.Ability{Base: tt.dexterity},
				Agility:   gc.Ability{Base: tt.agility},
				Defense:   gc.Ability{Base: 5},
			})

			world.Components.HP.Add(entity, &gc.HP{Current: 0, Max: 0})

			err := setMaxStats(world, entity)
			require.NoError(t, err)

			hp := world.Components.HP.Get(entity)
			abils, _ := query.AbilitiesOf(world, entity)

			assert.Equal(t, tt.vitality, abils.Vitality.Total(), "体力のTotal値が正しく初期化されていない")
			assert.Equal(t, tt.strength, abils.Strength.Total(), "力のTotal値が正しく初期化されていない")
			assert.Equal(t, tt.sensation, abils.Sensation.Total(), "感覚のTotal値が正しく初期化されていない")
			assert.Equal(t, tt.dexterity, abils.Dexterity.Total(), "器用さのTotal値が正しく初期化されていない")
			assert.Equal(t, tt.agility, abils.Agility.Total(), "素早さのTotal値が正しく初期化されていない")

			assert.Equal(t, tt.expectedHP, hp.Max, "最大HPの計算が正しくない: %s", tt.description)
			assert.Equal(t, tt.expectedHP, hp.Current, "現在HPが最大HPと同じでない: %s", tt.description)

			world.ECS.RemoveEntity(entity)
		})
	}
}

func TestSetMaxStats_WithoutComponents(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	entity := world.ECS.NewEntity()

	err := setMaxStats(world, entity)
	require.ErrorIs(t, err, errMissingStatsComponents)

	world.ECS.RemoveEntity(entity)
}

func TestFullRecover(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// テスト用エンティティを作成
	entity := world.ECS.NewEntity()
	world.Components.Abilities.Add(entity, &gc.Abilities{
		Vitality:  gc.Ability{Base: 10},
		Strength:  gc.Ability{Base: 8},
		Sensation: gc.Ability{Base: 7},
		Dexterity: gc.Ability{Base: 6},
		Agility:   gc.Ability{Base: 9},
		Defense:   gc.Ability{Base: 5},
	})
	world.Components.HP.Add(entity, &gc.HP{Current: 0, Max: 0})

	err := FullRecover(world, entity)
	require.NoError(t, err, "FullRecoverがエラーを返すべきではない")

	hp := world.Components.HP.Get(entity)
	abils, _ := query.AbilitiesOf(world, entity)

	assert.Equal(t, 10, abils.Vitality.Total(), "体力のTotal値が正しく設定されていない")
	assert.Equal(t, 8, abils.Strength.Total(), "力のTotal値が正しく設定されていない")

	expectedHP := 30 + 10*8 + 8 + 7 // 30 + 95 = 125
	assert.Equal(t, expectedHP, hp.Max, "最大HPが正しく計算されていない")
	assert.Equal(t, expectedHP, hp.Current, "現在HPが最大HPと一致していない")

	world.ECS.RemoveEntity(entity)
}

func TestSpawnEnemyHasAI(t *testing.T) {
	t.Parallel()
	// 敵エンティティがAIコンポーネントを持つことを確認
	world := testutil.InitTestWorld(t)

	// SpriteSheetsを初期化
	spriteSheets := make(map[string]gc.SpriteSheet)
	spriteSheets["field"] = gc.SpriteSheet{
		Sprites: map[string]gc.Sprite{
			"void":         {Width: 32, Height: 32},
			"wall_generic": {Width: 32, Height: 32},
			"floor":        {Width: 32, Height: 32},
			"player":       {Width: 32, Height: 32},
			"warp_next":    {Width: 32, Height: 32},
			"red_ball":     {Width: 32, Height: 32}, // 敵のスプライト
		},
	}
	world.Resources.SpriteSheets = spriteSheets

	// NPCを生成（タイル座標で指定）
	_, err := SpawnEnemy(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "fireball")
	require.NoError(t, err)

	// AIコンポーネントを持つエンティティが存在することを確認
	enemyFound := false
	enemyQuery := ecs.NewFilter2[gc.GridElement, gc.SoloAI](world.ECS).Query()
	for enemyQuery.Next() {
		enemyFound = true
	}

	assert.True(t, enemyFound, "SpawnEnemyで生成されたエンティティはAIコンポーネントを持つべき")
}

func TestSpawnEnemy_WithDropTable(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	// SpriteSheetsを初期化
	spriteSheets := make(map[string]gc.SpriteSheet)
	spriteSheets["field"] = gc.SpriteSheet{
		Sprites: map[string]gc.Sprite{
			"red_ball": {Width: 32, Height: 32},
		},
	}
	world.Resources.SpriteSheets = spriteSheets

	// 「火の玉」を生成（DropTableが定義されている敵）
	enemy, err := SpawnEnemy(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "fireball")
	require.NoError(t, err, "火の玉の生成に失敗")

	// DropTableコンポーネントが付与されていることを確認
	assert.True(t, world.Components.DropTable.Has(enemy), "火の玉はDropTableコンポーネントを持つべき")

	dropTable := world.Components.DropTable.Get(enemy)
	assert.Equal(t, rawschema.DropTableId("fireball"), dropTable.Name, "DropTableコンポーネントは同定キー(id)を持つべき")
}

func TestSpawnEnemy_AI(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	spriteSheets := make(map[string]gc.SpriteSheet)
	spriteSheets["field"] = gc.SpriteSheet{
		Sprites: map[string]gc.Sprite{
			"red_ball": {Width: 32, Height: 32},
		},
	}
	world.Resources.SpriteSheets = spriteSheets

	enemy, err := SpawnEnemy(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "fireball")
	require.NoError(t, err)

	assert.True(t, world.Components.SoloAI.Has(enemy))
	solo := world.Components.SoloAI.Get(enemy)
	assert.Equal(t, rawschema.Attack, solo.CombatDefault)
	assert.Equal(t, rawschema.Attack, solo.CombatCurrent)
}

func TestSpawnItem(t *testing.T) {
	t.Parallel()

	t.Run("複数個指定すると複数エンティティが生成される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		_, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)

		item, err := SpawnBackpackItem(world, "healing_potion", 5)
		require.NoError(t, err)

		// 個数は同一スタックのエンティティ数から導出する
		assert.Equal(t, 5, query.GetEntityCount(world, item))
	})

	t.Run("count=1を指定できる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		_, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)

		item, err := SpawnBackpackItem(world, "wooden_sword", 1)
		require.NoError(t, err)

		assert.Equal(t, 1, query.GetEntityCount(world, item))
	})

	t.Run("装備品も性能が同一なら1スタックに束ねられる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		_, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)

		// raw 由来のスポーン品は性能が同一なので、武器でも同一スタックになり一覧では1行になる。
		// 個体として分かれるのはクラフト乱数化などで性能が違うときだけ
		item, err := SpawnBackpackItem(world, "wooden_sword", 2)
		require.NoError(t, err)
		assert.Equal(t, 2, query.GetEntityCount(world, item))
	})

	t.Run("count=0を指定するとエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		_, err := SpawnBackpackItem(world, "wooden_sword", 0)
		require.ErrorIs(t, err, errNonPositiveCount)
	})

	t.Run("負のcountを指定するとエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		_, err := SpawnBackpackItem(world, "wooden_sword", -1)
		require.ErrorIs(t, err, errNonPositiveCount)
	})

	t.Run("存在しないアイテム名を指定するとエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)

		_, err = SpawnBackpackItem(world, "存在しないアイテム", 1)
		require.ErrorAs(t, err, new(raw.KeyNotFoundError))
	})

	t.Run("プレイヤー不在ではエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// バックパックはプレイヤーの所有物。所有者なしの生成は不変条件違反として拒否される
		_, err := SpawnBackpackItem(world, "healing_potion", 1)
		require.ErrorIs(t, err, query.ErrNoPlayer)
	})
}

func TestSpawnDoor(t *testing.T) {
	t.Parallel()

	t.Run("縦向き扉のスポーン", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		door, err := SpawnDoor(world, "door", plane.Coord[consts.Tile]{X: 10, Y: 10}, gc.DoorOrientationVertical)
		require.NoError(t, err, "SpawnDoor should not return an error")

		// SpriteRenderを確認（entity=0は有効なエンティティIDなので、コンポーネントの存在でチェック）
		require.True(t, world.Components.SpriteRender.Has(door))
		sprite := world.Components.SpriteRender.Get(door)
		assert.Equal(t, "field", sprite.SpriteSheetName)
		assert.Equal(t, "door_vertical_closed", sprite.SpriteKey)
		assert.Equal(t, rawschema.SpriteDepthTaller, sprite.Depth)

		// Doorコンポーネントを確認
		require.True(t, world.Components.Door.Has(door))
		doorComp := world.Components.Door.Get(door)
		assert.False(t, doorComp.IsOpen)
		assert.Equal(t, gc.DoorOrientationVertical, doorComp.Orientation)

		// 通れず見通せないことを確認
		assert.False(t, world.Components.Passage.Get(door).Passable)
		assert.False(t, world.Components.Visibility.Get(door).SeeThrough)
	})

	t.Run("横向き扉のスポーン", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		door, err := SpawnDoor(world, "door", plane.Coord[consts.Tile]{X: 10, Y: 10}, gc.DoorOrientationHorizontal)
		require.NoError(t, err)

		// SpriteRenderを確認
		sprite := world.Components.SpriteRender.Get(door)
		assert.Equal(t, "door_vertical_closed", sprite.SpriteKey)

		// Doorコンポーネントを確認
		doorComp := world.Components.Door.Get(door)
		assert.Equal(t, gc.DoorOrientationHorizontal, doorComp.Orientation)
	})

	t.Run("扉の欄を持たない置物はエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		_, err := SpawnDoor(world, "fence", plane.Coord[consts.Tile]{X: 10, Y: 10}, gc.DoorOrientationHorizontal)
		require.ErrorIs(t, err, ErrNotDoor)
	})
}

func TestDoor_開閉で高さが切り替わる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	door, err := SpawnDoor(world, "door", plane.Coord[consts.Tile]{X: 10, Y: 10}, gc.DoorOrientationHorizontal)
	require.NoError(t, err)

	// 閉じた扉は高さのある障壁で、ドロップシャドウを落とす高さ
	assert.Equal(t, rawschema.SpriteDepthTaller, world.Components.SpriteRender.Get(door).Depth)

	// 開くと平らな低い物になり、影を落とさない高さへ下がる
	require.NoError(t, OpenDoor(world, door))
	assert.Equal(t, rawschema.SpriteDepthRug, world.Components.SpriteRender.Get(door).Depth)

	// 閉じると高さが戻る
	require.NoError(t, CloseDoor(world, door))
	assert.Equal(t, rawschema.SpriteDepthTaller, world.Components.SpriteRender.Get(door).Depth)
}

func TestSpawnVisualEffect(t *testing.T) {
	t.Parallel()

	t.Run("GridElementを持つエンティティにエフェクトが生成される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		world.Components.GridElement.Add(entity, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})

		effect := gc.NewHealEffect(10)
		SpawnVisualEffect(entity, effect, world)

		// エフェクトエンティティが生成されたことを確認
		var foundEffect bool
		effectQuery := ecs.NewFilter1[gc.VisualEffects](world.ECS).Query()
		for effectQuery.Next() {
			foundEffect = true
		}
		assert.True(t, foundEffect)
	})

	t.Run("GridElementがないエンティティではエフェクトは生成されない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()

		effect := gc.NewHealEffect(10)
		SpawnVisualEffect(entity, effect, world)

		var foundEffect bool
		effectQuery := ecs.NewFilter1[gc.VisualEffects](world.ECS).Query()
		for effectQuery.Next() {
			foundEffect = true
		}
		assert.False(t, foundEffect)
	})
}

func TestSpawnNeutralNPC_商人を生成すると在庫と会話データを持つ(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	npc, err := SpawnNeutralNPC(world, plane.Coord[consts.Tile]{X: 3, Y: 4}, "merchant")
	require.NoError(t, err)

	require.True(t, world.Components.FactionNeutral.Has(npc), "中立派閥を持つ")
	require.True(t, world.Components.Dialog.Has(npc), "会話データを持つ")
	assert.Equal(t, "merchant_greeting", world.Components.Dialog.Get(npc).MessageKey)

	require.True(t, world.Components.GridElement.Has(npc))
	assert.Equal(t, plane.Coord[consts.Tile]{X: 3, Y: 4}, world.Components.GridElement.Get(npc).Coord)

	require.True(t, world.Components.HP.Has(npc))
	hp := world.Components.HP.Get(npc)
	assert.Equal(t, hp.Max, hp.Current, "全回復した状態で生成される")

	require.True(t, world.Components.SoloAI.Has(npc), "移動パターンを持つのでAIを持つ")
	solo := world.Components.SoloAI.Get(npc)
	assert.Equal(t, gc.AIStateWaiting, solo.SubState)
	assert.Equal(t, plane.Coord[consts.Tile]{X: 3, Y: 4}, solo.Origin, "生成位置がパトロール原点になる")
	assert.Equal(t, consts.AIVisionDistance, solo.ViewDistance)

	stockTotal, _ := merchantStockTotal(t, world)
	assert.Len(t, query.GetStorageItems(world, npc), stockTotal, "商人は行の総個数の在庫を積む")
}

func TestSpawnNeutralNPC_商人以外は在庫を積まない(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	npc, err := SpawnNeutralNPC(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "old_soldier")
	require.NoError(t, err)

	require.True(t, world.Components.FactionNeutral.Has(npc))
	stock := query.GetStorageItems(world, npc)
	assert.Empty(t, stock, "商人でないNPCは在庫を積まない")
}

func TestSpawnNeutralNPC_中立でないメンバーはエラーになる(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	_, err := SpawnNeutralNPC(world, plane.Coord[consts.Tile]{X: 0, Y: 0}, "ash")

	require.ErrorIs(t, err, errNotNeutralNPC)
}

func TestSpawnNeutralNPC_存在しない名前はエラーになる(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	_, err := SpawnNeutralNPC(world, plane.Coord[consts.Tile]{X: 0, Y: 0}, "no_such_member")

	require.ErrorAs(t, err, new(raw.KeyNotFoundError))
}

func TestSpawnFieldItem_腐敗食は生成時刻と保存期間を持つ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetGameTime(world).TotalTurns = 700

	bread, err := SpawnFieldItem(world, breadID, 5, 5, 1)
	require.NoError(t, err)
	require.True(t, world.Components.Perishable.Has(bread), "bread は腐敗する")

	p := world.Components.Perishable.Get(bread)
	assert.Equal(t, consts.Turn(700), p.RotUpdatedTurn, "生成時の総ターンを劣化の起点に刻む")
	assert.Equal(t, consts.Turn(0), p.RotAccrued, "生成直後の累積劣化量はゼロ")
	assert.Equal(t, 1500*consts.Minute, p.StageLength, "raw の stageLength を持つ")
}

func TestSpawnFieldItem_保存期間なしは腐敗しない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	sword, err := SpawnFieldItem(world, "wooden_sword", 5, 5, 1)
	require.NoError(t, err)
	assert.False(t, world.Components.Perishable.Has(sword), "stageLength 無しは Perishable を持たない")
}

func TestMoveToBackpack_1個1エンティティなので合流しない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	owner, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)

	// 同じ品を2つ拾ってバックパックへ移す。統合はせず2エンティティのまま残る。
	// 同一スタックとしての束ねは表示側が stackKey で行う
	b1, err := SpawnFieldItem(world, breadID, 1, 1, 1)
	require.NoError(t, err)
	require.NoError(t, MoveToBackpack(world, b1, owner))
	b2, err := SpawnFieldItem(world, breadID, 1, 1, 1)
	require.NoError(t, err)
	require.NoError(t, MoveToBackpack(world, b2, owner))

	assert.True(t, world.ECS.Alive(b1), "b1 は残る")
	assert.True(t, world.ECS.Alive(b2), "b2 も残る。合流で消えない")
	assert.Equal(t, 2, query.GetEntityCount(world, b1), "同一スタックとして個数2に数えられる")
}

func TestSpawnTile(t *testing.T) {
	t.Parallel()

	t.Run("通行不可タイルはPassableを持たない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity, err := SpawnTile(world, consts.TileNameWall, consts.Tile(3), consts.Tile(4), nil)
		require.NoError(t, err)

		require.True(t, world.Components.GridElement.Has(entity))
		grid := world.Components.GridElement.Get(entity)
		assert.Equal(t, consts.Tile(3), grid.X)
		assert.Equal(t, consts.Tile(4), grid.Y)
		assert.False(t, world.Components.Passage.Get(entity).Passable, "壁は通行不可")
	})

	t.Run("autoTileIndex指定でスプライトキーにインデックスが付く", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity, err := SpawnTile(world, consts.TileNameDirt, consts.Tile(0), consts.Tile(0), new(2))
		require.NoError(t, err)

		require.True(t, world.Components.SpriteRender.Has(entity))
		sprite := world.Components.SpriteRender.Get(entity)
		assert.Equal(t, "dirt_loam_2", sprite.SpriteKey, "オートタイルインデックスがスプライトキーに付与される")
	})

	t.Run("存在しないタイル名はKeyNotFoundErrorになる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		_, err := SpawnTile(world, "存在しないタイル", consts.Tile(0), consts.Tile(0), nil)
		require.Error(t, err)

		var keyErr raw.KeyNotFoundError
		require.ErrorAs(t, err, &keyErr)
		assert.Equal(t, "存在しないタイル", keyErr.Key)
		assert.Equal(t, "Tiles", keyErr.Collection)
	})
}

func TestGiveStartingGear_存在しないmemberはエラーになる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	owner := world.ECS.NewEntity()

	err := giveStartingGear(world, owner, "存在しないmember")
	require.ErrorIs(t, err, raw.NewKeyNotFoundError("存在しないmember", "Members"))
}

func TestSpawnPlayer_存在しない名前はエラーになる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "存在しないキャラ")

	require.ErrorIs(t, err, ErrMemberGeneration)
	var keyErr raw.KeyNotFoundError
	require.ErrorAs(t, err, &keyErr)
	assert.Equal(t, "存在しないキャラ", keyErr.Key)
	assert.Equal(t, "Members", keyErr.Collection)
}

func TestSpawnEnemy_存在しない名前はエラーになる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, err := SpawnEnemy(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "存在しない敵")

	require.ErrorIs(t, err, ErrEnemyGeneration)
	var keyErr raw.KeyNotFoundError
	require.ErrorAs(t, err, &keyErr)
	assert.Equal(t, "存在しない敵", keyErr.Key)
	assert.Equal(t, "Members", keyErr.Collection)
}

func TestSpawnStorageLoot_存在しないアイテム名はエラーになる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	storage := world.ECS.NewEntity()
	items := ecs.NewFilter1[gc.Item](world.ECS)
	beforeQuery := items.Query()
	before := beforeQuery.Count()
	beforeQuery.Close()

	err := SpawnStorageLoot(world, "存在しないアイテム", 1, storage, rand.New(rand.NewPCG(1, 2)))

	require.ErrorIs(t, err, ErrItemGeneration)
	afterQuery := items.Query()
	after := afterQuery.Count()
	afterQuery.Close()
	assert.Equal(t, before, after, "生成に失敗したのでアイテムの実体は増えない")
}

func TestSpawnFieldLoot_存在しないアイテム名はエラーになる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	items := ecs.NewFilter1[gc.Item](world.ECS)
	beforeQuery := items.Query()
	before := beforeQuery.Count()
	beforeQuery.Close()

	err := SpawnFieldLoot(world, "存在しないアイテム", 1, 1, 1, rand.New(rand.NewPCG(1, 2)))

	require.ErrorIs(t, err, ErrItemGeneration)
	afterQuery := items.Query()
	after := afterQuery.Count()
	afterQuery.Close()
	assert.Equal(t, before, after, "生成に失敗したのでアイテムの実体は増えない")
}

func TestDoorRaw_PropSourceを持たない実体は扉定義を持たない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	entity := world.ECS.NewEntity()

	_, ok := doorRaw(world, entity)

	assert.False(t, ok, "PropSource が無ければ raw の扉定義は引けない")
}

func TestDoorRaw_扉の定義を引けないrawIDはok偽(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		rawID string
	}{
		{name: "扉の見た目定義を持たないprop", rawID: "carpet"},
		{name: "propの表に無いid", rawID: "存在しないprop"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			entity := world.ECS.NewEntity()
			world.Components.PropSource.Add(entity, &gc.PropSource{ID: rawschema.PropId(tt.rawID)})

			_, ok := doorRaw(world, entity)

			assert.False(t, ok)
		})
	}
}

func TestSpawnStorageItem_countが0以下だとエラーになる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	storage := world.ECS.NewEntity()

	_, err := SpawnStorageItem(world, "wooden_sword", 0, storage)
	require.ErrorIs(t, err, errNonPositiveCount)
}

func TestSpawnSplashText_画面中央にスプラッシュ効果を生成する(t *testing.T) {
	t.Parallel()
	face := text.NewGoXFace(basicfont.Face7x13)
	tests := []struct {
		name     string
		textRes  *uiresource.TextResources
		wantFace text.Face
	}{
		{name: "フォントが無いとフェイス無しで生成する", textRes: nil, wantFace: nil},
		{name: "フォントがあればスプラッシュのフェイスを使う", textRes: &uiresource.TextResources{SplashFontFace: face}, wantFace: face},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			world.Resources.SetScreenDimensions(800, 600)
			world.Resources.UIResources.Text = tt.textRes

			SpawnSplashText(world, "はじまり")

			var found *gc.SplashTextEffect
			entityCount := 0
			q := ecs.NewFilter1[gc.VisualEffects](world.ECS).Query()
			for q.Next() {
				entityCount++
				effects := world.Components.VisualEffects.Get(q.Entity()).Effects
				for _, effect := range effects {
					if e, ok := effect.(*gc.SplashTextEffect); ok {
						found = e
					}
				}
			}
			require.Equal(t, 1, entityCount, "専用エンティティを1つだけ生成する")
			require.NotNil(t, found, "エフェクトエンティティが生成される")
			assert.Equal(t, "はじまり", found.Text)
			assert.Equal(t, plane.Coord[float64]{X: 400, Y: 240}, found.Offset)
			assert.Equal(t, tt.wantFace, found.Face)
		})
	}
}

func TestSpawnItemInBackpack(t *testing.T) {
	t.Parallel()

	t.Run("指定した持ち主のバックパックに生成する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		owner := world.ECS.NewEntity()

		item, err := SpawnItemInBackpack(world, "9mm_ap", 3, owner)
		require.NoError(t, err)
		assert.Equal(t, owner, world.Components.LocationInBackpack.Get(item).Owner)
		assert.Equal(t, 3, query.GetEntityCount(world, item))
	})

	t.Run("count=0を指定するとエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		_, err := SpawnItemInBackpack(world, "9mm_ap", 0, world.ECS.NewEntity())
		require.ErrorIs(t, err, errNonPositiveCount)
	})
}
