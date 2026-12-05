package systems

import (
	"fmt"
	"image/color"
	"math"

	"github.com/kijimaD/ruins/internal/colors"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/render3d"
	"github.com/kijimaD/ruins/internal/widgets/hud"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// ExtractHUDData はworldから全てのHUDデータを抽出する
func ExtractHUDData(world w.World) hud.Data {
	// メッセージエリアの高さは右下スタックと左下バッジの下端固定に共通で使う
	messageAreaHeight := hud.DefaultMessageAreaConfig.Height()
	return hud.Data{
		GameInfo:         extractGameInfo(world, messageAreaHeight),
		MacroMap:         extractMacroMapData(world),
		DebugOverlay:     extractDebugOverlay(world),
		MessageData:      extractMessageData(world, query.GetGameLog(world)),
		HandSlotsData:    extractHandSlotsData(world),
		StatusBadgesData: extractStatusBadgesData(world, messageAreaHeight),
	}
}

// extractGameInfo はゲーム基本情報を抽出する。messageAreaHeight は右下スタックの下端固定に使う
func extractGameInfo(world w.World, messageAreaHeight int) hud.GameInfoData {
	floorNumber := query.GetDungeon(world).CurrentStage.Depth

	// プレイヤー情報を抽出する
	var playerHP, playerMaxHP int
	var playerWeight, playerMaxWeight consts.Milligram
	var tempArrow hud.TemperatureArrow
	var bodyTempRatio float64
	var bodyTempVisible bool
	var ambientTemp int
	var ambientTempVisible bool
	var ambientTempColor color.RGBA
	var ambientShelterLabel string
	var currency consts.Currency
	playerQuery := ecs.NewFilter3[gc.Player, gc.HP, gc.WeightCapacity](world.ECS).Query()
	for playerQuery.Next() {
		entity := playerQuery.Entity()
		hp := world.Components.HP.Get(entity)
		cw := world.Components.WeightCapacity.Get(entity)
		currency = query.GetCurrency(world, entity)
		playerHP = hp.Current
		playerMaxHP = hp.Max
		playerWeight = cw.Current
		playerMaxWeight = cw.Max
		if world.Components.HealthStatus.Has(entity) {
			// セーブ由来のオフセットはクランプ幅の外でありうるので、割合を 0..1 に収める
			offset := world.Components.HealthStatus.Get(entity).BodyTempOffset
			bodyTempRatio = math.Max(0, math.Min(1, (offset-bodyTempMin)/(bodyTempMax-bodyTempMin)))
			bodyTempVisible = true
		}
		if world.Components.GridElement.Has(entity) && query.GetDungeon(world) != nil {
			// タイルの環境を1回だけ引き、気温の表示と体温の矢印の両方に使う
			grid := world.Components.GridElement.Get(entity)
			env := query.TileEnvironmentAt(world, grid.X, grid.Y)
			ambientTemp = query.AmbientTemperatureWith(world, grid.X, grid.Y, env)
			ambientTempVisible = true
			ambientTempColor = ambientTempDisplayColor(ambientTemp)
			ambientShelterLabel = query.ShelterName(world, env.Shelter)
			tempArrow = temperatureArrow(world, entity, ambientTemp, env)
		}
	}

	// 画面サイズを取得
	screenWidth, screenHeight := world.Resources.GetScreenDimensions()

	return hud.GameInfoData{
		FloorNumber:         floorNumber,
		ShowFloor:           !query.IsOnOverworld(world),
		PlayerHP:            playerHP,
		PlayerMaxHP:         playerMaxHP,
		PlayerWeight:        playerWeight,
		PlayerMaxWeight:     playerMaxWeight,
		TempArrow:           tempArrow,
		BodyTempRatio:       bodyTempRatio,
		BodyTempVisible:     bodyTempVisible,
		AmbientTemp:         ambientTemp,
		AmbientTempVisible:  ambientTempVisible,
		AmbientTempColor:    ambientTempColor,
		AmbientShelterLabel: ambientShelterLabel,
		WeatherName:         query.WeatherName(world, query.GetWeather(world).Current),
		AreaLabel:           areaLabel(world),
		MessageAreaHeight:   messageAreaHeight,
		Currency:            currency,
		ScreenDimensions: hud.ScreenDimensions{
			Width:  screenWidth,
			Height: screenHeight,
		},
	}
}

// extractMacroMapData は右上のマクロ地図データを抽出する。オーバーワールドにいればプレイヤー近傍の
// チャンク俯瞰モデルを組み、居なければ帯なしフラグだけ立ててウィジェットに地図を描かせない。
func extractMacroMapData(world w.World) hud.MacroMapData {
	screen := hud.ScreenDimensions{
		Width:  world.Resources.ScreenDimensions.Width,
		Height: world.Resources.ScreenDimensions.Height,
	}
	config := hud.MacroMapConfig{
		Width:      consts.MacroMapWidth,
		Height:     consts.MacroMapHeight,
		MinGlyphPx: consts.MacroMapMinGlyphPx,
		CellPx:     consts.MacroMapCellPx,
	}
	sb := query.GetSeamlessBand(world)
	if sb == nil || !sb.Active {
		return hud.MacroMapData{HasBand: false, Config: config, Screen: screen}
	}
	// プレイヤーの絶対チャンク行を中心に、パネルに収まるだけの行を見せる。プレイヤー不在時は帯全体
	playerTile, hasPlayer := query.PlayerBandTile(world)
	area := overworld.FullBandRange(sb.NorthIndex, sb.Cols, sb.Rows)
	if hasPlayer {
		centerRow := sb.AbsChunkRow(playerTile.Y)
		area = overworld.PlayerCenteredRange(centerRow, sb.Cols, hud.MacroMapRadius(config, int(sb.Cols)))
	}
	// 徐々に開くフォグ。探索済みチャンクだけを開放する。表示範囲・モデル・フォグは全画面図と共有する
	view := overworld.BuildMacroView(
		world.Resources.RawMaster, sb.RunSeed, sb.NorthIndex, sb.SpawnChunkY(), sb.ChunkW, sb.ChunkH,
		area, playerTile, hasPlayer, query.CubeTiles(world), query.DiscoveredChunks(world, sb),
	)
	view.MarkNests(world.Resources.RawMaster, sb.NorthIndex, sb.ChunkW, sb.ChunkH, area, query.SpawnerTiles(world))
	// カメラ不在時は北を既定にする
	var facing gc.Orient
	if cam := query.GetPlayerCamera(world); cam != nil {
		facing = cam.Orient
	}
	return hud.MacroMapData{HasBand: true, View: view, PlayerFacing: facing, Config: config, Screen: screen, Cube: extractCubeStatus(world)}
}

// extractCubeStatus は地図の下に出すキューブの欄を抽出する。キューブが現ステージにいなければ出さない。
func extractCubeStatus(world w.World) hud.CubeStatusData {
	cube, ok := query.ActiveCube(world)
	if !ok {
		return hud.CubeStatusData{}
	}
	fuel, _ := query.ChargeRatio(world, cube)
	hp := 0.0
	if world.Components.HP.Has(cube) {
		if p := world.Components.HP.Get(cube); p.Max > 0 {
			hp = max(0, min(1, float64(p.Current)/float64(p.Max)))
		}
	}
	return hud.CubeStatusData{
		Visible:   true,
		Name:      query.GetEntityName(cube, world),
		HPRatio:   hp,
		FuelRatio: fuel,
	}
}

// extractDebugOverlay はデバッグオーバーレイデータを抽出する
func extractDebugOverlay(world w.World) hud.DebugOverlayData {
	if !world.Resources.Config.ShowAIDebug {
		return hud.DebugOverlayData{Enabled: false}
	}

	screenDimensions := hud.ScreenDimensions{
		Width:  world.Resources.ScreenDimensions.Width,
		Height: world.Resources.ScreenDimensions.Height,
	}
	// 世界を描くのと同じ投影を使う。デバッグ表示だけ別の変換に取り残すと、
	// それを手本にして古い変換が新しい箇所へ広がる。
	// このデバッグ抽出は error を返せないので、投影が組めなければ表示を諦める
	projector, err := render3d.WorldProjector(world)
	if err != nil {
		return hud.DebugOverlayData{Enabled: false}
	}

	// AI状態情報と視界範囲情報を抽出
	var aiStates []hud.AIStateInfo
	var visionRanges []hud.VisionRangeInfo
	soloAIQuery := query.ActiveFilter2[gc.GridElement, gc.SoloAI](world).Query()
	for soloAIQuery.Next() {
		entity := soloAIQuery.Entity()
		gridElement := world.Components.GridElement.Get(entity)
		solo := world.Components.SoloAI.Get(entity)

		screen, ok := projector.BillboardTop(gridElement.Coord)
		if !ok {
			continue
		}

		var stateText string
		switch solo.SubState {
		case gc.AIStateWaiting:
			stateText = "WAITING"
		case gc.AIStateDriving:
			stateText = "ROAMING"
		case gc.AIStateChasing:
			stateText = "CHASING"
		case gc.AIStateFleeing:
			stateText = "FLEEING"
		default:
			stateText = "UNKNOWN"
		}
		aiStates = append(aiStates, hud.AIStateInfo{
			Screen:    screen,
			StateText: stateText,
		})

		// 視界円の半径は、足元から視界距離だけ離れたタイルまでの画面上の距離で表す
		scaledRadius := float32(0)
		if base, okBase := projector.TileCenter(gridElement.Coord, 0); okBase {
			edge := gridElement.Add(consts.Coord[consts.Tile]{X: solo.ViewDistance})
			if far, okFar := projector.TileCenter(edge, 0); okFar {
				scaledRadius = float32(math.Abs(float64(far.X - base.X)))
			}
		}
		visionRanges = append(visionRanges, hud.VisionRangeInfo{
			Screen:       screen,
			ScaledRadius: scaledRadius,
		})
	}

	// HP表示情報を抽出（プレイヤー以外のHPを持つエンティティ）
	var hpDisplays []hud.HPDisplayInfo
	hpDisplayQuery := query.ActiveFilter2[gc.GridElement, gc.HP](world).Query()
	for hpDisplayQuery.Next() {
		entity := hpDisplayQuery.Entity()
		// プレイヤーは除外
		if world.Components.Player.Has(entity) {
			continue
		}

		gridElement := world.Components.GridElement.Get(entity)
		hp := world.Components.HP.Get(entity)

		// エンティティ名を取得（デバッグ用）
		var entityName string
		if nameComp := world.Components.Name.Get(entity); nameComp != nil {
			entityName = string(nameComp.Name)
		} else {
			entityName = "Unknown"
		}

		screen, ok := projector.BillboardTop(gridElement.Coord)
		if !ok {
			continue
		}

		hpDisplays = append(hpDisplays, hud.HPDisplayInfo{
			Screen:     screen,
			CurrentHP:  hp.Current,
			MaxHP:      hp.Max,
			EntityName: entityName,
		})
	}

	return hud.DebugOverlayData{
		Enabled:          true,
		AIStates:         aiStates,
		VisionRanges:     visionRanges,
		HPDisplays:       hpDisplays,
		ScreenDimensions: screenDimensions,
	}
}

// extractMessageData はメッセージデータを抽出する
func extractMessageData(world w.World, store *gamelog.SafeSlice) hud.MessageData {
	screenDimensions := hud.ScreenDimensions{
		Width:  world.Resources.ScreenDimensions.Width,
		Height: world.Resources.ScreenDimensions.Height,
	}

	// デフォルト設定を使用
	config := hud.DefaultMessageAreaConfig

	return hud.MessageData{
		Messages:         store.GetHistory(),
		ScreenDimensions: screenDimensions,
		Config:           config,
	}
}

// extractHandSlotsData は手持ち欄データを抽出する
func extractHandSlotsData(world w.World) hud.HandSlotsData {
	screenDimensions := hud.ScreenDimensions{
		Width:  world.Resources.ScreenDimensions.Width,
		Height: world.Resources.ScreenDimensions.Height,
	}

	var slots []hud.HandSlotInfo

	// プレイヤーの手持ち欄の情報を取得
	query.Player(world, func(playerEntity ecs.Entity) {
		held := query.GetHeld(world, playerEntity)

		for i, item := range held {
			slotNumber := gc.SlotHand1 + gc.EquipmentSlotNumber(i)

			var weaponName string
			var spriteSheet, spriteName string
			var chargeRatio float64
			var hasCharge bool

			if item != nil {
				// 武器名を取得
				if nameComp := world.Components.Name.Get(*item); nameComp != nil {
					weaponName = query.T(world, nameComp.Name)
				} else {
					weaponName = "???"
				}

				// スプライト情報を取得
				if spriteRender := world.Components.SpriteRender.Get(*item); spriteRender != nil {
					spriteSheet = spriteRender.SpriteSheetName
					spriteName = spriteRender.SpriteKey
				}
				chargeRatio, hasCharge = query.ChargeRatio(world, *item)
			}

			slots = append(slots, hud.HandSlotInfo{
				SlotNumber:  slotNumber,
				WeaponName:  weaponName,
				SpriteSheet: spriteSheet,
				SpriteName:  spriteName,
				ChargeRatio: chargeRatio,
				HasCharge:   hasCharge,
			})
		}
	})

	return hud.HandSlotsData{
		Slots:            slots,
		SelectedSlot:     query.GetHandSelection(world).Slot,
		ScreenDimensions: screenDimensions,
	}
}

// extractStatusBadgesData はステータスバッジデータを抽出する
func extractStatusBadgesData(world w.World, messageAreaHeight int) hud.StatusBadgesData {
	var badges []hud.StatusBadge

	hungerQuery := ecs.NewFilter2[gc.Player, gc.Hunger](world.ECS).Query()
	for hungerQuery.Next() {
		entity := hungerQuery.Entity()
		if hunger := world.Components.Hunger.Get(entity); hunger != nil {
			level := hunger.GetLevel(world.Resources.NeedDefs)
			if stage, _ := world.Resources.NeedDefs.HungerStageOf(level); stage.Badge != nil {
				badges = append(badges, hud.StatusBadge{
					Text:  query.HungerName(world, level),
					Color: *stage.Badge,
				})
			}
		}
	}

	fatigueQuery := ecs.NewFilter2[gc.Player, gc.Fatigue](world.ECS).Query()
	for fatigueQuery.Next() {
		entity := fatigueQuery.Entity()
		level := world.Components.Fatigue.Get(entity).GetLevel(world.Resources.NeedDefs)
		if stage, _ := world.Resources.NeedDefs.FatigueStageOf(level); stage.Badge != nil {
			badges = append(badges, hud.StatusBadge{
				Text:  query.FatigueName(world, level),
				Color: *stage.Badge,
			})
		}
	}

	wetnessQuery := ecs.NewFilter2[gc.Player, gc.Wetness](world.ECS).Query()
	for wetnessQuery.Next() {
		entity := wetnessQuery.Entity()
		if stage := world.Components.Wetness.Get(entity).Stage(world.Resources.NeedDefs); stage.Badge != nil {
			badges = append(badges, hud.StatusBadge{
				Text:  query.T(world, stage.Name),
				Color: *stage.Badge,
			})
		}
	}

	// プレイヤーの体温バッジと不調バッジ。同じ Player+HealthStatus を1度だけ走査する。
	// 低体温は体温バッジが担うので不調バッジには重複させない
	healthQuery := ecs.NewFilter2[gc.Player, gc.HealthStatus](world.ECS).Query()
	for healthQuery.Next() {
		entity := healthQuery.Entity()
		if badge, ok := temperatureStateBadge(world, entity); ok {
			badges = append(badges, badge)
		}
		badges = append(badges, conditionBadges(world, world.Components.HealthStatus.Get(entity))...)
	}

	// 画面サイズを取得
	screenWidth, screenHeight := world.Resources.GetScreenDimensions()

	return hud.StatusBadgesData{
		Badges:            badges,
		MessageAreaHeight: messageAreaHeight,
		ScreenDimensions: hud.ScreenDimensions{
			Width:  screenWidth,
			Height: screenHeight,
		},
	}
}

// conditionBadges は低体温を除く不調を種類ごとに1つのバッジへまとめる。最も重い重症度を示し、
// 複数の部位にあれば部位の数を添える。並びは部位を順に見て最初に現れた順
func conditionBadges(world w.World, hs *gc.HealthStatus) []hud.StatusBadge {
	type summary struct {
		worst gc.Severity
		count int
	}
	cold := world.Resources.ConditionDefs.ByOnset(rawschema.Cold)
	var order []gc.ConditionType
	byType := map[gc.ConditionType]*summary{}
	for i := range hs.Parts {
		for j := range hs.Parts[i].Conditions {
			c := &hs.Parts[i].Conditions[j]
			if !c.IsActive() || c.Type == cold {
				continue
			}
			s, ok := byType[c.Type]
			if !ok {
				s = &summary{}
				byType[c.Type] = s
				order = append(order, c.Type)
			}
			s.count++
			if c.Severity > s.worst {
				s.worst = c.Severity
			}
		}
	}
	badges := make([]hud.StatusBadge, 0, len(order))
	for _, ct := range order {
		s := byType[ct]
		text := conditionLabel(world, ct, s.worst)
		if s.count > 1 {
			text += fmt.Sprintf(" ×%d", s.count)
		}
		badges = append(badges, hud.StatusBadge{Text: text, Color: theme.HUDConditionBadge})
	}
	return badges
}

// conditionLabel は状態の種類と重症度を現在言語で並べた表示名を返す。重症度が無ければ種類だけ
func conditionLabel(world w.World, ct gc.ConditionType, severity gc.Severity) string {
	name := query.ConditionName(world, ct)
	if severity == gc.SeverityNone {
		return name
	}
	return name + " " + query.T(world, severity.Name())
}

// ambientTempDisplayColor は周囲気温の表示色を返す。快適帯の中は白、下回ると青、上回ると赤に寄せる
func ambientTempDisplayColor(temp int) color.RGBA {
	switch {
	case temp < query.ComfortableTempLower:
		return theme.HUDAmbientCool
	case temp > query.ComfortableTempUpper:
		return theme.HUDAmbientWarm
	}
	return theme.HUDAmbientNeutral
}

// temperatureSteadyThreshold はこれ以下の変化量を一定とみなし、矢印を出さない境界
const temperatureSteadyThreshold = 0.001

// temperatureIntensityMax は矢印の色が最も濃くなる変化量
const temperatureIntensityMax = 0.12

// temperatureStateBadge はプレイヤーの体温状態バッジを返す。低体温の状態があるとき ok=true。
// 表示名で状態と重症度を、色で寒さを示す。変化の向きは矢印が別に担う
func temperatureStateBadge(world w.World, entity ecs.Entity) (hud.StatusBadge, bool) {
	hs := world.Components.HealthStatus.Get(entity)
	part := &hs.Parts[gc.BodyPartWholeBody]
	if cold := part.GetCondition(world.Resources.ConditionDefs.ByOnset(rawschema.Cold)); cold != nil {
		return hud.StatusBadge{Text: conditionLabel(world, cold.Type, cold.Severity), Color: theme.HUDColdBadge}, true
	}
	return hud.StatusBadge{}, false
}

// temperatureArrow はプレイヤーの体温変化の矢印を返す。体温がほぼ変わらないときは出さない。
// 温まると赤の上向き、冷えると青の下向き。色の濃さが変化の速さ。
// 変化は実処理と同じ bodyTempRate を読むので、環境が変われば即座に反映される
func temperatureArrow(world w.World, entity ecs.Entity, ambientTemp int, env gc.TileEnvironment) hud.TemperatureArrow {
	if !world.Components.HealthStatus.Has(entity) {
		return hud.TemperatureArrow{}
	}

	delta := bodyTempRateAt(world, entity, ambientTemp, env)

	var dir hud.TempDirection
	switch {
	case delta > temperatureSteadyThreshold:
		dir = hud.TempDirectionUp
	case delta < -temperatureSteadyThreshold:
		dir = hud.TempDirectionDown
	default:
		return hud.TemperatureArrow{}
	}
	return hud.TemperatureArrow{Visible: true, Direction: dir, Color: temperatureDirectionColor(dir, delta)}
}

// temperatureDirectionColor は変化の向きと速さの色を返す。温まると赤、冷えると青。変化が速いほど濃い
func temperatureDirectionColor(dir hud.TempDirection, delta float64) color.RGBA {
	intensity := math.Min(math.Abs(delta)/temperatureIntensityMax, 1.0)
	if dir == hud.TempDirectionUp {
		return colors.LerpColor(theme.HUDAmbientWarm, theme.HUDAmbientHot, intensity)
	}
	return colors.LerpColor(theme.HUDAmbientCool, theme.HUDAmbientCold, intensity)
}

// areaLabel は地上の現在地を「エリア名 / 建物名」で返す。建物が無ければエリア名だけ、地上でなければ空
func areaLabel(world w.World) string {
	area, ok := overworld.PlayerArea(world)
	if !ok {
		return ""
	}
	return formatAreaLabel(world, area)
}

// formatAreaLabel はエリアを「エリア名 / 建物名」に訳して組む。建物が無ければエリア名だけ
func formatAreaLabel(world w.World, area overworld.Area) string {
	if area.Name == "" {
		return ""
	}
	label := query.T(world, area.Name)
	if area.Building != "" {
		label += " / " + query.T(world, area.Building)
	}
	return label
}
