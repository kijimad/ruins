package systems

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSoakPerTurn は濡れ方の表を固定する。1ターンに増える量は、降水量と解けて水になる割合に比例する
func TestSoakPerTurn(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		precipitation float64
		outdoorTemp   int
		want          int
	}{
		{"雷雨は30分で全身が濡れきる", 12, 10, 3333},
		{"雨は90分で全身が濡れきる", 4, 10, 1111},
		{"0℃の吹雪は2時間で全身が濡れきる", 3, 0, 833},
		{"0℃の雪は4時間で全身が濡れきる", 1.5, 0, 416},
		{"-5℃の雪は半分だけしみて8時間", 1.5, -5, 208},
		{"-10℃の乾いた雪はしみない", 1.5, -10, 0},
		{"氷点下の雨は凍った粒としてしみない", 4, -30, 0},
		{"降らなければ濡れない", 0, 10, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, soakPerTurn(gc.WetnessMax, tt.precipitation, tt.outdoorTemp))
		})
	}
}

// TestLocalHumidity は立っている所の湿度を固定する。暖めた分だけ下がり、涼しい所は屋外のまま
func TestLocalHumidity(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                   string
		outdoorHumidity        float64
		outdoorTemp, localTemp int
		want                   float64
	}{
		{"屋外と同じ気温なら屋外の湿度", 0.4, 22, 22, 0.4},
		{"夏の屋内は涼しいので屋外の湿度のまま", 0.95, 22, 16, 0.95},
		{"10℃暖めると半分", 0.6, 0, 10, 0.3},
		{"冬の屋内は34℃暖めて大きく下がる", 0.6, -30, 4, 0.05683937124413993},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.InDelta(t, tt.want, localHumidity(tt.outdoorHumidity, tt.outdoorTemp, tt.localTemp), 1e-12)
		})
	}
}

// TestDryPerTurn は乾き方の表を固定する。表の屋外の気温と天候から立っている所の気温と湿度を出し、1ターンに乾く量を確かめる
func TestDryPerTurn(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		outdoorTemp     int
		outdoorHumidity float64
		localTemp       int
		want            int
	}{
		{"夏の屋外、晴れは約3時間", 22, 0.4, 22, 550},
		{"夏の屋外、曇りは約4時間半", 22, 0.6, 22, 366},
		{"夏の屋内、晴れは約4時間", 22, 0.4, 16, 400},
		{"夏の屋内、雨は約50時間", 22, 0.95, 16, 33},
		{"春の屋外、晴れは約13時間", 5, 0.4, 5, 125},
		{"雨の屋外は約80時間", 10, 0.95, 10, 20},
		{"冬の屋内は約10時間半", -30, 0.6, 4, 157},
		{"冬の屋内で火のそばは約1時間半", -30, 0.6, 27, 1112},
		{"冬の屋外で火のそばは凍って乾かない", -30, 0.6, -7, 0},
		{"雨の屋外で火のそばは雨とほぼ釣り合う", 10, 0.95, 33, 1109},
		{"0℃少し上の湿った所でも0に丸まらない", 1, 0.9, 1, 4},
		{"雷雨の日の屋内は湿度1のままで、火が無ければ乾かない", 22, 1.0, 16, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := localHumidity(tt.outdoorHumidity, tt.outdoorTemp, tt.localTemp)
			assert.Equal(t, tt.want, dryPerTurn(gc.WetnessMax, tt.localTemp, h))
		})
	}
}

func TestNextWetness(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                      string
		current, limit, gain, dry int
		immersion                 float64
		want                      int
	}{
		{"濡れる量と乾く量を足し引きする", 500, 1000, 100, 30, 0, 570},
		{"上限を超えない", 990, 1000, 100, 0, 0, 1000},
		{"0を下回らない", 10, 1000, 0, 30, 0, 0},
		{"浸かっていれば深さまで一気に濡れる", 0, 1000, 0, 0, 0.3, 300},
		{"深さより濡れていればそのまま", 800, 1000, 0, 30, 0.3, 770},
		{"乾かしても水の上では深さまで戻る", 0, 1000, 0, 20, 1, 1000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, nextWetness(tt.current, tt.limit, tt.gain, tt.dry, tt.immersion))
		})
	}
}

func TestWetnessSystem_地上の雨で濡れる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	query.EnsureSeamlessBand(world)
	query.GetWeather(world).Current = gc.WeatherRain
	query.GetGameTime(world).TotalTurns = 625
	// 外気温が凍る気温より上でないと、降る物は解けずに濡らさない
	require.Greater(t, query.OutdoorTemperatureAt(world, 5), wetnessFrozenTemp)

	require.NoError(t, (&WetnessSystem{}).Update(world))

	assert.Positive(t, world.Components.Wetness.Get(player).Current, "地上の屋根の無い所では雨で濡れる")
}

// TestWetnessSystem_防水で濡れる量が減る は、全身の防水が雨の降水量を減らすことを固定する。
// 乾く量は防水によらず同じなので、防水の有無で濡れの差は濡れる量の差になる
func TestWetnessSystem_防水で濡れる量が減る(t *testing.T) {
	t.Parallel()
	rain := testutil.InitTestWorld(t).Resources.WeatherDefs.Kinds[gc.WeatherRain].Precipitation
	var outdoorTemp int
	wetAfterRain := func(waterproof int) int {
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
		require.NoError(t, err)
		query.EnsureSeamlessBand(world)
		query.GetWeather(world).Current = gc.WeatherRain
		query.GetGameTime(world).TotalTurns = 625
		outdoorTemp = query.OutdoorTemperatureAt(world, 5)
		require.Positive(t, outdoorTemp, "解けた雨がそのまましみる気温にする")
		coat := world.ECS.NewEntity()
		world.Components.LocationEquipped.Add(coat, &gc.LocationEquipped{Owner: player})
		world.Components.Wearable.Add(coat, &gc.Wearable{EquipmentCategory: rawschema.EquipmentCategoryTORSO, WaterproofPercent: waterproof})

		require.NoError(t, (&WetnessSystem{}).Update(world))
		return world.Components.Wetness.Get(player).Current
	}

	bare := wetAfterRain(0)
	require.Positive(t, bare)
	assert.Equal(t, soakPerTurn(gc.WetnessMax, rain, outdoorTemp)-soakPerTurn(gc.WetnessMax, rain*float64(100-30)/100, outdoorTemp), bare-wetAfterRain(30))
	assert.Equal(t, 0, wetAfterRain(100), "全身で防水 100 なら雨で濡れない")
}

func TestWetnessSystem_屋根の下では降る物で濡れない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	at := plane.Coord[consts.Tile]{X: 5, Y: 5}
	player, err := lifecycle.SpawnPlayer(world, at, "ash")
	require.NoError(t, err)
	query.EnsureSeamlessBand(world)
	tile := world.ECS.NewEntity()
	world.Components.GridElement.Add(tile, &gc.GridElement{Coord: at})
	world.Components.TileEnvironment.Add(tile, &gc.TileEnvironment{Shelter: rawschema.Indoor})
	query.GetWeather(world).Current = gc.WeatherThunderstorm
	query.GetGameTime(world).TotalTurns = 625
	require.Greater(t, query.OutdoorTemperatureAt(world, 5), wetnessFrozenTemp)

	require.NoError(t, (&WetnessSystem{}).Update(world))

	assert.Equal(t, 0, world.Components.Wetness.Get(player).Current)
}

func TestWetnessSystem_乾いていく途中で段階が下がってもログを出さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	query.GetWeather(world).Current = gc.WeatherClear
	query.GetGameTime(world).TotalTurns = 625
	// 乾く気温でないと段階が下がらない
	require.Positive(t, dryPerTurn(gc.WetnessMax, query.OutdoorTemperatureAt(world, 5), 0.4))
	wetness := world.Components.Wetness.Get(player)
	// 濡れている段階の境目のすぐ上に置き、1ターン乾かして湿っている段階へ下げる
	wetness.Current = int(0.4*float64(wetness.Max)) + 1
	before := query.GetGameLog(world).Count()

	require.NoError(t, (&WetnessSystem{}).Update(world))

	assert.Equal(t, rawschema.WetnessStageIdDamp, wetness.Stage(world.Resources.NeedDefs).Level)
	assert.Equal(t, before, query.GetGameLog(world).Count(), "途中の下がり方ではログを出さない")
}

func TestWetnessSystem_地上の外では降る物で濡れない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	query.GetWeather(world).Current = gc.WeatherThunderstorm
	query.GetGameTime(world).TotalTurns = 625
	// 外気温が凍る気温より上でも、地上の外なので濡れないことを確かめる
	require.Greater(t, query.OutdoorTemperatureAt(world, 5), wetnessFrozenTemp)

	require.NoError(t, (&WetnessSystem{}).Update(world))

	assert.Equal(t, 0, world.Components.Wetness.Get(player).Current)
}

func TestWetnessSystem_深い水に入ると一気に濡れて段階のログが1回だけ出る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	at := plane.Coord[consts.Tile]{X: 5, Y: 5}
	player, err := lifecycle.SpawnPlayer(world, at, "ash")
	require.NoError(t, err)
	tile := world.ECS.NewEntity()
	world.Components.GridElement.Add(tile, &gc.GridElement{Coord: at})
	world.Components.TileEnvironment.Add(tile, &gc.TileEnvironment{Shelter: rawschema.Outdoor, Immersion: 1})
	before := query.GetGameLog(world).Count()

	require.NoError(t, (&WetnessSystem{}).Update(world))

	wetness := world.Components.Wetness.Get(player)
	assert.Equal(t, rawschema.WetnessStageIdSoaked, wetness.Stage(world.Resources.NeedDefs).Level)
	assert.Equal(t, before+1, query.GetGameLog(world).Count(), "乾いた状態から一気にずぶ濡れになっても、途中の段階のログは出さない")
}

func TestWetnessSystem_乾ききったときだけ乾いたログを出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	query.GetUserSettings(world).Language = "en"
	query.GetWeather(world).Current = gc.WeatherClear
	query.GetGameTime(world).TotalTurns = 625
	// 乾く気温でないと乾いた段階へ移らない
	require.Positive(t, dryPerTurn(gc.WetnessMax, query.OutdoorTemperatureAt(world, 5), 0.4))
	wetness := world.Components.Wetness.Get(player)
	wetness.Current = 1
	before := query.GetGameLog(world).Count()

	require.NoError(t, (&WetnessSystem{}).Update(world))

	assert.Equal(t, rawschema.WetnessStageIdDry, wetness.Stage(world.Resources.NeedDefs).Level)
	require.Equal(t, before+1, query.GetGameLog(world).Count(), "乾ききったときはログを1回出す")
	assert.Contains(t, query.GetGameLog(world).GetRecent(1)[0], "has dried off.")
}
