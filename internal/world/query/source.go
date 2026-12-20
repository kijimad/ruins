package query

import (
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// GetEntityID は実体を生んだ行の id を、表を問わず返す。種類の違う実体どうしを比べる所と並べる所に使う。
// 行から生まれていなければ空文字を返す。空文字どうしは等しいので、比べる側で除く。行を引くときは種類ごとのコンポーネントを読む
func GetEntityID(world w.World, entity ecs.Entity) string {
	if !world.ECS.Alive(entity) {
		return ""
	}
	c := world.Components
	switch {
	case c.ItemSource.Has(entity):
		return string(c.ItemSource.Get(entity).ID)
	case c.PropSource.Has(entity):
		return string(c.PropSource.Get(entity).ID)
	case c.TileSource.Has(entity):
		return string(c.TileSource.Get(entity).ID)
	case c.MemberSource.Has(entity):
		return string(c.MemberSource.Get(entity).ID)
	case c.DecorSource.Has(entity):
		return string(c.DecorSource.Get(entity).ID)
	case c.CubeSource.Has(entity):
		return string(c.CubeSource.Get(entity).ID)
	}
	return ""
}

// ItemIDOf は実体を生んだアイテムの行の id を返す。アイテムの行から生まれていなければ ok は偽
func ItemIDOf(world w.World, entity ecs.Entity) (rawschema.ItemId, bool) {
	if !world.ECS.Alive(entity) || !world.Components.ItemSource.Has(entity) {
		return "", false
	}
	return world.Components.ItemSource.Get(entity).ID, true
}

// PropIDOf は実体を生んだ置物の行の id を返す。置物の行から生まれていなければ ok は偽
func PropIDOf(world w.World, entity ecs.Entity) (rawschema.PropId, bool) {
	if !world.ECS.Alive(entity) || !world.Components.PropSource.Has(entity) {
		return "", false
	}
	return world.Components.PropSource.Get(entity).ID, true
}

// TileIDOf は実体を生んだタイルの行の id を返す。タイルの行から生まれていなければ ok は偽
func TileIDOf(world w.World, entity ecs.Entity) (rawschema.TileId, bool) {
	if !world.ECS.Alive(entity) || !world.Components.TileSource.Has(entity) {
		return "", false
	}
	return world.Components.TileSource.Get(entity).ID, true
}

// MemberIDOf は実体を生んだ member の行の id を返す。member の行から生まれていなければ ok は偽
func MemberIDOf(world w.World, entity ecs.Entity) (rawschema.MemberId, bool) {
	if !world.ECS.Alive(entity) || !world.Components.MemberSource.Has(entity) {
		return "", false
	}
	return world.Components.MemberSource.Get(entity).ID, true
}

// CommandTableOf は entity の member の行が持つ攻撃表の id を返す。member の行から生まれていないか、行が攻撃表を持たなければ ok は偽。
// MemberSource の行が raw に無ければ、整合性の誤りとして error を返す
func CommandTableOf(world w.World, entity ecs.Entity) (rawschema.CommandTableId, bool, error) {
	member, ok, err := memberRowOf(world, entity)
	if err != nil || !ok || member.CommandTableId == nil {
		return "", false, err
	}
	return *member.CommandTableId, true, nil
}

// DropTableOf は entity の member の行が持つドロップ表の id を返す。member の行から生まれていないか、行がドロップ表を持たなければ ok は偽。
// MemberSource の行が raw に無ければ、整合性の誤りとして error を返す
func DropTableOf(world w.World, entity ecs.Entity) (rawschema.DropTableId, bool, error) {
	member, ok, err := memberRowOf(world, entity)
	if err != nil || !ok || member.DropTableId == nil {
		return "", false, err
	}
	return *member.DropTableId, true, nil
}

func memberRowOf(world w.World, entity ecs.Entity) (rawschema.Member, bool, error) {
	id, ok := MemberIDOf(world, entity)
	if !ok {
		return rawschema.Member{}, false, nil
	}
	member, err := raw.FindMember(world.Resources.RawMaster, id)
	if err != nil {
		return rawschema.Member{}, false, err
	}
	return member, true, nil
}
