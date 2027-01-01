package macroplan

import (
	"math"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// 広域の表は、地上を1チャンクを1マスとする粗い格子で計画する。標高と降水は seed と座標だけで、気温と鉱脈と生物群系と
// リージョンはそれに北の深さの起点を足しただけで決まる。計画の帯は、その値を北へ順に並べて持つ。
// 座標は絶対のチャンクの座標で、北は -Y である。帯0の南の端の行を Y=0 に置き、帯 k は北の端の行 macroBandTop(k) から
// macroBandRows 行を持つ。
// 南と東西の果ては海で、海岸から内陸へ標高が上がる。海岸の線が果ての縁から離れる幅を macroCoastMax 未満に収めるので、
// 帯0の南の端の行は必ず海になり、東西の海岸から離れた候補の列の、帯0の北の端の2行は必ず陸になる

const (
	// macroCols は広域の表の東西のマスの数
	macroCols consts.Chunk = 128
	// macroBandRows は計画の帯1つの南北のマスの数
	macroBandRows consts.Chunk = 30

	// macroCoastMin と macroCoastMax は、果ての縁から海岸の線までのマスの数の範囲。海岸の線は縁に沿って滑らかに揺れる
	macroCoastMin = 2.0
	macroCoastMax = 12.0
	// macroCoastCell は海岸の線の揺れのノイズの格子の間隔のマスの数
	macroCoastCell = 9.0
	// macroCrashMargin は、東西の海岸の線が届きうる所からさらに内陸へ、墜落現場の候補にしない列の数
	macroCrashMargin consts.Chunk = 10

	// 標高は m で測る。海岸から内陸へ上がる土台に、丘と山脈の起伏を足す。起伏は土台の高さに比べて足すので、海岸の近くは平らになる
	macroCoastSlope      = 60.0
	macroInlandElevation = 300.0
	macroHillHeight      = 400.0
	macroHillCell        = 6.0
	macroMountainHeight  = 2000.0
	macroRidgeCell       = 9.0
	// macroRangeCell は、山脈の出る所を決めるノイズの格子の間隔。ノイズが macroRangeFrom から macroRangeWidth の幅で山脈の高さが立ち上がる
	macroRangeCell  = 28.0
	macroRangeFrom  = 0.55
	macroRangeWidth = 0.25

	// 気温は年平均の℃で測る。北の深さの寒さは macroColdMax で止まり、それより北は高さの寒さだけが変わる。
	// 北の深さだけで決まる境が東西にまっすぐ並ばないよう、macroTempJitter の幅で揺らす
	macroSouthTemp    = 5.0
	macroColdPerChunk = 1.0 / 3
	macroColdMax      = 35.0
	macroLapsePerKm   = 6.5
	macroTempJitter   = 2.5
	macroTempCell     = 12.0

	// 降水は年の mm で測る。海に近いほど多い。風は南の海から吹き、風上の南の macroUpwind マスに今の所より高い所があれば、
	// その差の分だけ減る
	macroInlandPrecip   = 250.0
	macroCoastPrecip    = 750.0
	macroPrecipDecay    = 15.0
	macroUpwind         = 8
	macroShadowPerMeter = 0.4
	macroPrecipJitter   = 200.0
	macroPrecipCell     = 10.0
	macroMinPrecip      = 50.0

	// 鉱脈の濃さの上限は、北の深さが macroOreDepthFull で macroOreDepthShare に、標高が macroOreElevationFull で残りに届く
	macroOreDepthFull     = 120.0
	macroOreElevationFull = 2000.0
	macroOreDepthShare    = 0.6
	macroOreCell          = 5.0

	macroVariantCell = 6.0
)

// 広域の表のノイズを互いに、また他の抽選と無相関にするハッシュチャネル
const (
	macroCoastSouthChannel uint64 = 0x636f6173745f73 // "coast_s"
	macroCoastWestChannel  uint64 = 0x636f6173745f77 // "coast_w"
	macroCoastEastChannel  uint64 = 0x636f6173745f65 // "coast_e"
	macroHillChannel       uint64 = 0x68696c6c5f6e   // "hill_n"
	macroRidgeChannel      uint64 = 0x72696467655f6e // "ridge_n"
	macroRangeChannel      uint64 = 0x72616e67655f6e // "range_n"
	macroPrecipChannel     uint64 = 0x707265636970   // "precip"
	macroTempChannel       uint64 = 0x74656d705f6e   // "temp_n"
	macroOreChannel        uint64 = 0x6f72655f6e     // "ore_n"
	macroVariantChannel    uint64 = 0x76617269616e74 // "variant"
	macroCrashSiteSalt     uint64 = 0x63726173685f63 // "crash_c"
)

// macroCell は広域の表の1マス
type macroCell struct {
	// elevation は標高の m。負なら海
	elevation float64
	// temperature は年平均の気温の℃
	temperature float64
	// precipitation は年降水量の mm
	precipitation float64
	// ore は鉱脈の濃さ。0から1
	ore float64
	// biome と variant は陸のマスの生物群系。海のマスは nil
	biome   *rawschema.Biome
	variant *rawschema.BiomeVariant
	// region は北の深さの危険度の段から引いたリージョン。海のマスも、同じ行の陸と同じ行を持つ。リージョンの表が無い raws では nil
	region *rawschema.Region
}

// isSea は標高が海面より下のマスなら true を返す
func (c macroCell) isSea() bool {
	return c.elevation < 0
}

// harvest は実りの濃さを、生物群系の大分類の行から返す。生物群系を持たないマスは0
func (c macroCell) harvest() float64 {
	if c.biome == nil {
		return 0
	}
	return c.biome.Harvest
}

// resource は資源の濃さを返す。実りと鉱脈の和を2で割り、0から1にする
func (c macroCell) resource() float64 {
	return (c.harvest() + c.ore) / 2
}

// macroBand は北へ順に並べる計画の1つの帯。帯の番号は墜落現場の帯を0として北へ数える
type macroBand struct {
	// cells は北の端の行から南へ、各行は西の端の列から東へ並べたマス
	cells [][]macroCell
}

// macroBandTop は帯 index の北の端の行を返す
func macroBandTop(index int) consts.Chunk {
	return -consts.Chunk(index+1)*macroBandRows + 1
}

// planMacroBand は帯 index を計画する。originY は北の深さの起点の行
func planMacroBand(raws rawschema.Raws, runSeed uint64, index int, originY consts.Chunk) macroBand {
	top := macroBandTop(index)
	// 降水が風上の南の行の標高を読むので、帯の南にはみ出して標高を求めておく
	elev := make([][]float64, macroBandRows+macroUpwind)
	for r := range elev {
		elev[r] = make([]float64, macroCols)
		for x := range macroCols {
			elev[r][x] = elevationAt(runSeed, plane.Coord[consts.Chunk]{X: x, Y: top + consts.Chunk(r)})
		}
	}
	biomes, variants := raw.PtrSlice(raws.Biomes), raw.PtrSlice(raws.BiomeVariants)
	regions := raw.RegionsOf(raws, runSeed)
	cells := make([][]macroCell, macroBandRows)
	for r := range macroBandRows {
		cells[r] = make([]macroCell, macroCols)
		for x := range macroCols {
			c := plane.Coord[consts.Chunk]{X: x, Y: top + r}
			e := elev[r][x]
			upwind := math.Inf(-1)
			for _, row := range elev[r+1 : r+1+macroUpwind] {
				upwind = max(upwind, row[x])
			}
			depth := consts.NorthDepth(originY, c.Y)
			fx, fy := float64(c.X), float64(c.Y)
			cell := macroCell{
				elevation:     e,
				temperature:   macroTemperature(depth, e, macroNoise(runSeed^macroTempChannel, fx, fy, macroTempCell)),
				precipitation: macroPrecipitation(coastDistance(runSeed, c), e, upwind, macroNoise(runSeed^macroPrecipChannel, fx, fy, macroPrecipCell)),
				ore:           macroOre(depth, e, macroNoise(runSeed^macroOreChannel, fx, fy, macroOreCell)),
				region:        regions.At(consts.DangerLevelForDepth(depth)),
			}
			if !cell.isSea() {
				cell.biome = biomeOf(biomes, e, cell.temperature, cell.precipitation)
			}
			if cell.biome != nil {
				cell.variant = variantOf(variants, cell.biome.Id, macroNoise(runSeed^macroVariantChannel, fx, fy, macroVariantCell))
			}
			cells[r][x] = cell
		}
	}
	return macroBand{cells: cells}
}

// CrashSite は墜落現場のマスを、帯0の陸のマスのうち、南か西か東の隣が海で真北が陸のものから seed で選ぶ。東西の海岸の線が届きうる所から
// macroCrashMargin 列までは選ばない。この範囲の列は帯0の南の端の行が海で北の端の2行が陸なので、どの列にも候補がある
func CrashSite(runSeed uint64) plane.Coord[consts.Chunk] {
	land := func(c plane.Coord[consts.Chunk]) bool { return elevationAt(runSeed, c) >= 0 }
	var cands []plane.Coord[consts.Chunk]
	lo, hi := macroCrashColumns()
	for y := macroBandTop(0); y <= 0; y++ {
		for x := lo; x <= hi; x++ {
			c := plane.Coord[consts.Chunk]{X: x, Y: y}
			if !land(c) || !land(plane.Coord[consts.Chunk]{X: x, Y: y - 1}) {
				continue
			}
			if !land(plane.Coord[consts.Chunk]{X: x, Y: y + 1}) || !land(plane.Coord[consts.Chunk]{X: x - 1, Y: y}) || !land(plane.Coord[consts.Chunk]{X: x + 1, Y: y}) {
				cands = append(cands, c)
			}
		}
	}
	i, ok := random.PickUniform(random.HashRoll(random.Mix64(runSeed^macroCrashSiteSalt)), cands)
	if !ok {
		// 標高の決まりが候補を保証し、TestCrashSite_どのseedでも帯0の海岸で真北が陸のマスを選ぶ が固定する
		panic("CrashSite: no coastal land in band 0")
	}
	return cands[i]
}

// macroCrashColumns は墜落現場の候補にする列の西の端と東の端を返す
func macroCrashColumns() (lo, hi consts.Chunk) {
	return macroCoastMax + macroCrashMargin, macroCols - 1 - macroCoastMax - macroCrashMargin
}

// macroNoise は格子の間隔 cell のマスで測った位置 (x, y) の値ノイズを [0, 1) で返す
func macroNoise(seed uint64, x, y, cell float64) float64 {
	return plane.ValueNoiseAt(seed, plane.Coord[float64]{X: x / cell, Y: y / cell})
}

// coastDistance は c から最も近い海岸の線までのマスの数を返す。海の側では負になる
func coastDistance(runSeed uint64, c plane.Coord[consts.Chunk]) float64 {
	x, y := float64(c.X), float64(c.Y)
	wiggle := func(channel uint64, t float64) float64 {
		return macroCoastMin + (macroCoastMax-macroCoastMin)*macroNoise(runSeed^channel, t, 0, macroCoastCell)
	}
	south := -y - wiggle(macroCoastSouthChannel, x)
	west := x - wiggle(macroCoastWestChannel, y)
	east := float64(macroCols-1) - x - wiggle(macroCoastEastChannel, y)
	return min(south, west, east)
}

// elevationAt は c の標高を返す。m。負なら海
func elevationAt(runSeed uint64, c plane.Coord[consts.Chunk]) float64 {
	base := min(coastDistance(runSeed, c)*macroCoastSlope, macroInlandElevation)
	if base <= 0 {
		return base
	}
	x, y := float64(c.X), float64(c.Y)
	hill := macroNoise(runSeed^macroHillChannel, x, y, macroHillCell)
	ridge := 1 - math.Abs(2*macroNoise(runSeed^macroRidgeChannel, x, y, macroRidgeCell)-1)
	belt := min(max((macroNoise(runSeed^macroRangeChannel, x, y, macroRangeCell)-macroRangeFrom)/macroRangeWidth, 0), 1)
	return base + base/macroInlandElevation*(macroHillHeight*hill+macroMountainHeight*ridge*ridge*belt)
}

// macroTemperature は北の深さ depth、標高 elevation のマスの年平均の気温を返す。℃。jitter は [0, 1) の揺れ
func macroTemperature(depth consts.Chunk, elevation, jitter float64) float64 {
	return macroSouthTemp - min(float64(depth)*macroColdPerChunk, macroColdMax) - max(elevation, 0)*macroLapsePerKm/1000 + (2*jitter-1)*macroTempJitter
}

// macroPrecipitation は海岸の線から coast マス内陸にあり、標高 elevation で、風上の最も高い標高が upwind のマスの年降水量を返す。
// mm。jitter は [0, 1) の揺れ
func macroPrecipitation(coast, elevation, upwind, jitter float64) float64 {
	moist := macroInlandPrecip + macroCoastPrecip*math.Exp(-max(coast, 0)/macroPrecipDecay)
	shadow := macroShadowPerMeter * max(upwind-elevation, 0)
	return max(moist-shadow+(2*jitter-1)*macroPrecipJitter, macroMinPrecip)
}

// macroOre は北の深さ depth、標高 elevation のマスの鉱脈の濃さを返す。北ほど、高い所ほど上限が上がる。
// lode は [0, 1) の揺れで、2乗して鉱脈を濃い塊に寄せる
func macroOre(depth consts.Chunk, elevation, lode float64) float64 {
	if elevation < 0 {
		return 0
	}
	limit := macroOreDepthShare*min(float64(depth)/macroOreDepthFull, 1) + (1-macroOreDepthShare)*min(elevation/macroOreElevationFull, 1)
	return lode * lode * limit
}

// biomeOf は陸のマスの生物群系の大分類を返す。標高の下限を持つ行のうち、下限に届く行があれば、下限の最も高い行を選ぶ。
// 無ければ気温と降水の範囲で引く。範囲の行は raw の検証がちょうど1つ当たるように保つ。表が空なら nil
func biomeOf(biomes []rawschema.Biome, elevation, temp, precip float64) *rawschema.Biome {
	var high *rawschema.Biome
	for i := range biomes {
		b := &biomes[i]
		if b.MinElevation != nil && elevation >= float64(*b.MinElevation) && (high == nil || *b.MinElevation > *high.MinElevation) {
			high = b
		}
	}
	if high != nil {
		return high
	}
	for i := range biomes {
		if b := &biomes[i]; b.MinElevation == nil && raw.BiomeContains(*b, temp, precip) {
			return b
		}
	}
	return nil
}

// variantOf は大分類 biome に属する違いの行から、[0, 1) の値 roll で重みを付けて1つを返す。
// raw の検証がどの大分類にも違いがあることを保つ
func variantOf(variants []rawschema.BiomeVariant, biome rawschema.BiomeId, roll float64) *rawschema.BiomeVariant {
	var own []*rawschema.BiomeVariant
	for i := range variants {
		if variants[i].Biome == biome {
			own = append(own, &variants[i])
		}
	}
	i, ok := random.Pick(fixedRoll(roll), own, func(v *rawschema.BiomeVariant) float64 { return float64(v.Weight) })
	if !ok {
		return nil
	}
	return own[i]
}

// fixedRoll は決まった [0, 1) の値を抽選の値として渡す
type fixedRoll float64

// Float64 は値をそのまま返す
func (r fixedRoll) Float64() float64 {
	return float64(r)
}
