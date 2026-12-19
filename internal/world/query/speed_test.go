package query

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
)

func TestCalculateSpeed(t *testing.T) {
	t.Parallel()

	t.Run("基本Speed（能力値なし）", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()

		speed := CalculateSpeed(world, entity)
		// 基本値100、能力値なし
		assert.Equal(t, 100, speed)
	})

	t.Run("能力値によるボーナス", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		world.Components.Abilities.Add(entity, &gc.Abilities{
			Agility:   gc.Ability{Base: 10},
			Dexterity: gc.Ability{Base: 5},
		})

		speed := CalculateSpeed(world, entity)
		// 基本100 + AGI*2 (20) + DEX*1 (5) = 125
		assert.Equal(t, 125, speed)
	})

	t.Run("飢餓は速度を下げる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		// 飢餓は意識を20下げ、歩行80%が速度へ乗る。効果は量から読み取り時に導出される
		world.Components.Hunger.Add(entity, &gc.Hunger{Current: 20, Max: 100})

		speed := CalculateSpeed(world, entity)
		// 素の速度100 × 歩行80% = 80
		assert.Equal(t, 80, speed)
	})

	t.Run("能力の素速度に飢餓が乗算で乗る", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		world.Components.Abilities.Add(entity, &gc.Abilities{
			Agility:   gc.Ability{Base: 10},
			Dexterity: gc.Ability{Base: 5},
		})
		world.Components.Hunger.Add(entity, &gc.Hunger{Current: 20, Max: 100})

		speed := CalculateSpeed(world, entity)
		// 素の速度 100 + AGI*2(20) + DEX*1(5) = 125。歩行80%が乗算で掛かり 125*80% = 100
		assert.Equal(t, 100, speed)
	})

	t.Run("過積載によるペナルティ", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		world.Components.Abilities.Add(entity, &gc.Abilities{}) // 運べる重さは基本の10kg
		load := world.ECS.NewEntity()
		world.Components.Weight.Add(load, &gc.Weight{Milligram: consts.MustParseWeight("15 kg")}) // 50%超過
		world.Components.LocationInBackpack.Add(load, &gc.LocationInBackpack{Owner: entity})

		speed := CalculateSpeed(world, entity)
		// 基本100 - 超過ペナルティ(50*25/100=12) = 88
		assert.Equal(t, 88, speed)
	})

	t.Run("体温異常によるペナルティ", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// lifecycleに依存しないよう手動でエンティティを構築する
		abils := &gc.Abilities{
			Vitality:  gc.Ability{Base: 10},
			Strength:  gc.Ability{Base: 8},
			Sensation: gc.Ability{Base: 7},
			Dexterity: gc.Ability{Base: 6},
			Agility:   gc.Ability{Base: 9},
			Defense:   gc.Ability{Base: 5},
		}
		skills := gc.NewSkills()
		hs := &gc.HealthStatus{}

		entity := world.ECS.NewEntity()
		world.Components.Player.Add(entity, &gc.Player{})
		world.Components.Abilities.Add(entity, abils)
		world.Components.Skills.Add(entity, skills)
		world.Components.HealthStatus.Add(entity, hs)

		// 通常時のSpeedを記録
		normalSpeed := CalculateSpeed(world, entity)

		// 低体温を付ける。Add で hs は格納先へコピーされ別物になるので、
		// ローカルの hs でなく Get で格納先を取り直して書き換える
		world.Components.HealthStatus.Get(entity).Parts[gc.BodyPartWholeBody].SetCondition(gc.HealthCondition{
			Type:     gc.ConditionType("hypothermia"),
			Severity: gc.SeverityMedium,
		})

		coldSpeed := CalculateSpeed(world, entity)
		t.Logf("normalSpeed=%d coldSpeed=%d", normalSpeed, coldSpeed)
		assert.Less(t, coldSpeed, normalSpeed, "低体温によりSpeedが低下するべき")
	})

	t.Run("複合ペナルティで最小値に達する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		world.Components.Hunger.Add(entity, &gc.Hunger{Current: 5, Max: 100}) // 飢餓(-20)
		world.Components.Abilities.Add(entity, &gc.Abilities{})               // 運べる重さは基本の10kg
		load := world.ECS.NewEntity()
		world.Components.Weight.Add(load, &gc.Weight{Milligram: consts.MustParseWeight("40 kg")}) // 大幅超過（最大-75）
		world.Components.LocationInBackpack.Add(load, &gc.LocationInBackpack{Owner: entity})

		speed := CalculateSpeed(world, entity)
		// ペナルティが大きくても最小値25を下回らない
		assert.Equal(t, 25, speed)
	})
}

func TestOverweightPenalty(t *testing.T) {
	t.Parallel()

	t.Run("超過なし", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		world.Components.Abilities.Add(entity, &gc.Abilities{}) // 運べる重さは基本の10kg
		load := world.ECS.NewEntity()
		world.Components.Weight.Add(load, &gc.Weight{Milligram: consts.MustParseWeight("8 kg")})
		world.Components.LocationInBackpack.Add(load, &gc.LocationInBackpack{Owner: entity})

		limit, _ := CarryLimit(world, entity)
		penalty := overweightPenalty(limit, CarriedWeight(world, entity))
		assert.Equal(t, 0, penalty)
	})

	t.Run("50%超過", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		world.Components.Abilities.Add(entity, &gc.Abilities{}) // 運べる重さは基本の10kg
		load := world.ECS.NewEntity()
		world.Components.Weight.Add(load, &gc.Weight{Milligram: consts.MustParseWeight("15 kg")})
		world.Components.LocationInBackpack.Add(load, &gc.LocationInBackpack{Owner: entity})

		limit, _ := CarryLimit(world, entity)
		penalty := overweightPenalty(limit, CarriedWeight(world, entity))
		// 50 * 25 / 100 = 12.5 -> -12
		assert.Equal(t, -12, penalty)
	})

	t.Run("最大ペナルティ", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		world.Components.Abilities.Add(entity, &gc.Abilities{}) // 運べる重さは基本の10kg
		load := world.ECS.NewEntity()
		world.Components.Weight.Add(load, &gc.Weight{Milligram: consts.MustParseWeight("50 kg")}) // 400%超過
		world.Components.LocationInBackpack.Add(load, &gc.LocationInBackpack{Owner: entity})

		limit, _ := CarryLimit(world, entity)
		penalty := overweightPenalty(limit, CarriedWeight(world, entity))
		// 最大-75
		assert.Equal(t, -75, penalty)
	})

	t.Run("敵にもバックパックの重さで当たる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		enemy := world.ECS.NewEntity()
		world.Components.FactionEnemy.Add(enemy, &gc.FactionEnemy{})
		world.Components.Abilities.Add(enemy, &gc.Abilities{}) // 運べる重さは基本の10kg
		load := world.ECS.NewEntity()
		world.Components.Weight.Add(load, &gc.Weight{Milligram: consts.MustParseWeight("15 kg")})
		world.Components.LocationInBackpack.Add(load, &gc.LocationInBackpack{Owner: enemy})

		limit, _ := CarryLimit(world, enemy)
		assert.Equal(t, -12, overweightPenalty(limit, CarriedWeight(world, enemy)))
	})

	t.Run("能力値を持たなければ当たらない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		load := world.ECS.NewEntity()
		world.Components.Weight.Add(load, &gc.Weight{Milligram: consts.MustParseWeight("15 kg")})
		world.Components.LocationInBackpack.Add(load, &gc.LocationInBackpack{Owner: entity})

		limit, _ := CarryLimit(world, entity)
		assert.Equal(t, 0, overweightPenalty(limit, CarriedWeight(world, entity)))
	})
}
