package raw

import (
	"testing"

	"github.com/kijimaD/ruins/internal/colors"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// makeWeatherRaws は天候と空腹・疲労の段階を持つ検証を通る raws を作り、mutate で崩す
func makeWeatherRaws(mutate func(*rawschema.Raws)) rawschema.Raws {
	seasons := func() []rawschema.WeatherSeasonWeight {
		return []rawschema.WeatherSeasonWeight{{Id: rawschema.Spring, Weight: 1}, {Id: rawschema.Summer, Weight: 1}, {Id: rawschema.Autumn, Weight: 1}, {Id: rawschema.Winter, Weight: 1}}
	}
	ids := []rawschema.WeatherId{rawschema.Clear, rawschema.Cloudy, rawschema.Rain, rawschema.Thunderstorm, rawschema.Snow, rawschema.Blizzard, rawschema.ColdSnap}
	weathers := make([]rawschema.Weather, 0, len(ids))
	for _, id := range ids {
		weathers = append(weathers, rawschema.Weather{Id: id, SpellMinutesMin: 100, SpellMinutesMax: 200, Seasons: seasons()})
	}
	raws := rawschema.Raws{
		Weathers: &weathers,
		HungerStages: &[]rawschema.HungerStage{
			{Id: rawschema.HungerStageIdSatiated, From: 0.9},
			{Id: rawschema.HungerStageIdNormal, From: 0.6},
			{Id: rawschema.HungerStageIdHungry, From: 0.3},
			{Id: rawschema.HungerStageIdStarving, From: 0},
		},
		FatigueStages: &[]rawschema.FatigueStage{
			{Id: rawschema.FatigueStageIdRested, From: 0},
			{Id: rawschema.FatigueStageIdNormal, From: 0.3},
			{Id: rawschema.FatigueStageIdTired, From: 0.5},
			{Id: rawschema.FatigueStageIdExhausted, From: 0.8},
		},
		FreshnessStages: &[]rawschema.FreshnessStage{
			{Id: rawschema.Fresh, From: 0},
			{Id: rawschema.Stale, From: 1},
			{Id: rawschema.Rotten, From: 2},
		},
	}
	mutate(&raws)
	return raws
}

func TestValidateWeathersAndNeedStages(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		mutate  func(*rawschema.Raws)
		wantErr error
	}{
		{
			name:   "enum の全値を持てば通る",
			mutate: func(*rawschema.Raws) {},
		},
		{
			name: "スペルの下限が上限を超える",
			mutate: func(r *rawschema.Raws) {
				(*r.Weathers)[0].SpellMinutesMin = 300
			},
			wantErr: errSpellMinutesReversed,
		},
		{
			name: "空腹の段階に割合0が無い",
			mutate: func(r *rawschema.Raws) {
				(*r.HungerStages)[3].From = 0.1
			},
			wantErr: errNeedStageNoZero,
		},
		{
			name: "疲労の段階に割合0が無い",
			mutate: func(r *rawschema.Raws) {
				(*r.FatigueStages)[0].From = 0.1
			},
			wantErr: errNeedStageNoZero,
		},
		{
			name: "鮮度の段階に0から始まるものが無い",
			mutate: func(r *rawschema.Raws) {
				(*r.FreshnessStages)[0].From = 1
			},
			wantErr: errNeedStageNoZero,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			raws := makeWeatherRaws(tt.mutate)
			err := validateWeathers(raws)
			if err == nil {
				err = validateNeedStages(raws)
			}
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestNewWeatherDefs_実データ(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	defs := NewWeatherDefs(raws)

	got := map[gc.WeatherKind]gc.WeatherDef{}
	for k := range gc.NumWeatherKind {
		got[gc.WeatherKind(k)] = defs.Kinds[gc.WeatherKind(k)]
	}
	assert.Equal(t, map[gc.WeatherKind]gc.WeatherDef{
		gc.WeatherClear:        {Name: "Clear", Effect: gc.WeatherEffect{TempModifier: 2, VisionDelta: 0}, Severity: 0, SpellTurnsMin: 2250 * consts.TurnsPerMinute, SpellTurnsMax: 4500 * consts.TurnsPerMinute, SeasonWeights: [gc.NumSeason]float64{1.4, 1.8, 1.1, 0.6}, Humidity: 0.4, WindSpeed: 2},
		gc.WeatherCloudy:       {Name: "Cloudy", Effect: gc.WeatherEffect{TempModifier: 0, VisionDelta: 0}, Severity: 0, SpellTurnsMin: 1500 * consts.TurnsPerMinute, SpellTurnsMax: 3000 * consts.TurnsPerMinute, SeasonWeights: [gc.NumSeason]float64{1.2, 1.0, 1.2, 0.9}, Humidity: 0.6, WindSpeed: 2},
		gc.WeatherRain:         {Name: "Rain", Effect: gc.WeatherEffect{TempModifier: -2, VisionDelta: -6}, Severity: 0, SpellTurnsMin: 750 * consts.TurnsPerMinute, SpellTurnsMax: 2250 * consts.TurnsPerMinute, SeasonWeights: [gc.NumSeason]float64{0.9, 1.1, 0.8, 0.2}, Fall: gc.WeatherFall{Shape: rawschema.Streak, Count: 70, Speed: 9, Drift: 1.5, Veil: 0}, Humidity: 0.95, Precipitation: 4, WindSpeed: 6},
		gc.WeatherThunderstorm: {Name: "Thunderstorm", Effect: gc.WeatherEffect{TempModifier: -4, VisionDelta: -14}, Severity: 0, SpellTurnsMin: 300 * consts.TurnsPerMinute, SpellTurnsMax: 900 * consts.TurnsPerMinute, SeasonWeights: [gc.NumSeason]float64{0.3, 0.6, 0.3, 0.0}, Fall: gc.WeatherFall{Shape: rawschema.Streak, Count: 70, Speed: 14, Drift: 4, Veil: 0}, Flash: gc.WeatherFlash{Interval: 360, Strength: 0.6}, Humidity: 1.0, Precipitation: 12, WindSpeed: 10},
		gc.WeatherSnow:         {Name: "Snow", Effect: gc.WeatherEffect{TempModifier: -3, VisionDelta: -10}, Severity: 1, SpellTurnsMin: 1200 * consts.TurnsPerMinute, SpellTurnsMax: 2250 * consts.TurnsPerMinute, SeasonWeights: [gc.NumSeason]float64{3.0, 2.0, 3.5, 3.5}, Fall: gc.WeatherFall{Shape: rawschema.Flake, Count: 90, Speed: 1.2, Drift: 0.4, Veil: 0}, Humidity: 0.85, Precipitation: 1.5, WindSpeed: 4},
		gc.WeatherBlizzard:     {Name: "Blizzard", Effect: gc.WeatherEffect{TempModifier: -8, VisionDelta: -28}, Severity: 2, SpellTurnsMin: 450 * consts.TurnsPerMinute, SpellTurnsMax: 900 * consts.TurnsPerMinute, SeasonWeights: [gc.NumSeason]float64{0.3, 0.1, 0.5, 2.4}, Fall: gc.WeatherFall{Shape: rawschema.Flake, Count: 220, Speed: 3.5, Drift: 5, Veil: 0.25}, Humidity: 0.9, Precipitation: 3, WindSpeed: 14},
		gc.WeatherColdSnap:     {Name: "Cold snap", Effect: gc.WeatherEffect{TempModifier: -15, VisionDelta: 0}, Severity: 2, SpellTurnsMin: 1500 * consts.TurnsPerMinute, SpellTurnsMax: 3000 * consts.TurnsPerMinute, SeasonWeights: [gc.NumSeason]float64{0.1, 0.0, 0.2, 1.6}, Humidity: 0.3, WindSpeed: 0},
	}, got)
}

func TestNewNeedDefs_実データ(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	defs := NewNeedDefs(raws)

	assert.Equal(t, gc.NeedDefs{
		Hunger: []gc.HungerStage{
			{Level: rawschema.HungerStageIdSatiated, Name: "Full", From: 0.95, ReachedLog: "%s is now full.", Badge: new(colors.Green4)},
			{Level: rawschema.HungerStageIdNormal, Name: "Normal", From: 0.66},
			{Level: rawschema.HungerStageIdHungry, Name: "Hungry", From: 0.33, Condition: gc.SeverityMinor, Badge: new(colors.Amber3)},
			{Level: rawschema.HungerStageIdStarving, Name: "Starving", From: 0, Condition: gc.SeverityMedium, WakesSleeper: true, Badge: new(colors.Red3)},
		},
		Fatigue: []gc.FatigueStage{
			{Level: rawschema.FatigueStageIdRested, Name: "Rested", From: 0},
			{Level: rawschema.FatigueStageIdNormal, Name: "Normal", From: 0.3, CanSleep: true},
			{Level: rawschema.FatigueStageIdTired, Name: "Tired", From: 0.5, Condition: gc.SeverityMinor, CanSleep: true, Badge: new(colors.Amber3)},
			{Level: rawschema.FatigueStageIdExhausted, Name: "Exhausted", From: 0.8, Condition: gc.SeverityMedium, CanSleep: true, Badge: new(colors.Red3)},
		},
		Freshness: []gc.FreshnessDef{
			{Level: rawschema.Fresh, From: 0, Name: "Fresh", NutritionPercent: 100, EatLog: "%s ate fresh %s."},
			{Level: rawschema.Stale, From: 1, Name: "Stale", NutritionPercent: 50, EatLog: "%s ate old %s.", Marker: true},
			{Level: rawschema.Rotten, From: 2, Name: "Rotten", NutritionPercent: 30, EatLog: "%s ate spoiled %s.", Marker: true, IllnessChancePercent: 25},
		},
		Wetness: []gc.WetnessStage{
			{Level: rawschema.WetnessStageIdDry, Name: "Dry", From: 0, Dry: true, ReachedLog: "%s has dried off."},
			{Level: rawschema.WetnessStageIdDamp, Name: "Damp", From: 0, ReachedLog: "%s is getting damp.", Badge: new(colors.Blue5)},
			{Level: rawschema.WetnessStageIdWet, Name: "Wet", From: 0.4, ReachedLog: "%s is wet.", Badge: new(colors.Blue4)},
			{Level: rawschema.WetnessStageIdSoaked, Name: "Soaked", From: 0.75, ReachedLog: "%s is soaked to the skin.", Badge: new(colors.Blue3)},
		},
	}, defs)
}

func TestNewCalendarDefs_実データ(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	assert.Equal(t, gc.CalendarDefs{
		TimesOfDay: [gc.NumTimeOfDay]gc.TimeOfDayDef{
			gc.TimeDawn:     {Name: "Dawn", TempModifier: 0, Daylight: 0.15, AmbientColor: colors.Float3(colors.Peach5)},
			gc.TimeMorning:  {Name: "Morning", TempModifier: 5, Daylight: 0.72, AmbientColor: colors.Float3(colors.Yellow5)},
			gc.TimeDay:      {Name: "Noon", TempModifier: 10, Daylight: 0.95, AmbientColor: colors.Float3(colors.White)},
			gc.TimeEvening:  {Name: "Evening", TempModifier: 5, Daylight: 0.4, AmbientColor: colors.Float3(colors.Orange5)},
			gc.TimeNight:    {Name: "Night", TempModifier: -5, Daylight: 0.04, AmbientColor: colors.Float3(colors.Indigo4)},
			gc.TimeMidnight: {Name: "Midnight", TempModifier: -10, Daylight: 0.03, AmbientColor: colors.Float3(colors.Indigo3)},
		},
		Seasons: [gc.NumSeason]gc.SeasonDef{
			gc.SeasonSpring: {Name: "Spring", Temp: 5},
			gc.SeasonSummer: {Name: "Summer", Temp: 22},
			gc.SeasonAutumn: {Name: "Autumn", Temp: 0},
			gc.SeasonWinter: {Name: "Winter", Temp: -30},
		},
	}, NewCalendarDefs(raws))
}

func TestNewMaterialDefs_実データ(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	defs, err := NewMaterialDefs(raws)
	require.NoError(t, err)
	disassembly := func(item string, per consts.Milligram) *gc.MaterialDisassembly {
		return &gc.MaterialDisassembly{Item: item, PerWeight: per}
	}
	assert.Equal(t, gc.MaterialDefs{
		"wood":    {Name: "Wood", HeatPerKg: 200, Disassembly: disassembly("branch", 300*consts.MilligramPerGram)},
		"paper":   {Name: "Paper", HeatPerKg: 300},
		"cloth":   {Name: "Cloth", HeatPerKg: 160, Disassembly: disassembly("rag", 100*consts.MilligramPerGram)},
		"leather": {Name: "Leather", HeatPerKg: 120, Disassembly: disassembly("leather_scrap", 200*consts.MilligramPerGram)},
		"plant":   {Name: "Plant fiber", HeatPerKg: 120},
		"food":    {Name: "Food", HeatPerKg: 60},
		"bone":    {Name: "Bone", HeatPerKg: 40, Disassembly: disassembly("ancient_bone", 200*consts.MilligramPerGram)},
		"oil":     {Name: "Oil", HeatPerKg: 1000},
		"coal":    {Name: "Coal", HeatPerKg: 800},
		"plastic": {Name: "Plastic", HeatPerKg: 240},
		"metal":   {Name: "Metal", HeatPerKg: 0, Disassembly: disassembly("scrap_iron", consts.MilligramPerKg)},
		"stone":   {Name: "Stone", HeatPerKg: 0, Disassembly: disassembly("stone", consts.MilligramPerKg)},
		"glass":   {Name: "Glass", HeatPerKg: 0},
		"crystal": {Name: "Crystal", HeatPerKg: 0, Disassembly: disassembly("crystal_powder", 100*consts.MilligramPerGram)},
		"ceramic": {Name: "Ceramic", HeatPerKg: 0},
		"liquid":  {Name: "Liquid", HeatPerKg: 0},
	}, defs)
}

func TestNewSkillDefs_道具の分類が伸ばすスキルの実データ(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	defs, err := NewSkillDefs(raws)
	require.NoError(t, err)
	assert.Equal(t, map[rawschema.ToolCategoryId]rawschema.SkillId{
		"prying":    "mechanic",
		"precision": "mechanic",
		"cutting":   "mechanic",
	}, defs.ToolSkills)
}

func TestNewTileEnvDefs_実データ(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	assert.Equal(t, gc.TileEnvDefs{
		Shelters: map[rawschema.Shelter]gc.ShelterDef{
			rawschema.Outdoor: {Name: "Outdoor", AnchorTemp: 10, InfluencePercent: 100, DaylightPercent: 100, WindPercent: 100},
			rawschema.Partial: {Name: "Semi-outdoor", AnchorTemp: 12, InfluencePercent: 60, Covered: true, DaylightPercent: 60, WindPercent: 50},
			rawschema.Indoor:  {Name: "Indoor", AnchorTemp: 15, InfluencePercent: 25, Covered: true, DaylightPercent: 25},
		},
		Water:   map[rawschema.WaterExposure]int{rawschema.Nearby: -5, rawschema.Submerged: -10},
		Foliage: map[rawschema.FoliageId]int{"grass": -1, "forest": -3},
	}, NewTileEnvDefs(raws))
}

func TestValidateWetnessStages(t *testing.T) {
	t.Parallel()
	dry := rawschema.WetnessStage{Id: rawschema.WetnessStageIdDry, Dry: new(true)}
	damp := rawschema.WetnessStage{Id: rawschema.WetnessStageIdDamp, From: 0}
	wet := rawschema.WetnessStage{Id: rawschema.WetnessStageIdWet, From: 0.4}
	tests := []struct {
		name    string
		stages  []rawschema.WetnessStage
		wantErr error
	}{
		{"乾いた段階が1つで、濡れた段階に from 0 があれば通る", []rawschema.WetnessStage{dry, damp, wet}, nil},
		{"表が無ければ見ない", nil, nil},
		{"乾いた段階が無いと落とす", []rawschema.WetnessStage{damp, wet}, errWetnessDryCount},
		{"乾いた段階が2つあると落とす", []rawschema.WetnessStage{dry, dry, damp}, errWetnessDryCount},
		{"乾いた段階を除いて from 0 が無いと落とす", []rawschema.WetnessStage{dry, wet}, errNeedStageNoZero},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateWetnessStages(tt.stages)
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}
