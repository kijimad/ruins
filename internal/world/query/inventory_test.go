package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
)

func TestFindStackInInventory_名前が一致するバックパック内アイテムを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	owner := world.ECS.NewEntity()
	item := world.ECS.NewEntity()
	world.Components.LocationInBackpack.Add(item, &gc.LocationInBackpack{Owner: owner})
	world.Components.Name.Add(item, &gc.Name{Name: "回復薬"})
	world.Components.ItemSource.Add(item, &gc.ItemSource{ID: "回復薬"})

	got, found := query.FindStackInInventory(world, owner, "回復薬")
	assert.True(t, found)
	assert.Equal(t, item, got)
}

func TestFindStackInInventory_ほかの者のバックパックは対象外(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	owner := world.ECS.NewEntity()
	other := world.ECS.NewEntity()
	item := world.ECS.NewEntity()
	world.Components.LocationInBackpack.Add(item, &gc.LocationInBackpack{Owner: other})
	world.Components.ItemSource.Add(item, &gc.ItemSource{ID: "回復薬"})

	_, found := query.FindStackInInventory(world, owner, "回復薬")
	assert.False(t, found)
}

func TestFindStackInInventory_名前が一致しなければ見つからない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	owner := world.ECS.NewEntity()
	item := world.ECS.NewEntity()
	world.Components.LocationInBackpack.Add(item, &gc.LocationInBackpack{Owner: owner})
	world.Components.Name.Add(item, &gc.Name{Name: "回復薬"})

	_, found := query.FindStackInInventory(world, owner, "毒薬")
	assert.False(t, found)
}

func TestFindStackInInventory_スタックでなければ対象外(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	owner := world.ECS.NewEntity()
	item := world.ECS.NewEntity()
	world.Components.LocationInBackpack.Add(item, &gc.LocationInBackpack{Owner: owner})
	world.Components.Name.Add(item, &gc.Name{Name: "回復薬"})

	_, found := query.FindStackInInventory(world, owner, "回復薬")
	assert.False(t, found)
}

func TestFindStackInInventory_バックパック内でなければ対象外(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	owner := world.ECS.NewEntity()
	item := world.ECS.NewEntity()
	world.Components.Name.Add(item, &gc.Name{Name: "回復薬"})

	_, found := query.FindStackInInventory(world, owner, "回復薬")
	assert.False(t, found)
}

func TestFindStackInInventory_ほかの者のバックパックの物は返さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	owner, other := world.ECS.NewEntity(), world.ECS.NewEntity()
	item := world.ECS.NewEntity()
	world.Components.LocationInBackpack.Add(item, &gc.LocationInBackpack{Owner: other})
	world.Components.ItemSource.Add(item, &gc.ItemSource{ID: "回復薬"})

	_, found := query.FindStackInInventory(world, owner, "回復薬")
	assert.False(t, found)
}

func TestFindStackInInventory_病気を起こしうる鮮度の段階の物は選ばない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	owner := world.ECS.NewEntity()
	salmon := func(stages int) ecs.Entity {
		e := world.ECS.NewEntity()
		world.Components.LocationInBackpack.Add(e, &gc.LocationInBackpack{Owner: owner})
		world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "salmon"})
		world.Components.Perishable.Add(e, &gc.Perishable{StageLength: 10, RotAccrued: consts.Turn(stages * 10)})
		return e
	}
	salmon(100)
	_, found := query.FindStackInInventory(world, owner, "salmon")
	assert.False(t, found, "腐った物しか無ければ材料にならない")

	fresh := salmon(0)
	got, found := query.FindStackInInventory(world, owner, "salmon")
	assert.True(t, found)
	assert.Equal(t, fresh, got)
}

func TestFindAmmoInInventory_口径タグが一致するバックパック内弾薬を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	owner := world.ECS.NewEntity()
	ammo := world.ECS.NewEntity()
	world.Components.LocationInBackpack.Add(ammo, &gc.LocationInBackpack{Owner: owner})
	world.Components.Ammo.Add(ammo, &gc.Ammo{AmmoTag: "9mm"})
	world.Components.ItemSource.Add(ammo, &gc.ItemSource{ID: "9mm_fmj"})

	got, found := query.FindAmmoInInventory(world, owner, "9mm", "")
	assert.True(t, found)
	assert.Equal(t, ammo, got)
}

func TestFindAmmoInInventory_口径タグが一致しなければ見つからない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	owner := world.ECS.NewEntity()
	ammo := world.ECS.NewEntity()
	world.Components.LocationInBackpack.Add(ammo, &gc.LocationInBackpack{Owner: owner})
	world.Components.Ammo.Add(ammo, &gc.Ammo{AmmoTag: "9mm"})
	world.Components.ItemSource.Add(ammo, &gc.ItemSource{ID: "9mm_fmj"})

	_, found := query.FindAmmoInInventory(world, owner, "rifle", "")
	assert.False(t, found)
}

func TestFindAmmoInInventory_該当が無ければゼロ値エンティティを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	owner := world.ECS.NewEntity()
	got, found := query.FindAmmoInInventory(world, owner, "shell", "")
	assert.False(t, found)
	assert.Zero(t, got)
}

func TestFindAmmoInInventory_優先する種類があればそれを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	owner := world.ECS.NewEntity()
	ids := []string{"9mm_ap", "9mm_hp", "9mm_fmj"}
	ammos := make([]ecs.Entity, 0, len(ids))
	for _, id := range ids {
		ammo := world.ECS.NewEntity()
		world.Components.LocationInBackpack.Add(ammo, &gc.LocationInBackpack{Owner: owner})
		world.Components.Ammo.Add(ammo, &gc.Ammo{AmmoTag: "9mm"})
		world.Components.ItemSource.Add(ammo, &gc.ItemSource{ID: rawschema.ItemId(id)})
		ammos = append(ammos, ammo)
	}

	got, found := query.FindAmmoInInventory(world, owner, "9mm", "9mm_hp")
	assert.True(t, found)
	assert.Equal(t, ammos[1], got)

	got, found = query.FindAmmoInInventory(world, owner, "9mm", "9mm_jhp")
	assert.True(t, found)
	assert.Equal(t, ammos[0], got, "優先する種類が無く数も同じなら raw id の辞書順で先の弾種を返す")
}

func TestFindAmmoInInventory_ほかの持ち主の弾薬は返さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	owner := world.ECS.NewEntity()
	other := world.ECS.NewEntity()
	ammo := world.ECS.NewEntity()
	world.Components.LocationInBackpack.Add(ammo, &gc.LocationInBackpack{Owner: other})
	world.Components.Ammo.Add(ammo, &gc.Ammo{AmmoTag: "9mm"})
	world.Components.ItemSource.Add(ammo, &gc.ItemSource{ID: "9mm_fmj"})

	_, found := query.FindAmmoInInventory(world, owner, "9mm", "")
	assert.False(t, found)
}

func TestFindAmmoInInventory_同じ数ならraw_idの辞書順で先の弾種を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	owner := world.ECS.NewEntity()
	ids := []string{"9mm_fmj", "9mm_ap"}
	ammos := make([]ecs.Entity, 0, len(ids))
	for _, id := range ids {
		ammo := world.ECS.NewEntity()
		world.Components.LocationInBackpack.Add(ammo, &gc.LocationInBackpack{Owner: owner})
		world.Components.Ammo.Add(ammo, &gc.Ammo{AmmoTag: "9mm"})
		world.Components.ItemSource.Add(ammo, &gc.ItemSource{ID: rawschema.ItemId(id)})
		ammos = append(ammos, ammo)
	}

	got, found := query.FindAmmoInInventory(world, owner, "9mm", "")
	assert.True(t, found)
	assert.Equal(t, ammos[1], got)
}

func TestFindAmmoInInventory_優先する種類が無ければ一番多い弾種を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	owner := world.ECS.NewEntity()
	ids := []string{"9mm_ap", "9mm_fmj", "9mm_fmj"}
	ammos := make([]ecs.Entity, 0, len(ids))
	for _, id := range ids {
		ammo := world.ECS.NewEntity()
		world.Components.LocationInBackpack.Add(ammo, &gc.LocationInBackpack{Owner: owner})
		world.Components.Ammo.Add(ammo, &gc.Ammo{AmmoTag: "9mm"})
		world.Components.ItemSource.Add(ammo, &gc.ItemSource{ID: rawschema.ItemId(id)})
		ammos = append(ammos, ammo)
	}

	got, found := query.FindAmmoInInventory(world, owner, "9mm", "9mm_hp")
	assert.True(t, found)
	assert.Equal(t, ammos[1], got)
}

func TestFindStackInInventory_使いかけの物は選ばず新品を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	owner := world.ECS.NewEntity()
	stick := func(current int) {
		e := world.ECS.NewEntity()
		world.Components.LocationInBackpack.Add(e, &gc.LocationInBackpack{Owner: owner})
		world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "wooden_stick"})
		world.Components.Charge.Add(e, &gc.Charge{Max: 80, Current: current})
	}
	stick(40)
	_, found := query.FindStackInInventory(world, owner, "wooden_stick")
	assert.False(t, found, "使いかけの物しか無ければ材料にならない")

	stick(80)
	got, found := query.FindStackInInventory(world, owner, "wooden_stick")
	assert.True(t, found)
	assert.Equal(t, 80, world.Components.Charge.Get(got).Current, "新品を返す")
}

func TestLoadedAmmoName_装填中の弾薬名を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	fire := &gc.Fire{LoadedAmmo: "9mm_fmj"}

	got := query.LoadedAmmoName(world, fire)

	assert.Equal(t, query.T(world, "9mm FMJ"), got)
}

func TestLoadedAmmoName_該当アイテムが無ければidをそのまま返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	fire := &gc.Fire{LoadedAmmo: "no_such_item"}

	got := query.LoadedAmmoName(world, fire)

	assert.Equal(t, "no_such_item", got)
}

func TestItemLabel(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	battery := world.ECS.NewEntity()
	world.Components.Name.Add(battery, &gc.Name{Name: "Battery"})
	world.Components.EnergyStore.Add(battery, &gc.EnergyStore{Kind: rawschema.EnergyKindElectric, Amount: 750})
	lantern := world.ECS.NewEntity()
	world.Components.Name.Add(lantern, &gc.Name{Name: "Lantern"})
	world.Components.EnergyStore.Add(lantern, &gc.EnergyStore{Kind: rawschema.EnergyKindOil, Amount: 600})
	world.Components.Switch.Add(lantern, &gc.Switch{})
	stone := world.ECS.NewEntity()
	world.Components.Name.Add(stone, &gc.Name{Name: "Stone"})

	assert.Equal(t, []string{
		"2 Battery (750)",
		"Lantern (600) (" + query.T(world, "Switched off") + ")",
		"Stone",
	}, []string{query.ItemLabel(world, battery, 2), query.ItemLabel(world, lantern, 1), query.ItemLabel(world, stone, 1)})
}
