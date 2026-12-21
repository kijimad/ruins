package dungeon

import (
	"errors"
	"fmt"
	"math/rand/v2"

	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/kijimaD/ruins/internal/i18n"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// StageDefinition はステージ種別の静的マスタ。セーブに含めず StageKey.Name で引く。
// マスタ、すなわち不変の設定と、プレイ固有データ、すなわち StageKey・StageField・SeamlessBand などの
// 可変でセーブ対象のデータを分ける境界。種別はフラグでなく実装する型で表す。
type StageDefinition interface {
	// Name は種別の識別名。StageKey.Name と一致し、登録表を引くキーになる
	Name() string
	// BaseTemperature は基本気温。摂氏
	BaseTemperature() int
}

// PlannerWeight はマップ種類と出現重みのペアを表す
type PlannerWeight struct {
	PlannerType mapplanner.PlannerType
	Weight      float64
}

// DungeonDefinition はフロアを生成して潜る通常ダンジョンのマスタ。
// フィールドは不変なので非公開にし、アクセサ経由でのみ読む。
//
// 型名は OverworldDefinition と対になる Definition 系で、両者が同じ StageDefinition を実装することを表す。
// パッケージ名との stutter より、対称な命名で種別の並びを読みやすくする方を優先する。
//
//nolint:revive // DungeonDefinition は OverworldDefinition と対称にするため意図的にこの名前にする
type DungeonDefinition struct {
	name        string
	displayName i18n.Msgid
	enemyTable  rawschema.EnemyTableId
	itemTable   rawschema.ItemTableId
	enemyCount  rawschema.RandInt
	itemCount   rawschema.RandInt
	plannerPool []PlannerWeight
	baseTemp    int
	ground      rawschema.TileId
	nextPortal  rawschema.PropId
	prevPortal  rawschema.PropId
}

// Name はダンジョンの識別名を返す。raw の dungeons の行の id にあたる
func (d *DungeonDefinition) Name() string { return d.name }

// DisplayName はダンジョンの表示名を返す
func (d *DungeonDefinition) DisplayName() i18n.Msgid { return d.displayName }

// BaseTemperature は基本気温を返す
func (d *DungeonDefinition) BaseTemperature() int { return d.baseTemp }

// EnemyTableName は敵テーブル名を返す
func (d *DungeonDefinition) EnemyTableName() rawschema.EnemyTableId { return d.enemyTable }

// ItemTableName はアイテムテーブル名を返す
func (d *DungeonDefinition) ItemTableName() rawschema.ItemTableId { return d.itemTable }

// EnemyCount はフロアに置く敵の数を返す
func (d *DungeonDefinition) EnemyCount() rawschema.RandInt { return d.enemyCount }

// ItemCount はフロアに置くアイテムの数を返す
func (d *DungeonDefinition) ItemCount() rawschema.RandInt { return d.itemCount }

// PlannerPool は使用するマップ種類と重みの一覧を返す。表示や検証での読み取り用。
func (d *DungeonDefinition) PlannerPool() []PlannerWeight { return d.plannerPool }

var (
	// errEmptyPlannerPool は抽選するプランナープールが空のときに返す
	errEmptyPlannerPool = errors.New("planner pool is empty")
	// errZeroPlannerWeight はプランナープールの重みの合計が0のときに返す
	errZeroPlannerWeight = errors.New("planner pool total weight is 0")
)

// SelectPlanner は PlannerPool から重み付き抽選で PlannerType を選ぶ。
// プランナー抽選はフロアを生成するダンジョン固有の振る舞いなのでこの型のメソッドにする。
func (d *DungeonDefinition) SelectPlanner(rng *rand.Rand) (mapplanner.PlannerType, error) {
	if len(d.plannerPool) == 0 {
		return mapplanner.PlannerType{}, fmt.Errorf("%w: %s", errEmptyPlannerPool, d.name)
	}

	i, ok := random.Pick(rng, d.plannerPool, func(pw PlannerWeight) float64 { return pw.Weight })
	if !ok {
		return mapplanner.PlannerType{}, fmt.Errorf("%w: %s", errZeroPlannerWeight, d.name)
	}
	return d.plannerPool[i].PlannerType, nil
}

// NextPortal は次の階へ進むポータルの置物の行 id を返す
func (d *DungeonDefinition) NextPortal() rawschema.PropId { return d.nextPortal }

// PrevPortal は1つ上の階へ戻るポータルの置物の行 id を返す
func (d *DungeonDefinition) PrevPortal() rawschema.PropId { return d.prevPortal }

// Ground は地面を下地で埋める間取りの下地のタイルを返す。持たなければ空
func (d *DungeonDefinition) Ground() rawschema.TileId { return d.ground }

// OverworldDefinition は帯をスライドし続けるオーバーワールドのマスタ。
// フロアを生成しないので、ダンジョン専用のテーブルやプランナーを持たない。
// 帯形状 chunkW/chunkH/cols は静的な設定なのでマスタが持つ。RunSeed はプレイごとに変わるため
// プレイ固有データ SeamlessBand が持ち、ここには含めない。
type OverworldDefinition struct {
	name     string
	baseTemp int
	chunkW   consts.Tile
	chunkH   consts.Tile
	cols     consts.Chunk
	rows     consts.Chunk
}

// NewOverworldDefinition はオーバーワールド種別を構成する。帯形状を含む設定を渡す。
// rows は帯の縦チャンク行数で、北から南へ rows 本のレーンが並ぶ。
// 本番は登録済みの DungeonOverworld を使い、テストは任意形状の種別を組むのに使う。
func NewOverworldDefinition(name string, baseTemp int, chunkW, chunkH consts.Tile, cols, rows consts.Chunk) *OverworldDefinition {
	return &OverworldDefinition{name: name, baseTemp: baseTemp, chunkW: chunkW, chunkH: chunkH, cols: cols, rows: rows}
}

// Name はオーバーワールドの識別名を返す
func (o *OverworldDefinition) Name() string { return o.name }

// BaseTemperature は基本気温を返す
func (o *OverworldDefinition) BaseTemperature() int { return o.baseTemp }

// BandShape は帯の形状、1チャンクの幅と高さ、横のチャンク数、縦の行数を返す。RunSeed は含まない。
func (o *OverworldDefinition) BandShape() (chunkW, chunkH consts.Tile, cols, rows consts.Chunk) {
	return o.chunkW, o.chunkH, o.cols, o.rows
}
