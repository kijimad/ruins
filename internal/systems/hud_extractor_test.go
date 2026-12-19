package systems

import (
	"testing"

	"github.com/kijimaD/ruins/internal/colors"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/gamelog"
	mapplanner "github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/widgets/hud"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestExtractMacroMapData_帯なしはHasBandを偽にする は、オーバーワールド外では帯が無く HasBand が
// 偽になり、パネル寸法だけが設定されることを固定する。ウィジェットはこれを見て地図を描かない。
func TestExtractMacroMapData_帯なしはHasBandを偽にする(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Resources.SetScreenDimensions(800, 600)

	data := extractMacroMapData(world)

	assert.False(t, data.HasBand, "SeamlessBand が無ければ帯なし")
	assert.Empty(t, data.View.Cells, "帯が無ければセルは空")
	assert.Equal(t, consts.MacroMapWidth, data.Config.Width, "パネル幅は設定される")
	assert.Equal(t, consts.MacroMapHeight, data.Config.Height, "パネル高さは設定される")
	assert.Equal(t, consts.MacroMapMinGlyphPx, data.Config.MinGlyphPx, "glyph 閾値は設定される")
	assert.Equal(t, 800, data.Screen.Width, "画面幅を持つ")
}

// TestExtractMacroMapData_オーバーワールドは近傍をフォグ付きで開く は、オーバーワールドにいると
// プレイヤー中心の近傍窓が組まれ、探索済みチャンクだけが開放され未探索は伏せられることを固定する。
func TestExtractMacroMapData_オーバーワールドは近傍をフォグ付きで開く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Resources.SetScreenDimensions(800, 600)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 1), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world)) // プレイヤーとキューブをスポーンする

	// 探索フォグを1タイルぶん開ける。VisionSystem が書くのと同じ ExploredTiles を直接埋める。
	// Start 直後は未探索なので、そのままだと全チャンクがフォグで伏せられる
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	pg := world.Components.GridElement.Get(player)
	query.GetCurrentStageField(world).ExploredTiles[gc.GridElement{Coord: pg.Coord}] = true

	data := extractMacroMapData(world)

	assert.True(t, data.HasBand, "オーバーワールドでは帯がある")
	require.NotEmpty(t, data.View.Cells, "窓のセルが並ぶ")
	// セルは等倍の10pxなので、150pxのパネルに15行が収まる
	assert.Len(t, data.View.Cells, 15, "プレイヤー中心にパネルに収まるだけの行を見せる")

	var discovered, hidden int
	for _, row := range data.View.Cells {
		for _, cell := range row {
			if cell.Discovered {
				discovered++
			} else {
				hidden++
			}
		}
	}
	assert.Positive(t, discovered, "プレイヤー周辺は開放される")
	assert.Positive(t, hidden, "未探索の近傍はフォグで伏せる")
}

func TestExtractGameInfo(t *testing.T) {
	t.Parallel()

	t.Run("プレイヤー情報とフロア番号を反映する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t, testutil.WithCurrentStage(gc.NewDungeonStage("test", 3)))
		world.Resources.SetScreenDimensions(800, 600)

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.HP.Add(player, &gc.HP{Current: 30, Max: 50})
		world.Components.Abilities.Add(player, &gc.Abilities{})
		load := world.ECS.NewEntity()
		world.Components.Weight.Add(load, &gc.Weight{Milligram: 1000})
		world.Components.LocationInBackpack.Add(load, &gc.LocationInBackpack{Owner: player})

		info := extractGameInfo(world, hud.DefaultMessageAreaConfig.Height())

		assert.Equal(t, 3, info.FloorNumber)
		assert.Equal(t, 30, info.PlayerHP)
		assert.Equal(t, 50, info.PlayerMaxHP)
		assert.Equal(t, consts.Milligram(1000), info.PlayerWeight)
		assert.Equal(t, consts.MustParseWeight("10 kg"), info.PlayerMaxWeight, "能力値が0なら運べる重さは基本の10kg")
		assert.Equal(t, 800, info.ScreenDimensions.Width)
		assert.Equal(t, 600, info.ScreenDimensions.Height)

		config := hud.DefaultMessageAreaConfig
		expectedHeight := config.Height()
		assert.Equal(t, expectedHeight, info.MessageAreaHeight)
	})

	t.Run("プレイヤー不在時はゼロ値になる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		info := extractGameInfo(world, hud.DefaultMessageAreaConfig.Height())

		assert.Equal(t, 0, info.PlayerHP)
		assert.Equal(t, 0, info.PlayerMaxHP)
		assert.Equal(t, consts.Milligram(0), info.PlayerWeight)
		assert.Equal(t, consts.Milligram(0), info.PlayerMaxWeight)
	})
}

func TestExtractHandSlotsData(t *testing.T) {
	t.Parallel()

	t.Run("武器未装備なら空スロットを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.FactionAlly.Add(player, &gc.FactionAlly{})

		query.GetHandSelection(world).Slot = gc.SlotHand1

		data := extractHandSlotsData(world)

		require.Len(t, data.Slots, 5)
		for _, slot := range data.Slots {
			assert.Empty(t, slot.WeaponName)
			assert.Empty(t, slot.SpriteSheet)
			assert.Empty(t, slot.SpriteName)
		}
		assert.Equal(t, gc.SlotHand1, data.SelectedSlot)
	})

	t.Run("装備した武器のスロットに情報を反映する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.FactionAlly.Add(player, &gc.FactionAlly{})

		weapon := world.ECS.NewEntity()
		world.Components.Melee.Add(weapon, &gc.Melee{})
		world.Components.Name.Add(weapon, &gc.Name{Name: "レイピア"})
		world.Components.SpriteRender.Add(weapon, &gc.SpriteRender{SpriteSheetName: "weapons", SpriteKey: "rapier"})
		world.Components.LocationEquipped.Add(weapon, &gc.LocationEquipped{Owner: player, EquipmentSlot: gc.SlotHand1})

		query.GetHandSelection(world).Slot = gc.SlotHand3

		data := extractHandSlotsData(world)

		require.Len(t, data.Slots, 5)
		assert.Equal(t, "レイピア", data.Slots[0].WeaponName)
		assert.Equal(t, "weapons", data.Slots[0].SpriteSheet)
		assert.Equal(t, "rapier", data.Slots[0].SpriteName)
		for i := 1; i < 5; i++ {
			assert.Empty(t, data.Slots[i].WeaponName, "他のスロットは空のまま")
		}
		assert.Equal(t, gc.SlotHand3, data.SelectedSlot, "選択中の手持ち欄をそのまま渡す")
		assert.False(t, data.Slots[0].HasCharge, "残量を持たない武器はゲージを描かない")
	})

	t.Run("残量を持つ灯りは残量の割合を渡す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.FactionAlly.Add(player, &gc.FactionAlly{})

		torch := world.ECS.NewEntity()
		world.Components.Melee.Add(torch, &gc.Melee{})
		world.Components.Name.Add(torch, &gc.Name{Name: "松明"})
		world.Components.Charge.Add(torch, &gc.Charge{Max: 600, Current: 300})
		world.Components.LocationEquipped.Add(torch, &gc.LocationEquipped{Owner: player, EquipmentSlot: gc.SlotHand2})

		data := extractHandSlotsData(world)

		assert.True(t, data.Slots[1].HasCharge)
		assert.InDelta(t, 0.5, data.Slots[1].ChargeRatio, 1e-9)
	})
}

func TestExtractStatusBadgesData(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		hunger     gc.Hunger
		wantBadges int
	}{
		{
			name:       "普通状態ではバッジが付かない",
			hunger:     gc.Hunger{Current: 400, Max: 500},
			wantBadges: 0,
		},
		{
			name:       "空腹状態ではバッジが付く",
			hunger:     gc.Hunger{Current: 100, Max: 500},
			wantBadges: 1,
		},
		{
			name:       "飢餓状態ではバッジが付く",
			hunger:     gc.Hunger{Current: 10, Max: 500},
			wantBadges: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			query.GetUserSettings(world).Language = "en"
			world.Resources.SetScreenDimensions(640, 480)

			player := world.ECS.NewEntity()
			world.Components.Player.Add(player, &gc.Player{})
			hunger := tt.hunger
			world.Components.Hunger.Add(player, &hunger)

			data := extractStatusBadgesData(world, hud.DefaultMessageAreaConfig.Height())

			require.Len(t, data.Badges, tt.wantBadges)
			if tt.wantBadges > 0 {
				assert.Equal(t, query.HungerName(world, hunger.GetLevel(world.Resources.NeedDefs)), data.Badges[0].Text)
				stage, _ := world.Resources.NeedDefs.HungerStageOf(hunger.GetLevel(world.Resources.NeedDefs))
				assert.Equal(t, *stage.Badge, data.Badges[0].Color)
			}
			assert.Equal(t, 640, data.ScreenDimensions.Width)
			assert.Equal(t, 480, data.ScreenDimensions.Height)
		})
	}
}

func TestExtractStatusBadgesData_不調バッジ(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	query.GetUserSettings(world).Language = "en"
	world.Resources.SetScreenDimensions(640, 480)
	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	hs := &gc.HealthStatus{}
	hs.Parts[gc.BodyPartArms].SetCondition(gc.HealthCondition{Type: gc.ConditionType("fracture"), Timer: 60, Severity: gc.TimerToSeverity(60)})
	hs.Parts[gc.BodyPartWholeBody].SetCondition(gc.HealthCondition{Type: gc.ConditionType("hypothermia"), Timer: 60, Severity: gc.TimerToSeverity(60)})
	world.Components.HealthStatus.Add(player, hs)

	data := extractStatusBadgesData(world, hud.DefaultMessageAreaConfig.Height())

	// 骨折は不調バッジ、低体温は体温バッジ。低体温を不調バッジに二重で出さないので合計2つ
	texts := make([]string, 0, len(data.Badges))
	for _, b := range data.Badges {
		texts = append(texts, b.Text)
	}
	require.Len(t, data.Badges, 2, "低体温は体温バッジの1つだけで二重に出さない")
	assert.Contains(t, texts, "Fracture Medium", "骨折がバッジに出る")
	assert.Contains(t, texts, "Hypothermia Medium", "低体温は体温バッジで出る")
}

func TestExtractStatusBadgesData_同じ種類の不調を1つにまとめて現在言語で出す(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	query.GetUserSettings(world).Language = "ja"
	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	world.Components.Hunger.Add(player, &gc.Hunger{Current: 100, Max: 500})
	hs := &gc.HealthStatus{}
	hs.Parts[gc.BodyPartArms].SetCondition(gc.HealthCondition{Type: gc.ConditionType("fracture"), Timer: 60, Severity: gc.TimerToSeverity(60)})
	hs.Parts[gc.BodyPartLegs].SetCondition(gc.HealthCondition{Type: gc.ConditionType("fracture"), Timer: 90, Severity: gc.TimerToSeverity(90)})
	hs.Parts[gc.BodyPartFeet].SetCondition(gc.HealthCondition{Type: gc.ConditionType("fracture"), Timer: 60, Severity: gc.TimerToSeverity(60)})
	hs.Parts[gc.BodyPartHead].SetCondition(gc.HealthCondition{Type: gc.ConditionType("laceration"), Timer: 30, Severity: gc.TimerToSeverity(30)})
	hs.Parts[gc.BodyPartWholeBody].SetCondition(gc.HealthCondition{Type: gc.ConditionType("hypothermia"), Timer: 60, Severity: gc.TimerToSeverity(60)})
	world.Components.HealthStatus.Add(player, hs)

	data := extractStatusBadgesData(world, hud.DefaultMessageAreaConfig.Height())

	texts := make([]string, 0, len(data.Badges))
	for _, b := range data.Badges {
		texts = append(texts, b.Text)
	}
	assert.Equal(t, []string{"飢餓", "低体温 中", "切り傷 軽", "骨折 重 ×3"}, texts)
}

func TestExtractMessageData_メッセージ履歴と画面情報を反映する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Resources.SetScreenDimensions(1024, 768)

	store := gamelog.NewSafeSlice(10)
	store.Push("メッセージ1")
	store.Push("メッセージ2")

	data := extractMessageData(world, store)

	assert.Equal(t, []string{"メッセージ1", "メッセージ2"}, data.Messages)
	assert.Equal(t, 1024, data.ScreenDimensions.Width)
	assert.Equal(t, 768, data.ScreenDimensions.Height)
	assert.Equal(t, hud.DefaultMessageAreaConfig, data.Config)
}

func TestExtractDebugOverlay(t *testing.T) {
	t.Parallel()

	t.Run("無効時はEnabledがfalseになる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		world.Resources.Config.ShowAIDebug = false

		data := extractDebugOverlay(world)

		assert.False(t, data.Enabled)
		assert.Empty(t, data.AIStates)
		assert.Empty(t, data.VisionRanges)
		assert.Empty(t, data.HPDisplays)
	})

	t.Run("有効時はAI状態と視界範囲とHP表示を反映する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		world.Resources.Config.ShowAIDebug = true
		world.Resources.SetScreenDimensions(800, 600)

		camera := world.ECS.NewEntity()
		world.Components.Camera.Add(camera, &gc.Camera{Scale: 1.0, Pitch: gc.CameraDefaultPitch, Dist: gc.CameraDefaultDist})
		world.Components.GridElement.Add(camera, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}})

		soloAI := world.ECS.NewEntity()
		world.Components.GridElement.Add(soloAI, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 2, Y: 0}})
		world.Components.SoloAI.Add(soloAI, &gc.SoloAI{SubState: gc.AIStateChasing, ViewDistance: 5})

		enemy := world.ECS.NewEntity()
		world.Components.GridElement.Add(enemy, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 0}})
		world.Components.HP.Add(enemy, &gc.HP{Current: 3, Max: 10})
		world.Components.Name.Add(enemy, &gc.Name{Name: "敵"})

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}})
		world.Components.HP.Add(player, &gc.HP{Current: 40, Max: 40})

		data := extractDebugOverlay(world)

		require.True(t, data.Enabled)
		require.Len(t, data.AIStates, 1)
		assert.Equal(t, "CHASING", data.AIStates[0].StateText)

		// 視界円の半径は、足元から ViewDistance タイルだけ離れた位置までの画面上の距離になる。
		// 透視投影なので、タイル数にタイルサイズを掛けた一定値にはならず既定カメラの見え方で決まる
		require.Len(t, data.VisionRanges, 1)
		assert.InDelta(t, 189.46, data.VisionRanges[0].ScaledRadius, 0.01)

		// プレイヤーはHP表示対象から除外され、敵のみ残る
		require.Len(t, data.HPDisplays, 1)
		assert.Equal(t, 3, data.HPDisplays[0].CurrentHP)
		assert.Equal(t, 10, data.HPDisplays[0].MaxHP)
		assert.Equal(t, "敵", data.HPDisplays[0].EntityName)
	})
}

func TestExtractHUDData_全カテゴリのデータを集約する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Resources.SetScreenDimensions(800, 600)

	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	world.Components.FactionAlly.Add(player, &gc.FactionAlly{})
	world.Components.HP.Add(player, &gc.HP{Current: 10, Max: 10})
	world.Components.Abilities.Add(player, &gc.Abilities{})
	world.Components.Wallet.Add(player, &gc.Wallet{Currency: 500})
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}})

	data := ExtractHUDData(world)

	assert.Equal(t, 10, data.GameInfo.PlayerHP)
	assert.Equal(t, consts.Currency(500), data.GameInfo.Currency)
	require.Len(t, data.HandSlotsData.Slots, 5)
	assert.Equal(t, 800, data.MacroMap.Screen.Width)
}

// newColdPlayer は基本気温0度のダンジョンに体が冷えた低体温状態のプレイヤーを作る。
// 矢印の向きは環境から導出されるので、この時点では冷える向きになる
func newColdPlayer(t *testing.T) (w.World, ecs.Entity) {
	t.Helper()
	world := testutil.InitTestWorld(t)
	query.GetDungeon(world).CurrentStage = gc.NewDungeonStage("dead_forest", 1)
	e, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	hs := world.Components.HealthStatus.Get(e)
	hs.BodyTempOffset = -3.0
	hs.Parts[gc.BodyPartWholeBody].UpdateConditionTimer(gc.ConditionType("hypothermia"), 40)
	return world, e
}

func TestExtractGameInfo_体温ゲージの割合を返す(t *testing.T) {
	t.Parallel()
	world, _ := newColdPlayer(t)

	info := extractGameInfo(world, hud.DefaultMessageAreaConfig.Height())

	require.True(t, info.BodyTempVisible)
	assert.InDelta(t, 0.4, info.BodyTempRatio, 1e-9, "オフセット-3はクランプ幅-5..0の 0.4 に写る")
}

func TestExtractGameInfo_異常な体温オフセットでも割合を0から1に収める(t *testing.T) {
	t.Parallel()
	world, e := newColdPlayer(t)

	// セーブの編集などでクランプ幅の外の値が入っても、ゲージ描画が枠外へ出ない
	world.Components.HealthStatus.Get(e).BodyTempOffset = -100
	assert.InDelta(t, 0.0, extractGameInfo(world, hud.DefaultMessageAreaConfig.Height()).BodyTempRatio, 1e-9)

	world.Components.HealthStatus.Get(e).BodyTempOffset = 100
	assert.InDelta(t, 1.0, extractGameInfo(world, hud.DefaultMessageAreaConfig.Height()).BodyTempRatio, 1e-9)
}

func TestTemperatureArrow_冷えると青の下向き(t *testing.T) {
	t.Parallel()
	world, e := newColdPlayer(t)
	grid := world.Components.GridElement.Get(e)
	temp, err := query.AmbientTemperatureAt(world, grid.X, grid.Y)
	require.NoError(t, err)

	arrow := temperatureArrow(world, e, temp, query.TileEnvironmentAt(world, grid.X, grid.Y))
	require.True(t, arrow.Visible, "体温状態があれば矢印を出す")
	assert.Equal(t, hud.TempDirectionDown, arrow.Direction, "冷えるので下向き")
	assert.Greater(t, arrow.Color.B, arrow.Color.R, "冷える向きは青が強い")
}

func TestTemperatureArrow_熱源のそばでは赤の上向き(t *testing.T) {
	t.Parallel()
	world, e := newColdPlayer(t)

	// 環境の冷えを上回る暖かさになるよう焚き火を2つ隣接させる
	hearth1, err := lifecycle.SpawnProp(world, "hearth", 6, 5)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(hearth1).Amount = 60
	world.Components.Switch.Get(hearth1).On = true
	hearth2, err := lifecycle.SpawnProp(world, "hearth", 4, 5)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(hearth2).Amount = 60
	world.Components.Switch.Get(hearth2).On = true
	grid := world.Components.GridElement.Get(e)
	temp, err := query.AmbientTemperatureAt(world, grid.X, grid.Y)
	require.NoError(t, err)

	arrow := temperatureArrow(world, e, temp, query.TileEnvironmentAt(world, grid.X, grid.Y))
	require.True(t, arrow.Visible)
	assert.Equal(t, hud.TempDirectionUp, arrow.Direction, "温まるので上向き")
	assert.Greater(t, arrow.Color.R, arrow.Color.B, "温まる向きは赤が強い")
}

func TestTemperatureArrow_体温が変わらなければ出さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	e := world.ECS.NewEntity()
	world.Components.Player.Add(e, &gc.Player{})
	world.Components.HealthStatus.Add(e, &gc.HealthStatus{})

	assert.Equal(t, hud.TemperatureArrow{}, temperatureArrow(world, e, 20, gc.TileEnvironment{Shelter: rawschema.Outdoor}))
}

// TestTemperatureArrow_吹きさらしの風で下を向く は、風の無い天候では冷えない気温でも、
// 地上の吹きさらしで風が強いと矢印が下を向くことを固定する。裸で 13℃ は快適の下限 12℃ を上回る
func TestTemperatureArrow_吹きさらしの風で下を向く(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		weather gc.WeatherKind
		want    hud.TemperatureArrow
	}{
		{"曇りはそよ風なので冷えない", gc.WeatherCloudy, hud.TemperatureArrow{}},
		{"雷雨の風で 4℃ 冷えて下を向く", gc.WeatherThunderstorm, hud.TemperatureArrow{Visible: true, Direction: hud.TempDirectionDown, Color: temperatureDirectionColor(hud.TempDirectionDown, calcBodyTempRate(13-4))}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			query.EnsureSeamlessBand(world)
			query.GetWeather(world).Current = tt.weather
			e := world.ECS.NewEntity()
			world.Components.Player.Add(e, &gc.Player{})
			world.Components.HealthStatus.Add(e, &gc.HealthStatus{})
			world.Components.GridElement.Add(e, &gc.GridElement{})

			assert.Equal(t, tt.want, temperatureArrow(world, e, 13, gc.TileEnvironment{Shelter: rawschema.Outdoor}))
		})
	}
}

func TestTemperatureArrow_状態が無くても寒い環境なら早期警告を出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetDungeon(world).CurrentStage = gc.NewDungeonStage("dead_forest", 1)
	e, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	temp, err := query.AmbientTemperatureAt(world, 5, 5)
	require.NoError(t, err)

	arrow := temperatureArrow(world, e, temp, query.TileEnvironmentAt(world, 5, 5))
	require.True(t, arrow.Visible, "環境が冷やす向きなら状態の確定前から矢印を出す")
	assert.Equal(t, hud.TempDirectionDown, arrow.Direction, "冷える向き")
}

func TestTemperatureDirectionColor_変化が速いほど濃くなる(t *testing.T) {
	t.Parallel()
	slow := temperatureDirectionColor(hud.TempDirectionUp, 0.03)
	fast := temperatureDirectionColor(hud.TempDirectionUp, 0.12)
	assert.Greater(t, slow.G, fast.G, "温まる向きは速いほど濃い赤になる")

	slowCool := temperatureDirectionColor(hud.TempDirectionDown, -0.03)
	fastCool := temperatureDirectionColor(hud.TempDirectionDown, -0.12)
	assert.Greater(t, slowCool.R, fastCool.R, "冷える向きは速いほど濃い青になる")
}

func TestTemperatureStateBadge_低体温は寒色バッジ(t *testing.T) {
	t.Parallel()
	world, e := newColdPlayer(t)

	badge, ok := temperatureStateBadge(world, e)
	require.True(t, ok, "体温状態があればバッジを出す")
	assert.Greater(t, badge.Color.B, badge.Color.R, "低体温は寒色")
}

func TestTemperatureStateBadge_快適時は出さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	e := world.ECS.NewEntity()
	world.Components.Player.Add(e, &gc.Player{})
	world.Components.HealthStatus.Add(e, &gc.HealthStatus{})

	_, ok := temperatureStateBadge(world, e)
	assert.False(t, ok, "体温状態が無ければバッジを出さない")
}

func TestAmbientTempDisplayColor(t *testing.T) {
	t.Parallel()

	// RGBA 値そのものは固定しない。分岐の向き、寒色か暖色か白かだけを見る。
	// 境界ちょうどの白は確定値なので直接比較する
	white := theme.HUDAmbientNeutral

	t.Run("快適帯の下限を下回ると寒色", func(t *testing.T) {
		t.Parallel()
		c := ambientTempDisplayColor(query.ComfortableTempLower - 1)
		assert.Greater(t, c.B, c.R, "寒色は青が赤より強い")
	})

	t.Run("快適帯の上限を上回ると暖色", func(t *testing.T) {
		t.Parallel()
		c := ambientTempDisplayColor(query.ComfortableTempUpper + 1)
		assert.Greater(t, c.R, c.B, "暖色は赤が青より強い")
	})

	t.Run("快適帯の下限ちょうどは白", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, white, ambientTempDisplayColor(query.ComfortableTempLower))
	})

	t.Run("快適帯の上限ちょうどは白", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, white, ambientTempDisplayColor(query.ComfortableTempUpper))
	})
}

func TestExtractCubeStatus_燃料ゲージは燃料ポイントの割合(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		current int
		want    float64
	}{
		{name: "満タン", current: int(consts.CubeFuelCapacityBase), want: 1},
		{name: "半分", current: int(consts.CubeFuelCapacityBase) / 2, want: 0.5},
		{name: "空", current: 0, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			cube, err := lifecycle.SpawnCube(world, plane.Coord[consts.Tile]{X: 5, Y: 5})
			require.NoError(t, err)
			world.Components.EnergyStore.Get(cube).Amount = gc.EnergyAmount(tt.current)

			got := extractCubeStatus(world)

			assert.True(t, got.Visible)
			assert.InDelta(t, tt.want, got.FuelRatio, 1e-9)
		})
	}
}

func TestExtractStatusBadgesData_濡れのバッジ(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		current int
		want    []hud.StatusBadge
	}{
		{"乾いていればバッジを出さない", 0, nil},
		{"全身が濡れきるとずぶ濡れのバッジを出す", gc.WetnessMax, []hud.StatusBadge{{Text: "Soaked", Color: colors.Blue3}}},
		{"少しでも濡れれば湿っているのバッジを出す", 1, []hud.StatusBadge{{Text: "Damp", Color: colors.Blue5}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			query.GetUserSettings(world).Language = "en"
			world.Resources.SetScreenDimensions(640, 480)
			player := world.ECS.NewEntity()
			world.Components.Player.Add(player, &gc.Player{})
			world.Components.Wetness.Add(player, &gc.Wetness{Max: gc.WetnessMax, Current: tt.current})

			data := extractStatusBadgesData(world, hud.DefaultMessageAreaConfig.Height())

			assert.Equal(t, tt.want, data.Badges)
		})
	}
}
