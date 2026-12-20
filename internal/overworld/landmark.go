package overworld

import (
	"fmt"
	"math/rand/v2"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/kijimaD/ruins/internal/maptemplate"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// 点在ランドマークは、集落や市街地の無い原野に小さな景色の変化を置く地物。チャンクの行が属するリージョンの目印から
// 出現重みで決定的に選び、探索の単調さを崩す。

// landmarkKindAt は当選チャンクに置くランドマークの施設の id を、行が属するリージョンの目印の重みで抽選する。
// 行が属するリージョンが無ければ ok=false。リージョンの表が無い raws では目印を置かない
func landmarkKindAt(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], spawnRow consts.Chunk, wa gc.WideAreaParams) (rawschema.FacilityId, bool) {
	reg := query.RegionsOf(raws, runSeed).At(query.DangerLevelForDepth(consts.NorthDepth(spawnRow, c.Y)))
	if reg == nil {
		return "", false
	}
	i, ok := random.Pick(random.HashRoll(random.Mix2D(runSeed^placementOf(raws, rawschema.PointFeatureKindLandmark, wa).Salt, c.X, c.Y)), reg.Landmarks, func(l rawschema.RegionLandmark) float64 { return float64(l.Weight) })
	if !ok {
		// リージョンが目印を1つ以上持ち、重みが1以上であることを raw のスキーマが保証する
		panic("landmarkKindAt: no landmark to pick")
	}
	return reg.Landmarks[i].Landmark, true
}

// wildernessLandmarkFeature は自然の点在ランドマークの feature 実装。
type wildernessLandmarkFeature struct{}

// landmarkMargin はランドマークの絵とチャンクの縁の間に空けるマス数
const landmarkMargin consts.Tile = 1

// landmarkOrigins は幅 w 高さ h の絵の原点の候補を、チャンク内の座標で北西から順に返す。絵はチャンクの縁から
// landmarkMargin 以上離す
func landmarkOrigins(w, h, chunkW, chunkH consts.Tile) []plane.Coord[consts.Tile] {
	var out []plane.Coord[consts.Tile]
	for oy := landmarkMargin; oy+h+landmarkMargin <= chunkH; oy++ {
		for ox := landmarkMargin; ox+w+landmarkMargin <= chunkW; ox++ {
			out = append(out, plane.Coord[consts.Tile]{X: ox, Y: oy})
		}
	}
	return out
}

// place は当選チャンクの荒れ地に、ランドマークの施設の絵を1つ置く。景色の脇役なので主役の地物には譲り、構図を
// 壊さない。地物の優先度は chunkTypeAt が一元管理するので、ランドマークは「このチャンクの種別が
// ランドマークか」を問い合わせるだけにする。上位地物を足しても chunkTypeAt を直せば済む。
func (wildernessLandmarkFeature) place(world w.World, runSeed uint64, c plane.Coord[consts.Chunk], cols consts.Chunk, g chunkGeom, p gc.GenParams) error {
	spawnRow := spawnRowOf(world)
	if chunkTypeAt(world.Resources.RawMaster, runSeed, c, cols, spawnRow, p.WideArea) != chunkLandmark {
		return nil
	}
	loader, err := maptemplate.FacilityTemplates()
	if err != nil {
		return fmt.Errorf("failed to load facility templates: %w", err)
	}
	seed := random.Mix2D(runSeed^placementOf(world.Resources.RawMaster, rawschema.PointFeatureKindLandmark, p.WideArea).Salt, c.X, c.Y)
	// ストリーム 0 は絵と原点の抽選。spawnFacility が戦利品と敵に使う 0x4 と 0x5 と分ける
	rng := rand.New(rand.NewPCG(seed, 0))
	fac, ok := landmarkKindAt(world.Resources.RawMaster, runSeed, c, spawnRow, p.WideArea)
	if !ok {
		return nil
	}
	cells, err := planFacility(loader, fac, rng.Uint64(), rng)
	if err != nil {
		return fmt.Errorf("failed to plan landmark %q: %w", fac, err)
	}
	origins := landmarkOrigins(consts.Tile(len(cells[0])), consts.Tile(len(cells)), g.chunkW, g.chunkH)
	// チャンクに収まらない大きさの絵なら、このチャンクには置かない
	if len(origins) == 0 {
		return nil
	}
	o := origins[rng.IntN(len(origins))]
	if _, _, err := spawnFacility(world, g, cells, o.X, o.Y, fac, urbanDangerAt(world, c), seed, p.Facility); err != nil {
		return fmt.Errorf("failed to place landmark %q: %w", fac, err)
	}
	return nil
}
