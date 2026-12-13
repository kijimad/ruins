package components

import (
	"fmt"
	"image/color"
	"math"

	"github.com/kijimaD/ruins/internal/i18n"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/mlange-42/ark/ecs"
)

// InvalidEntity は無効なエンティティを表す。ark は id 0 を予約ゼロエンティティとし
// 実エンティティには割り当てないため、ゼロ値 Entity は安全な無効値として使える。
// エラー時の戻り値などに使う。格納済みエンティティの生存確認には world.ECS.Alive を使う。
var InvalidEntity = ecs.Entity{}

// Upsert はコンポーネントを追加または更新する。
// Arkの Add は既存でパニックし、Set は不在でパニックするため、Has判定で使い分ける。
// 死亡エンティティには設定できずエラーを返す（ArkのHas/Add/Setは死亡でパニックするため事前に弾く）。
func Upsert[T any](world *ecs.World, comp *ecs.Map[T], entity ecs.Entity, data *T) error {
	if !world.Alive(entity) {
		return fmt.Errorf("cannot set component on dead entity: entity=%v", entity)
	}
	if comp.Has(entity) {
		comp.Set(entity, data)
	} else {
		comp.Add(entity, data)
	}
	return nil
}

// addComp は非nilなら対応するMapにコンポーネントを付与する
func addComp[T any](m *ecs.Map[T], entity ecs.Entity, v *T) {
	if v != nil {
		m.Add(entity, v)
	}
}

// CameraDefaultScale は2D描画のズーム率の初期値
const CameraDefaultScale = 0.8

// 3Dオービットカメラの既定値と可動域。見下ろし角と距離のクランプ、向きの巡回といった
// カメラ操作の入力がこの範囲を参照する
const (
	CameraDefaultPitch = 0.62
	CameraDefaultDist  = 16
	CameraMinPitch     = 0.15
	CameraMaxPitch     = 1.45
	CameraMinDist      = 3
	CameraMaxDist      = 25
	// CameraOrientCount は水平角の分割数。8にすると45度刻みで一周する
	CameraOrientCount = 8
)

// Orient はカメラの水平向きを45度刻みで表す。0..CameraOrientCount-1 を巡回する一次情報で、
// 3D世界の描画と、重ねるカーソルやエフェクトの投影と、移動キーの向き解決が同じ値を読む。
type Orient int

// Yaw は水平角をラジアンで返す
func (o Orient) Yaw() float64 {
	return float64(o) * (2 * math.Pi / CameraOrientCount)
}

// Rotated は delta 段だけ回した向きを返す。負や範囲外でも巡回に収める
func (o Orient) Rotated(delta int) Orient {
	n := (int(o)+delta)%CameraOrientCount + CameraOrientCount
	return Orient(n % CameraOrientCount)
}

// Camera は視点を表すコンポーネント。真上から見下ろす2D描画と、ダンジョンのローポリ3D描画とで
// 別々の座標系を1つに持つ。2Dはマップ生成ビジュアライザ、3Dはダンジョン本編が使う。
type Camera struct {
	// Scale/Pos/Target は真上から見下ろす2D描画のカメラ。ズーム率とワールドピクセルの位置。
	// 追従のため、位置は実際値と目標値を別々に持つ
	Scale  float64
	Pos    consts.Coord[consts.WorldPixel]
	Target consts.Coord[consts.WorldPixel]

	// Orient は水平向き、Pitch は見下ろし角のラジアン、Dist は注視点からカメラまでのタイル数
	Orient      Orient
	Pitch, Dist float64
}

// Yaw は水平角をラジアンで返す
func (c Camera) Yaw() float64 {
	return c.Orient.Yaw()
}

// Consumable は消耗品。一度使うとなくなる
type Consumable struct {
	TargetType TargetType
}

// Name はエンティティの表示名を保持する
type Name struct {
	// Name は画面に出す表示名
	Name i18n.Msgid
	// Custom はプレイヤーが付けた名前。訳さずにそのまま出す。空なら Name を訳す
	Custom string
}

// RawID は生成元 raw 定義の Id を保持する同定キー。raw 参照とスタックの同種判定に使う。表示には使わない
type RawID struct {
	// ID は英語の id
	ID string
}

// Description は説明
type Description struct {
	Description i18n.Msgid
}

// Dialog は会話データ
type Dialog struct {
	MessageKey string // メッセージキー
}

// Wearable は装備品。キャラクタが装備することでパラメータを変更できる
type Wearable struct {
	Defense           int                         // 防御力
	EquipmentCategory rawschema.EquipmentCategory // 装備部位
	EquipBonus        EquipBonus                  // ステータスへのボーナス
	InsulationCold    int                         // 耐寒（快適温度の下限を下げる）
	InsulationHeat    int                         // 耐暑（快適温度の上限を上げる）
	WaterproofPercent int                         // 降る物で濡れるのを防ぐ割合。全身への寄与の百分率
	WindproofPercent  int                         // 風で冷えるのを防ぐ割合。全身への寄与の百分率
}

// Player は操作対象の主人公キャラクター
type Player struct{}

// Profession はプレイヤーが選択した職業を保持する
type Profession struct {
	ID string // raw.Profession.ID に対応する
}

// Dead はキャラクターが死亡している状態を示すマーカーコンポーネント
// 死亡時の処理(ドロップ/統計処理/ゲームログ...)を共通化するために使う
type Dead struct{}

// Wallet はプレイヤーの資金を管理する
type Wallet struct {
	Currency consts.Currency
}

// HP は生命力・耐久を表すコンポーネント
// なくなるとキャラクターはゲームオーバー、物は壊れる
type HP Pool[int]

// Charge はアイテムの残量。単位を持たず、減る量は減らす側が決める。灯りは照らしている間に、武器と道具は攻撃で減り、
// 燃料と灯りは残量を移し合うと減る。キューブは運転で減り、熱量として読む。Max は生成時に写すので、raw を変えても生成済みの物には効かない
type Charge Pool[int]

// WeightCapacity は重量容量を表すコンポーネント。
// Playerの所持重量とStorageの格納重量の両方に使用する。
// Maxは最大容量、Currentは現在の重量を表す。単位はミリグラムの整数
type WeightCapacity Pool[consts.Milligram]

// ProvidesHealing は回復する性質。
// Amount の意味は Kind で決まる。HealNumeral なら絶対回復量、HealRatio なら最大HPに対する倍率。
type ProvidesHealing struct {
	Kind   HealAmountKind
	Amount float64
}

// Calc は基準値(最大HP)から実際の回復量を計算する。絶対量指定の場合baseは無視される
func (ph ProvidesHealing) Calc(base int) int {
	if ph.Kind == HealRatio {
		return int(float64(base) * ph.Amount)
	}
	return int(ph.Amount)
}

// ProvidesNutrition は空腹度を回復する性質
type ProvidesNutrition struct {
	Amount int // 回復量（この値だけ空腹度を減らす）
}

// Remedy は不調を治療する性質。使うと Treats に一致する不調から1つを治療済みにする。選び方は activity の remedyTarget に従う。
// Treats をスライスにするのは、1つのアイテムに関連する複数種の不調を治させるため。
// 救急道具が骨折も切り傷も扱えれば、症状ごとに別のアイテムを何度も使う手間が減る。
// Potency は治療の質で HealthCondition.TendQuality に入り、回復速度を左右する。100 が標準
type Remedy struct {
	Treats  []ConditionType // 治療できる不調の種類。1つのアイテムが複数種を治せる
	Potency consts.Percent
}

// Value はアイテムの基本価値
// 売買時の基準となる。実際の売値・買値は店や状況に応じて倍率が適用される
type Value struct {
	Value int
}

// Weight はアイテムの重量。内部はミリグラムの整数で持ち、関数で単位表記する。
// 所持重量の計算に使用される
type Weight struct {
	consts.Milligram
}

// Recipe はクラフトに必要な素材
type Recipe struct {
	Inputs []RecipeInput
}

// StatsChanged はステータス再計算が必要なことを示すダーティーフラグ
// フラグ系コンポーネントは、トリガーした順序に関わらず安定して実行させるために使う
type StatsChanged struct{}

// WeightDirty は重量の再計算が必要であることを示すダーティフラグ
// フラグ系コンポーネントは、トリガーした順序に関わらず安定して実行させるために使う
type WeightDirty struct{}

// Ammo は弾薬アイテムの性能を定義する
type Ammo struct {
	AmmoTag       rawschema.AmmoKindId // 口径タグ。武器の AmmoTag とマッチする
	DamageBonus   int                  // ダメージ修正値
	AccuracyBonus int                  // 命中率修正値
}

// Attacker は近接・遠距離攻撃の共通インターフェース。
// ダメージ計算や命中判定など攻撃種別を問わない共通処理で使用する
type Attacker interface {
	GetAccuracy() int
	GetDamage() int
	GetAttackCount() int
	GetElement() rawschema.Element
	GetAttackCategory() rawschema.AttackCategory
	GetCost() int
	GetTargetType() TargetType
}

// Melee は近接攻撃の性質。近接攻撃毎にこの数値と作用対象のステータスを加味して、最終的なダメージ量を決定する
type Melee struct {
	Accuracy       int                      // 命中率
	Damage         int                      // 攻撃力
	AttackCount    int                      // 攻撃回数
	Element        rawschema.Element        // 攻撃属性
	AttackCategory rawschema.AttackCategory // 攻撃種別
	Cost           int                      // 行動コスト
	TargetType     TargetType               // 対象タイプ
}

// GetAccuracy はAttackerの実装
func (m *Melee) GetAccuracy() int { return m.Accuracy }

// GetDamage はAttackerの実装
func (m *Melee) GetDamage() int { return m.Damage }

// GetAttackCount はAttackerの実装
func (m *Melee) GetAttackCount() int { return m.AttackCount }

// GetElement はAttackerの実装
func (m *Melee) GetElement() rawschema.Element { return m.Element }

// GetAttackCategory はAttackerの実装
func (m *Melee) GetAttackCategory() rawschema.AttackCategory { return m.AttackCategory }

// GetCost はAttackerの実装
func (m *Melee) GetCost() int { return m.Cost }

// GetTargetType はAttackerの実装
func (m *Melee) GetTargetType() TargetType { return m.TargetType }

// ThrowAttack は物を投げたときの攻撃の値。コンポーネントでなく、投げるときに raw の欄か重さから導く。投げた物は必ず無くなる
type ThrowAttack struct {
	Damage   int
	Accuracy int
	Blast    *Blast // 爆ぜる物だけが持つ
}

// Blast は爆風の値。爆ぜたマスから Radius マスまでの者すべてに効く
type Blast struct {
	Radius    int
	Element   rawschema.Element
	Condition ConditionType // 空なら不調を付けない
}

// GetAccuracy はAttackerの実装
func (t ThrowAttack) GetAccuracy() int { return t.Accuracy }

// GetDamage はAttackerの実装
func (t ThrowAttack) GetDamage() int { return t.Damage }

// GetAttackCount はAttackerの実装。投げるのは1回
func (t ThrowAttack) GetAttackCount() int { return 1 }

// GetElement はAttackerの実装。爆風の属性を返し、爆風が無ければ無属性
func (t ThrowAttack) GetElement() rawschema.Element {
	if t.Blast == nil || t.Blast.Element == "" {
		return rawschema.ElementNONE
	}
	return t.Blast.Element
}

// GetAttackCategory はAttackerの実装
func (t ThrowAttack) GetAttackCategory() rawschema.AttackCategory {
	return rawschema.AttackCategoryThrow
}

// GetCost はAttackerの実装。持ち物の詳細に出す値で、投げるのに使う行動の点数は ThrowBehavior の Info が決める
func (t ThrowAttack) GetCost() int { return 1 }

// GetTargetType はAttackerの実装。狙った敵1体に当てる
func (t ThrowAttack) GetTargetType() TargetType {
	return TargetType{TargetGroup: rawschema.TargetGroupENEMY, TargetNum: rawschema.SINGLE}
}

// Fire は遠距離攻撃の性質。射撃パラメータと弾薬管理を含む
type Fire struct {
	// 攻撃パラメータ
	Accuracy       int                      // 命中率
	Damage         int                      // 攻撃力
	AttackCount    int                      // 攻撃回数
	Element        rawschema.Element        // 攻撃属性
	AttackCategory rawschema.AttackCategory // 攻撃種別
	Cost           int                      // 行動コスト
	TargetType     TargetType               // 対象タイプ
	// 弾薬管理
	Magazine            int                  // 現在の装弾数
	MagazineSize        int                  // 最大装弾数
	ReloadEffort        int                  // リロード完了に必要な総工数
	AmmoTag             rawschema.AmmoKindId // 使用する弾薬の口径タグ。Ammoコンポーネントの AmmoTag とマッチする
	LoadedDamageBonus   int                  // 装填中の弾薬によるダメージ修正値。リロード時に設定される
	LoadedAccuracyBonus int                  // 装填中の弾薬による命中修正値。リロード時に設定される
	LoadedAmmo          string               // 装填中の弾薬の raw id。リロード時に設定され、撃ち切ると空に戻る。Magazine が正なら必ず設定する
}

// UsesAmmo は弾を込めて撃つ武器かを返す。弾倉を持たない武器は弾を使わず、撃つたびに残量だけが減る
func (f *Fire) UsesAmmo() bool { return f.MagazineSize > 0 }

// GetAccuracy はAttackerの実装
func (f *Fire) GetAccuracy() int { return f.Accuracy }

// GetDamage はAttackerの実装
func (f *Fire) GetDamage() int { return f.Damage }

// GetAttackCount はAttackerの実装
func (f *Fire) GetAttackCount() int { return f.AttackCount }

// GetElement はAttackerの実装
func (f *Fire) GetElement() rawschema.Element { return f.Element }

// GetAttackCategory はAttackerの実装
func (f *Fire) GetAttackCategory() rawschema.AttackCategory { return f.AttackCategory }

// GetCost はAttackerの実装
func (f *Fire) GetCost() int { return f.Cost }

// GetTargetType はAttackerの実装
func (f *Fire) GetTargetType() TargetType { return f.TargetType }

// CommandTable はAI用の、戦闘コマンドテーブル名
type CommandTable struct {
	Name string
}

// DropTable はドロップテーブル名
type DropTable struct {
	Name string
}

// SheetImage はシート画像情報
type SheetImage struct {
	SheetName   string
	SheetNumber *int
}

// 派閥は種別ごとに独立したマーカーコンポーネントとして表現する。
// archetypeクエリ（「全敵」「全味方」）が効くため archetype ECS に適している。
// 派閥は排他（1エンティティは高々1つ）で、生成時に EntitySpec で1つだけ指定する。

// FactionAlly は味方派閥(プレイヤー側)のマーカー。プレイヤーのほか、戦わない味方としてキューブも持つ。
// 味方を対象にする処理を足すときは、キューブが含まれてよいかを確かめる
type FactionAlly struct{}

// FactionEnemy は敵性派閥(プレイヤーと敵対)のマーカー
type FactionEnemy struct{}

// FactionNeutral は中立派閥(会話可能NPC)のマーカー
type FactionNeutral struct{}

// 位置は種別ごとに独立したコンポーネントとして表現する。
// archetypeクエリ（「全装備品」「全バックパックアイテム」）が効くため、
// タグ付き単一コンポーネントより archetype ECS に適している。
// 排他（1エンティティは高々1つの位置）は lifecycle の MoveToX 関数で保証する。

// LocationInBackpack はバックパック内位置
type LocationInBackpack struct {
	Owner ecs.Entity // バックパックの所有者
}

// LocationEquipped は装備中位置
type LocationEquipped struct {
	Owner         ecs.Entity
	EquipmentSlot EquipmentSlotNumber
}

// LocationOnField はフィールド上位置
type LocationOnField struct{}

// LocationInStorage は収納内位置
type LocationInStorage struct {
	Owner ecs.Entity // 収納コンテナのエンティティ
}

// Item は可搬アイテムであることを示すマーカーコンポーネント。拾えてバックパックへ入る
type Item struct{}

// Prop は設置物であることを示すマーカーコンポーネント。1タイルに1つ置かれ、既定で拾えない
// 家具・構造物・自然物・場の効果の総称
type Prop struct{}

// Remains は敵や物が消えた跡に床へ残す装飾であることを示すマーカーコンポーネント。
// 置物でもアイテムでもなく、通行・操作・拾得・積み込みのどれにも関わらない
type Remains struct{}

// Decor は草や土の模様のような地面の飾りであることを示すマーカーコンポーネント。地面の飾りの表 decors の行から
// 作り、Remains と同じく置物でもアイテムでもない
type Decor struct{}

// LightSource は光源コンポーネント
type LightSource struct {
	Radius  consts.Tile // 照明範囲
	Color   color.RGBA  // 光の色
	Enabled bool        // 有効/無効
}

// Door は開閉可能な扉コンポーネント
type Door struct {
	IsOpen      bool            // 開いているかどうか
	Orientation DoorOrientation // 扉の向き
}

// Pose はエンティティがマスの中でどう置かれるか。向く方角 Facing と、マスの中で立つ位置 Anchor
type Pose struct {
	Facing consts.Cardinal
	Anchor PoseAnchor
}

// PoseAnchor はマスの中で立つ位置
type PoseAnchor int

const (
	// AnchorCenter はマスの真ん中に立つ
	AnchorCenter PoseAnchor = iota
	// AnchorBack は向きの背の側へ寄せて立つ
	AnchorBack
)

// DoorOrientation は扉の向き
type DoorOrientation int

const (
	// DoorOrientationHorizontal は横向きの扉
	DoorOrientationHorizontal DoorOrientation = iota
	// DoorOrientationVertical は縦向きの扉
	DoorOrientationVertical
)
