package dungeon

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// loadRaws は実データの raw を読む
func loadRaws(t *testing.T) rawschema.Raws {
	t.Helper()
	raws, err := raw.LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	return raws
}

func TestGetAllDungeons_実データ(t *testing.T) {
	t.Parallel()

	type planner struct {
		Name   string
		Weight float64
	}
	type view struct {
		Name, EnemyTable, ItemTable string
		BaseTemp                    int
		EnemyCount, ItemCount       rawschema.RandInt
		Planners                    []planner
	}
	defs := GetAllDungeons(loadRaws(t))
	got := make([]view, 0, len(defs))
	for _, d := range defs {
		v := view{Name: d.Name(), EnemyTable: string(d.EnemyTableName()), ItemTable: string(d.ItemTableName()), BaseTemp: d.BaseTemperature(), EnemyCount: d.EnemyCount(), ItemCount: d.ItemCount()}
		for _, p := range d.PlannerPool() {
			v.Planners = append(v.Planners, planner{Name: p.PlannerType.Name, Weight: p.Weight})
		}
		got = append(got, v)
	}
	assert.Equal(t, []view{
		{Name: "dead_forest", EnemyTable: "forest", ItemTable: "forest", BaseTemp: 0, EnemyCount: rawschema.RandInt{Base: 5, Spread: 4}, ItemCount: rawschema.RandInt{Base: 8, Spread: 5}, Planners: []planner{{"forest", 5}, {"small_room", 2}, {"big_room", 1}}},
		{Name: "ash_cave", EnemyTable: "cave", ItemTable: "cave", BaseTemp: 5, EnemyCount: rawschema.RandInt{Base: 5, Spread: 4}, ItemCount: rawschema.RandInt{Base: 8, Spread: 5}, Planners: []planner{{"cave", 6}, {"small_room", 1}, {"big_room", 2}}},
		{Name: "forgotten_ruins", EnemyTable: "ruins_area", ItemTable: "ruins_area", BaseTemp: 15, EnemyCount: rawschema.RandInt{Base: 5, Spread: 4}, ItemCount: rawschema.RandInt{Base: 8, Spread: 5}, Planners: []planner{{"small_room", 4}, {"ruins", 3}, {"big_room", 2}}},
	}, got)
}

func TestGetStageDefinition(t *testing.T) {
	t.Parallel()
	raws := loadRaws(t)

	t.Run("raw の行のダンジョンを id で引ける", func(t *testing.T) {
		t.Parallel()
		def, found := GetStageDefinition(raws, "dead_forest")
		require.True(t, found)
		assert.Equal(t, "dead_forest", def.Name())
		_, ok := def.(*DungeonDefinition)
		require.True(t, ok, "通常ダンジョンは DungeonDefinition")
	})

	t.Run("オーバーワールドは OverworldDefinition として引ける", func(t *testing.T) {
		t.Parallel()
		def, found := GetStageDefinition(raws, "Overworld")
		require.True(t, found)
		_, ok := def.(*OverworldDefinition)
		assert.True(t, ok, "オーバーワールドは OverworldDefinition でフロアを生成しない別の型")
	})

	t.Run("存在しないダンジョンはfalseを返す", func(t *testing.T) {
		t.Parallel()
		_, found := GetStageDefinition(raws, "存在しないダンジョン")
		assert.False(t, found)
	})
}

func TestBaseTemperatureFor(t *testing.T) {
	t.Parallel()
	raws := loadRaws(t)

	t.Run("raw の行のダンジョンの気温を返す", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, 5, BaseTemperatureFor(raws, "ash_cave"))
	})

	t.Run("一覧に出さない行のダンジョンの気温も返す", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, 20, BaseTemperatureFor(raws, DebugTownID))
	})

	t.Run("未登録の名前は0を返す", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, 0, BaseTemperatureFor(raws, "存在しないダンジョン"))
	})
}

func TestDefinitions(t *testing.T) {
	t.Parallel()

	t.Run("DungeonOverworldの設定が正しい", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, "Overworld", DungeonOverworld.Name())
		assert.Equal(t, 0, DungeonOverworld.BaseTemperature())
		chunkW, chunkH, cols, rows := DungeonOverworld.BandShape()
		assert.Equal(t, consts.Tile(30), chunkW)
		assert.Equal(t, consts.Tile(30), chunkH)
		assert.Equal(t, consts.Chunk(15), cols)
		assert.Equal(t, consts.Chunk(15), rows)
	})
}

func TestNewDungeonDefinition_行の下地を引き継ぐ(t *testing.T) {
	t.Parallel()

	forest := newDungeonDefinition(&rawschema.Dungeon{Id: "forest", Ground: new(rawschema.TileId("dirt"))})
	assert.Equal(t, rawschema.TileId("dirt"), forest.Ground())
	cave := newDungeonDefinition(&rawschema.Dungeon{Id: "cave"})
	assert.Empty(t, cave.Ground(), "行が下地を省けば空")
}

// TestNewDungeonDefinition_行の表示名を引き継ぐ は raw の行の名前が DisplayName に写ることを検証する。
func TestNewDungeonDefinition_行の表示名を引き継ぐ(t *testing.T) {
	t.Parallel()

	forest := newDungeonDefinition(&rawschema.Dungeon{Id: "forest", Name: "森"})
	assert.Equal(t, i18n.Msgid("森"), forest.DisplayName())
}

// TestGetDungeonDefinition は名前から遺跡の定義を引き、未登録と階を生成しない定義をそれぞれのエラーで返すことを検証する。
func TestGetDungeonDefinition(t *testing.T) {
	t.Parallel()
	raws := loadRaws(t)

	t.Run("見つかればダンジョン定義を返す", func(t *testing.T) {
		t.Parallel()
		def, err := GetDungeonDefinition(raws, "ash_cave")
		require.NoError(t, err)
		assert.Equal(t, "ash_cave", def.Name())
	})

	t.Run("未登録ならエラーを返す", func(t *testing.T) {
		t.Parallel()
		_, err := GetDungeonDefinition(raws, "存在しないダンジョン")
		require.ErrorIs(t, err, errStageNotFound)
	})

	t.Run("階を生成しない定義ならエラーを返す", func(t *testing.T) {
		t.Parallel()
		_, err := GetDungeonDefinition(raws, DungeonOverworld.Name())
		require.ErrorIs(t, err, errNotDungeon)
	})
}
