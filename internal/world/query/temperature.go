package query

import (
	"errors"
	"math"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/geometry"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// 温度閾値の定数
const (
	// ComfortableTempLower は快適温度の下限
	ComfortableTempLower = 11
	// ComfortableTempUpper は快適温度の上限
	ComfortableTempUpper = 30
)

// Insulation は部位ごとの断熱値
type Insulation struct {
	Cold int // 耐寒。快適温度の下限を下げる
	Heat int // 耐暑。快適温度の上限を上げる
}

// comfortableRange は断熱値から快適温度範囲を計算する
func comfortableRange(insulation Insulation) (lower, upper int) {
	return ComfortableTempLower - insulation.Cold, ComfortableTempUpper + insulation.Heat
}

// sleepTemperatureMargin は入眠可能な温度を快適帯からどれだけ広げるか。
// 快適でなくとも多少の寒暖なら眠れる。値は実プレイで調整する
const sleepTemperatureMargin = 5

// SleepableTemperatureRange は立っている所の環境 env での実効の断熱込みの快適帯を、margin ぶん広げた入眠可能な温度帯を返す。
// この帯を外れると寒すぎ暑すぎで眠れず、火を焚くか屋内に入る必要がある
func SleepableTemperatureRange(world w.World, entity ecs.Entity, env gc.TileEnvironment) (lower, upper int) {
	cl, cu := comfortableRange(EffectiveInsulation(world, entity, env))
	return cl - sleepTemperatureMargin, cu + sleepTemperatureMargin
}

// stageBaseTemperature はステージの基本気温を返す。値はステージ生成時に StageField.BaseTemp へ
// 確定済みで、ここは読むだけ。StageField 未確定なら基本気温0として扱う。
// dungeon 登録表を引かないことで query から dungeon への依存を断つ
func stageBaseTemperature(world w.World) int {
	if field := GetCurrentStageField(world); field != nil {
		return field.BaseTemp
	}
	return 0
}

// AmbientTemperatureAt はタイルの周囲気温を返す。ステージの基本気温、囲われに応じて
// 受け方を変えた世界温度、タイルの加算℃、熱源の押し上げの4項の和になる。
// 緯度勾配は引数 y のタイル固有の緯度で測るので、同じ帯でも北のタイルほど寒い。
func AmbientTemperatureAt(world w.World, x, y consts.Tile) (int, error) {
	_, temp, ok := AmbientAt(world, x, y)
	if !ok {
		return 0, errors.New("dungeon resource is not set")
	}
	return temp, nil
}

// AmbientAt は (x, y) に立つ者の環境と、AmbientTemperatureAt と同じ周囲気温を返す。
// ダンジョンが無ければ ok は false で、気温を見ない。環境を気温と実効の断熱の両方に使う所が読む
func AmbientAt(world w.World, x, y consts.Tile) (env gc.TileEnvironment, temp int, ok bool) {
	if GetDungeon(world) == nil {
		return gc.TileEnvironment{}, 0, false
	}
	env = TileEnvironmentAt(world, x, y)
	return env, AmbientTemperatureWith(world, x, y, env), true
}

// AmbientTemperatureWith はタイルの環境 env を受け取り、AmbientTemperatureAt と同じ周囲気温を返す。
// 呼ぶ側がすでにタイルの環境を引いていれば、タイルの走査を省ける
func AmbientTemperatureWith(world w.World, x, y consts.Tile, env gc.TileEnvironment) int {
	// 天候の寒さも世界温度の一項なので、屋内は ShelteredWorldTemp で緩和される。末尾で引くと屋内外が同じだけ寒くなってしまう
	return stageBaseTemperature(world) +
		world.Resources.TileEnvDefs.ShelteredWorldTemp(env.Shelter, outdoorWorldTemperatureAt(world, y)) +
		world.Resources.TileEnvDefs.TempModifier(env) +
		ambientHeatAt(world, x, y)
}

// OutdoorTemperatureAt は屋外の気温を返す。ClimateTemperatureAt に時間帯と天候の補正を足した値で、
// 囲われ・タイルの補正・熱源を含まない。立っている所の気温と比べて、暖めた分を測るのに使う
func OutdoorTemperatureAt(world w.World, y consts.Tile) int {
	return stageBaseTemperature(world) + outdoorWorldTemperatureAt(world, y)
}

// outdoorWorldTemperatureAt は屋外の世界温度を返す。その日の季節と緯度の分に、時間帯と天候を足す
func outdoorWorldTemperatureAt(world w.World, y consts.Tile) int {
	gt := GetGameTime(world)
	return climateWorldTemperatureAt(world, y) + world.Resources.CalendarDefs.TimesOfDay[gt.GetTimeOfDay()].TempModifier +
		world.Resources.WeatherDefs.Kinds[GetWeather(world).Current].Effect.TempModifier
}

// ClimateTemperatureAt は屋外のその日の平均気温を返す。ステージの基本気温と季節と緯度の和で、
// 時間帯・天候・屋内外・熱源を含まないので1日の中では変わらない
func ClimateTemperatureAt(world w.World, y consts.Tile) int {
	return stageBaseTemperature(world) + climateWorldTemperatureAt(world, y)
}

// climateWorldTemperatureAt は世界温度のうち、その日の中で変わらない季節と緯度の分を返す
func climateWorldTemperatureAt(world w.World, y consts.Tile) int {
	return world.Resources.CalendarDefs.SeasonalTemperatureForDay(GetGameTime(world).GetDayNumber()) - latitudeCold(world, y)
}

// 雪がまだらに積もる気温の幅。その日の平均気温が snowStartTemperature で積もり始め、
// snowFullTemperature で屋根の無い土の地面の全てを覆う
const (
	snowStartTemperature = 5
	snowFullTemperature  = -30
)

// SnowFraction はその日の平均気温 temp から、雪に覆われる地面のマスの割合を 0 から 1 で返す
func SnowFraction(temp int) float64 {
	switch {
	case temp >= snowStartTemperature:
		return 0
	case temp <= snowFullTemperature:
		return 1
	}
	return float64(snowStartTemperature-temp) / float64(snowStartTemperature-snowFullTemperature)
}

// SnowFractionAt は帯ローカル座標 y の行で、雪に覆われる地面のマスの割合を返す
func SnowFractionAt(world w.World, y consts.Tile) float64 {
	return SnowFraction(ClimateTemperatureAt(world, y))
}

// 雪の積もり方のむら。snowPatchSize マスほどの大きさでなめらかに変わる値を主にし、マスごとの揺らぎを
// snowJitterWeight だけ混ぜる。雪は塊で積もり始め、寒くなるほど塊が広がってつながる
const (
	snowPatchSize    = 6
	snowJitterWeight = 0.2
)

// SnowRankAt は帯ローカル座標 (x, y) のマスが雪に覆われる順位を 0 以上 1 未満で返す。割合がこれを上回れば覆われる。
// 帯がずれても同じ場所で同じ値になるよう絶対座標から決める
func SnowRankAt(world w.World, x, y consts.Tile) float64 {
	absY := int(y)
	if sb := GetSeamlessBand(world); sb != nil {
		absY = int(sb.LocalToAbsY(y))
	}
	ax := int(x)
	gx, gy := consts.FloorDiv(ax, snowPatchSize), consts.FloorDiv(absY, snowPatchSize)
	fx := smoothstep(float64(ax-gx*snowPatchSize) / snowPatchSize)
	fy := smoothstep(float64(absY-gy*snowPatchSize) / snowPatchSize)
	top := lerp(unitHash(gx, gy), unitHash(gx+1, gy), fx)
	bottom := lerp(unitHash(gx, gy+1), unitHash(gx+1, gy+1), fx)
	patch := lerp(top, bottom, fy)
	return (1-snowJitterWeight)*patch + snowJitterWeight*unitHash(ax*snowPatchSize+1, absY*snowPatchSize+1)
}

// unitHash は格子点 (x, y) から 0 以上 1 未満の決定的な値を返す
func unitHash(x, y int) float64 {
	h := consts.Mix2D(0, x, y)
	return float64(h>>11) / (1 << 53)
}

func smoothstep(t float64) float64 { return t * t * (3 - 2*t) }

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

// snowEdgeWidth は雪の塊の縁で、量が0から1まで変わる順位の幅。縁ほど薄く積もり、境目がぼける
const snowEdgeWidth = 0.25

// SnowAmount は雪の割合 fraction とマスの順位 rank から積もる量を 0 から 1 で返す。割合と順位の差から決め、
// 塊の内側ほど濃く縁ほど薄い。割合が1なら全てのマスが1になるよう、割合を縁の幅ぶん引き伸ばす
func SnowAmount(fraction, rank float64) float64 {
	if fraction <= 0 {
		return 0
	}
	return math.Min(math.Max((fraction*(1+snowEdgeWidth)-rank)/snowEdgeWidth, 0), 1)
}

// 奥地ほど寒い緯度勾配のパラメータ。奥へ進んだチャンク距離が増えるほど世界温度を下げる。値は実プレイで調整する。
// 北ほど寒い順は旅の終わりまで緯度が受け持つので、頭打ちは旅の終わりの深さに合わせる
const (
	// latitudeColdChunksPerDegree は1℃下がるまでに奥へ進むチャンク数
	latitudeColdChunksPerDegree = 2
	// latitudeColdMax は緯度勾配で下げる℃の上限。これ以上奥へ進んでも寒くならない
	latitudeColdMax = 55
)

// NorthDepthChunks は帯ローカル座標 y が湧き位置から北へ何チャンク進んだかを返す。
// 起点は初期帯の中央行 SpawnChunkY で、開始地点を穏やかに保つ。手前や帯を持たないステージでは0。
// 緯度勾配と HUD の奥地表示がこの1関数を共有する。絶対軸 Y で測るので帯シフトをまたいでも連続。
func NorthDepthChunks(world w.World, y consts.Tile) int {
	sb := GetSeamlessBand(world)
	// ChunkH<=0 はゼロ除算を、Rows<=0 は起点計算を壊す。未初期化の退化帯を計算より前に弾く
	if sb == nil || sb.ChunkH <= 0 || sb.Rows <= 0 {
		return 0
	}
	// 絶対 Y は北側で負になりうるので consts.FloorDiv でチャンク境界を連続させる
	currentChunkY := consts.FloorDiv(int(sb.LocalToAbsY(y)), int(sb.ChunkH))
	if depth := int(sb.SpawnChunkY()) - currentChunkY; depth > 0 {
		return depth
	}
	return 0
}

// latitudeCold は帯ローカル座標 y の緯度勾配の寒さ、すなわち世界温度から差し引く℃を返す。
// 基礎的な寒さはステージの基本気温が担い、緯度勾配は北ほど寒い加算分だけを表す。行が属するリージョンの寒さの差も足す
func latitudeCold(world w.World, y consts.Tile) int {
	depth := NorthDepthChunks(world, y)
	cold := latitudeColdForDepth(depth)
	if r := regionAtDepth(world, depth); r != nil && r.ColdOffset != nil {
		cold -= int(*r.ColdOffset)
	}
	return cold
}

// latitudeColdForDepth は湧き位置から奥へ進んだチャンク距離から差し引く℃を返す純粋計算。
// 距離に比例して単調増加し、latitudeColdMax で頭打ちになる。起点手前や負の距離では0。
func latitudeColdForDepth(chunksDeep int) int {
	if chunksDeep <= 0 {
		return 0
	}
	if cold := chunksDeep / latitudeColdChunksPerDegree; cold < latitudeColdMax {
		return cold
	}
	return latitudeColdMax
}

// ambientHeatPerWarmth は熱源の暖かさ1あたり環境気温へ押し上げる℃。
// 体温タイマーへの直接回復とは別の効きで、火を焚けば周囲気温そのものが上がる。
// 状態は持たず、毎回そのターンの熱源から平衡値を出す。値は実プレイで調整する。
// 焚き火 warmth 0.75 の半径内で +23℃ になり、春の夜が火のそばで快適帯に入る
const ambientHeatPerWarmth = 30

// ambientHeatAt はタイル座標に届く熱源の環境気温への押し上げ℃を返す
func ambientHeatAt(world w.World, x, y consts.Tile) int {
	return int(math.Round(HeatSourceWarmthAt(world, x, y) * ambientHeatPerWarmth))
}

// 濡れが冷やす度合い。値は実プレイで調整する
const (
	// wetnessInsulationLoss は全身が濡れきったときに服の断熱が失われる割合
	wetnessInsulationLoss = 0.6
	// wetnessChillTemp は全身が濡れきった肌と服が奪う熱を、気温の低さに直した値。℃。
	// 濡れた服は熱を伝えやすいので、乾かない氷点下でも冷える
	wetnessChillTemp = 5.0
)

// 風が体を冷やす度合い。値は実プレイで調整する
const (
	// windCalmSpeed はこれ以下の風では体が冷えない風速。m/s
	windCalmSpeed = 2.0
	// windChillPerSpeed は windCalmSpeed を超えた風速 1 m/s ごとに体が冷える分を、気温の低さに直した値。℃。
	// 現実の風冷えの指標は肌をさらした顔の冷え方なので、服を着た体には緩めにする
	windChillPerSpeed = 0.5
)

// EffectiveInsulation は立っている所の環境 env で、装備の断熱に濡れと風を効かせた値を返す。
// 服は濡れの割合に比例して暖かさを失い、濡れた肌と服は熱を奪う。Wetness を持たない者は乾いているとみなす。
// 地上の吹きさらしでは、そよ風より強い分の風が防風で防げなかった分だけ熱を奪う。
// 負の断熱には暖かさを失う割合を掛けず、奪われる熱だけを足す。暑さへの強さ Heat には濡れも風も効かせない
func EffectiveInsulation(world w.World, entity ecs.Entity, env gc.TileEnvironment) Insulation {
	ins, proof := equippedProtection(world, entity)
	ratio := wetnessRatio(world, entity)
	cold := float64(ins.Cold)
	if cold > 0 {
		cold *= 1 - wetnessInsulationLoss*ratio
	}
	wind := windChillPerSpeed * max(exposedWind(world, env)-windCalmSpeed, 0) * float64(100-proof.Wind) / 100
	// 丸めは最後に1回だけ、最も近い整数へ行う。端数がちょうど .5 なら 0 から遠い側へ丸めるので、正は暖かく負は寒く寄る。
	// 切り捨てると、わずかに濡れただけで断熱が1落ちる
	ins.Cold = int(math.Round(cold - wetnessChillTemp*ratio - wind))
	return ins
}

// wetnessRatio は全身の濡れの割合を 0 から 1 で返す。Wetness を持たない者は乾いているとみなす
func wetnessRatio(world w.World, entity ecs.Entity) float64 {
	if !world.Components.Wetness.Has(entity) {
		return 0
	}
	return world.Components.Wetness.Get(entity).Ratio()
}

// exposedWind は環境 env に立つ者が受ける風速を返す。地上でだけ吹き、囲われが風を受ける割合で弱まる。
// 地上には必ず天候がある
func exposedWind(world w.World, env gc.TileEnvironment) float64 {
	if !IsOnOverworld(world) {
		return 0
	}
	speed := world.Resources.WeatherDefs.Kinds[GetWeather(world).Current].WindSpeed
	return speed * float64(world.Resources.TileEnvDefs.WindPercent(env.Shelter)) / 100
}

// Weatherproof は全身で降る物と風を防ぐ割合。0 から 100 の百分率
type Weatherproof struct {
	Water int
	Wind  int
}

// proofPercentMax は全身で防ぐ割合の上限
const proofPercentMax = 100

// EquippedWeatherproof は owner が着ている装備の防水と防風をそれぞれ足し、100 で頭打ちにして返す
func EquippedWeatherproof(world w.World, owner ecs.Entity) Weatherproof {
	_, proof := equippedProtection(world, owner)
	return proof
}

// equippedProtection は owner が着ている装備を1回走査し、耐寒と耐暑の合計と、全身の防水と防風を返す。
// 防水と防風は耐寒と同じく足し、100 で頭打ちにする
func equippedProtection(world w.World, owner ecs.Entity) (Insulation, Weatherproof) {
	var ins Insulation
	var proof Weatherproof
	equipQuery := ecs.NewFilter2[gc.LocationEquipped, gc.Wearable](world.ECS).Query()
	for equipQuery.Next() {
		item := equipQuery.Entity()
		if world.Components.LocationEquipped.Get(item).Owner != owner {
			continue
		}
		wearable := world.Components.Wearable.Get(item)
		ins.Cold += wearable.InsulationCold
		ins.Heat += wearable.InsulationHeat
		proof.Water += wearable.WaterproofPercent
		proof.Wind += wearable.WindproofPercent
	}
	proof.Water = min(proof.Water, proofPercentMax)
	proof.Wind = min(proof.Wind, proofPercentMax)
	return ins, proof
}

// TileEnvironmentAt は指定座標のタイル環境を返す。タイルが無ければ屋外の環境を返す。
// 気温の加算℃は TileEnvDefs.TempModifier で求める
func TileEnvironmentAt(world w.World, x, y consts.Tile) gc.TileEnvironment {
	env := gc.TileEnvironment{Shelter: rawschema.Outdoor}
	tileTempQuery := ActiveFilter2[gc.GridElement, gc.TileEnvironment](world).Query()
	for tileTempQuery.Next() {
		entity := tileTempQuery.Entity()
		grid := world.Components.GridElement.Get(entity)
		if grid.X == x && grid.Y == y {
			env = *world.Components.TileEnvironment.Get(entity)
			tileTempQuery.Close()
			break
		}
	}
	return env
}

// HeatSourceWarmthAt はタイル座標に届く全熱源の暖かさ合計を返す。
// 各熱源は半径内で距離によらず一律に効き、半径外は効かない。複数の熱源は加算する。
func HeatSourceWarmthAt(world w.World, x, y consts.Tile) float64 {
	at := consts.Coord[consts.Tile]{X: x, Y: y}
	var warmth float64
	heatQuery := ActiveFilter2[gc.HeatSource, gc.GridElement](world).Query()
	defer heatQuery.Close()
	for heatQuery.Next() {
		entity := heatQuery.Entity()
		src := world.Components.HeatSource.Get(entity)
		grid := world.Components.GridElement.Get(entity)
		if geometry.ChebyshevDistance(at, grid.Coord) <= int(src.Radius) {
			warmth += src.Warmth
		}
	}
	return warmth
}
