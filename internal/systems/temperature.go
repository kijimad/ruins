package systems

import (
	"errors"
	"math"

	"github.com/kijimaD/ruins/internal/i18n"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// TemperatureSystem は体温の更新を行うシステム
// 環境気温から健康状態のタイマーを更新する
type TemperatureSystem struct{}

// String はシステム名を返す
func (sys *TemperatureSystem) String() string {
	return "TemperatureSystem"
}

// naturalRecoveryPerTurn は悪化方向でないときに体温状態タイマーが1ターンで下がる量
const naturalRecoveryPerTurn = 0.25

// 体温の定数。値は実プレイで調整する
const (
	// bodyTempColdBand は平熱からこれだけ下がるまでを正常とみなす帯。これより冷えると低体温タイマーが進む
	bodyTempColdBand = 2.0
	// bodyTempMin はオフセットの下限クランプ
	bodyTempMin = -5.0
	// bodyTempMax はオフセットの上限クランプ。平熱が上限
	bodyTempMax = 0.0
	// bodyTempHomeostasisPerTurn は外因が無いときに平熱へ戻る1ターンの量
	bodyTempHomeostasisPerTurn = 0.1
	// bodyTempComfortTemp はこれ以上なら体温が下がらない有効温度
	bodyTempComfortTemp = 12
	// bodyTempColdPerDegree は有効温度が適温を1℃下回るごとに1ターンで下がる体温
	bodyTempColdPerDegree = 0.002
)

// Update は環境から体温を動かし、正常帯を外れた体温で健康状態のタイマーを進める
func (sys *TemperatureSystem) Update(world w.World) error {
	if query.GetDungeon(world) == nil {
		return errors.New("dungeon resource is not set")
	}

	// 体温の生存機構はプレイヤーと味方だけに適用する。空腹・疲労と同じく敵には効かせない
	var toMark []ecs.Entity
	healthQuery := query.ActiveFilter3[gc.HealthStatus, gc.GridElement, gc.FactionAlly](world).Query()
	for healthQuery.Next() {
		entity := healthQuery.Entity()
		hs := world.Components.HealthStatus.Get(entity)

		// 体温を環境レートぶん動かす
		rate := bodyTempRate(world, entity)
		hs.BodyTempOffset = math.Max(bodyTempMin, math.Min(bodyTempMax, hs.BodyTempOffset+rate))

		isPlayer := world.Components.Player.Has(entity)

		// 低体温進行倍率を取得する。体温の物理には掛けず、タイマー進行にだけ掛ける
		coldProgressPct := query.ProficiencyValue(world, entity, rawschema.ProficiencyIdColdProgress)

		// 体温の帯判定から健康状態を更新
		hasChange := updateTemperatureConditions(world, hs, isPlayer, coldProgressPct)

		// 状態変化があれば属性を再計算
		if isPlayer && hasChange {
			toMark = append(toMark, entity)
		}
	}

	for _, entity := range toMark {
		if !world.Components.StatsChanged.Has(entity) {
			world.Components.StatsChanged.Add(entity, &gc.StatsChanged{})
		}
	}

	return nil
}

// bodyTempRate は現在地の環境が1ターンに動かす体温の変化量を返す。温まる向きが正。
// 立っている所の気温を求めて bodyTempRateAt に渡す
func bodyTempRate(world w.World, entity ecs.Entity) float64 {
	if !world.Components.HealthStatus.Has(entity) || !world.Components.GridElement.Has(entity) {
		return 0
	}
	if query.GetDungeon(world) == nil {
		return 0
	}
	grid := world.Components.GridElement.Get(entity)
	env := query.TileEnvironmentAt(world, grid.X, grid.Y)
	return bodyTempRateAt(world, entity, query.AmbientTemperatureWith(world, grid.X, grid.Y, env), env)
}

// bodyTempRateAt は立っている所の環境 env と、そこから求めた気温 ambientTemp から、1ターンに動く体温の変化量を返す。温まる向きが正。
// Update の適用と HUD のトレンド矢印が同じこの関数を読む。HUD は求めた気温を使い回してタイルの走査を減らす
func bodyTempRateAt(world w.World, entity ecs.Entity, ambientTemp int, env gc.TileEnvironment) float64 {
	if !world.Components.HealthStatus.Has(entity) || !world.Components.GridElement.Has(entity) {
		return 0
	}
	grid := world.Components.GridElement.Get(entity)
	insulation := query.EffectiveInsulation(world, entity, env)
	offset := world.Components.HealthStatus.Get(entity).BodyTempOffset

	var rate float64
	if cold := calcBodyTempRate(ambientTemp + insulation.Cold); cold < 0 {
		rate += cold
	}
	// 熱源は冷えた体だけを温める。平熱以上では効かせない
	if offset < 0 {
		rate += query.HeatSourceWarmthAt(world, grid.X, grid.Y)
	}
	// 外因が無ければ恒常性で平熱へ戻る
	if rate == 0 && offset < 0 {
		return math.Min(bodyTempHomeostasisPerTurn, -offset)
	}
	return rate
}

// updateTemperatureConditions は体温の正常帯判定から全身の体温状態タイマーを更新する。
// - 帯の外では超過に応じてタイマーが進み、帯の中では自然回復する。
// - isPlayerがtrueの場合、状態変化時にログを出力する。
// - coldProgressPctは低体温進行倍率%。100が基準で、低いほど進行が遅くなる。
// - 戻り値: 状態のSeverityが変化した場合trueを返す
func updateTemperatureConditions(world w.World, hs *gc.HealthStatus, isPlayer bool, coldProgressPct consts.Percent) bool {
	hasChange := false
	partHealth := &hs.Parts[gc.BodyPartWholeBody]
	offset := hs.BodyTempOffset

	var changes []gc.SeverityChange

	// 低体温の処理
	cold := world.Resources.ConditionDefs.ByOnset(rawschema.Cold)
	switch {
	case offset < -bodyTempColdBand:
		delta := coldProgressPct.ApplyFloat(timerProgress(-offset - bodyTempColdBand))
		changes = append(changes, partHealth.UpdateConditionTimer(cold, delta))
	case partHealth.GetCondition(cold) != nil:
		changes = append(changes, partHealth.UpdateConditionTimer(cold, -naturalRecoveryPerTurn))
	}

	for _, change := range changes {
		if change.Prev != change.Current {
			hasChange = true
			if isPlayer {
				logTemperatureChange(world, change.Current, change.Prev)
			}
		}
	}

	return hasChange
}

// timerProgress は正常帯からの超過 excess °C に応じたタイマー進行量を返す。
// 帯の縁で 0.25、超過1°Cごとに +0.25、上限 1.0
func timerProgress(excess float64) float64 {
	return math.Min(naturalRecoveryPerTurn+0.25*excess, 1.0)
}

// BodyTempColdBand は平熱からこれだけ下がると低体温タイマーが進む帯。バランス導出が
// 低体温の到達時間を出せるよう公開する。
const BodyTempColdBand = bodyTempColdBand

// CalcBodyTempRate は実効温度から1ターンの体温変化量を返す純関数。バランス導出用の公開窓。
func CalcBodyTempRate(effectiveTemp int) float64 { return calcBodyTempRate(effectiveTemp) }

// calcBodyTempRate は有効温度から体温の変化量を計算する。適温を下回った分に比例して負へ大きくなり、
// 適温以上は0で正の値は返さない。比例にするのは、屋内で少し暖かいだけでも冷え方が変わるようにするため
func calcBodyTempRate(effectiveTemp int) float64 {
	if effectiveTemp >= bodyTempComfortTemp {
		return 0
	}
	return -float64(bodyTempComfortTemp-effectiveTemp) * bodyTempColdPerDegree
}

// logTemperatureChange は状態変化をログ出力する
func logTemperatureChange(world w.World, current, prev gc.Severity) {
	var msg i18n.Msgid
	if current > prev {
		msg = getWorseningMessage(current)
	} else {
		msg = getRecoveryMessage(current)
	}

	if msg != "" {
		gamelog.New(query.GetGameLog(world)).
			Markup(gamelog.Tag("warning", query.T(world, msg))).
			Log()
	}
}

// getWorseningMessage は寒さによる不調が悪化したときのメッセージを返す
func getWorseningMessage(severity gc.Severity) i18n.Msgid {
	switch severity {
	case gc.SeverityNone:
		return ""
	case gc.SeverityMinor:
		return "The cold is setting in"
	case gc.SeverityMedium:
		return "You are quite cold"
	case gc.SeveritySevere:
		return "The cold is dangerous"
	}
	return ""
}

// getRecoveryMessage は寒さによる不調が回復したときのメッセージを返す
func getRecoveryMessage(severity gc.Severity) i18n.Msgid {
	switch severity {
	case gc.SeverityNone:
		return "You have warmed up"
	case gc.SeverityMinor:
		return "You are warming up a little"
	case gc.SeverityMedium:
		return "Still cold, but a little better"
	case gc.SeveritySevere:
		return ""
	}
	return ""
}
