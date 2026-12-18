package raw

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// Defs は raw から導く、ゲームの間に変わらない定義の束
type Defs struct {
	ConditionDefs gc.ConditionDefs
	SkillDefs     gc.SkillDefs
	WeatherDefs   gc.WeatherDefs
	TileEnvDefs   gc.TileEnvDefs
	NeedDefs      gc.NeedDefs
	MaterialDefs  gc.MaterialDefs
	CalendarDefs  gc.CalendarDefs
}

// NewDefs は rw から定義の束を作る
func NewDefs(rw rawschema.Raws) (Defs, error) {
	conditions, err := NewConditionDefs(rw)
	if err != nil {
		return Defs{}, err
	}
	skills, err := NewSkillDefs(rw)
	if err != nil {
		return Defs{}, err
	}
	materials, err := NewMaterialDefs(rw)
	if err != nil {
		return Defs{}, err
	}
	return Defs{
		ConditionDefs: conditions,
		SkillDefs:     skills,
		WeatherDefs:   NewWeatherDefs(rw),
		TileEnvDefs:   NewTileEnvDefs(rw),
		NeedDefs:      NewNeedDefs(rw),
		MaterialDefs:  materials,
		CalendarDefs:  NewCalendarDefs(rw),
	}, nil
}
