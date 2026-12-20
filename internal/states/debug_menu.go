package states

import (
	"errors"
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/loader"
	"github.com/kijimaD/ruins/internal/logger"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/messagedata"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/gameaction"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// untranslated は開発者向けの画面に出す英語を、訳さずにそのまま返す。訳し忘れでなく訳さないことを呼び出しで示す
func untranslated(s string) string { return s }

// debugTownLayout はデバッグの町の間取りの行の id。入るたびに作り直すため間取りを指して入る
const debugTownLayout = "debug_town"

// NewDebugMenuState はデバッグメニューを、打った文字で絞り込める検索メニューとして作る
func NewDebugMenuState() (es.State[w.World], error) {
	return NewSearchMenu(debugMenuChoices), nil
}

// debugMenuChoices はデバッグメニューの選択肢を返す。開発用のスポーンやメッセージ確認を見出しで分けてまとめる
func debugMenuChoices(world w.World) []Choice {
	choices := []Choice{
		{Label: untranslated("Items"), Header: true},
		{Label: untranslated("Spawn healing potion (inventory)"), Run: popAfter(func(world w.World) error {
			_, err := lifecycle.SpawnBackpackItem(world, "healing_potion", 1)
			return err
		})},
		{Label: untranslated("Spawn ray gun (inventory)"), Run: popAfter(func(world w.World) error {
			_, err := lifecycle.SpawnBackpackItem(world, "ray_gun", 1)
			return err
		})},
		{Label: untranslated("Spawn escape device parts (inventory)"), Run: popAfter(func(world w.World) error {
			// 合成して使うクリアの経路を試せるよう、修理のレシピの材料をそろえる
			for id, count := range map[rawschema.ItemId]int{"broken_escape_core": 1, "signal_amplifier": 1, "power_cell": 2, "electric_wire": 4} {
				if _, err := lifecycle.SpawnBackpackItem(world, id, count); err != nil {
					return err
				}
			}
			return nil
		})},
		{Label: untranslated("Body"), Header: true},
		{Label: untranslated("Inflict conditions"), Run: popAfter(debugInflictConditions)},
		{Label: untranslated("Treat all conditions"), Run: popAfter(debugTreatAllConditions)},
		{Label: untranslated("Exhaust fatigue"), Run: popAfter(debugExhaustFatigue)},
		{Label: untranslated("Starve hunger"), Run: popAfter(debugStarveHunger)},
		{Label: untranslated("Soak"), Run: popAfter(debugSetWetness(true))},
		{Label: untranslated("Dry off"), Run: popAfter(debugSetWetness(false))},
		{Label: untranslated("Damage self (-10 HP)"), Run: popAfter(debugDamageSelf(10))},
		{Label: untranslated("Toggle invincible"), Run: popAfter(debugToggleInvincible)},
		{Label: untranslated("Enemies"), Header: true},
		{Label: untranslated("Spawn enemy: fireball (hostile)"), Run: stayAfter(func(world w.World) error { return spawnEnemyNearPlayer(world, "fireball") })},
		{Label: untranslated("Spawn enemy: moss turtle (neutral)"), Run: stayAfter(func(world w.World) error { return spawnEnemyNearPlayer(world, "moss_turtle") })},
		{Label: untranslated("Spawn enemy: rat (cowardly)"), Run: stayAfter(func(world w.World) error { return spawnEnemyNearPlayer(world, "rat") })},
		{Label: untranslated("Spawn enemy: iron sentinel (stationary)"), Run: stayAfter(func(world w.World) error { return spawnEnemyNearPlayer(world, "iron_sentinel") })},
		{Label: untranslated("Spawn enemy: poison spider (wallHug)"), Run: stayAfter(func(world w.World) error { return spawnEnemyNearPlayer(world, "poison_spider") })},
		{Label: untranslated("Spawn enemy: slime (swarm)"), Run: stayAfter(func(world w.World) error { return spawnEnemyNearPlayer(world, "slime") })},
		{Label: untranslated("Spawn enemy: skeleton soldier (patrol)"), Run: stayAfter(func(world w.World) error { return spawnEnemyNearPlayer(world, "skeleton_soldier") })},
		{Label: untranslated("Spawn enemy: stray dog (territorial)"), Run: stayAfter(func(world w.World) error { return spawnEnemyNearPlayer(world, "stray_dog") })},
		{Label: untranslated("Kill nearby enemies"), Run: popAfter(debugKillNearbyEnemies)},
		{Label: untranslated("Props"), Header: true},
		{Label: untranslated("Spawn prop: moving_stone (move cost)"), Run: stayAfter(func(world w.World) error { return spawnPropNearPlayer(world, "moving_stone") })},
		{Label: untranslated("Spawn prop: hearth"), Run: stayAfter(func(world w.World) error { return spawnPropNearPlayer(world, "hearth") })},
		{Label: untranslated("Spawn prop: barrel (destructible)"), Run: stayAfter(func(world w.World) error { return spawnPropNearPlayer(world, "barrel") })},
		{Label: untranslated("Spawn prop: construction_sign (impassable)"), Run: stayAfter(func(world w.World) error { return spawnPropNearPlayer(world, "construction_sign") })},
		{Label: untranslated("Spawn prop: wooden crate (storage, with items)"), Run: stayAfter(spawnStorageWithItems)},
		{Label: untranslated("Time"), Header: true},
		{Label: untranslated("Advance time of day"), Run: popAfter(func(world w.World) error {
			query.GetGameTime(world).AdvanceToNextTimeOfDay()
			return nil
		})},
		{Label: untranslated("Advance to spawner appearance"), Run: popAfter(func(world w.World) error {
			// 次にスポナーが現れる夜明けへ置く
			gt := query.GetGameTime(world)
			gt.TotalTurns = query.NextSpawnerAppearTurn(gt.TotalTurns)
			return nil
		})},
		{Label: untranslated("Advance to raid night"), Run: popAfter(func(world w.World) error {
			// 帯の中のスポナーの一番近い襲撃のターンへ置く
			gt := query.GetGameTime(world)
			if next, ok := query.NextRaidTurn(world, gt.TotalTurns); ok {
				gt.TotalTurns = next
			}
			return nil
		})},
		{Label: untranslated("Advance season"), Run: popAfter(func(world w.World) error {
			query.GetGameTime(world).AdvanceToNextSeason()
			return nil
		})},
	}
	// 天候ごとに、その天候へ切り替えて1スペル分続ける選択肢を足す
	choices = append(choices, Choice{Label: untranslated("Weather"), Header: true})
	for k := range gc.NumWeatherKind {
		kind := gc.WeatherKind(k)
		def := world.Resources.WeatherDefs.Kinds[kind]
		choices = append(choices, Choice{Label: untranslated(fmt.Sprintf("Set weather: %s", def.Name)), Run: popAfter(func(world w.World) error {
			weather := query.GetWeather(world)
			weather.Current = kind
			weather.UntilTurn = query.GetGameTime(world).TotalTurns + def.SpellTurnsMax
			return nil
		})})
	}
	choices = append(choices, []Choice{
		{Label: untranslated("Screens"), Header: true},
		{Label: untranslated("Game over"), Run: pushChoice(NewGameOverMessageState)},
		{Label: untranslated("Run result (death screen)"), Run: func(world w.World) (es.Transition[w.World], error) {
			// 死因に目印の debug を入れて結果画面を確認する
			if s := query.GetRunStats(world); s != nil {
				s.Cause = gc.CauseDebug
			}
			return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{NewRunResultState}}, nil
		}},
		{Label: untranslated("Run result (clear screen)"), Run: func(_ w.World) (es.Transition[w.World], error) {
			return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{NewRunClearState}}, nil
		}},
		{Label: untranslated("Opening"), Run: pushChoice(NewOpeningState)},
		{Label: untranslated("Name input"), Run: pushChoice(NewCharacterNamingState)},
		{Label: untranslated("Job selection"), Run: pushChoice(NewCharacterJobState("Ash"))},
		{Label: untranslated("Messages"), Header: true},
		{Label: untranslated("Message display test"), Run: pushMessage(messagedata.NewSystemMessage("The game was saved automatically.\n\nYour progress has been recorded safely."))},
		{Label: untranslated("Item acquisition event"), Run: func(world w.World) (es.Transition[w.World], error) {
			player, err := query.GetPlayerEntity(world)
			if err != nil {
				return es.Transition[w.World]{}, err
			}
			for id, count := range map[rawschema.ItemId]int{"iron": 1, "wooden_stick": 1, "ferrite_core": 2} {
				if err := lifecycle.ChangeStackCount(world, player, id, count); err != nil {
					return es.Transition[w.World]{}, fmt.Errorf("failed to add item: %w", err)
				}
			}
			md := &messagedata.MessageData{Speaker: ""}
			md.AddText("Found a treasure chest.\n\nObtained iron.\nObtained a wooden stick.\nObtained 2 ferrite cores.\n")
			return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{func() (es.State[w.World], error) { return NewMessageState(md) }}}, nil
		}},
		{Label: untranslated("Chained message test"), Run: pushMessage(messagedata.NewSystemMessage("Battle begins.").SystemMessage("Sword clashes against sword.").SystemMessage("Victory."))},
		{Label: untranslated("Long message test"), Run: pushMessage(messagedata.NewSystemMessage("This is a test of a very long message.\n\nThe message window resizes automatically, and we confirm that even long text is displayed properly.\n\nThis test verifies that multi-line text and line breaks are handled correctly, and that the window background and border are drawn properly.\n\nMixed content should also display without any problems.\nLet us check punctuation, symbols, and numbers like 123 as well."))},
		{Label: untranslated("Choice branch message test"), Run: pushMessage(messagedata.NewDialogMessage("Encountered an enemy.", "").
			WithChoiceMessage("Fight", messagedata.NewSystemMessage("Fought.")).
			WithChoiceMessage("Negotiate", messagedata.NewSystemMessage("Negotiated.")).
			WithChoiceMessage("Flee", messagedata.NewSystemMessage("Fled.")))},
		{Label: untranslated("Message with background test"), Run: func(_ w.World) (es.Transition[w.World], error) {
			md := messagedata.NewDialogMessage("This is a test of a message with a background.", "System")
			md.BackgroundKey = "hospital1"
			return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{func() (es.State[w.World], error) { return NewMessageState(md) }}}, nil
		}},
		{Label: untranslated("Stages"), Header: true},
		{Label: untranslated("Start overworld"), Run: func(world w.World) (es.Transition[w.World], error) {
			return es.Transition[w.World]{Type: es.TransReplace, NewStateFuncs: []es.StateFactory[w.World]{newGameState(world)}}, nil
		}},
	}...)

	// 絵を使わない間取りごとにデバッグ遺跡へ入る選択肢を平坦に追加する。マップ生成の見た目を試す用途。
	// TransReplace ではなく TransPop でゲームへ戻し、DungeonState.Update が dungeon.Rebuild を指定プランナーで通す
	planners := mapplanner.ProceduralPlannerTypes(world.Resources.RawMaster)
	for i := range planners {
		name := planners[i].Name
		choices = append(choices, Choice{Label: untranslated(fmt.Sprintf("Generate debug dungeon %s", name)), Run: popAfter(func(world w.World) error {
			return lifecycle.RequestStateChange(world, gc.WarpDungeonEnterWithPlannerEvent(dungeon.DebugID, rawschema.LayoutId(name)))
		})})
	}

	// 区域の種類ごとに、北で一番近い区域の手前まで帯を進める。帯は地上にしか無い
	districts := raw.PtrSlice(world.Resources.RawMaster.Districts)
	if !query.IsOnOverworld(world) {
		districts = nil
	}
	for i := range districts {
		id := districts[i].Id
		choices = append(choices, Choice{Label: untranslated(fmt.Sprintf("Jump to next district %s", id)), Run: popAfter(func(world w.World) error {
			return lifecycle.RequestStateChange(world, gc.DebugJumpToDistrictEvent(id))
		})})
	}
	choices = append(choices, Choice{Label: untranslated("Reload raw.toml and regenerate band"), Run: popAfter(debugReloadRaws(loader.LoadRawsFromDisk))})

	// 街用NPC・収納箱をスポーン地点の隣に固定配置したデバッグステージへ入る。
	// 街の会話・売買・収納を入ってすぐテストできる
	choices = append(choices, Choice{Label: untranslated("Generate debug stage"), Run: popAfter(func(world w.World) error {
		return lifecycle.RequestStateChange(world, gc.WarpDungeonEnterWithPlannerEvent(dungeon.DebugTownID, debugTownLayout))
	})})

	choices = append(choices,
		Choice{Label: untranslated("Debug"), Header: true},
		Choice{Label: untranslated("Toggle debug display"), Run: popAfter(func(world w.World) error {
			world.Resources.Config.ShowMapDebug = !world.Resources.Config.ShowMapDebug
			world.Resources.Config.ShowAIDebug = !world.Resources.Config.ShowAIDebug
			world.Resources.Config.NoEncounter = !world.Resources.Config.NoEncounter
			return nil
		})},
		Choice{Label: untranslated("Toggle performance monitor"), Run: popAfter(debugToggleMonitor)},
		Choice{Label: untranslated("Component list"), Run: pushChoice(NewComponentDebugState)},
		Choice{Label: untranslated("Close"), Run: func(_ w.World) (es.Transition[w.World], error) {
			return es.Transition[w.World]{Type: es.TransPop}, nil
		}},
	)
	return choices
}

// debugToggleMonitor はパフォーマンスモニターの表示を切り替える
func debugToggleMonitor(world w.World) error {
	world.Resources.Config.ShowMonitor = !world.Resources.Config.ShowMonitor
	return nil
}

// debugInflictConditions はデバッグでプレイヤーへ raw の不調をまとめて付ける。量から導出する不調は付けられない
func debugInflictConditions(world w.World) error {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	if !world.Components.HealthStatus.Has(player) {
		return nil
	}
	hs := world.Components.HealthStatus.Get(player)
	defs := world.Resources.ConditionDefs
	cold := defs.ByOnset(rawschema.Cold)
	for _, ct := range defs.Types() {
		if defs.IsDerived(ct) {
			continue
		}
		part, timer := gc.BodyPartWholeBody, 60.0
		if def, _ := defs.Def(ct); len(def.Parts) > 0 {
			part = def.Parts[0]
		}
		if ct == cold {
			timer = 90
		}
		hs.Parts[part].SetCondition(gc.HealthCondition{Type: ct, Timer: timer, Severity: gc.TimerToSeverity(timer)})
	}
	return nil
}

// debugExhaustFatigue はデバッグでプレイヤーの疲労を過労まで上げる。入眠をすぐ試すため
func debugExhaustFatigue(world w.World) error {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	if !world.Components.Fatigue.Has(player) {
		return nil
	}
	fatigue := world.Components.Fatigue.Get(player)
	fatigue.Current = fatigue.Max
	return nil
}

// debugStarveHunger はデバッグでプレイヤーの空腹を飢餓まで下げる。栄養失調の効果をすぐ試すため
func debugStarveHunger(world w.World) error {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	if !world.Components.Hunger.Has(player) {
		return nil
	}
	hunger := world.Components.Hunger.Get(player)
	hunger.Current = 0
	return nil
}

// debugSetWetness はデバッグでプレイヤーを全身が濡れきった状態か、乾いた状態にする。
// 水の上では次のターンに水の深さまで戻る
func debugSetWetness(soaked bool) func(w.World) error {
	return func(world w.World) error {
		player, err := query.GetPlayerEntity(world)
		if err != nil {
			return err
		}
		if !world.Components.Wetness.Has(player) {
			return nil
		}
		wetness := world.Components.Wetness.Get(player)
		wetness.Current = 0
		if soaked {
			wetness.Current = wetness.Max
		}
		return nil
	}
}

// debugTreatAllConditions はデバッグでプレイヤーの全不調を治療済みにする。回復軌道の確認用。
// 低体温は TemperatureSystem が体温から進めるので TendQuality では治らない
func debugTreatAllConditions(world w.World) error {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	if !world.Components.HealthStatus.Has(player) {
		return nil
	}
	hs := world.Components.HealthStatus.Get(player)
	for p := range hs.Parts {
		for i := range hs.Parts[p].Conditions {
			// 150% は回復1.5倍の良質な治療。回復軌道に乗る様子を確認する
			hs.Parts[p].Conditions[i].TendQuality = 150
		}
	}
	return nil
}

// debugDamageSelf はデバッグでプレイヤーの HP を削る。HP の自然回復を観察する用
func debugDamageSelf(amount int) func(w.World) error {
	return func(world w.World) error {
		player, err := query.GetPlayerEntity(world)
		if err != nil {
			return err
		}
		gameaction.ApplyDamage(world, player, amount, player)
		return nil
	}
}

// playerGridElement はプレイヤーの GridElement を返す。位置を持たない文脈ではエラーにする。
// GridElement 不在の Get は Ark で panic するため、デバッグスポーンの前に弾く
func playerGridElement(world w.World) (*gc.GridElement, error) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return nil, err
	}
	if !world.Components.GridElement.Has(player) {
		return nil, errors.New("cannot spawn because the player has no position")
	}
	return world.Components.GridElement.Get(player), nil
}

func spawnPropNearPlayer(world w.World, id rawschema.PropId) error {
	playerGrid, err := playerGridElement(world)
	if err != nil {
		return err
	}
	_, err = lifecycle.SpawnProp(world, id, playerGrid.X+2, playerGrid.Y)
	return err
}

// spawnStorageWithItems はプレイヤーの隣にアイテム入り木箱をスポーンする
func spawnStorageWithItems(world w.World) error {
	playerGrid, err := playerGridElement(world)
	if err != nil {
		return err
	}
	storageEntity, err := lifecycle.SpawnProp(world, "wooden_crate", playerGrid.X+2, playerGrid.Y)
	if err != nil {
		return err
	}

	items := []struct {
		id    rawschema.ItemId
		count int
	}{
		{"healing_potion", 3},
		{"grenade", 1},
		{"torch", 1},
		{"lighter", 1},
	}
	for _, item := range items {
		if _, err := lifecycle.SpawnStorageItem(world, item.id, item.count, storageEntity); err != nil {
			return fmt.Errorf("failed to spawn storage item: %w", err)
		}
	}
	return nil
}

// spawnEnemyNearPlayer はプレイヤーから少し離れた位置に敵をスポーンする
func spawnEnemyNearPlayer(world w.World, id rawschema.MemberId) error {
	playerGrid, err := playerGridElement(world)
	if err != nil {
		return err
	}
	_, err = lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: playerGrid.X + 8, Y: playerGrid.Y}, id)
	return err
}

// debugKillNearbyEnemiesRange はデバッグで倒す敵の、プレイヤーからのチェビシェフ距離の上限
const debugKillNearbyEnemiesRange consts.Tile = 30

// debugKillNearbyEnemies はデバッグでプレイヤーの近くの敵を倒す。囲まれずに周りを見て回るため
func debugKillNearbyEnemies(world w.World) error {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	center := world.Components.GridElement.Get(player).Coord
	var targets []ecs.Entity
	q := query.ActiveFilter3[gc.FactionEnemy, gc.GridElement, gc.HP](world).Query()
	for q.Next() {
		p := world.Components.GridElement.Get(q.Entity()).Coord
		if max(plane.Abs(p.X-center.X), plane.Abs(p.Y-center.Y)) <= debugKillNearbyEnemiesRange {
			targets = append(targets, q.Entity())
		}
	}
	for _, e := range targets {
		gameaction.ApplyDamage(world, e, world.Components.HP.Get(e).Current, player)
	}
	return nil
}

// debugToggleInvincible はデバッグでプレイヤーの無敵を切り替える。無敵の間は DebugInvincibleSystem がプレイヤーを満たす
func debugToggleInvincible(world w.World) error {
	cfg := world.Resources.Config
	cfg.DebugInvincible = !cfg.DebugInvincible
	return nil
}

// debugReloadRaws は load で raw を読み直して raw と定義の束を入れ替え、地上にいれば帯を raw の生成の調整値で作り直す関数を返す。
// 読めないか、定義の束を作れないか、生成の調整値が使えない値なら何も変えず、理由はログに出す。地上でなくても生成の調整値を検査し、raw 全体を1つの正しさで扱う。
// 既にある実体は生まれた行の id を持ち、引くたびに今の raw から行を読む。行を消すか id を変えて読み直すと、その id を持つ実体を引いたときにエラーで止まる
func debugReloadRaws(load func() (rawschema.Raws, error)) func(w.World) error {
	return func(world w.World) error {
		rw, err := load()
		var defs raw.Defs
		if err == nil {
			defs, err = raw.NewDefs(rw)
		}
		var params gc.GenParams
		if err == nil {
			// 作り直しでも検査するが、そこで落ちると raw を入れ替えたあとでゲームが止まるので、入れ替える前に確かめる
			params = overworld.DefaultGenParams(rw)
			err = overworld.ValidateGenParams(params)
		}
		if err != nil {
			// 理由の文は TOML の断片を含みマークアップとして読めないことがあるので、ゲームのログには出さない
			logger.New(logger.CategoryWorld).Error("failed to reload raw.toml", "error", err.Error())
			gamelog.New(query.GetGameLog(world)).Markup(untranslated("Failed to reload raw.toml. See the log for the reason.")).Log()
			return nil
		}
		world.Resources.RawMaster = rw
		world.Resources.Defs = defs
		gamelog.New(query.GetGameLog(world)).Markup(untranslated("Reloaded raw.toml.")).Log()
		if !query.IsOnOverworld(world) {
			// 帯は地上に戻っても作り直さず、セーブした値で続きを生成する
			gamelog.New(query.GetGameLog(world)).Markup(untranslated("Generation params take effect when reloaded on the overworld.")).Log()
			return nil
		}
		return lifecycle.RequestStateChange(world, gc.DebugRegenerateBandEvent(params))
	}
}
