package balance

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
)

// WorldTemperatureAtDay は day 日目の屋外世界温度のベース値を返す。CalendarDefs.SeasonalTemperatureForDay を
// 単一出典で参照する季節変動そのもので、生存の寒さ圧の上流入力になる。
func WorldTemperatureAtDay(calendar gc.CalendarDefs, day consts.DayNumber) int {
	return calendar.SeasonalTemperatureForDay(day)
}
