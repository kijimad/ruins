package raw

import (
	"cmp"
	"slices"
	"sync"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// RegionStage は危険度の範囲が同じリージョンの行の集まり。挑戦ごとにこの中から1つを引く
type RegionStage struct {
	MinDanger consts.Danger
	// MaxDanger は nil なら果てまで受け持つ
	MaxDanger *consts.Danger
	Regions   []*rawschema.Region
}

// RegionStages はリージョンの行を、範囲が同じ行の段にまとめて南から順に返す
func RegionStages(raws rawschema.Raws) []RegionStage {
	var out []RegionStage
	regions := PtrSlice(raws.Regions)
	for i := range regions {
		r := &regions[i]
		lo := consts.Danger(r.MinDanger)
		var hi *consts.Danger
		if r.MaxDanger != nil {
			v := consts.Danger(*r.MaxDanger)
			hi = &v
		}
		j := slices.IndexFunc(out, func(st RegionStage) bool {
			return st.MinDanger == lo && (st.MaxDanger == nil) == (hi == nil) && (hi == nil || *st.MaxDanger == *hi)
		})
		if j < 0 {
			out = append(out, RegionStage{MinDanger: lo, MaxDanger: hi})
			j = len(out) - 1
		}
		out[j].Regions = append(out[j].Regions, r)
	}
	slices.SortFunc(out, func(a, b RegionStage) int { return cmp.Compare(a.MinDanger, b.MinDanger) })
	return out
}

// regionSalt はリージョンを引くハッシュ入力を、区域や散布の抽選とずらすタグ。overworld の feature.go のソルトの並びと重ねない
const regionSalt uint64 = 8

// RegionPlan は1つの挑戦で、段ごとに引いたリージョンの並び。南の段から並ぶ。リージョンの表の無い raws では空になる
type RegionPlan struct {
	stages []regionPick
}

// regionPick は1つの段と、その段で引いたリージョン
type regionPick struct {
	stage  RegionStage
	region *rawschema.Region
}

// regionPlansCacheLimit を超えて覚えたら全て忘れる。遊びの raw と種は1つなので、テストで多くの種を引くときだけ効く
const regionPlansCacheLimit = 512

type regionPlanKey struct {
	rows    *[]rawschema.Region
	runSeed uint64
}

var (
	regionPlansMu    sync.Mutex
	regionPlansCache = map[regionPlanKey]RegionPlan{}
)

// RegionsOf は種 runSeed の挑戦のリージョンの並びを返す。寒さの計算からフレームごとに引かれるので、リージョンの行の
// スライスと種ごとに一度だけ作って覚える。行の数か配列が変わったスライスは作り直す。行の値のその場の書き換えは見ない
func RegionsOf(raws rawschema.Raws, runSeed uint64) RegionPlan {
	if raws.Regions == nil {
		return RegionPlan{}
	}
	key := regionPlanKey{rows: raws.Regions, runSeed: runSeed}
	regionPlansMu.Lock()
	defer regionPlansMu.Unlock()
	if p, ok := regionPlansCache[key]; ok && p.builtFrom(*raws.Regions) {
		return p
	}
	var p RegionPlan
	for _, st := range RegionStages(raws) {
		roll := random.HashRoll(random.Mix2D(runSeed^regionSalt, int(st.MinDanger), 0))
		i, ok := random.Pick(roll, st.Regions, func(r *rawschema.Region) float64 { return float64(r.Weight) })
		if !ok {
			// 段は1行以上を持ち、重みが1以上であることを raw のスキーマが保証する
			panic("region stage has no region")
		}
		p.stages = append(p.stages, regionPick{stage: st, region: st.Regions[i]})
	}
	if len(regionPlansCache) >= regionPlansCacheLimit {
		clear(regionPlansCache)
	}
	regionPlansCache[key] = p
	return p
}

// At は危険度 danger を受け持つリージョンを返す。受け持つリージョンが無ければ nil
func (p RegionPlan) At(danger consts.Danger) *rawschema.Region {
	for _, pk := range p.stages {
		if danger >= pk.stage.MinDanger && (pk.stage.MaxDanger == nil || danger <= *pk.stage.MaxDanger) {
			return pk.region
		}
	}
	return nil
}

// FirstDangerWith は区域 district を出すリージョンを引いた段のうち、一番南の段の下端の危険度を返す
func (p RegionPlan) FirstDangerWith(district rawschema.DistrictId) (consts.Danger, bool) {
	for _, pk := range p.stages {
		if slices.Contains(pk.region.Districts, district) {
			return pk.stage.MinDanger, true
		}
	}
	return 0, false
}

// Empty はリージョンの表が無い raws から作った並びかを返す
func (p RegionPlan) Empty() bool { return len(p.stages) == 0 }

// builtFrom は並びが行のスライス rows から作ったものかを、行の数と行のアドレスで確かめる
func (p RegionPlan) builtFrom(rows []rawschema.Region) bool {
	n := 0
	for _, pk := range p.stages {
		n += len(pk.stage.Regions)
	}
	if n != len(rows) {
		return false
	}
	if n == 0 {
		return true
	}
	for _, pk := range p.stages {
		if slices.Contains(pk.stage.Regions, &rows[0]) {
			return true
		}
	}
	return false
}
