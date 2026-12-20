package states

import (
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/overworld"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
)

// genParamRow は帯の生成の調整値の1項目。label は訳の msgid。選ぶたびに steps を小さい順に巡る
type genParamRow struct {
	label i18n.Msgid
	get   func(gc.GenParams) float64
	set   func(*gc.GenParams, float64)
	steps []float64
}

var (
	amountSteps = []float64{0, 0.5, 1, 2, 4}
	cellSteps   = []float64{2, 3, 4, 6, 8}
)

// wideAreaParamRows と facilityParamRows は下書きで変えられる項目を、広域と施設の層に分けて並べる
var (
	wideAreaParamRows = []genParamRow{
		{"Wide area loot multiplier", func(p gc.GenParams) float64 { return p.WideArea.LootMultiplier }, func(p *gc.GenParams, v float64) { p.WideArea.LootMultiplier = v }, amountSteps},
		{"Wide area enemy multiplier", func(p gc.GenParams) float64 { return p.WideArea.EnemyMultiplier }, func(p *gc.GenParams, v float64) { p.WideArea.EnemyMultiplier = v }, amountSteps},
		{"Roadside range", func(p gc.GenParams) float64 { return float64(p.WideArea.RoadsideRange) }, func(p *gc.GenParams, v float64) { p.WideArea.RoadsideRange = consts.Chunk(v) }, []float64{0, 1, 2, 3}},
		{"Big phase mod", func(p gc.GenParams) float64 { return float64(p.WideArea.BigPhaseMod) }, func(p *gc.GenParams, v float64) { p.WideArea.BigPhaseMod = consts.Tile(v) }, []float64{1, 2, 3, 4, 6}},
		{"Forest cell", func(p gc.GenParams) float64 { return p.WideArea.ForestCell }, func(p *gc.GenParams, v float64) { p.WideArea.ForestCell = v }, cellSteps},
		{"Lake cell", func(p gc.GenParams) float64 { return p.WideArea.LakeCell }, func(p *gc.GenParams, v float64) { p.WideArea.LakeCell = v }, cellSteps},
		{"Spacing multiplier", func(p gc.GenParams) float64 { return p.WideArea.SpacingMultiplier }, func(p *gc.GenParams, v float64) { p.WideArea.SpacingMultiplier = v }, []float64{0.5, 1, 2}},
	}
	facilityParamRows = []genParamRow{
		{"Facility loot multiplier", func(p gc.GenParams) float64 { return p.Facility.LootMultiplier }, func(p *gc.GenParams, v float64) { p.Facility.LootMultiplier = v }, amountSteps},
		{"Facility enemy multiplier", func(p gc.GenParams) float64 { return p.Facility.EnemyMultiplier }, func(p *gc.GenParams, v float64) { p.Facility.EnemyMultiplier = v }, amountSteps},
	}
)

// nextStep は steps のうち cur より大きい最初の段階を返す。cur が一番大きい段階以上なら最初の段階へ戻る
func nextStep(steps []float64, cur float64) float64 {
	for _, s := range steps {
		if s > cur {
			return s
		}
	}
	return steps[0]
}

// newDebugGenParamsState は帯の生成の調整値を下書きで変え、適用すると帯を作り直すメニューを作る。
// 下書きは開いたときの帯の値から始め、適用するまで帯には書かない
func newDebugGenParamsState(world w.World) es.StateFactory[w.World] {
	draft := query.GetSeamlessBand(world).GenParams
	return func() (es.State[w.World], error) {
		return NewSearchMenu(func(world w.World) []Choice { return genParamsChoices(world, &draft) }), nil
	}
}

// genParamsChoices は下書き draft の各項目と、適用と既定値へ戻す選択肢を返す。ラベルに下書きの今の値を出す
func genParamsChoices(world w.World, draft *gc.GenParams) []Choice {
	var choices []Choice
	add := func(header string, rows []genParamRow) {
		choices = append(choices, Choice{Label: header, Header: true})
		for _, r := range rows {
			choices = append(choices, Choice{Label: fmt.Sprintf("%s: %g", query.T(world, r.label), r.get(*draft)), Run: stayAfter(func(_ w.World) error {
				r.set(draft, nextStep(r.steps, r.get(*draft)))
				return nil
			})})
		}
	}
	add(query.T(world, "Wide area layer"), wideAreaParamRows)
	add(query.T(world, "Facility layer"), facilityParamRows)
	return append(choices,
		Choice{Label: query.T(world, "Apply"), Header: true},
		Choice{Label: query.T(world, "Apply and regenerate band"), Run: popAfter(func(world w.World) error {
			return lifecycle.RequestStateChange(world, gc.DebugRegenerateBandEvent(*draft))
		})},
		Choice{Label: query.T(world, "Reset draft to defaults"), Run: stayAfter(func(_ w.World) error {
			*draft = overworld.DefaultGenParams()
			return nil
		})},
	)
}
