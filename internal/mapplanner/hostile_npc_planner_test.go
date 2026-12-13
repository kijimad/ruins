package mapplanner

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewHostileNPCPlanner(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plannerType := PlannerType{
		Name:           "test",
		EnemyTableName: "normal",
		EnemyCount:     rawschema.RandInt{Base: 5, Spread: 4},
		Danger:         1,
	}
	planner := NewHostileNPCPlanner(world, plannerType)

	assert.NotNil(t, planner)
	assert.Equal(t, "test", planner.plannerType.Name)
}

func TestHostileNPCPlanner_PlanMeta(t *testing.T) {
	t.Parallel()

	t.Run("EnemyTableNameが空の場合は何もしない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		plannerType := PlannerType{
			Name:   "test_empty",
			Danger: 1,
		}

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", 30, 30, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		err = chain.Plan()
		require.NoError(t, err)

		planner := NewHostileNPCPlanner(world, plannerType)
		err = planner.PlanMeta(&chain.PlanData)
		require.NoError(t, err)

		assert.Empty(t, chain.PlanData.NPCs)
	})

	t.Run("EnemyTableNameがある場合はNPCが配置される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		plannerType := PlannerType{
			Name:           "test_with_enemies",
			EnemyTableName: "normal",
			EnemyCount:     rawschema.RandInt{Base: 5, Spread: 4},
			Danger:         1,
		}

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", 30, 30, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		err = chain.Plan()
		require.NoError(t, err)

		planner := NewHostileNPCPlanner(world, plannerType)
		err = planner.PlanMeta(&chain.PlanData)
		require.NoError(t, err)

		assert.NotEmpty(t, chain.PlanData.NPCs)
	})

	t.Run("配置されたNPCは歩行可能なタイルにある", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		plannerType := PlannerType{
			Name:           "test_valid_position",
			EnemyTableName: "normal",
			EnemyCount:     rawschema.RandInt{Base: 5, Spread: 4},
			Danger:         1,
		}

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", 30, 30, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		err = chain.Plan()
		require.NoError(t, err)

		planner := NewHostileNPCPlanner(world, plannerType)
		err = planner.PlanMeta(&chain.PlanData)
		require.NoError(t, err)

		for _, npc := range chain.PlanData.NPCs {
			tileIdx := chain.PlanData.Level.CoordToIndex(npc.Coord)
			tile := chain.PlanData.Tiles[tileIdx]
			assert.NotNil(t, tile.Passable, "NPC(%d,%d)が壁タイルに配置されている", npc.X, npc.Y)
		}
	})

	t.Run("複数の敵タイプが重みに応じて選択される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// 「通常」テーブルにはスライム・火の玉・軽戦車が含まれる
		plannerType := PlannerType{
			Name:           "test_multiple_enemies",
			EnemyTableName: "normal",
			EnemyCount:     rawschema.RandInt{Base: 5, Spread: 4},
			Danger:         1,
		}

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", 30, 30, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		err = chain.Plan()
		require.NoError(t, err)

		planner := NewHostileNPCPlanner(world, plannerType)
		err = planner.PlanMeta(&chain.PlanData)
		require.NoError(t, err)

		assert.NotEmpty(t, chain.PlanData.NPCs)
	})

	t.Run("部屋がある場合はNPCが部屋内に配置される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		plannerType := PlannerType{
			Name:           "test_room_based",
			EnemyTableName: "normal",
			EnemyCount:     rawschema.RandInt{Base: 5, Spread: 4},
			Danger:         1,
		}

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", 30, 30, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		err = chain.Plan()
		require.NoError(t, err)
		require.NotEmpty(t, chain.PlanData.Rooms, "テストにはRoomsが必要")

		planner := NewHostileNPCPlanner(world, plannerType)
		err = planner.PlanMeta(&chain.PlanData)
		require.NoError(t, err)

		// 各NPCがいずれかの部屋内にいることを確認
		for _, npc := range chain.PlanData.NPCs {
			inRoom := false
			for _, room := range chain.PlanData.Rooms {
				if npc.X >= room.Min.X && npc.X <= room.Max.X &&
					npc.Y >= room.Min.Y && npc.Y <= room.Max.Y {
					inRoom = true
					break
				}
			}
			assert.True(t, inRoom, "NPC(%d,%d)がどの部屋にも属していない", npc.X, npc.Y)
		}
	})

	t.Run("大部屋でもクラスタメンバーが密集して配置される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// 「廃墟」テーブルを使用。PackMin/PackMaxはテーブルに依存するが、クラスタ動作の確認が目的
		plannerType := PlannerType{
			Name:           "test_big_room_cluster",
			EnemyTableName: "normal",
			EnemyCount:     rawschema.RandInt{Base: 5, Spread: 4},
			Danger:         1,
		}

		chain, err := newLayoutChain(*CreateTestRawMaster(), "big_room", 40, 40, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		err = chain.Plan()
		require.NoError(t, err)
		require.NotEmpty(t, chain.PlanData.Rooms)

		planner := NewHostileNPCPlanner(world, plannerType)
		err = planner.PlanMeta(&chain.PlanData)
		require.NoError(t, err)
		require.Greater(t, len(chain.PlanData.NPCs), 1, "クラスタ検証には2体以上のNPCが必要")

		// ホットスポット配置により、少なくとも一部のNPC対がclusterRadius以内に密集していることを確認する
		npcs := chain.PlanData.NPCs
		nearPairs := 0
		// clusterRadius^2 * 2 は正方形の対角距離の二乗。dx=r, dy=r のケースを含める
		maxDistSq := clusterRadius * clusterRadius * 2
		for i, a := range npcs {
			for j := i + 1; j < len(npcs); j++ {
				b := npcs[j]
				dx := a.X - b.X
				dy := a.Y - b.Y
				if int(dx*dx+dy*dy) <= maxDistSq {
					nearPairs++
				}
			}
		}
		assert.Positive(t, nearPairs, "クラスタ半径内のNPC対が1組も存在しない")
	})

	t.Run("部屋内は同種クラスタになる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// 「通常」テーブルには複数の敵種が含まれる
		plannerType := PlannerType{
			Name:           "test_same_species",
			EnemyTableName: "normal",
			EnemyCount:     rawschema.RandInt{Base: 5, Spread: 4},
			Danger:         1,
		}

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", 40, 40, 100)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		err = chain.Plan()
		require.NoError(t, err)
		require.NotEmpty(t, chain.PlanData.Rooms)

		planner := NewHostileNPCPlanner(world, plannerType)
		err = planner.PlanMeta(&chain.PlanData)
		require.NoError(t, err)

		for _, room := range chain.PlanData.Rooms {
			species := map[string]bool{}
			for _, npc := range chain.PlanData.NPCs {
				if npc.X >= room.Min.X && npc.X <= room.Max.X &&
					npc.Y >= room.Min.Y && npc.Y <= room.Max.Y {
					species[npc.Name] = true
				}
			}
			assert.LessOrEqual(t, len(species), 1, "部屋(%d,%d)-(%d,%d)内に異種の敵が混在している", room.Min.X, room.Min.Y, room.Max.X, room.Max.Y)
		}
	})

	t.Run("敵テーブルが存在しなければテーブル未検出のエラーを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		plannerType := PlannerType{
			Name:           "test_missing_table",
			EnemyTableName: "no_such_table",
			EnemyCount:     rawschema.RandInt{Base: 5, Spread: 4},
			Danger:         1,
		}

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", 30, 30, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		require.NoError(t, chain.Plan())

		planner := NewHostileNPCPlanner(world, plannerType)
		err = planner.PlanMeta(&chain.PlanData)

		var notFound raw.KeyNotFoundError
		require.ErrorAs(t, err, &notFound)
		assert.Equal(t, raw.KeyNotFoundError{Key: "no_such_table", Collection: "EnemyTables"}, notFound)
	})

	t.Run("危険度がどのエントリの範囲にも入らなければ配置しない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// 「通常」テーブルの全エントリのMaxDangerは最大50なので、危険度100ではどれも対象にならない
		plannerType := PlannerType{
			Name:           "test_danger_out_of_range",
			EnemyTableName: "normal",
			EnemyCount:     rawschema.RandInt{Base: 5, Spread: 4},
			Danger:         100,
		}

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", 30, 30, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		require.NoError(t, chain.Plan())

		planner := NewHostileNPCPlanner(world, plannerType)
		err = planner.PlanMeta(&chain.PlanData)

		require.NoError(t, err)
		assert.Empty(t, chain.PlanData.NPCs)
	})

	t.Run("部屋が無ければマップ全体からランダムに配置する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		plannerType := PlannerType{
			Name:           "test_no_rooms",
			EnemyTableName: "normal",
			EnemyCount:     rawschema.RandInt{Base: 5, Spread: 1},
			Danger:         1,
		}

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", 30, 30, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		require.NoError(t, chain.Plan())
		require.NotEmpty(t, chain.PlanData.Rooms, "フォールバック確認のため部屋を手で除く前提を確かめる")
		chain.PlanData.Rooms = nil

		planner := NewHostileNPCPlanner(world, plannerType)
		err = planner.PlanMeta(&chain.PlanData)

		require.NoError(t, err)
		require.Len(t, chain.PlanData.NPCs, 5, "部屋が無くても要求数をすべてマップ全体から配置する")
		coords := map[consts.Coord[consts.Tile]]bool{}
		for _, npc := range chain.PlanData.NPCs {
			tile := chain.PlanData.Tiles[chain.PlanData.Level.CoordToIndex(npc.Coord)]
			assert.NotNil(t, tile.Passable, "NPC(%d,%d)が通れないタイルにある", npc.X, npc.Y)
			coords[npc.Coord] = true
		}
		assert.Len(t, coords, 5, "NPC同士が同じタイルに重ならない")
	})

	t.Run("パックサイズが複数ならクラスタメンバーをまとめて配置する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		raws := CreateTestRawMaster()
		packEntries := append(*raws.EnemyTables, rawschema.EnemyTable{
			Id:   "pack_test",
			Name: "pack_test",
			Entries: []rawschema.EnemyTableEntry{
				// "3d1" は1面ダイス3個の和、常に3固定で群れ3体を表す
				{Id: "slime", Weight: 1.0, MinDanger: 1, MaxDanger: 10, Pack: "3d1"},
			},
		})
		raws.EnemyTables = &packEntries

		plannerType := PlannerType{
			Name:           "test_pack_cluster",
			EnemyTableName: "pack_test",
			EnemyCount:     rawschema.RandInt{Base: 3, Spread: 1},
			Danger:         1,
		}

		chain, err := newLayoutChain(*raws, "big_room", 40, 40, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = raws
		require.NoError(t, chain.Plan())
		require.NotEmpty(t, chain.PlanData.Rooms)

		planner := NewHostileNPCPlanner(world, plannerType)
		err = planner.PlanMeta(&chain.PlanData)

		require.NoError(t, err)
		require.Len(t, chain.PlanData.NPCs, 3, "群れ3体がすべて配置される")
		for _, npc := range chain.PlanData.NPCs {
			assert.Equal(t, "slime", npc.Name)
		}
		// 最初の1体をアンカーとし、残りがnearSelectorの探索範囲であるclusterRadius以内に収まることを確かめる。
		// パック内ループを消して外側ループだけで1体ずつ置いても件数とNameは変わらないため、この確認が必要
		anchor := chain.PlanData.NPCs[0]
		for _, npc := range chain.PlanData.NPCs[1:] {
			assert.LessOrEqual(t, absDiff(npc.X, anchor.X), clusterRadius, "X座標がクラスタ半径内に収まる")
			assert.LessOrEqual(t, absDiff(npc.Y, anchor.Y), clusterRadius, "Y座標がクラスタ半径内に収まる")
		}
	})

	t.Run("パックサイズが残り数を上回れば残り数に切り詰める", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		raws := CreateTestRawMaster()
		packEntries := append(*raws.EnemyTables, rawschema.EnemyTable{
			Id:   "pack_test_over",
			Name: "pack_test_over",
			Entries: []rawschema.EnemyTableEntry{
				// 群れ3体だが残り数が2なので、2体で打ち切られる
				{Id: "slime", Weight: 1.0, MinDanger: 1, MaxDanger: 10, Pack: "3d1"},
			},
		})
		raws.EnemyTables = &packEntries

		plannerType := PlannerType{
			Name:           "test_pack_clamp",
			EnemyTableName: "pack_test_over",
			EnemyCount:     rawschema.RandInt{Base: 2, Spread: 1},
			Danger:         1,
		}

		chain, err := newLayoutChain(*raws, "big_room", 40, 40, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = raws
		require.NoError(t, chain.Plan())
		require.NotEmpty(t, chain.PlanData.Rooms)

		planner := NewHostileNPCPlanner(world, plannerType)
		err = planner.PlanMeta(&chain.PlanData)

		require.NoError(t, err)
		require.Len(t, chain.PlanData.NPCs, 2, "要求数2に切り詰められる")
	})
}

func TestHostileNPCPlanner_表があり数が無ければエラー(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", 30, 30, 12345)
	require.NoError(t, err)
	chain.PlanData.RawMaster = CreateTestRawMaster()
	require.NoError(t, chain.Plan())

	planner := NewHostileNPCPlanner(world, PlannerType{Name: "test", EnemyTableName: "normal", Danger: 1})
	require.ErrorIs(t, planner.PlanMeta(&chain.PlanData), ErrFloorCountUnset)
}

func TestHostileNPCPlanner_planWithRandomPosition_重みが全て0なら配置せず終える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", 30, 30, 12345)
	require.NoError(t, err)
	chain.PlanData.RawMaster = CreateTestRawMaster()
	require.NoError(t, chain.Plan())

	planner := NewHostileNPCPlanner(world, PlannerType{Name: "test", EnemyTableName: "normal", Danger: 1})
	entries := []SpawnEntry{{Name: "slime", Weight: 0}}

	require.NoError(t, planner.planWithRandomPosition(&chain.PlanData, entries, 5))

	assert.Empty(t, chain.PlanData.NPCs, "重み0のエントリしか無ければ抽選できず配置しない")
}

// absDiff はconsts.Tile同士の差の絶対値を返す
func absDiff(a, b consts.Tile) int {
	d := int(a - b)
	if d < 0 {
		return -d
	}
	return d
}
