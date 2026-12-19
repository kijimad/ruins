package query

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
)

func TestGetEntityWeight(t *testing.T) {
	t.Parallel()

	t.Run("Weightなしのエンティティは0", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		e := world.ECS.NewEntity()
		assert.Equal(t, consts.Milligram(0), GetEntityWeight(world, e))
	})

	t.Run("単体アイテム", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		e := world.ECS.NewEntity()
		world.Components.Weight.Add(e, &gc.Weight{Milligram: consts.MustParseWeight("1.5 kg")})
		assert.Equal(t, consts.MustParseWeight("1.5 kg"), GetEntityWeight(world, e))
	})

	t.Run("1個1エンティティなので重量は個数を掛けない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		e := world.ECS.NewEntity()
		world.Components.Weight.Add(e, &gc.Weight{Milligram: consts.MustParseWeight("0.5 kg")})
		assert.Equal(t, consts.MustParseWeight("0.5 kg"), GetEntityWeight(world, e))
	})
}

func TestCarriedWeight(t *testing.T) {
	t.Parallel()
	t.Run("バックパック内の単一アイテム", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()

		item := world.ECS.NewEntity()
		world.Components.Weight.Add(item, &gc.Weight{Milligram: consts.MustParseWeight("1 kg")})
		world.Components.LocationInBackpack.Add(item, &gc.LocationInBackpack{Owner: player})

		weight := CarriedWeight(world, player)
		assert.Equal(t, consts.MustParseWeight("1 kg"), weight)
	})

	t.Run("バックパック内の複数アイテム", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()

		item1 := world.ECS.NewEntity()
		world.Components.Weight.Add(item1, &gc.Weight{Milligram: consts.MustParseWeight("1 kg")})
		world.Components.LocationInBackpack.Add(item1, &gc.LocationInBackpack{Owner: player})

		item2 := world.ECS.NewEntity()
		world.Components.Weight.Add(item2, &gc.Weight{Milligram: consts.MustParseWeight("2 kg")})
		world.Components.LocationInBackpack.Add(item2, &gc.LocationInBackpack{Owner: player})

		weight := CarriedWeight(world, player)
		assert.Equal(t, consts.MustParseWeight("3 kg"), weight)
	})

	t.Run("同種5個は各エンティティの重量を合算する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()

		for range 5 {
			item := world.ECS.NewEntity()
			world.Components.Weight.Add(item, &gc.Weight{Milligram: consts.MustParseWeight("0.5 kg")})
			world.Components.LocationInBackpack.Add(item, &gc.LocationInBackpack{Owner: player})
		}

		weight := CarriedWeight(world, player)
		assert.Equal(t, consts.MustParseWeight("2.5 kg"), weight)
	})

	t.Run("装備中のアイテム", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()

		item := world.ECS.NewEntity()
		world.Components.Weight.Add(item, &gc.Weight{Milligram: consts.MustParseWeight("3 kg")})
		world.Components.LocationEquipped.Add(item, &gc.LocationEquipped{
			Owner:         player,
			EquipmentSlot: gc.SlotHead,
		})

		weight := CarriedWeight(world, player)
		assert.Equal(t, consts.MustParseWeight("3 kg"), weight)
	})

	t.Run("バックパックと装備の合計", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()

		item1 := world.ECS.NewEntity()
		world.Components.Weight.Add(item1, &gc.Weight{Milligram: consts.MustParseWeight("1 kg")})
		world.Components.LocationInBackpack.Add(item1, &gc.LocationInBackpack{Owner: player})

		item2 := world.ECS.NewEntity()
		world.Components.Weight.Add(item2, &gc.Weight{Milligram: consts.MustParseWeight("3 kg")})
		world.Components.LocationEquipped.Add(item2, &gc.LocationEquipped{
			Owner:         player,
			EquipmentSlot: gc.SlotHead,
		})

		weight := CarriedWeight(world, player)
		assert.Equal(t, consts.MustParseWeight("4 kg"), weight)
	})

	t.Run("他のプレイヤーの装備は含まない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player1 := world.ECS.NewEntity()
		player2 := world.ECS.NewEntity()

		item := world.ECS.NewEntity()
		world.Components.Weight.Add(item, &gc.Weight{Milligram: consts.MustParseWeight("3 kg")})
		world.Components.LocationEquipped.Add(item, &gc.LocationEquipped{
			Owner:         player2,
			EquipmentSlot: gc.SlotHead,
		})

		weight := CarriedWeight(world, player1)
		assert.Equal(t, consts.Milligram(0), weight)
	})

	t.Run("フィールド上のアイテムは含まない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()

		item := world.ECS.NewEntity()
		world.Components.Weight.Add(item, &gc.Weight{Milligram: consts.MustParseWeight("5 kg")})
		world.Components.LocationOnField.Add(item, &gc.LocationOnField{})

		weight := CarriedWeight(world, player)
		assert.Equal(t, consts.Milligram(0), weight)
	})

	t.Run("収納内のアイテム", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		storage := world.ECS.NewEntity()

		item := world.ECS.NewEntity()
		world.Components.Weight.Add(item, &gc.Weight{Milligram: consts.MustParseWeight("2 kg")})
		world.Components.LocationInStorage.Add(item, &gc.LocationInStorage{Owner: storage})

		weight := CarriedWeight(world, storage)
		assert.Equal(t, consts.MustParseWeight("2 kg"), weight)
	})
}

func TestCarryLimit(t *testing.T) {
	t.Parallel()
	t.Run("筋力から運べる重さを導く", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()
		world.Components.Abilities.Add(player, &gc.Abilities{
			Strength: gc.Ability{Base: 10},
		})

		limit, ok := CarryLimit(world, player)
		assert.True(t, ok)
		assert.Equal(t, consts.MustParseWeight("30 kg"), limit) // 10 + 10*2
	})

	t.Run("重量スキルによる倍率が適用される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()
		world.Components.Abilities.Add(player, &gc.Abilities{
			Strength: gc.Ability{Base: 10},
		})
		// 重量Lv10と筋力10: 倍率 = 100 + 10*4 + 10 = 150 → 基本(30.0) * 150/100 = 45.0
		skills := gc.NewSkills()
		skills.Get("weight_bearing").Value = 10
		world.Components.Skills.Add(player, skills)

		limit, _ := CarryLimit(world, player)
		assert.Equal(t, consts.MustParseWeight("45 kg"), limit)
	})

	t.Run("装備の筋力の補正も足す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()
		world.Components.Abilities.Add(player, &gc.Abilities{
			Strength: gc.Ability{Base: 10},
		})
		belt := world.ECS.NewEntity()
		world.Components.Wearable.Add(belt, &gc.Wearable{EquipBonus: gc.EquipBonus{Strength: 5}})
		world.Components.LocationEquipped.Add(belt, &gc.LocationEquipped{Owner: player})

		limit, _ := CarryLimit(world, player)
		assert.Equal(t, consts.MustParseWeight("40 kg"), limit) // 10 + 15*2
	})

	t.Run("能力値を持たなければ偽", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		storage := world.ECS.NewEntity()
		world.Components.StorageCapacity.Add(storage, &gc.StorageCapacity{Max: consts.MustParseWeight("20 kg")})

		limit, ok := CarryLimit(world, storage)
		assert.False(t, ok)
		assert.Equal(t, consts.Milligram(0), limit)
	})
}
