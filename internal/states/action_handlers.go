package states

import (
	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/gamelog"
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

	return appendVehicleActions(world, gridElement, appendToggleActions(world, gridElement, actions))
}

// appendVehicleActions は、足元の乗り物のアクションを足す。出すかは実行と同じ query.CanOpenVehicleMenu と query.CanStartDriving が決める。
// 停めた乗り物なら車体のどのマスからもメニューを開け、運転を始める。運転している間は車体の上で運転をやめる
func appendVehicleActions(world w.World, playerGrid *gc.GridElement, actions []InteractionAction) []InteractionAction {
	q := query.ActiveFilter2[gc.Vehicle, gc.GridElement](world).Query()
	for q.Next() {
		vehicle := q.Entity()
		if query.CanOpenVehicleMenu(world, vehicle, playerGrid.Coord) == nil {
			actions = append(actions, InteractionAction{Label: query.T(world, "Open vehicle menu"), Target: vehicle, Interaction: gc.InteractionOpenVehicleMenu})
		}
		switch {
		case query.CanStartDriving(world, vehicle, playerGrid.Coord) == nil:
			actions = append(actions, InteractionAction{Label: query.T(world, "Drive"), Target: vehicle, Interaction: gc.InteractionDrive})
		case !world.Components.Deployed.Has(vehicle) && query.InVehicleBody(world, vehicle, playerGrid.Coord):
			actions = append(actions, InteractionAction{Label: query.T(world, "Stop driving"), Target: vehicle, Interaction: gc.InteractionDrive})
		}
	}
	return actions
}

// appendToggleActions は足元と隣のマスに置いてあるスイッチを持つ物へ、点けるか消すかのアクションを足す。
// 同じマスに積んだ同じ物は、先に見つけた1つだけを出す
func appendToggleActions(world w.World, playerGrid *gc.GridElement, actions []InteractionAction) []InteractionAction {
	seen := map[query.LocatedStackKey]bool{}
	q := query.ActiveFilter2[gc.Switch, gc.GridElement](world).Without(ecs.C[gc.Dead]()).Query()
	for q.Next() {
		e := q.Entity()
		grid := world.Components.GridElement.Get(e)
		if plane.Chebyshev(playerGrid.Coord, grid.Coord) > 1 {
			continue
		}
		if key, ok := query.LocatedStackKeyOf(world, e); ok {
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		dirLabel := query.T(world, activity.GetDirectionLabel(playerGrid, grid))
		label := query.T(world, "Switch on %s (%s)", query.GetEntityName(e, world), dirLabel)
		if query.IsSwitchedOn(world, e) {
			label = query.T(world, "Switch off %s (%s)", query.GetEntityName(e, world), dirLabel)
		}
		actions = append(actions, InteractionAction{Label: label, Target: e, Interaction: gc.InteractionToggle})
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

// startPickupMenu は足元と周囲8タイルの品物を並べた拾うメニューを、品物が1つでも開く。拾える物が無ければログを出して開かない
func startPickupMenu(world w.World) (es.Transition[w.World], error) {
	if len(nearbyPickupActions(world)) == 0 {
		gamelog.New(query.GetGameLog(world)).
			Markup(query.T(world, "There is nothing to pick up nearby.")).
			Log()
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{
		func() (es.State[w.World], error) {
			return &PickupMenuState{}, nil
		},
	}}, nil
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
			c := plane.Coord[consts.Tile]{X: playerGrid.X + dx, Y: playerGrid.Y + dy}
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
		case gc.InteractionRepair:
			result = append(result, InteractionAction{
				Label:       query.T(world, "Repair %s (%s)", query.GetEntityName(interactableEntity, world), dirLabel),
				Target:      interactableEntity,
				Interaction: interaction,
			})
		case gc.InteractionItem, gc.InteractionMelee, gc.InteractionStorage:
			// アクションメニューに出さない種類。default を置かず exhaustive に全種別を
			// 明示させ、新しい InteractionKind の対応漏れを lint で検知する
		case gc.InteractionToggle, gc.InteractionOpenVehicleMenu, gc.InteractionDrive:
			// 点け消しと乗り物のアクションは Interactable でなく、appendToggleActions と appendVehicleActions が
			// 足元と隣を走査して組む。ここには来ないが exhaustive のため case を明示する
		}
	}

	return result
}
