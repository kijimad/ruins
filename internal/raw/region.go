package raw

import (
	"cmp"
	"slices"

	"github.com/kijimaD/ruins/internal/consts"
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
