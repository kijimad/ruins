package states

import (
	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/geometry"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// InteractionAction はインタラクション可能なアクション情報
type InteractionAction struct {
	Label       string             // 表示ラベル
	Target      ecs.Entity         // ターゲットエンティティ
	Interaction gc.InteractionKind // 実行するインタラクション
}

// GetInteractionActions はプレイヤー周辺の実行可能なアクションを取得する
func GetInteractionActions(world w.World) []InteractionAction {
	playerEntity, err := query.GetPlayerEntity(world)
	if err != nil {
		return nil
	}

	if !world.Components.GridElement.Has(playerEntity) {
		return nil
	}

	gridElement := world.Components.GridElement.Get(playerEntity)

	var actions []InteractionAction

	// インタラクティブな相互作用を全て取得してアクションを生成
	interactableEntities := activity.GetAllInteractiveInteractablesInRange(world, gridElement)
	for _, interactableEntity := range interactableEntities {
		if !world.Components.GridElement.Has(interactableEntity) {
			continue
		}
		if !world.Components.Interactable.Has(interactableEntity) {
			continue
		}

		interactable := world.Components.Interactable.Get(interactableEntity)
		interactableGrid := world.Components.GridElement.Get(interactableEntity)
		// 実体単位でなく相互作用単位で発動範囲を絞る。隣接に来た実体でも、直上でしか発動しない
		// 相互作用、例えばポータルは隣接メニューへ出さない。範囲判定は
		// GetAllInteractiveInteractablesInRange と同じ IsInActivationRange を使う
		var inRange []gc.InteractionKind
		for _, interaction := range interactable.Interactions {
			config := interaction.Config()
			if (config.ActivationWay == gc.ActivationWayManual || config.ActivationWay == gc.ActivationWayOnCollision) &&
				query.IsInActivationRange(gridElement, interactableGrid, config.ActivationRange) {
				inRange = append(inRange, interaction)
			}
		}
		if len(inRange) > 0 {
			dirLabel := query.T(world, activity.GetDirectionLabel(gridElement, interactableGrid))
			actions = append(actions, getInteractionActions(world, &gc.Interactable{Interactions: inRange}, interactableEntity, dirLabel)...)
		}
	}

	actions = appendIgniteActions(world, playerEntity, gridElement, actions)
	return appendFeedFuelActions(world, gridElement, actions)
}

// appendFeedFuelActions は隣接する、燃えている火へ給油するアクションを足す。
// 対象は Burning を持つ火だけ。着火した火は必ず Burning を持つので、これが火であることの判定を兼ねる。
// 燃料の有無に関わらず出し、残ターン数を確認しつつ、燃料を持っていればくべられるようにする。
func appendFeedFuelActions(world w.World, playerGrid *gc.GridElement, actions []InteractionAction) []InteractionAction {
	fireQuery := query.ActiveFilter2[gc.Burning, gc.GridElement](world).Query()
	for fireQuery.Next() {
		fire := fireQuery.Entity()
		grid := world.Components.GridElement.Get(fire)
		if !geometry.IsAdjacent(playerGrid.Coord, grid.Coord) {
			continue
		}
		dirLabel := query.T(world, activity.GetDirectionLabel(playerGrid, grid))
		actions = append(actions, InteractionAction{
			Label:       query.T(world, "Feed fire (%s)", dirLabel),
			Target:      fire,
			Interaction: gc.InteractionFeedFuel,
		})
	}
	return actions
}

// appendIgniteActions は火種を持つとき、隣接タイルの燃焼物へ着火するアクションをタイルごとに1つ足す。
// 足元は自分が燃えるため対象にしない。同じタイルに複数の燃料があっても着火は1タイル1回にまとめる。
// 着火の可否は火種の所持だけで判定する。火種を消費するかは別の関心で、ここでは扱わない。
func appendIgniteActions(world w.World, player ecs.Entity, playerGrid *gc.GridElement, actions []InteractionAction) []InteractionAction {
	if _, ok := query.FireStarterOf(world, player); !ok {
		return actions
	}
	// タイルごとに代表の燃料を1つ選ぶ。map の走査順に依存しないよう出現順を別に記録する
	repByTile := map[consts.Coord[consts.Tile]]ecs.Entity{}
	var order []consts.Coord[consts.Tile]
	// 地面の燃焼物を隣接タイルで絞るので GridElement も条件に入れる。フィルタで保証されるので Get は安全
	fuelQuery := query.ActiveFilter3[gc.Material, gc.LocationOnField, gc.GridElement](world).Query()
	for fuelQuery.Next() {
		entity := fuelQuery.Entity()
		if !query.IsCombustible(world, entity) {
			continue
		}
		coord := world.Components.GridElement.Get(entity).Coord
		if !geometry.IsAdjacent(playerGrid.Coord, coord) {
			continue
		}
		if _, seen := repByTile[coord]; !seen {
			repByTile[coord] = entity
			order = append(order, coord)
		}
	}
	for _, coord := range order {
		rep := repByTile[coord]
		grid := world.Components.GridElement.Get(rep)
		dirLabel := query.T(world, activity.GetDirectionLabel(playerGrid, grid))
		actions = append(actions, InteractionAction{
			Label:       query.T(world, "Light fire (%s)", dirLabel),
			Target:      rep,
			Interaction: gc.InteractionIgnite,
		})
	}
	return actions
}

// GetSameTileManualActions はプレイヤー直上のManual発動アクションを全て取得する
func GetSameTileManualActions(world w.World) []InteractionAction {
	playerEntity, err := query.GetPlayerEntity(world)
	if err != nil {
		return nil
	}
	if !world.Components.GridElement.Has(playerEntity) {
		return nil
	}
	playerGrid := world.Components.GridElement.Get(playerEntity)

	var actions []InteractionAction
	sameTileQuery := query.ActiveFilter2[gc.GridElement, gc.Interactable](world).Query()
	for sameTileQuery.Next() {
		entity := sameTileQuery.Entity()
		if world.Components.Dead.Has(entity) {
			continue
		}
		ge := world.Components.GridElement.Get(entity)
		if ge.X != playerGrid.X || ge.Y != playerGrid.Y {
			continue
		}
		interactable := world.Components.Interactable.Get(entity)
		// Manual+SameTileのインタラクションのみフィルタする
		var filtered []gc.InteractionKind
		for _, interaction := range interactable.Interactions {
			config := interaction.Config()
			if config.ActivationRange == gc.ActivationRangeSameTile && config.ActivationWay == gc.ActivationWayManual {
				filtered = append(filtered, interaction)
			}
		}
		if len(filtered) > 0 {
			actions = append(actions, getInteractionActions(world, &gc.Interactable{Interactions: filtered}, entity, query.T(world, "directly above"))...)
		}
	}

	return actions
}

// startPickup は足元と周囲8タイルから拾う。アイテム1つだけならそのまま拾い、それ以外は拾うメニューを開く
func startPickup(world w.World) (es.Transition[w.World], error) {
	actions := nearbyPickupActions(world)
	if len(actions) == 1 && actions[0].Interaction == gc.InteractionItem {
		player, err := query.GetPlayerEntity(world)
		if err != nil {
			return es.Transition[w.World]{Type: es.TransNone}, err
		}
		_, err = activity.ExecuteInteraction(player, actions[0].Target, actions[0].Interaction, world)
		return es.Transition[w.World]{Type: es.TransNone}, err
	}
	return startPickupMenu(world)
}

// startPickupMenu は足元と周囲8タイルから拾うメニューを、アイテム1つだけでも開く。束から個数を選んで拾うときに使う
func startPickupMenu(world w.World) (es.Transition[w.World], error) {
	if len(nearbyPickupActions(world)) == 0 {
		gamelog.New(query.GetGameLog(world)).
			Markup(query.T(world, "There is nothing to pick up nearby.")).
			Log()
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{
		func() (es.State[w.World], error) {
			return NewChoiceMenu(pickupChoices), nil
		},
	}}, nil
}

// pickupChoices は拾うメニューの選択肢を返す。収納を選ぶとメニューを閉じ、まだ探していなければ探し始める。
// 床の品物の行は束から個数を選んで拾える
func pickupChoices(world w.World) (string, []Choice) {
	actions := nearbyPickupActions(world)
	choices := make([]Choice, 0, len(actions))
	for _, a := range actions {
		choice := Choice{Label: a.Label, Run: func(world w.World) (es.Transition[w.World], error) {
			player, err := query.GetPlayerEntity(world)
			if err != nil {
				return es.Transition[w.World]{}, err
			}
			result, err := activity.ExecuteInteraction(player, a.Target, a.Interaction, world)
			if err != nil {
				return es.Transition[w.World]{}, err
			}
			if a.Interaction == gc.InteractionStorage {
				// 探し始めたか開いたなら閉じ、開く要求が拾うメニューごと開き直す。敵が近くて探せなければ一覧に残す
				if result != nil && result.Success {
					return es.Transition[w.World]{Type: es.TransPop}, nil
				}
				return es.Transition[w.World]{Type: es.TransNone}, nil
			}
			return afterPickup(world), nil
		}}
		if a.Interaction == gc.InteractionItem {
			choice.Amount = &ChoiceAmount{
				Title: query.GetEntityName(a.Target, world),
				Limit: query.GetEntityCount(world, a.Target),
				Run: func(world w.World, count int) (es.Transition[w.World], error) {
					player, err := query.GetPlayerEntity(world)
					if err != nil {
						return es.Transition[w.World]{}, err
					}
					if _, err := activity.Execute(activity.NewPickupStackActivity(world, a.Target, count), player, world); err != nil {
						return es.Transition[w.World]{}, err
					}
					return afterPickup(world), nil
				},
			}
		}
		choices = append(choices, choice)
	}
	return "", choices
}

// afterPickup は拾ったあとの拾うメニューの遷移を返す。近くに拾う物が残っていればメニューに留まり、無ければ閉じる
func afterPickup(world w.World) es.Transition[w.World] {
	if len(nearbyPickupActions(world)) == 0 {
		return es.Transition[w.World]{Type: es.TransPop}
	}
	return es.Transition[w.World]{Type: es.TransNone}
}

// nearbyPickupActions は足元と周囲8タイルの収納と、タイルごとにスタックで束ねた床のアイテムを行にする
func nearbyPickupActions(world w.World) []InteractionAction {
	player, err := query.GetPlayerEntity(world)
	if err != nil || !world.Components.GridElement.Has(player) {
		return nil
	}
	playerGrid := world.Components.GridElement.Get(player)

	var actions []InteractionAction
	for dy := consts.Tile(-1); dy <= 1; dy++ {
		for dx := consts.Tile(-1); dx <= 1; dx++ {
			c := consts.Coord[consts.Tile]{X: playerGrid.X + dx, Y: playerGrid.Y + dy}
			dirLabel := query.T(world, activity.GetDirectionLabel(playerGrid, &gc.GridElement{Coord: c}))
			if storage, ok := interactableAt(world, c, gc.InteractionStorage); ok {
				actions = append(actions, InteractionAction{
					Label:       storageLabel(world, storage, dirLabel),
					Target:      storage,
					Interaction: gc.InteractionStorage,
				})
			}
			for _, stack := range query.GroupStacks(world, query.PickablesAt(world, c)) {
				actions = append(actions, InteractionAction{
					Label:       query.T(world, "Pick up %s (%s)", query.ItemLabel(world, stack.Rep, stack.Count), dirLabel),
					Target:      stack.Rep,
					Interaction: gc.InteractionItem,
				})
			}
		}
	}
	return actions
}

// storageLabel は収納の行の文言を返す。まだ探していない収納、空の収納、中身のある収納を見分けさせる
func storageLabel(world w.World, storage ecs.Entity, dirLabel string) string {
	name := query.GetEntityName(storage, world)
	switch {
	case !world.Components.Searched.Has(storage):
		return query.T(world, "Search %s (%s)", name, dirLabel)
	case !query.HasStorageItems(world, storage):
		return query.T(world, "Open %s (empty) (%s)", name, dirLabel)
	default:
		return query.T(world, "Open %s (%s)", name, dirLabel)
	}
}

// getInteractionActions はInteractableに対応するアクションを取得する
func getInteractionActions(world w.World, interactable *gc.Interactable, interactableEntity ecs.Entity, dirLabel string) []InteractionAction {
	var result []InteractionAction

	for _, interaction := range interactable.Interactions {
		switch interaction {
		case gc.InteractionDoor:
			if world.Components.Door.Has(interactableEntity) {
				door := world.Components.Door.Get(interactableEntity)
				var label string
				if door.IsOpen {
					label = query.T(world, "Close (%s)", dirLabel)
				} else {
					label = query.T(world, "Open (%s)", dirLabel)
				}
				result = append(result, InteractionAction{
					Label:       label,
					Target:      interactableEntity,
					Interaction: interaction,
				})
			}
		case gc.InteractionTalk:
			if world.Components.Name.Has(interactableEntity) {
				result = append(result, InteractionAction{
					Label:       query.T(world, "Talk (%s)", query.GetEntityName(interactableEntity, world)),
					Target:      interactableEntity,
					Interaction: interaction,
				})
			}
		case gc.InteractionPortalNext:
			result = append(result, InteractionAction{
				Label:       query.T(world, "Warp (next floor)"),
				Target:      interactableEntity,
				Interaction: interaction,
			})
		case gc.InteractionPortalPrev:
			result = append(result, InteractionAction{
				Label:       query.T(world, "Warp (previous floor)"),
				Target:      interactableEntity,
				Interaction: interaction,
			})
		case gc.InteractionDungeonEnter:
			result = append(result, InteractionAction{
				Label:       query.T(world, "Enter ruins"),
				Target:      interactableEntity,
				Interaction: interaction,
			})
		case gc.InteractionOpenCubeMenu:
			result = append(result, InteractionAction{
				Label:       query.T(world, "Open cube menu"),
				Target:      interactableEntity,
				Interaction: interaction,
			})
		case gc.InteractionItem, gc.InteractionMelee, gc.InteractionStorage, gc.InteractionSwap:
			// アクションメニューに出さない種類。default を置かず exhaustive に全種別を
			// 明示させ、新しい InteractionKind の対応漏れを lint で検知する
		case gc.InteractionIgnite:
			// 着火はエンティティの Interactable でなく appendIgniteActions が隣接タイル走査で
			// タイル単位に組む。ここには来ないが exhaustive のため case を明示する
		case gc.InteractionFeedFuel:
			// 給油も Interactable でなく appendFeedFuelActions が隣接の火を走査して組む。
			// ここには来ないが exhaustive のため case を明示する
		}
	}

	return result
}
