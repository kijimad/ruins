package raw

import (
	"testing"

	"github.com/kijimaD/ruins/internal/colors"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseTargetType(t *testing.T) {
	t.Parallel()

	t.Run("空文字列はゼロ値を返す", func(t *testing.T) {
		t.Parallel()
		result := parseTargetType("", "SINGLE")
		assert.Equal(t, gc.TargetType{}, result)
	})

	t.Run("正常な値を変換する", func(t *testing.T) {
		t.Parallel()
		result := parseTargetType("ENEMY", "SINGLE")
		assert.Equal(t, rawschema.TargetGroupENEMY, result.TargetGroup)
		assert.Equal(t, rawschema.SINGLE, result.TargetNum)
	})

	t.Run("ALLYとALLの組み合わせ", func(t *testing.T) {
		t.Parallel()
		result := parseTargetType("ALLY", "ALL")
		assert.Equal(t, rawschema.TargetGroupALLY, result.TargetGroup)
		assert.Equal(t, rawschema.ALL, result.TargetNum)
	})
}

func TestParseMelee(t *testing.T) {
	t.Parallel()

	t.Run("正常な近接攻撃を変換する", func(t *testing.T) {
		t.Parallel()
		m := &rawschema.Melee{
			Accuracy:       80,
			Damage:         25,
			AttackCount:    2,
			Element:        "FIRE",
			AttackCategory: "sword",
			Cost:           100,
			TargetGroup:    "ENEMY",
			TargetNum:      "SINGLE",
		}
		result := parseMelee(m)
		assert.Equal(t, 80, result.Accuracy)
		assert.Equal(t, 25, result.Damage)
		assert.Equal(t, 2, result.AttackCount)
		assert.Equal(t, rawschema.ElementFIRE, result.Element)
		assert.Equal(t, rawschema.AttackCategorySword, result.AttackCategory)
		assert.Equal(t, 100, result.Cost)
		assert.Equal(t, rawschema.TargetGroupENEMY, result.TargetType.TargetGroup)
	})

}

func TestParseFire(t *testing.T) {
	t.Parallel()

	t.Run("正常な射撃攻撃を変換する", func(t *testing.T) {
		t.Parallel()
		f := &rawschema.Fire{
			Accuracy:       70,
			Damage:         30,
			AttackCount:    1,
			Element:        "THUNDER",
			AttackCategory: "rifle",
			Cost:           150,
			TargetGroup:    "ENEMY",
			TargetNum:      "SINGLE",
			Magazine:       &rawschema.Magazine{Size: 10, ReloadEffort: 50, AmmoTag: "9mm"},
		}
		result := parseFire(f)
		assert.Equal(t, 70, result.Accuracy)
		assert.Equal(t, 30, result.Damage)
		assert.Equal(t, rawschema.ElementTHUNDER, result.Element)
		assert.Equal(t, rawschema.AttackCategoryRifle, result.AttackCategory)
		assert.Equal(t, 10, result.MagazineSize)
		assert.Equal(t, 50, result.ReloadEffort)
		assert.Equal(t, rawschema.AmmoKindId("9mm"), result.AmmoTag)
		assert.Zero(t, result.Magazine, "空のマガジンで出現する")
		assert.Empty(t, result.LoadedAmmo)
	})

	t.Run("弾倉を書かない武器は弾を使わない", func(t *testing.T) {
		t.Parallel()
		f := &rawschema.Fire{AttackCategory: "throw"}
		result := parseFire(f)
		assert.Zero(t, result.MagazineSize)
		assert.Zero(t, result.ReloadEffort)
		assert.Empty(t, result.AmmoTag)
	})

}

func TestNewProvidesHealingFromAPI(t *testing.T) {
	t.Parallel()

	t.Run("PERCENTAGE型は倍率で変換する", func(t *testing.T) {
		t.Parallel()
		h := &rawschema.ProvidesHealing{
			ValueType: rawschema.PERCENTAGE,
			Ratio:     0.5,
		}
		result := newProvidesHealingFromAPI(h)
		assert.Equal(t, gc.HealRatio, result.Kind)
		assert.Equal(t, 0.5, result.Amount)
	})

	t.Run("デフォルトは絶対量で変換する", func(t *testing.T) {
		t.Parallel()
		h := &rawschema.ProvidesHealing{
			Amount: 50,
		}
		result := newProvidesHealingFromAPI(h)
		assert.Equal(t, gc.HealNumeral, result.Kind)
		assert.Equal(t, 50.0, result.Amount)
	})
}

func TestNewBookFromAPI(t *testing.T) {
	t.Parallel()

	t.Run("正常な本を変換する", func(t *testing.T) {
		t.Parallel()
		b := &rawschema.Book{
			TotalEffort: 100,
			Skill: &rawschema.SkillBook{
				TargetSkill:   "sword",
				MaxLevel:      5,
				RequiredLevel: 2,
			},
		}
		result, err := newBookFromAPI(b)
		require.NoError(t, err)
		assert.Equal(t, 100, result.Effort.Max)
		assert.Equal(t, rawschema.SkillId("sword"), result.Skill.TargetSkill)
		assert.Equal(t, 5, result.Skill.MaxLevel)
		assert.Equal(t, 2, result.Skill.RequiredLevel)
	})

	t.Run("Skillがnilでエラー", func(t *testing.T) {
		t.Parallel()
		b := &rawschema.Book{TotalEffort: 100}
		_, err := newBookFromAPI(b)
		assert.Error(t, err)
	})

}

func TestToGCLightSource(t *testing.T) {
	t.Parallel()

	t.Run("nilはnilを返す", func(t *testing.T) {
		t.Parallel()
		assert.Nil(t, toGCLightSource(nil))
	})

	t.Run("点いた光源にする", func(t *testing.T) {
		t.Parallel()
		ls := &rawschema.LightSource{Radius: 5, Color: rawschema.PaletteColorOrange4}
		assert.Equal(t, &gc.LightSource{Radius: 5, Color: colors.Orange4, Enabled: true}, toGCLightSource(ls))
	})
}

func TestToGCHeatSource(t *testing.T) {
	t.Parallel()

	t.Run("nilはnilを返す", func(t *testing.T) {
		t.Parallel()
		assert.Nil(t, toGCHeatSource(nil))
	})

	t.Run("正常な値を変換する", func(t *testing.T) {
		t.Parallel()
		hs := &rawschema.HeatSource{Radius: 3, Warmth: 12.5}
		result := toGCHeatSource(hs)
		require.NotNil(t, result)
		assert.Equal(t, consts.Tile(3), result.Radius)
		assert.Equal(t, 12.5, result.Warmth)
	})
}

func TestToGCBedding(t *testing.T) {
	t.Parallel()

	t.Run("nilはnilを返す", func(t *testing.T) {
		t.Parallel()
		assert.Nil(t, toGCBedding(nil))
	})

	t.Run("正常な値を変換する", func(t *testing.T) {
		t.Parallel()
		b := &rawschema.Bedding{Quality: 120}
		result := toGCBedding(b)
		require.NotNil(t, result)
		assert.Equal(t, consts.Percent(120), result.Quality)
	})
}

func TestKeyNotFoundError(t *testing.T) {
	t.Parallel()

	err := NewKeyNotFoundError("sword", "items")
	assert.Equal(t, "key not found: sword in items", err.Error())
}

func TestPaletteColor_CUEの列挙とパレットの名前がそろう(t *testing.T) {
	t.Parallel()
	values := rawschema.PaletteColorValues()
	names := make([]string, 0, len(values))
	for _, v := range values {
		names = append(names, string(v))
	}
	assert.ElementsMatch(t, colors.PaletteNames(), names)
}
