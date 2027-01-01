package activity

import (
	"errors"

	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/i18n"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/gamelog"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// ExecuteDriveAction は矢印の入力 input で、運転している乗り物を動かすか向き直る。運転していなければ handled=false
func ExecuteDriveAction(world w.World, input gc.Direction) (handled bool, err error) {
	vehicle, ok := query.DrivenVehicle(world)
	if !ok || !query.PlayerOnVehicleBody(world, vehicle) {
		return false, nil
	}
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return true, err
	}
	comp, ok := NewDriveActivity(world, vehicle, input)
	if !ok {
		return true, nil
	}
	_, err = Execute(comp, player, world)
	return true, err
}

// ExecuteMoveAction は移動アクションを実行する
func ExecuteMoveAction(world w.World, direction gc.Direction) error {
	entity, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}

	if !world.Components.GridElement.Has(entity) {
		return errors.New("player has no GridElement component")
	}

	// 運転している間に歩いたら車体を停める
	if vehicle, ok := query.DrivenVehicle(world); ok {
		lifecycle.StopDriving(world, vehicle)
		gamelog.New(query.GetGameLog(world)).Markup(query.T(world, "You started walking and stopped driving.")).Log()
	}

	gridElement := world.Components.GridElement.Get(entity)
	current := gridElement.Coord

	next := current.Add(direction.GetDelta())

	// 移動先の同居 Interactable を全て見て、OnCollision 方式のものを自動実行する。ポータルのような
	// Manual 単独の Interactable が同じタイルに同居しても、NPC の会話などの OnCollision を取りこぼさない。
	targetGrid := &gc.GridElement{Coord: next}
	for _, interactableEntity := range interactablesAtSameTile(world, targetGrid) {
		interactable := world.Components.Interactable.Get(interactableEntity)
		for _, interaction := range interactable.Interactions {
			collides := InteractionSpecOf(interaction).collides
			if collides == nil || !collides(world, entity, interactableEntity) {
				continue
			}
			_, err := ExecuteInteraction(entity, interactableEntity, interaction, world)
			return err
		}
	}

	if !query.CanMoveTo(world, next, current, entity) {
		logBlockers(world, next)
		return nil
	}
	destination := gc.GridElement{Coord: next}
	// 重量超過はプレイヤーの通常状態。Execute はユーザ起因の失敗を gamelog へ出したうえで
	// err=nil を返すため、壁への歩き込みと同じく no-op になる
	_, err = Execute(NewMoveActivity(destination), entity, world)
	return err
}

// logBlockers は c で通行を塞ぐタイルと置物の名前を出す。黙って止まると、何に塞がれたか分からないため。
// 移動キーは押し続けるとリピートし、止まってもターンが進まないので、前の歩き込みで出した文が最新の行なら重ねない
func logBlockers(world w.World, c plane.Coord[consts.Tile]) {
	var msgs []string
	query.ForEachImpassable(world, func(e ecs.Entity) {
		if world.Components.GridElement.Get(e).Coord == c {
			msgs = append(msgs, query.T(world, "%s is here.", query.GetEntityName(e, world)))
		}
	})
	if len(msgs) == 0 {
		return
	}
	last := query.GetGameLog(world).GetRecentEntries(1)
	if len(last) == 1 && last[0].Text() == (gamelog.LogEntry{Fragments: gamelog.ParseMarkup(msgs[len(msgs)-1])}).Text() {
		return
	}
	for _, msg := range msgs {
		gamelog.New(query.GetGameLog(world)).Markup(msg).Log()
	}
}

// ExecuteWaitAction は待機アクションを実行する
func ExecuteWaitAction(world w.World) error {
	entity, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}

	_, err = Execute(NewWaitActivity(1), entity, world)
	return err
}

// interactablesAtSameTile は指定タイルにある生存 Interactable を全て返す。同一タイルにポータルと
// NPC のように複数の Interactable が同居しうるため、先着1件でなく全件を返して取りこぼしを防ぐ。
func interactablesAtSameTile(world w.World, targetGrid *gc.GridElement) []ecs.Entity {
	var found []ecs.Entity
	interactableQuery := query.ActiveFilter2[gc.GridElement, gc.Interactable](world).Without(ecs.C[gc.Dead]()).Query()
	for interactableQuery.Next() {
		entity := interactableQuery.Entity()
		ge := world.Components.GridElement.Get(entity)
		// 直上タイルのみ
		if ge.X == targetGrid.X && ge.Y == targetGrid.Y {
			found = append(found, entity)
		}
	}
	return found
}

// GetAllInteractiveInteractablesInRange は範囲内の生存 Interactable を返す。Manual と OnCollision が対象。
// 死体を含めると再攻撃で不変条件違反になるため除外する
func GetAllInteractiveInteractablesInRange(world w.World, targetGrid *gc.GridElement) []ecs.Entity {
	var results []ecs.Entity

	rangeQuery := query.ActiveFilter2[gc.GridElement, gc.Interactable](world).Without(ecs.C[gc.Dead]()).Query()
	for rangeQuery.Next() {
		entity := rangeQuery.Entity()
		interactable := world.Components.Interactable.Get(entity)
		gridElement := world.Components.GridElement.Get(entity)

		for _, interaction := range interactable.Interactions {
			config := InteractionSpecOf(interaction).Config
			if (config.ActivationWay == gc.ActivationWayManual || config.ActivationWay == gc.ActivationWayOnCollision) &&
				query.IsInActivationRange(targetGrid, gridElement, config.ActivationRange) {
				results = append(results, entity)
				break // 同じエンティティを重複追加しない
			}
		}
	}

	return results
}

// GetDirectionLabel はプレイヤーからターゲットへの方向ラベルを取得する
func GetDirectionLabel(playerGrid, targetGrid *gc.GridElement) i18n.Msgid {
	d := targetGrid.Sub(playerGrid.Coord)

	if d.X == 0 && d.Y == 0 {
		return "here"
	}

	// 8方向を判定
	if d.Y < 0 {
		if d.X < 0 {
			return "upper left"
		} else if d.X > 0 {
			return "upper right"
		}
		return "up"
	} else if d.Y > 0 {
		if d.X < 0 {
			return "lower left"
		} else if d.X > 0 {
			return "lower right"
		}
		return "down"
	}
	if d.X < 0 {
		return "left"
	}
	return "right"
}

// showTileInteractionMessage は範囲内の全Manual相互作用のメッセージと、足元の置物を表示する
func showTileInteractionMessage(world w.World, playerGrid *gc.GridElement) {
	entities := GetAllInteractiveInteractablesInRange(world, playerGrid)
	// 同一スタックは1行にまとめる。床の同種エンティティごとに重複ログを出さない
	loggedItemStacks := map[query.StackKey]bool{}
	logged := map[ecs.Entity]bool{}
	for _, entity := range entities {
		interactable := world.Components.Interactable.Get(entity)
		entityGrid := world.Components.GridElement.Get(entity)
		for _, interaction := range interactable.Interactions {
			spec := InteractionSpecOf(interaction)
			if spec.Config.ActivationWay != gc.ActivationWayManual || spec.hereMessage == nil {
				continue
			}
			// 実体はいずれかの相互作用で範囲内だが、ログはこの相互作用自身の範囲を満たすときだけ出す。
			// 別の相互作用で範囲入りした実体の、直上専用ログを隣接で出さない
			if !query.IsInActivationRange(playerGrid, entityGrid, spec.Config.ActivationRange) {
				continue
			}
			if key, ok := query.StackKeyOf(world, entity); ok {
				if loggedItemStacks[key] {
					continue
				}
				loggedItemStacks[key] = true
			}
			gamelog.New(query.GetGameLog(world)).Markup(spec.hereMessage(world, entity)).Log()
			logged[entity] = true
		}
	}

	// 置物は通れて殴れても足元の相互作用を持たないので、乗ったことが分かるよう名前を出す。
	// ワープのように専用の文を出した置物は重ねて出さない。開いた扉は通り道、車体の部品は乗り物の一部なので出さない
	q := query.ActiveFilter2[gc.GridElement, gc.Prop](world).Without(ecs.C[gc.Dead](), ecs.C[gc.Door](), ecs.C[gc.Deployable]()).Query()
	for q.Next() {
		e := q.Entity()
		if world.Components.GridElement.Get(e).Coord != playerGrid.Coord || logged[e] {
			continue
		}
		gamelog.New(query.GetGameLog(world)).
			Markup(query.T(world, "%s is here.", query.GetEntityName(e, world))).
			Log()
	}
}
