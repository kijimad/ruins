package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// coldDungeonName は基本気温0度のテスト用ダンジョン定義名。raw の dungeons の行の id。
const coldDungeonName = "dead_forest"

func TestNorthDepthChunks(t *testing.T) {
	t.Parallel()

	t.Run("帯を持たないステージでは0", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		assert.Equal(t, 0, query.NorthDepthChunks(world, 45), "帯データが無ければ奥行きは0")
	})

	t.Run("退化した帯は0を返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
		sb := query.EnsureSeamlessBand(world)
		// ChunkH=0 はゼロ除算を、Rows=0 は起点計算をそれぞれ壊すので、退化入力は0で弾く
		sb.ChunkH, sb.Rows = 0, 0
		assert.Equal(t, 0, query.NorthDepthChunks(world, 45), "ChunkH=0/Rows=0 の退化帯は0")
	})

	t.Run("湧き位置を起点に奥行きを測る", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
		sb := query.EnsureSeamlessBand(world)
		// chunkH=30, rows=3 なら中央行は chunk1。ここが湧き位置で奥行き0の起点。北は -Y
		sb.ChunkH, sb.Rows = 30, 3

		assert.Equal(t, 0, query.NorthDepthChunks(world, 45), "中央行(chunk1)は起点なので0")
		assert.Equal(t, 0, query.NorthDepthChunks(world, 75), "南(chunk2)はクランプで0")
		assert.Equal(t, 1, query.NorthDepthChunks(world, 15), "1つ北(chunk0)は1")
	})

	t.Run("帯シフトぶん奥行きが増える", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
		sb := query.EnsureSeamlessBand(world)
		sb.ChunkH, sb.Rows = 30, 3
		sb.NorthIndex = 5 // 5チャンク北へストリーミング済み

		// 絶対Y = 45 - 5*30 = -105 → chunk-4。起点 chunk1 から 5 北
		assert.Equal(t, 5, query.NorthDepthChunks(world, 45), "シフトぶん奥行きが増える")
	})

	t.Run("シフト境界で奥行きが1ずつ連続する", func(t *testing.T) {
		t.Parallel()
		depthAt := func(northIndex consts.Chunk) int {
			world := testutil.InitTestWorld(t)
			query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
			sb := query.EnsureSeamlessBand(world)
			sb.ChunkH, sb.Rows, sb.NorthIndex = 30, 3, northIndex
			return query.NorthDepthChunks(world, 45)
		}
		// 同じ帯ローカル Y=45 で、北シフトが1増えると奥行きも丁度1増える。負の絶対Yの床除算で境界が飛ばない
		assert.Equal(t, depthAt(4)+1, depthAt(5), "シフトをまたいで奥行きが連続する")
	})
}

func TestTileEnvironmentAt(t *testing.T) {
	t.Parallel()

	t.Run("囲われは緩和度として返り加算℃には入らない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		tile := world.ECS.NewEntity()
		world.Components.GridElement.Add(tile, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 5, Y: 5}})
		world.Components.TileEnvironment.Add(tile, &gc.TileEnvironment{
			Shelter: rawschema.Indoor,
		})

		env := query.TileEnvironmentAt(world, 5, 5)
		assert.Equal(t, gc.TileEnvironment{Shelter: rawschema.Indoor}, env)
		assert.Equal(t, 0, world.Resources.TileEnvDefs.TempModifier(env))
	})

	t.Run("水と植生は加算℃として返る", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		tile := world.ECS.NewEntity()
		world.Components.GridElement.Add(tile, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 5, Y: 5}})
		world.Components.TileEnvironment.Add(tile, &gc.TileEnvironment{
			Shelter: rawschema.Outdoor,
			Water:   rawschema.Nearby,
			Foliage: "forest",
		})

		env := query.TileEnvironmentAt(world, 5, 5)
		assert.Equal(t, gc.TileEnvironment{Shelter: rawschema.Outdoor, Water: rawschema.Nearby, Foliage: "forest"}, env)
		assert.Equal(t, -8, world.Resources.TileEnvDefs.TempModifier(env))
	})

	t.Run("タイルが存在しない場合は屋外かつ0を返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		env := query.TileEnvironmentAt(world, 5, 5)
		assert.Equal(t, gc.TileEnvironment{Shelter: rawschema.Outdoor}, env)
		assert.Equal(t, 0, world.Resources.TileEnvDefs.TempModifier(env))
	})
}

func TestAmbientTemperatureAt_オーバーワールドは季節の世界温度そのもの(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	// 25日目の昼。冬の底 -30 に昼補正 +10
	query.GetGameTime(world).TotalTurns = 24*1500 + 500
	// 帯データの有無が屋外判定を兼ねる。オーバーワールドにして帯を付ける
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	query.EnsureSeamlessBand(world)

	temp, err := query.AmbientTemperatureAt(world, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, -20, temp, "屋外は季節世界温度 -30 に昼補正 +10 を足す")
}

func TestAmbientTemperatureAt_Dungeon未設定ならエラー(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.SetDungeon(world, nil)

	_, err := query.AmbientTemperatureAt(world, 0, 0)
	require.Error(t, err)
}

func TestAmbientTemperatureAt_屋外はステージ定義が無くても世界温度を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetGameTime(world).TotalTurns = 24*1500 + 500
	query.GetDungeon(world).CurrentStage = gc.StageKey{Name: "未登録の屋外"}
	query.EnsureSeamlessBand(world)

	temp, err := query.AmbientTemperatureAt(world, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, -20, temp, "屋外はステージ定義に依らず世界温度そのものを返す")
}

func TestAmbientTemperatureAt_ダンジョンの囲われたタイルは世界温度を緩和して受ける(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetGameTime(world).TotalTurns = 24*1500 + 500
	query.GetDungeon(world).CurrentStage = gc.NewDungeonStage(coldDungeonName, 1)

	tile := world.ECS.NewEntity()
	world.Components.GridElement.Add(tile, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 0, Y: 0}})
	world.Components.TileEnvironment.Add(tile, &gc.TileEnvironment{Shelter: rawschema.Indoor})

	temp, err := query.AmbientTemperatureAt(world, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, 7, temp, "屋内はアンカー15へ外気の1/4だけ寄せた 15+(-20-15)/4 = 7 になる")
}

func TestAmbientTemperatureAt_ダンジョンの囲われていないタイルは世界温度をそのまま受ける(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetGameTime(world).TotalTurns = 24*1500 + 500
	query.GetDungeon(world).CurrentStage = gc.NewDungeonStage(coldDungeonName, 1)

	temp, err := query.AmbientTemperatureAt(world, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, -20, temp, "囲われが無ければ基本気温 0 に世界温度 -20 をそのまま足す")
}

func TestAmbientTemperatureAt_オーバーワールドの屋内タイルは世界温度を緩和して受ける(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetGameTime(world).TotalTurns = 24*1500 + 500
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	query.EnsureSeamlessBand(world)

	tile := world.ECS.NewEntity()
	world.Components.GridElement.Add(tile, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 0, Y: 0}})
	world.Components.TileEnvironment.Add(tile, &gc.TileEnvironment{Shelter: rawschema.Indoor})

	temp, err := query.AmbientTemperatureAt(world, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, 7, temp, "オーバーワールドの屋内はアンカー15へ外気の1/4だけ寄せた 7 になる")
}

func TestAmbientTemperatureAt_温暖時も屋内は屋外より寒くならない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetGameTime(world).TotalTurns = 0
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	query.EnsureSeamlessBand(world)

	tile := world.ECS.NewEntity()
	world.Components.GridElement.Add(tile, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 0, Y: 0}})
	world.Components.TileEnvironment.Add(tile, &gc.TileEnvironment{Shelter: rawschema.Indoor})

	temp, err := query.AmbientTemperatureAt(world, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, 13, temp, "屋内はアンカー15へ外気の1/4だけ寄せた 15+(5-15)/4 = 13 で屋外の 5 より暖かい")
}

func TestAmbientTemperatureAt_熱源は環境気温を押し上げる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetGameTime(world).TotalTurns = 24*1500 + 500
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	query.EnsureSeamlessBand(world)

	fire := world.ECS.NewEntity()
	world.Components.GridElement.Add(fire, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 0, Y: 0}})
	world.Components.HeatSource.Add(fire, &gc.HeatSource{Radius: 2, Warmth: 0.75})

	temp, err := query.AmbientTemperatureAt(world, 1, 0)
	require.NoError(t, err)
	assert.Equal(t, 3, temp, "半径内は一律。押し上げは 0.75*30=22.5→23℃ で -20 が 3 になる")
}

func TestAmbientTemperatureAt_半屋外タイルは世界温度を中間の強さで受ける(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetGameTime(world).TotalTurns = 24*1500 + 500
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	query.EnsureSeamlessBand(world)

	tile := world.ECS.NewEntity()
	world.Components.GridElement.Add(tile, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 0, Y: 0}})
	world.Components.TileEnvironment.Add(tile, &gc.TileEnvironment{Shelter: rawschema.Partial})

	temp, err := query.AmbientTemperatureAt(world, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, -7, temp, "半屋外はアンカー12へ外気の6割だけ寄せた 12+(-20-12)*0.6 = -7 になる")
}

func TestAmbientTemperatureAt_冬の屋内は屋外より暖かい(t *testing.T) {
	t.Parallel()
	const winterNoon consts.Turn = 24*1500 + 500

	outdoor := func() int {
		world := testutil.InitTestWorld(t)
		query.GetGameTime(world).TotalTurns = winterNoon
		query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
		query.EnsureSeamlessBand(world)
		temp, err := query.AmbientTemperatureAt(world, 0, 0)
		require.NoError(t, err)
		return temp
	}()
	indoor := func() int {
		world := testutil.InitTestWorld(t)
		query.GetGameTime(world).TotalTurns = winterNoon
		query.GetDungeon(world).CurrentStage = gc.NewDungeonStage(coldDungeonName, 1)
		tile := world.ECS.NewEntity()
		world.Components.GridElement.Add(tile, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 0, Y: 0}})
		world.Components.TileEnvironment.Add(tile, &gc.TileEnvironment{Shelter: rawschema.Indoor})
		temp, err := query.AmbientTemperatureAt(world, 0, 0)
		require.NoError(t, err)
		return temp
	}()

	assert.Greater(t, indoor, outdoor, "冬でも屋内は屋外より暖かい退避先になる")
}

func TestAmbientTemperatureAt_StageFieldの基本気温を足す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	// 開始直後の春。世界温度 = 5。基本気温は StageField に確定済みの値を読む
	query.GetGameTime(world).TotalTurns = 0
	key := gc.NewDungeonStage(coldDungeonName, 1)
	query.GetDungeon(world).CurrentStage = key
	query.EnsureStageField(world, key).BaseTemp = 20

	temp, err := query.AmbientTemperatureAt(world, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, 25, temp, "基本気温 20 に屋外世界温度 5 を足した 25 になる")
}

func TestCalculateEquippedInsulation(t *testing.T) {
	t.Parallel()

	t.Run("装備なしの場合は全て0", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
		require.NoError(t, err)

		insulation := query.CalculateEquippedInsulation(world, player)
		assert.Equal(t, 0, insulation.Cold)
		assert.Equal(t, 0, insulation.Heat)
	})

	t.Run("装備の断熱値が合算される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
		require.NoError(t, err)

		armor := world.ECS.NewEntity()
		world.Components.Wearable.Add(armor, &gc.Wearable{
			EquipmentCategory: rawschema.EquipmentCategoryTORSO,
			InsulationCold:    10,
			InsulationHeat:    5,
		})
		world.Components.LocationEquipped.Add(armor, &gc.LocationEquipped{
			Owner: player,
		})

		helmet := world.ECS.NewEntity()
		world.Components.Wearable.Add(helmet, &gc.Wearable{
			EquipmentCategory: rawschema.EquipmentCategoryHEAD,
			InsulationCold:    3,
			InsulationHeat:    2,
		})
		world.Components.LocationEquipped.Add(helmet, &gc.LocationEquipped{
			Owner: player,
		})

		insulation := query.CalculateEquippedInsulation(world, player)
		assert.Equal(t, 13, insulation.Cold)
		assert.Equal(t, 7, insulation.Heat)
	})

	t.Run("別オーナーの装備は数えない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
		require.NoError(t, err)
		other := world.ECS.NewEntity()

		armor := world.ECS.NewEntity()
		world.Components.Wearable.Add(armor, &gc.Wearable{
			EquipmentCategory: rawschema.EquipmentCategoryTORSO,
			InsulationCold:    10,
			InsulationHeat:    5,
		})
		world.Components.LocationEquipped.Add(armor, &gc.LocationEquipped{Owner: other})

		insulation := query.CalculateEquippedInsulation(world, player)
		assert.Equal(t, 0, insulation.Cold, "別オーナーの装備は数えない")
		assert.Equal(t, 0, insulation.Heat)
	})
}

func TestHeatSourceWarmthAt_半径内は一律で効き半径外は無視する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	addHeatSource := func(x, y, radius consts.Tile, warmth float64) {
		e := world.ECS.NewEntity()
		world.Components.GridElement.Add(e, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: x, Y: y}})
		world.Components.HeatSource.Add(e, &gc.HeatSource{Radius: radius, Warmth: warmth})
	}
	addHeatSource(5, 5, 2, 0.6)
	addHeatSource(20, 20, 1, 9.9)

	// 半径内は距離によらず満額。減衰しない
	assert.InDelta(t, 0.6, query.HeatSourceWarmthAt(world, 5, 5), 1e-9)
	assert.InDelta(t, 0.6, query.HeatSourceWarmthAt(world, 6, 5), 1e-9)
	assert.InDelta(t, 0.6, query.HeatSourceWarmthAt(world, 7, 5), 1e-9)
	// 半径外は効かない
	assert.InDelta(t, 0.0, query.HeatSourceWarmthAt(world, 8, 5), 1e-9)
}

func TestHeatSourceWarmthAt_複数の熱源を加算する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	addHeatSource := func(x, y, radius consts.Tile, warmth float64) {
		e := world.ECS.NewEntity()
		world.Components.GridElement.Add(e, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: x, Y: y}})
		world.Components.HeatSource.Add(e, &gc.HeatSource{Radius: radius, Warmth: warmth})
	}
	addHeatSource(5, 5, 1, 0.5)
	addHeatSource(6, 6, 2, 0.3)

	// (5,5) は両熱源の半径内なので満額どうしを加算する
	assert.InDelta(t, 0.8, query.HeatSourceWarmthAt(world, 5, 5), 1e-9)
}

func TestClimateTemperatureAt_時間帯を含まないその日の平均気温で雪の割合を決める(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		turns        consts.Turn
		wantClimate  int
		wantAmbient  int
		wantFraction float64
	}{
		{"冬の昼は昼の補正を除いた冬の底で全面に雪が積もる", 24*1500 + 500, -30, -20, 1},
		{"春の始まりは雪が積もらない", 0, 5, 5, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			query.GetGameTime(world).TotalTurns = tt.turns
			query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
			query.EnsureSeamlessBand(world)

			ambient, err := query.AmbientTemperatureAt(world, 0, 0)
			require.NoError(t, err)
			assert.Equal(t, tt.wantAmbient, ambient)
			assert.Equal(t, tt.wantClimate, query.ClimateTemperatureAt(world, 0))
			assert.InDelta(t, tt.wantFraction, query.SnowFractionAt(world, 0), 1e-9)
		})
	}
}

func TestSnowFraction(t *testing.T) {
	t.Parallel()

	tests := []struct {
		temp int
		want float64
	}{
		{10, 0},
		{5, 0},
		{0, 5.0 / 35},
		{-5, 10.0 / 35},
		{-30, 1},
		{-40, 1},
	}
	for _, tt := range tests {
		assert.InDelta(t, tt.want, query.SnowFraction(tt.temp), 1e-9, "%d℃", tt.temp)
	}
}

func TestSnowAmount_割合と順位の差から縁ほど薄く積もる(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		fraction float64
		rank     float64
		want     float64
	}{
		{"割合が0なら積もらない", 0, 0, 0},
		{"割合が1なら順位が最も高いマスも全面に積もる", 1, 0.999, 1},
		{"縁の幅の中ほどは半分積もる", 0.5, 0.5, 0.5},
		{"順位が割合を十分に上回れば積もらない", 0.5, 0.7, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.InDelta(t, tt.want, query.SnowAmount(tt.fraction, tt.rank), 1e-9)
		})
	}
}

func TestSnowFractionAt_春でも北へ進むほど雪の割合が増える(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		northIndex consts.Chunk
		want       float64
	}{
		{"北へ4チャンクは3℃で35分の2", 4, 2.0 / 35},
		{"北へ6チャンクは2℃で35分の3", 6, 3.0 / 35},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			query.GetGameTime(world).TotalTurns = 0
			query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
			sb := query.EnsureSeamlessBand(world)
			sb.ChunkH, sb.Rows, sb.NorthIndex = 30, 3, tt.northIndex

			assert.InDelta(t, tt.want, query.SnowFractionAt(world, 45), 1e-9)
		})
	}
}

func TestSnowRankAt_帯がずれても同じ場所は同じ順位になる(t *testing.T) {
	t.Parallel()

	rankAt := func(northIndex consts.Chunk, y consts.Tile) float64 {
		world := testutil.InitTestWorld(t)
		query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
		sb := query.EnsureSeamlessBand(world)
		sb.ChunkH, sb.Rows, sb.NorthIndex = 30, 3, northIndex
		return query.SnowRankAt(world, 7, y)
	}
	// 帯が1チャンク北へずれると、同じ絶対座標は帯ローカルで1チャンクぶん南に来る
	assert.InDelta(t, rankAt(0, 15), rankAt(1, 45), 1e-12)
}

func TestEffectiveInsulation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		cold     int
		wetness  *gc.Wetness
		wantCold int
	}{
		{"濡れを持たない者は装備の断熱のまま", 20, nil, 20},
		{"乾いていれば装備の断熱のまま", 20, &gc.Wetness{Max: 100, Current: 0}, 20},
		{"わずかに濡れただけでは断熱は変わらない", 20, &gc.Wetness{Max: 100000, Current: 1}, 20},
		{"半分濡れると round(20×0.7−2.5)", 20, &gc.Wetness{Max: 100, Current: 50}, 12},
		{"全身が濡れきると round(20×0.4−5)", 20, &gc.Wetness{Max: 100, Current: 100}, 3},
		{"薄着では気化の冷えで負になる", 2, &gc.Wetness{Max: 100, Current: 100}, -4},
		{"負の断熱は濡れで減らさず気化の冷えだけ足す", -4, &gc.Wetness{Max: 100, Current: 100}, -9},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			owner := world.ECS.NewEntity()
			if tt.wetness != nil {
				world.Components.Wetness.Add(owner, tt.wetness)
			}
			item := world.ECS.NewEntity()
			world.Components.LocationEquipped.Add(item, &gc.LocationEquipped{Owner: owner})
			world.Components.Wearable.Add(item, &gc.Wearable{InsulationCold: tt.cold, InsulationHeat: 3})

			assert.Equal(t, query.Insulation{Cold: tt.wantCold, Heat: 3}, query.EffectiveInsulation(world, owner))
		})
	}
}

func TestOutdoorTemperatureAt_気候に時間帯と天候を足す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	gt := query.GetGameTime(world)
	tod := world.Resources.CalendarDefs.TimesOfDay[gt.GetTimeOfDay()].TempModifier
	weather := world.Resources.WeatherDefs.Kinds[query.GetWeather(world).Current].Effect.TempModifier

	assert.Equal(t, query.ClimateTemperatureAt(world, 5)+tod+weather, query.OutdoorTemperatureAt(world, 5))
}
