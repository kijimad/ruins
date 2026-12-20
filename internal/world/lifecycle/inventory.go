package lifecycle

import (
	"errors"
	"fmt"

	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

var (
	// errZeroCountChange は個数の変化量が0のときに返す
	errZeroCountChange = errors.New("count change must not be zero")
	// errInsufficientItemCount は所持数を超えて減らそうとしたときに返す
	errInsufficientItemCount = errors.New("insufficient item count")
	// errNoStackLocation はバックパックにも収納にもないアイテムを増やそうとしたときに返す
	errNoStackLocation = errors.New("cannot add to stack: entity has no backpack or storage location")
	// errStackNotFound は未所持のスタックアイテムを減らそうとしたときに返す
	errStackNotFound = errors.New("stackable item not found")
)

// ChangeItemCount は entity が属するスタックの個数を delta だけ増減する。
// 個数は保存しないので、増加は同種を delta 個生成し、減少は同一スタックのエンティティを
// |delta| 個取り除く。1個1エンティティのため、これがスタック数の変更になる。
func ChangeItemCount(world w.World, entity ecs.Entity, delta int) error {
	if delta == 0 {
		return errZeroCountChange
	}

	if delta > 0 {
		if err := addToStack(world, entity, delta); err != nil {
			return err
		}
	} else {
		if err := removeFromStack(world, entity, -delta); err != nil {
			return err
		}
	}

	return nil
}

// removeFromStack は entity と同一スタックのエンティティを n 個取り除く。在庫が足りなければエラー。
func removeFromStack(world w.World, entity ecs.Entity, n int) error {
	members := query.StackMembers(world, entity)
	if n > len(members) {
		return fmt.Errorf("%w: have=%d, remove=%d", errInsufficientItemCount, len(members), n)
	}
	for i := range n {
		RemoveItem(world, members[i])
	}
	return nil
}

// addToStack は entity と同じ位置へ同種のアイテムを n 個生成する。腐敗品は生成直後の鮮度になる。
func addToStack(world w.World, entity ecs.Entity, n int) error {
	id := rawschema.ItemId(world.Components.RawID.Get(entity).ID)
	switch {
	case world.Components.LocationInBackpack.Has(entity):
		owner := world.Components.LocationInBackpack.Get(entity).Owner
		for range n {
			e, err := spawnItemBase(world, id)
			if err != nil {
				return err
			}
			if err := MoveToBackpack(world, e, owner); err != nil {
				return err
			}
		}
	case world.Components.LocationInStorage.Has(entity):
		owner := world.Components.LocationInStorage.Get(entity).Owner
		for range n {
			e, err := spawnItemBase(world, id)
			if err != nil {
				return err
			}
			if err := MoveToStorage(world, e, owner); err != nil {
				return err
			}
		}
	default:
		return errNoStackLocation
	}
	return nil
}

// ChangeStackCount は owner のバックパックにある指定した名前のスタックアイテムの数量を変更する。
// amount が正の場合は増加、負の場合は減少する。束が無いときの増加は owner のバックパックに作る。
// 束は FindStackInInventory で選ぶので、使いかけの物と病気を起こしうる鮮度の段階の物は数えない。
// そうした束しか無いときの減少は errStackNotFound になる
func ChangeStackCount(world w.World, owner ecs.Entity, name rawschema.ItemId, amount int) error {
	if amount == 0 {
		return errZeroCountChange
	}

	entity, found := query.FindStackInInventory(world, owner, name)
	if found {
		return ChangeItemCount(world, entity, amount)
	}

	if amount < 0 {
		return fmt.Errorf("%w: %s", errStackNotFound, name)
	}

	_, err := SpawnItemInBackpack(world, name, amount, owner)
	return err
}
