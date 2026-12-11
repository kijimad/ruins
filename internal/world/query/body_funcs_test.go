package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
)

func TestConditionName_定義があれば訳した表示名を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := query.ConditionName(world, gc.ConditionType("hypothermia"))

	assert.Equal(t, query.T(world, "Hypothermia"), got)
}

func TestConditionName_定義が無ければidをそのまま返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := query.ConditionName(world, gc.ConditionType("no_such_condition"))

	assert.Equal(t, "no_such_condition", got)
}

func TestConditionDescription_定義があれば訳した概要を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := query.ConditionDescription(world, gc.ConditionType("hypothermia"))

	assert.Equal(t, query.T(world, "The body is dangerously cold. Warm up to recover."), got)
}

func TestConditionDescription_定義が無ければ空文字を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := query.ConditionDescription(world, gc.ConditionType("no_such_condition"))

	assert.Empty(t, got)
}

func TestHungerName_定義があれば訳した表示名を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := query.HungerName(world, rawschema.HungerStageIdSatiated)

	assert.Equal(t, query.T(world, "Full"), got)
}

func TestHungerName_定義が無ければidをそのまま返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := query.HungerName(world, rawschema.HungerStageId("no_such_stage"))

	assert.Equal(t, "no_such_stage", got)
}

func TestFatigueName_定義があれば訳した表示名を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := query.FatigueName(world, rawschema.FatigueStageIdExhausted)

	assert.Equal(t, query.T(world, "Exhausted"), got)
}

func TestFatigueName_定義が無ければidをそのまま返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := query.FatigueName(world, rawschema.FatigueStageId("no_such_stage"))

	assert.Equal(t, "no_such_stage", got)
}

func TestWeatherName_天候種の訳した表示名を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := query.WeatherName(world, gc.WeatherClear)

	assert.Equal(t, query.T(world, "Clear"), got)
}

func TestTimeOfDayName_時間帯の訳した表示名を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := query.TimeOfDayName(world, gc.TimeDawn)

	assert.Equal(t, query.T(world, "Dawn"), got)
}

func TestSeasonName_季節の訳した表示名を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := query.SeasonName(world, gc.SeasonSpring)

	assert.Equal(t, query.T(world, "Spring"), got)
}

func TestShelterName_定義があれば訳した表示名を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := query.ShelterName(world, rawschema.Shelter("outdoor"))

	assert.Equal(t, query.T(world, "Outdoor"), got)
}

func TestShelterName_定義が無ければidをそのまま返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := query.ShelterName(world, rawschema.Shelter("no_such_shelter"))

	assert.Equal(t, "no_such_shelter", got)
}

func TestBodyPartName_部位の訳した表示名を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := query.BodyPartName(world, gc.BodyPartHead)

	assert.Equal(t, query.T(world, "Head"), got)
}
