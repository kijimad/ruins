package overworld

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/world/query"
)

// 下地の地形は、区域や道より先に、位置だけから決まる森と湖。リージョンの行が閾値と描き方を持つ。
// 幹線は生の地形を見て引き、湖のチャンクのうち幹線が通るものは陸に戻す。区域と道と描画は、幹線を通した後の地形を見る

// terrainKind はチャンクの下地の地形。実体は文字列で、%v やテスト失敗の出力に種別名が出る
type terrainKind string

const (
	terrainOpen   terrainKind = "open"
	terrainForest terrainKind = "forest"
	terrainLake   terrainKind = "lake"
)

const (
	// forestNoiseChannel と lakeNoiseChannel は森と湖のノイズを他の抽選と無相関にするハッシュチャネル
	forestNoiseChannel uint64 = 0x666f726573745f6e // "forest_n"
	lakeNoiseChannel   uint64 = 0x6c616b655f6e7a   // "lake_nz"
	// terrainSpawnClear は開始チャンクから下地の地形を置かない範囲。チェビシェフ距離のチャンク数。墜落現場の周りを開けておく
	terrainSpawnClear consts.Chunk = 2
)

// rawTerrainAt は幹線を通す前のチャンク c の地形と、c の行が属するリージョンを返す。湖を森より先に見る。
// リージョンの表が無い raws では地形を置かない
func rawTerrainAt(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk, wa gc.WideAreaParams) (terrainKind, *rawschema.Region) {
	reg := query.RegionsOf(raws, runSeed).At(query.DangerLevelForDepth(consts.NorthDepth(spawnRow, c.Y)))
	if reg == nil {
		return terrainOpen, nil
	}
	s := spawnChunkOf(cols, spawnRow)
	if max(abs(c.X-s.X), abs(c.Y-s.Y)) <= terrainSpawnClear {
		return terrainOpen, reg
	}
	// チャンクの真ん中で測る
	x, y := float64(c.X)+0.5, float64(c.Y)+0.5
	if reg.Lake != nil && lakeField(runSeed, x, y, wa) > reg.Lake.Threshold {
		return terrainLake, reg
	}
	if reg.Forest != nil && forestField(runSeed, x, y, wa) > reg.Forest.Threshold {
		return terrainForest, reg
	}
	return terrainOpen, reg
}

// forestField は森のノイズを、チャンクの単位で測った位置 (x, y) で返す。格子の間隔は wa.ForestCell
func forestField(runSeed uint64, x, y float64, wa gc.WideAreaParams) float64 {
	return plane.ValueNoiseAt(runSeed^forestNoiseChannel, plane.Coord[float64]{X: x / wa.ForestCell, Y: y / wa.ForestCell})
}

// lakeField は湖のノイズを、チャンクの単位で測った位置 (x, y) で返す。チャンクの真ん中で閾値を超えれば湖のチャンクになり、
// 湖の岸はタイルの細かさで測った同じノイズの等高線になる
func lakeField(runSeed uint64, x, y float64, wa gc.WideAreaParams) float64 {
	return plane.ValueNoiseAt(runSeed^lakeNoiseChannel, plane.Coord[float64]{X: x / wa.LakeCell, Y: y / wa.LakeCell})
}

// terrainAt は幹線を通した後のチャンク c の地形と、c の行が属するリージョンを返す。幹線の通る湖のチャンクは陸にする
func terrainAt(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk, wa gc.WideAreaParams) (terrainKind, *rawschema.Region) {
	t, reg := rawTerrainAt(raws, runSeed, c, cols, spawnRow, wa)
	if t == terrainLake && onTrunk(raws, runSeed, c, cols, spawnRow, wa) {
		return terrainOpen, reg
	}
	return t, reg
}

// isLake は c が道の計画で見る湖のチャンクかを返す。区域と集落は置かず、道はほかに回り込めないときだけ通す
func isLake(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk, wa gc.WideAreaParams) bool {
	t, _ := terrainAt(raws, runSeed, c, cols, spawnRow, wa)
	return t == terrainLake
}

// shownTerrainAt は描くチャンク c の地形と、c の行が属するリージョンを返す。道が通る湖のチャンクは堤として陸に描く
func shownTerrainAt(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk, wa gc.WideAreaParams) (terrainKind, *rawschema.Region) {
	t, reg := terrainAt(raws, runSeed, c, cols, spawnRow, wa)
	if t != terrainLake {
		return t, reg
	}
	if _, road := planAt(raws, runSeed, c.Y, cols, spawnRow, wa).roads[c]; road {
		return terrainOpen, reg
	}
	return t, reg
}
