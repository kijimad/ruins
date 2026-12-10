package query

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
)

// setExhaustedFatigue は過労の疲労を付ける。効果は保存された不調でなく、量から読み取り時に導出される
func setExhaustedFatigue(world w.World, entity ecs.Entity) {
	world.Components.Fatigue.Add(entity, &gc.Fatigue{Current: 900, Max: 1000})
}

func TestProficiencyValue_疲労は武器命中を下げる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	entity := world.ECS.NewEntity()
	world.Components.Skills.Add(entity, gc.NewSkills())

	base := int(ProficiencyValue(world, entity, rawschema.ProficiencyIdSwordAccuracy))

	// 過労は中度で意識を20下げ、操作機能80%が命中へ乗る
	setExhaustedFatigue(world, entity)
	tired := int(ProficiencyValue(world, entity, rawschema.ProficiencyIdSwordAccuracy))

	assert.Equal(t, base*80/100, tired, "過労で命中が80%に下がる")
}

func TestProficiencyValue_疲労は命中以外に効かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	entity := world.ECS.NewEntity()
	world.Components.Skills.Add(entity, gc.NewSkills())
	setExhaustedFatigue(world, entity)

	// ProfMaxWeight は身体機能を畳まないので、全身性の低下では変わらない
	assert.Equal(t, int(world.Resources.SkillDefs.ProficiencyValue(gc.NewSkills(), nil, gc.HealthyBodyFuncs(), rawschema.ProficiencyIdMaxWeight)),
		int(ProficiencyValue(world, entity, rawschema.ProficiencyIdMaxWeight)), "身体機能を畳まない倍率キーは全身性で変わらない")
}

func TestProficiencySources_疲労の内訳が値と一致する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	entity := world.ECS.NewEntity()
	world.Components.Skills.Add(entity, gc.NewSkills())
	setExhaustedFatigue(world, entity)

	value := int(ProficiencyValue(world, entity, rawschema.ProficiencyIdSwordAccuracy))
	sum := int(consts.PercentBase)
	var sawBodyFunc bool
	for _, s := range ProficiencySources(world, entity, rawschema.ProficiencyIdSwordAccuracy) {
		sum += s.Value
		// 疲労は意識を下げ、命中は操作機能の畳み込みとして内訳に載る
		if s.Kind == gc.SourceBodyFunc {
			sawBodyFunc = true
		}
	}
	assert.Equal(t, value, sum, "内訳の合計は値に一致する")
	assert.True(t, sawBodyFunc, "疲労が下げた身体機能の内訳が載る")
}

func TestProficiencySources_Skillsが無ければnilを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	entity := world.ECS.NewEntity()

	sources := ProficiencySources(world, entity, rawschema.ProficiencyIdSwordAccuracy)

	assert.Nil(t, sources, "Skillsが無ければ内訳は空")
}

func TestAttackTypeName_表にあれば訳した表示名を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := AttackTypeName(world, rawschema.AttackCategorySword)

	assert.Equal(t, T(world, "Sword"), got)
}

func TestAttackTypeName_表に無ければidをそのまま返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := AttackTypeName(world, rawschema.AttackCategory("no_such_category"))

	assert.Equal(t, "no_such_category", got)
}

func TestSkillName_訳した表示名を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got := SkillName(world, rawschema.SkillId("sword"))

	assert.Equal(t, T(world, "Swordsmanship"), got)
}
