package dungeon

import (
	"errors"
	"fmt"

	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// デバッグで名前を指して入るダンジョンの行の id
const (
	// DebugID は小部屋だけのデバッグ用ダンジョン
	DebugID = "debug"
	// DebugTownID は街用NPCと収納箱を絵で固定配置したデバッグ用ダンジョン
	DebugTownID = "debug_town"
)

// 内部用のステージのマスタ定義
var (
	// DungeonOverworld はオーバーワールド帯を表す定義。
	// フロアを作り直さず帯をスライドさせ続ける。ダンジョン専用フィールドを持たない別の型。
	// 帯形状 30x30 のチャンクを横15枚・縦15枚並べる。1チャンク=1建物=地図の1マスの縮尺。
	// 1タイルを 1m とし、チャンクは 20 四方の区画と幅 10 の街路からなる。
	// この形状はマスタの設定で、RunSeed だけがプレイごとに変わる。
	DungeonOverworld = NewOverworldDefinition("Overworld", 0, 30, 30, 15, 15)
)

// GetAllDungeons は raw の dungeons の行から、遺跡の入口から入れる全ダンジョン定義を行の順に返す。
// オーバーワールドの定義と、入口の重みが0のデバッグ用の行は含まない。
func GetAllDungeons(raws rawschema.Raws) []*DungeonDefinition {
	rows := raw.PtrSlice(raws.Dungeons)
	defs := make([]*DungeonDefinition, 0, len(rows))
	for i := range rows {
		if !raw.DungeonReachable(&rows[i]) {
			continue
		}
		defs = append(defs, newDungeonDefinition(&rows[i]))
	}
	return defs
}

// newDungeonDefinition は raw の dungeons の1行からダンジョン定義を組み立てる
func newDungeonDefinition(row *rawschema.Dungeon) *DungeonDefinition {
	pool := make([]PlannerWeight, 0, len(row.Planners))
	for _, p := range row.Planners {
		pool = append(pool, PlannerWeight{PlannerType: mapplanner.LayoutPlannerType(p.Id), Weight: p.Weight})
	}
	def := &DungeonDefinition{
		name:        string(row.Id),
		displayName: i18n.Msgid(row.Name),
		enemyTable:  row.EnemyTable,
		itemTable:   row.ItemTable,
		enemyCount:  row.EnemyCount,
		itemCount:   row.ItemCount,
		baseTemp:    row.BaseTemp,
		plannerPool: pool,
		nextPortal:  row.NextPortal,
		prevPortal:  row.PrevPortal,
	}
	if row.Ground != nil {
		def.ground = *row.Ground
	}
	return def
}

// internalDefinitions は選択画面に表示しない内部用の定義
var internalDefinitions = []StageDefinition{
	DungeonOverworld,
}

// BaseTemperatureFor は名前のステージ定義の基本気温を返す。未登録は0。
// ステージ生成時に StageField.BaseTemp へ写し、気温計算が dungeon 登録表を引かずに済むようにする
func BaseTemperatureFor(raws rawschema.Raws, name string) int {
	if def, ok := GetStageDefinition(raws, name); ok {
		return def.BaseTemperature()
	}
	return 0
}

// GetStageDefinition は名前からステージ定義のマスタを取得する。ダンジョンは raw の行の id で引き、入口の重みが0のデバッグ用の行も引く。
func GetStageDefinition(raws rawschema.Raws, name string) (StageDefinition, bool) {
	// 内部用の定義を先にチェックする
	for _, k := range internalDefinitions {
		if k.Name() == name {
			return k, true
		}
	}
	rows := raw.PtrSlice(raws.Dungeons)
	for i := range rows {
		if string(rows[i].Id) == name {
			return newDungeonDefinition(&rows[i]), true
		}
	}
	return nil, false
}

var (
	// errStageNotFound は名前のステージ定義が登録されていないときに返す
	errStageNotFound = errors.New("stage definition not found")
	// errNotDungeon は名前の定義が階を生成しない種別のときに返す
	errNotDungeon = errors.New("stage definition cannot generate a floor")
)

// GetDungeonDefinition は名前から階を生成する遺跡の定義を引く。未登録、またはオーバーワールドのような
// 階を生成しない定義なら error を返す
func GetDungeonDefinition(raws rawschema.Raws, defName string) (*DungeonDefinition, error) {
	def, found := GetStageDefinition(raws, defName)
	if !found {
		return nil, fmt.Errorf("%w: %s", errStageNotFound, defName)
	}
	dk, ok := def.(*DungeonDefinition)
	if !ok {
		return nil, fmt.Errorf("%w: %s", errNotDungeon, defName)
	}
	return dk, nil
}
