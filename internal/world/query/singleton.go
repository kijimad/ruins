package query

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/i18n"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// GetSingleton はシングルトンエンティティからコンポーネントを取得する。未初期化の場合はnilを返す
func GetSingleton[T any](world w.World, comp *ecs.Map[T]) *T {
	if !comp.Has(world.Resources.SingletonEntity) {
		return nil
	}
	return comp.Get(world.Resources.SingletonEntity)
}

// GetTurnState はシングルトンエンティティからターン状態を取得する
func GetTurnState(world w.World) *gc.TurnState {
	return GetSingleton[gc.TurnState](world, world.Components.TurnState)
}

// GetDungeon はシングルトンエンティティからDungeonを取得する
// ダンジョン未開始の場合はnilを返す
func GetDungeon(world w.World) *gc.Dungeon {
	return GetSingleton[gc.Dungeon](world, world.Components.Dungeon)
}

// GetDungeonVisit はシングルトンから今入っている遺跡の訪れを取得する
func GetDungeonVisit(world w.World) *gc.DungeonVisit {
	return GetSingleton[gc.DungeonVisit](world, world.Components.DungeonVisit)
}

// GetHandSelection はシングルトンから選択中の手持ち欄を取得する
func GetHandSelection(world w.World) *gc.HandSelection {
	return GetSingleton[gc.HandSelection](world, world.Components.HandSelection)
}

// GetGameTime はシングルトンからゲーム内時間を取得する
func GetGameTime(world w.World) *gc.GameTime {
	return GetSingleton[gc.GameTime](world, world.Components.GameTime)
}

// GetPlayTime はシングルトンからプレイ実時間の計測状態を取得する。プレイ時間は pt.Elapsed() で読む
func GetPlayTime(world w.World) *gc.PlayTime {
	return GetSingleton[gc.PlayTime](world, world.Components.PlayTime)
}

// GetVisionState はシングルトンから視界計算の一時状態を取得する
func GetVisionState(world w.World) *gc.VisionState {
	return GetSingleton[gc.VisionState](world, world.Components.VisionState)
}

// GetUserSettings はシングルトンからグローバル設定を取得する
func GetUserSettings(world w.World) *gc.UserSettings {
	return GetSingleton[gc.UserSettings](world, world.Components.UserSettings)
}

// GetRunStats はシングルトンから run 統計を取得する
func GetRunStats(world w.World) *gc.RunStats {
	return GetSingleton[gc.RunStats](world, world.Components.RunStats)
}

// T は現在の設定言語での msgid の訳を返す。現在言語は UserSettings、マスタは Resources.I18N から引く。
// args を渡すと訳を書式として整形する。"%s攻撃力" のようにデータ値を差し込む訳に使う。
func T(world w.World, msgid i18n.Msgid, args ...any) string {
	var lang string
	if s := GetUserSettings(world); s != nil {
		lang = s.Language
	}
	return world.Resources.I18N.Translate(lang, msgid, args...)
}

// Translator は msgid を現在の設定言語へ訳す関数を返す。差し込む値を持たない基盤の文言に使う
func Translator(world w.World) func(msgid string) string {
	return func(msgid string) string { return T(world, i18n.Msgid(msgid)) }
}

// stageFieldEntity は key に束縛された StageField エンティティを返す。
// クエリ反復は途中 return するとワールドロックが残るため、最後まで回してから返す。
func stageFieldEntity(world w.World, key gc.StageKey) (ecs.Entity, bool) {
	var found ecs.Entity
	ok := false
	q := ecs.NewFilter2[gc.StageField, gc.StageBound](world.ECS).Query()
	for q.Next() {
		if !ok && world.Components.StageBound.Get(q.Entity()).Key == key {
			found = q.Entity()
			ok = true
		}
	}
	return found, ok
}

// currentStageEntity は現ステージ CurrentStage のStageField エンティティを返す。
func currentStageEntity(world w.World) (ecs.Entity, bool) {
	return stageFieldEntity(world, GetDungeon(world).CurrentStage)
}

// ensureStageFieldEntity は key に束縛された StageField エンティティを確保して返す。
// 無ければ生成する。返り値は必ず生存エンティティなので、呼び出し側は Has/Get を安全に使える。
func ensureStageFieldEntity(world w.World, key gc.StageKey) ecs.Entity {
	if e, ok := stageFieldEntity(world, key); ok {
		return e
	}
	e := world.ECS.NewEntity()
	world.Components.StageBound.Add(e, &gc.StageBound{Key: key})
	world.Components.StageField.Add(e, gc.NewStageField())
	return e
}

// EnsureStageField は key に束縛された StageField を確保して返す。無ければ生成する。
// ステージ生成時に呼び、そのステージのフィールド寸法などを書き込む。
// StageBound を直接付けるため、生成物を束縛する stage.Bind の対象からは外れる。
func EnsureStageField(world w.World, key gc.StageKey) *gc.StageField {
	return world.Components.StageField.Get(ensureStageFieldEntity(world, key))
}

// GetCurrentStageField は現ステージの StageField を返す。未生成なら nil。
func GetCurrentStageField(world w.World) *gc.StageField {
	e, ok := currentStageEntity(world)
	if !ok {
		return nil
	}
	return world.Components.StageField.Get(e)
}

// GetSeamlessBand は現ステージが持つ帯の永続状態を返す。持たなければ nil。
// nil はオーバーワールドでないことを意味する。
func GetSeamlessBand(world w.World) *gc.SeamlessBand {
	e, ok := currentStageEntity(world)
	if !ok || !world.Components.SeamlessBand.Has(e) {
		return nil
	}
	return world.Components.SeamlessBand.Get(e)
}

// EnsureSeamlessBand は現ステージの StageField エンティティに帯の永続状態を確保して返す。
// オーバーワールドを現ステージに確定してから呼ぶ。以後この帯データの有無が
// オーバーワールド判定を兼ねる。
func EnsureSeamlessBand(world w.World) *gc.SeamlessBand {
	e := ensureStageFieldEntity(world, GetDungeon(world).CurrentStage)
	if !world.Components.SeamlessBand.Has(e) {
		world.Components.SeamlessBand.Add(e, &gc.SeamlessBand{})
	}
	return world.Components.SeamlessBand.Get(e)
}

// IsOnOverworld は現在地がオーバーワールドかを返す。オーバーワールド固有の振る舞い
// すなわち帯シフトの gate に使い、場所判定をこの1関数へ集約する。
//
// 種別・深度・名前で判定せず、現ステージの StageField エンティティが帯データ SeamlessBand を持つかで判定する。
// オーバーワールドもダンジョン階も同じ「ステージ」で、違いは保有データだけという設計に従う。
// 帯データは遺跡進入で退避され現ステージから外れるため、遺跡内へ効果が漏れない。
func IsOnOverworld(world w.World) bool {
	e, ok := currentStageEntity(world)
	return ok && world.Components.SeamlessBand.Has(e)
}

// GetGameLog はシングルトンエンティティからGameLogストアを取得する
func GetGameLog(world w.World) *gamelog.SafeSlice {
	gl := GetSingleton[gc.GameLog](world, world.Components.GameLog)
	if gl == nil {
		return nil
	}
	return gl.Store
}

// SetDungeon はシングルトンエンティティにDungeonを設定する。
// nilを渡すとダンジョン未開始として扱い、コンポーネントを取り除く
func SetDungeon(world w.World, dungeon *gc.Dungeon) {
	entity := world.Resources.SingletonEntity
	comp := world.Components.Dungeon
	if dungeon == nil {
		if comp.Has(entity) {
			comp.Remove(entity)
		}
		return
	}
	if comp.Has(entity) {
		comp.Set(entity, dungeon)
	} else {
		comp.Add(entity, dungeon)
	}
}

// GetSpatialIndex はシングルトンから空間インデックスを取得する
// 未構築の場合は構築する
func GetSpatialIndex(world w.World) *gc.SpatialIndex {
	si := GetSingleton[gc.SpatialIndex](world, world.Components.SpatialIndex)
	if si == nil {
		return nil
	}
	if !si.Built {
		buildSpatialIndex(world, si)
	}
	if si.MapWidth == 0 || si.MapHeight == 0 {
		return nil
	}
	return si
}

// PassCostAt は c へ移るときに標準の移動に足す移動コストを返す。空間インデックスが無ければ 0 を返す
func PassCostAt(world w.World, c plane.Coord[consts.Tile]) int {
	si := GetSpatialIndex(world)
	if si == nil {
		return 0
	}
	buildPassCosts(world, si)
	return si.PassCosts[gc.GridElement{Coord: c}]
}

// CostliestPassageAt は c のマスで移動コストを持つ物のうち、一番コストの大きい物を返す。
// 同じコストなら生まれた行の id の順で選び、引くたびに同じ物を返す。空間インデックスが無いか、移動コストの無いマスなら false を返す
func CostliestPassageAt(world w.World, c plane.Coord[consts.Tile]) (ecs.Entity, bool) {
	si := GetSpatialIndex(world)
	if si == nil {
		return ecs.Entity{}, false
	}
	buildPassCosts(world, si)
	e, ok := si.CostliestPassages[gc.GridElement{Coord: c}]
	return e, ok
}

// buildPassCosts は未構築なら移動コストの表を作る。床を全て回すので、引かれたときに1回だけ作る
func buildPassCosts(world w.World, si *gc.SpatialIndex) {
	if si.PassCosts != nil {
		return
	}
	si.PassCosts = map[gc.GridElement]int{}
	si.CostliestPassages = map[gc.GridElement]ecs.Entity{}
	q := ActiveFilter2[gc.GridElement, gc.Passage](world).Without(ecs.C[gc.Dead]()).Query()
	for q.Next() {
		e := q.Entity()
		passage := world.Components.Passage.Get(e)
		if !passage.Passable || passage.Cost <= 0 {
			continue
		}
		g := *world.Components.GridElement.Get(e)
		si.PassCosts[g] += passage.Cost
		cur, ok := si.CostliestPassages[g]
		if !ok {
			si.CostliestPassages[g] = e
			continue
		}
		most := world.Components.Passage.Get(cur).Cost
		if passage.Cost > most || (passage.Cost == most && GetEntityID(e, world) < GetEntityID(cur, world)) {
			si.CostliestPassages[g] = e
		}
	}
}

// InvalidateSpatialIndex は空間インデックスを無効化する。次回アクセス時に再構築される
func InvalidateSpatialIndex(world w.World) {
	si := GetSingleton[gc.SpatialIndex](world, world.Components.SpatialIndex)
	if si != nil {
		si.Invalidate()
	}
}

// UpdateCharacterPositionInIndex は移動に伴い空間インデックスのキャラ位置を増分更新する。
// 無効化→全再構築のチャーンを避けるための入口。
// インデックスが未構築なら何もしないため、
// 意図的に GetSpatialIndex ではなく GetSingleton を使う。
func UpdateCharacterPositionInIndex(world w.World, entity ecs.Entity, from, to plane.Coord[consts.Tile]) {
	si := GetSingleton[gc.SpatialIndex](world, world.Components.SpatialIndex)
	if si == nil {
		return
	}
	si.MoveCharacter(from, to, entity)
}

// buildSpatialIndex は壁・キャラクター・プレイヤーの位置をスキャンしてインデックスを構築する
func buildSpatialIndex(world w.World, si *gc.SpatialIndex) {
	dungeon := GetDungeon(world)
	field := GetCurrentStageField(world)
	if dungeon == nil || field == nil {
		return
	}
	si.MapWidth = field.Level.TileWidth
	si.MapHeight = field.Level.TileHeight
	si.Blocked = make(map[gc.GridElement]bool)
	si.PassCosts = nil
	si.CostliestPassages = nil
	si.Characters = make(map[gc.GridElement]ecs.Entity)
	si.PlayerEntity = nil

	ForEachImpassable(world, func(e ecs.Entity) {
		si.Blocked[*world.Components.GridElement.Get(e)] = true
	})

	// キャラクター位置のインデックス構築。退避中ステージのキャラクターは現ステージに混ぜない
	characterQuery := ActiveFilter1[gc.GridElement](world).Query()
	for characterQuery.Next() {
		entity := characterQuery.Entity()
		if world.Components.Dead.Has(entity) {
			continue
		}
		isCharacter := world.Components.Player.Has(entity) ||
			world.Components.SoloAI.Has(entity)
		if !isCharacter {
			continue
		}
		grid := world.Components.GridElement.Get(entity)
		si.Characters[*grid] = entity
		if world.Components.Player.Has(entity) {
			si.PlayerEntity = new(entity)
		}
	}

	si.Built = true
	si.BuildCount++ // 再構築チャーン検知用の累積カウンタ
}
