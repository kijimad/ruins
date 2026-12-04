package components

import (
	"testing"

	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
)

func TestWetness_Ratio(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []float64{0, 0.25, 1, 0}, []float64{
		NewWetness().Ratio(),
		(&Wetness{Max: 100, Current: 25}).Ratio(),
		(&Wetness{Max: 100, Current: 100}).Ratio(),
		(&Wetness{Max: 0, Current: 10}).Ratio(),
	}, "上限が0以下なら乾いているとみなす")
}

func TestWetness_Stage(t *testing.T) {
	t.Parallel()
	defs := NeedDefs{Wetness: []WetnessStage{
		{Level: rawschema.WetnessStageIdDry, Dry: true},
		{Level: rawschema.WetnessStageIdDamp, From: 0},
		{Level: rawschema.WetnessStageIdSoaked, From: 0.75},
	}}
	assert.Equal(t, []rawschema.WetnessStageId{
		rawschema.WetnessStageIdDry, rawschema.WetnessStageIdDamp, rawschema.WetnessStageIdSoaked,
	}, []rawschema.WetnessStageId{
		NewWetness().Stage(defs).Level,
		(&Wetness{Max: 100, Current: 1}).Stage(defs).Level,
		(&Wetness{Max: 100, Current: 80}).Stage(defs).Level,
	})
}
