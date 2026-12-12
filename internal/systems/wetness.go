package systems

import (
	"math"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/gamelog"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// WetnessSystem は1ターンごとに体を濡らし、乾かす。地上の屋根の無い所では降る物で、防水で防げなかった分だけ濡れ、水のタイルでは深さまで濡れる。
// 乾く速さは立っている所の気温と、屋外から暖めて下がった湿度で決まる。段階が変わったらログを出す
type WetnessSystem struct{}

// String はシステム名を返す
func (sys WetnessSystem) String() string {
	return "WetnessSystem"
}

// 濡れ方と乾き方の調整値。値は実プレイで調整する
const (
	// wetnessTurnsPerHour は1時間のターン数。降水量と乾くまでの長さを時間で決める
	wetnessTurnsPerHour = float64(consts.MinutesPerHour * consts.TurnsPerMinute)
	// wetnessSoakMillimeters はこの量の水を浴びると全身が濡れきる。服が吸える水の量の目安。mm
	wetnessSoakMillimeters = 6.0
	// wetnessFrozenTemp はこれ以下で降る物が乾いた雪や凍った粒で、服にしみない気温。℃
	wetnessFrozenTemp = -10
	// wetnessDryFloorTemp はこれ以下で水が凍り、乾かない気温。℃
	wetnessDryFloorTemp = 0
	// wetnessDryRefTemp は乾き方の基準の気温。℃
	wetnessDryRefTemp = 20
	// wetnessDryRefHumidity は乾き方の基準の湿度
	wetnessDryRefHumidity = 0.5
	// wetnessDryRefTurns は基準の気温と湿度で、全身が濡れきった状態から乾くまでのターン数。4時間
	wetnessDryRefTurns = 4 * wetnessTurnsPerHour
	// wetnessHumidityHalvingTemp は空気をこれだけ暖めると相対湿度がおよそ半分になる温度。℃
	wetnessHumidityHalvingTemp = 10.0
)

// Update は濡れを持つ者の濡れを1ターン進める
func (sys *WetnessSystem) Update(world w.World) error {
	if query.GetDungeon(world) == nil {
		return nil
	}
	// クエリの反復中にログを書かないよう、先に集めてから進める
	var entities []ecs.Entity
	q := query.ActiveFilter2[gc.Wetness, gc.GridElement](world).Query()
	for q.Next() {
		entities = append(entities, q.Entity())
	}
	for _, entity := range entities {
		sys.step(world, entity)
	}
	return nil
}

// step は1人の濡れを1ターン進め、段階が変わったらログを出す
func (sys *WetnessSystem) step(world w.World, entity ecs.Entity) {
	wetness := world.Components.Wetness.Get(entity)
	grid := world.Components.GridElement.Get(entity)
	env := query.TileEnvironmentAt(world, grid.X, grid.Y)
	weather := world.Resources.WeatherDefs.Kinds[query.GetWeather(world).Current]
	outdoorTemp := query.OutdoorTemperatureAt(world, grid.Y)
	localTemp := query.AmbientTemperatureWith(world, grid.X, grid.Y, env)

	gain := 0
	// 降る物で濡れるのは地上の屋根の無い所だけにする。天候の見た目と視界も地上でだけ効く
	// 防水を引くための装備の走査は、降っている時だけにする
	if query.IsOnOverworld(world) && !world.Resources.TileEnvDefs.Covered(env.Shelter) && weather.Precipitation > 0 {
		proof := query.EquippedWeatherproof(world, entity)
		gain = soakPerTurn(wetness.Max, weather.Precipitation*float64(100-proof.Water)/100, outdoorTemp)
	}
	// 遺跡の中も地上の天候の湿度を引く。遺跡は地上の横にあり、空気は外と同じとみなす
	dry := dryPerTurn(wetness.Max, localTemp, localHumidity(weather.Humidity, outdoorTemp, localTemp))

	next := nextWetness(wetness.Current, wetness.Max, gain, dry, env.Immersion)
	if next == wetness.Current {
		return
	}
	before := wetness.Stage(world.Resources.NeedDefs)
	wetness.Current = next
	after := wetness.Stage(world.Resources.NeedDefs)
	if after.Level != before.Level {
		logWetnessChange(world, entity, before, after)
	}
}

// soakPerTurn は量の上限 limit のうち、1ターンに降る物で濡れる量を返す。降る水の量のうち、解けて服にしみる割合だけ濡れる
func soakPerTurn(limit int, precipitation float64, outdoorTemp int) int {
	if precipitation <= 0 {
		return 0
	}
	// 1時間の降水量を1時間のターン数で割る
	return int(float64(limit) * precipitation / wetnessTurnsPerHour / wetnessSoakMillimeters * meltRatio(outdoorTemp))
}

// meltRatio は降った物のうち、解けて服にしみる割合を返す。0℃ 以上は全て水で 1、wetnessFrozenTemp 以下は乾いた雪で 0。
// 降る物が凍っているかは天候の名前でなく気温だけで決める
func meltRatio(outdoorTemp int) float64 {
	return min(max(float64(outdoorTemp-wetnessFrozenTemp)/float64(-wetnessFrozenTemp), 0), 1)
}

// localHumidity は立っている所の相対湿度を返す。屋外より暖めた分だけ下がり、涼しい所では屋外の湿度のままにする
func localHumidity(outdoorHumidity float64, outdoorTemp, localTemp int) float64 {
	warmed := max(localTemp-outdoorTemp, 0)
	h := outdoorHumidity * math.Pow(2, -float64(warmed)/wetnessHumidityHalvingTemp)
	return min(max(h, 0), 1)
}

// dryPerTurn は量の上限 limit のうち、1ターンに乾く量を返す。気温が wetnessDryFloorTemp 以下では乾かない
func dryPerTurn(limit, localTemp int, humidity float64) int {
	if localTemp <= wetnessDryFloorTemp {
		return 0
	}
	byTemp := float64(localTemp-wetnessDryFloorTemp) / float64(wetnessDryRefTemp-wetnessDryFloorTemp)
	byHumidity := (1 - humidity) / (1 - wetnessDryRefHumidity)
	// 丸めは最後の1回だけにする
	return int(float64(limit) / wetnessDryRefTurns * byTemp * byHumidity)
}

// nextWetness は今の濡れの量に、濡れる量と乾く量を足し引きした次の量を返す。水に浸かっている間は、その深さまで一気に濡れる
func nextWetness(current, limit, gain, dry int, immersion float64) int {
	next := min(max(current+gain-dry, 0), limit)
	return max(next, int(immersion*float64(limit)))
}

// logWetnessChange は濡れの段階が変わったときのログを出す。上がった時は達した段階の、下がった時は乾いた時だけのログを出す
func logWetnessChange(world w.World, entity ecs.Entity, before, after gc.WetnessStage) {
	if !world.Components.Player.Has(entity) {
		return
	}
	if !wetterStage(after, before) && !after.Dry {
		return
	}
	if after.ReachedLog == "" {
		return
	}
	name := query.NameMarkup(entity, query.GetEntityName(entity, world), world)
	gamelog.New(query.GetGameLog(world)).Markup(query.T(world, after.ReachedLog, name)).Log()
}

// wetterStage は段階 a が b より濡れているかを返す。乾いた段階が一番乾いていて、濡れた段階は from が大きいほど濡れている
func wetterStage(a, b gc.WetnessStage) bool {
	switch {
	case a.Dry:
		return false
	case b.Dry:
		return true
	}
	return a.From > b.From
}
