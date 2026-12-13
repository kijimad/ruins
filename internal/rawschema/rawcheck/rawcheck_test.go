package rawcheck_test

import (
	"testing"

	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/rawschema/rawcheck"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidate_実データが通る(t *testing.T) {
	t.Parallel()
	raws, err := raw.LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	require.NoError(t, rawcheck.Validate(raws))
}

func TestValidate_違反を位置で返す(t *testing.T) {
	t.Parallel()
	raws := rawschema.Raws{Items: &[]rawschema.Item{{Id: "x", Name: "x", Description: "d", SpriteKey: "Bad Key", SpriteSheetName: "s"}}}
	err := rawcheck.Validate(raws)
	var ce *rawcheck.Error
	require.ErrorAs(t, err, &ce)
	assert.Equal(t, []string{"items.0.spriteKey"}, ce.Paths())
}

func TestValidate_区域の高さがリージョンに収まらなければ位置で返す(t *testing.T) {
	t.Parallel()
	raws := makeRefRaws(func(r *rawschema.Raws) { (*r.Districts)[0].Sizes[0].H = 6 })
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(raws), &ce)
	assert.Equal(t, []string{"districts.0.sizes_fit.0"}, ce.Paths())
}

func TestValidate_区域の空きが0なら位置で返す(t *testing.T) {
	t.Parallel()
	raws := makeRefRaws(func(r *rawschema.Raws) { (*r.Districts)[0].Separation = 0 })
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(raws), &ce)
	assert.Equal(t, []string{"districts.0.separation"}, ce.Paths())
}

func TestValidate_コードだけが組む描画の段を書くと位置で返す(t *testing.T) {
	t.Parallel()
	for _, depth := range []rawschema.SpriteDepth{rawschema.SpriteDepthSnow, rawschema.SpriteDepthRemains, rawschema.SpriteDepthItem, rawschema.SpriteDepthPlayer} {
		raws := makeRefRaws(func(r *rawschema.Raws) { (*r.Props)[0].SpriteRender.Depth = depth })
		var ce *rawcheck.Error
		require.ErrorAs(t, rawcheck.Validate(raws), &ce, depth)
		assert.Equal(t, []string{"props.0.spriteRender.depth"}, ce.Paths(), depth)
	}
}

func TestValidate_効果を持つ物が消費物でないと位置で返す(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func(*rawschema.Item)
	}{
		{name: "治療を持つ物", mutate: func(it *rawschema.Item) { it.Consumable = nil }},
		{name: "栄養だけを持つ物", mutate: func(it *rawschema.Item) {
			it.Consumable, it.Remedy, it.ProvidesNutrition = nil, nil, new(10)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			raws := makeRefRaws(func(r *rawschema.Raws) { tt.mutate(&(*r.Items)[0]) })
			var ce *rawcheck.Error
			require.ErrorAs(t, rawcheck.Validate(raws), &ce)
			assert.Equal(t, []string{"items.0.consumable"}, ce.Paths())
		})
	}
}

func TestValidate_ダイス表記の違反を位置で返す(t *testing.T) {
	t.Parallel()
	// 個数0の 0d6 は Dice の正規表現が弾く
	raws := makeRefRaws(func(r *rawschema.Raws) { (*r.EnemyTables)[0].Entries[0].Pack = "0d6" })
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(raws), &ce)
	assert.Equal(t, []string{"enemyTables.0.entries.0.pack"}, ce.Paths())
}

func TestValidate_下地を使う間取りを持つダンジョンは下地を持つ(t *testing.T) {
	t.Parallel()
	raws := makeRefRaws(func(r *rawschema.Raws) {
		(*r.Layouts)[0].Tiles.Floor = "ground"
	})
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(raws), &ce)
	assert.Equal(t, []string{"dungeons.0.ground"}, ce.Paths())

	(*raws.Dungeons)[0].Ground = new(rawschema.EntityID("floor"))
	require.NoError(t, rawcheck.Validate(raws), "下地を持てば通る")
}

func TestValidate_携行光源を持つアイテムは残量を持つ(t *testing.T) {
	t.Parallel()
	raws := makeRefRaws(func(r *rawschema.Raws) {
		*r.Items = append(*r.Items, rawschema.Item{
			Id: "lamp", Name: "Lamp", Description: "Lamp", SpriteSheetName: "field", SpriteKey: "lamp",
			LightSource: &rawschema.LightSource{Radius: 4, Color: rawschema.PaletteColorWhite},
		})
	})
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(raws), &ce)
	assert.Equal(t, []string{"items.1.charge"}, ce.Paths())

	(*raws.Items)[1].Charge = &rawschema.Charge{Max: 1500}
	require.NoError(t, rawcheck.Validate(raws), "残量を持てば通る")
}

func TestValidate_スイッチを持つアイテムは近接攻撃も射撃も持たない(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		attack func(item, ref *rawschema.Item)
		want   []string
	}{
		{name: "近接攻撃を書くと落ちる", attack: func(item, ref *rawschema.Item) { item.Melee = ref.Melee }, want: []string{"items.1.meleeAbsent"}},
		{name: "射撃を書くと落ちる", attack: func(item, _ *rawschema.Item) {
			item.Fire = &rawschema.Fire{Accuracy: 100, Damage: 1, AttackCount: 1, AttackCategory: rawschema.AttackCategoryFist, Cost: 1, Element: rawschema.ElementNONE, TargetGroup: rawschema.TargetGroupENEMY, TargetNum: rawschema.SINGLE}
		}, want: []string{"items.1.fireAbsent"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			raws := makeRefRaws(func(r *rawschema.Raws) {
				lamp := rawschema.Item{
					Id: "lamp", Name: "Lamp", Description: "Lamp", SpriteSheetName: "field", SpriteKey: "lamp",
					LightSource: &rawschema.LightSource{Radius: 4, Color: rawschema.PaletteColorWhite},
					Charge:      &rawschema.Charge{Max: 1500},
					Switch:      &rawschema.Switch{},
				}
				tt.attack(&lamp, &(*r.Items)[0])
				*r.Items = append(*r.Items, lamp)
			})
			var ce *rawcheck.Error
			require.ErrorAs(t, rawcheck.Validate(raws), &ce)
			assert.Equal(t, tt.want, ce.Paths())

			(*raws.Items)[1].Melee = nil
			(*raws.Items)[1].Fire = nil
			require.NoError(t, rawcheck.Validate(raws), "近接攻撃も射撃も持たなければ通る")
		})
	}
}

func TestValidate_装着する物は持ち物のスイッチも携行光源も持たない(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		attach func(item *rawschema.Item)
		want   []string
	}{
		{name: "スイッチを書くと落ちる", attach: func(item *rawschema.Item) { item.Switch = &rawschema.Switch{} }, want: []string{"items.1.switchAbsent"}},
		{name: "携行光源を書くと落ちる", attach: func(item *rawschema.Item) {
			item.LightSource = &rawschema.LightSource{Radius: 4, Color: rawschema.PaletteColorWhite}
			item.Charge = &rawschema.Charge{Max: 1500}
		}, want: []string{"items.1.lightSourceAbsent"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			raws := makeRefRaws(func(r *rawschema.Raws) {
				heater := rawschema.Item{
					Id: "heater", Name: "Heater", Description: "Heater", SpriteSheetName: "field", SpriteKey: "heater",
					Deployable: &rawschema.Deployable{},
				}
				tt.attach(&heater)
				*r.Items = append(*r.Items, heater)
			})
			var ce *rawcheck.Error
			require.ErrorAs(t, rawcheck.Validate(raws), &ce)
			assert.Equal(t, tt.want, ce.Paths())

			(*raws.Items)[1].Switch = nil
			(*raws.Items)[1].LightSource = nil
			(*raws.Items)[1].Charge = nil
			require.NoError(t, rawcheck.Validate(raws), "持ち物のスイッチも携行光源も持たなければ通る")
		})
	}
}

func TestValidate_武器と道具のアイテムは残量を持つ(t *testing.T) {
	t.Parallel()
	melee := rawschema.Melee{Accuracy: 100, Damage: 1, AttackCount: 1, AttackCategory: rawschema.AttackCategoryFist, Element: rawschema.ElementNONE, TargetGroup: rawschema.TargetGroupENEMY, TargetNum: rawschema.SINGLE}
	fire := rawschema.Fire{Accuracy: 100, Damage: 1, AttackCount: 1, AttackCategory: rawschema.AttackCategoryHandgun, Element: rawschema.ElementNONE, TargetGroup: rawschema.TargetGroupENEMY, TargetNum: rawschema.SINGLE, Cost: 100}
	tool := rawschema.Tool{Categories: []rawschema.ToolCategoryId{"mining"}, Grade: 1}
	tests := []struct {
		name string
		item func(it *rawschema.Item)
	}{
		{name: "近接攻撃", item: func(it *rawschema.Item) { it.Melee = &melee }},
		{name: "射撃", item: func(it *rawschema.Item) { it.Fire = &fire }},
		{name: "道具", item: func(it *rawschema.Item) { it.Melee = &melee; it.Tool = &tool }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			raws := makeRefRaws(func(r *rawschema.Raws) {
				it := rawschema.Item{Id: "stick", Name: "Stick", Description: "Stick", SpriteSheetName: "field", SpriteKey: "stick"}
				tt.item(&it)
				*r.Items = append(*r.Items, it)
			})
			var ce *rawcheck.Error
			require.ErrorAs(t, rawcheck.Validate(raws), &ce)
			assert.Equal(t, []string{"items.1.charge"}, ce.Paths())

			(*raws.Items)[1].Charge = &rawschema.Charge{Max: 150}
			require.NoError(t, rawcheck.Validate(raws), "残量を持てば通る")
		})
	}
}

func TestValidate_満たせる燃料の種別(t *testing.T) {
	t.Parallel()
	melee := rawschema.Melee{Accuracy: 100, Damage: 1, AttackCount: 1, AttackCategory: rawschema.AttackCategoryFist, Element: rawschema.ElementNONE, TargetGroup: rawschema.TargetGroupENEMY, TargetNum: rawschema.SINGLE}
	oil := rawschema.FuelKindId("oil")
	lamp := func() rawschema.Item {
		return rawschema.Item{
			Id: "lamp", Name: "Lamp", Description: "Lamp", SpriteSheetName: "field", SpriteKey: "lamp",
			LightSource: &rawschema.LightSource{Radius: 4, Color: rawschema.PaletteColorWhite},
			Melee:       &melee,
			Charge:      &rawschema.Charge{Max: 1500, AcceptedFuel: &oil},
		}
	}
	fuel := func() rawschema.Item {
		return rawschema.Item{
			Id: "oil", Name: "Oil", Description: "Oil", SpriteSheetName: "field", SpriteKey: "oil",
			Charge: &rawschema.Charge{Max: 1500},
			Refill: &rawschema.Refill{Kind: oil},
		}
	}
	kinds := []rawschema.FuelKind{{Id: oil}}
	tests := []struct {
		name      string
		fuelKinds []rawschema.FuelKind
		items     func() []rawschema.Item
		want      []string
	}{
		{name: "種別の表にある種別なら通る", fuelKinds: kinds, items: func() []rawschema.Item { return []rawschema.Item{lamp(), fuel()} }, want: nil},
		{name: "表に無い種別は灯りも燃料も落ちる", items: func() []rawschema.Item { return []rawschema.Item{lamp(), fuel()} }, want: []string{"items.1.charge.acceptedFuel_ref", "items.2.refill.kind_ref"}},
		{name: "灯りでない行の種別は落ちる", fuelKinds: kinds, items: func() []rawschema.Item {
			stick := rawschema.Item{Id: "stick", Name: "Stick", Description: "Stick", SpriteSheetName: "field", SpriteKey: "stick", Melee: &melee, Charge: &rawschema.Charge{Max: 80, AcceptedFuel: &oil}}
			return []rawschema.Item{stick, fuel()}
		}, want: []string{"items.1.lightSource"}},
		{name: "燃料は残量を持つ", fuelKinds: kinds, items: func() []rawschema.Item {
			f := fuel()
			f.Charge = nil
			return []rawschema.Item{f}
		}, want: []string{"items.1.charge.max"}},
		{name: "燃料は燃料を受けない", fuelKinds: kinds, items: func() []rawschema.Item {
			f := fuel()
			f.Charge.AcceptedFuel = &oil
			return []rawschema.Item{f}
		}, want: []string{"items.1.charge.acceptedFuel"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			raws := makeRefRaws(func(r *rawschema.Raws) {
				*r.Items = append(*r.Items, tt.items()...)
				if tt.fuelKinds != nil {
					r.FuelKinds = &tt.fuelKinds
				}
			})
			err := rawcheck.Validate(raws)
			if tt.want == nil {
				require.NoError(t, err)
				return
			}
			var ce *rawcheck.Error
			require.ErrorAs(t, err, &ce)
			assert.Equal(t, tt.want, ce.Paths())
		})
	}
}

func TestError_Paths_位置を並べて重複を除く(t *testing.T) {
	t.Parallel()

	e := &rawcheck.Error{Violations: []rawcheck.Violation{
		{Path: "items.1.id", Message: "x"},
		{Path: "items.0.id", Message: "y"},
		{Path: "items.1.id", Message: "z"},
	}}
	assert.Equal(t, []string{"items.0.id", "items.1.id"}, e.Paths())
}

func TestValidate_タイルのidに下地を残す地形の予約語を使わない(t *testing.T) {
	t.Parallel()
	raws := makeRefRaws(func(r *rawschema.Raws) {
		g := (*r.Tiles)[1]
		g.Id = "ground"
		*r.Tiles = append(*r.Tiles, g)
	})
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(raws), &ce)
	assert.Equal(t, []string{"tiles.2.id"}, ce.Paths())
}

func TestValidate_無属性を軽減する熟練度は位置で返す(t *testing.T) {
	t.Parallel()
	raws, err := raw.LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	(*(*raws.Skills)[0].Proficiencies)[0].Resists = new(rawschema.ElementNONE)
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(raws), &ce)
	assert.Equal(t, []string{"skills.0.proficiencies.0.resists"}, ce.Paths())
}

func TestValidate_危険度の下限と上限が同じなら通る(t *testing.T) {
	t.Parallel()
	raws := makeRefRaws(func(r *rawschema.Raws) {
		e := &(*r.EnemyTables)[0].Entries[0]
		e.MinDanger, e.MaxDanger = 3, 3
		i := &(*r.ItemTables)[0].Entries[0]
		i.MinDanger, i.MaxDanger = 3, 3
		g := &(*r.Regions)[0]
		g.MinDanger, g.MaxDanger = 3, new(3)
	})
	require.NoError(t, rawcheck.Validate(raws))
}

func TestValidate_危険度の範囲が逆転すると位置で返す(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		mutate   func(*rawschema.Raws)
		wantPath string
	}{
		{"敵テーブル", func(r *rawschema.Raws) {
			e := &(*r.EnemyTables)[0].Entries[0]
			e.MinDanger, e.MaxDanger = 2, 1
		}, "enemyTables.0.entries.0.maxDanger"},
		{"アイテムテーブル", func(r *rawschema.Raws) {
			e := &(*r.ItemTables)[0].Entries[0]
			e.MinDanger, e.MaxDanger = 2, 1
		}, "itemTables.0.entries.0.maxDanger"},
		{"リージョン", func(r *rawschema.Raws) {
			g := &(*r.Regions)[0]
			g.MinDanger, g.MaxDanger = 2, new(1)
		}, "regions.0.maxDanger"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var ce *rawcheck.Error
			require.ErrorAs(t, rawcheck.Validate(makeRefRaws(tt.mutate)), &ce)
			assert.Equal(t, []string{tt.wantPath}, ce.Paths())
		})
	}
}

func TestValidate_層と下地の地形の制約の違反を位置で返す(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func(*rawschema.Raws)
		want   string
	}{
		{name: "全てのチャンクに施設を建てる層に散布を書く", mutate: func(r *rawschema.Raws) {
			(*r.Districts)[0].Layers[0].Scatter = new(rawschema.EntityID("meadow"))
		}, want: "districts.0.layers.0.scatterAbsent"},
		{name: "揺れの格子の間隔が0", mutate: func(r *rawschema.Raws) {
			w := validWater()
			w.ShoreCell = 0
			(*r.Regions)[0].Lake = &rawschema.TerrainLake{Threshold: 0.5, Water: w}
		}, want: "regions.0.lake.water.shoreCell"},
		{name: "森の閾値が1", mutate: func(r *rawschema.Raws) {
			(*r.Regions)[0].Forest = &rawschema.TerrainForest{Threshold: 1, Scatter: "meadow"}
		}, want: "regions.0.forest.threshold"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var ce *rawcheck.Error
			require.ErrorAs(t, rawcheck.Validate(makeRefRaws(tt.mutate)), &ce)
			assert.Equal(t, []string{tt.want}, ce.Paths())
		})
	}
}

func TestValidate_下地の森と湖は通る(t *testing.T) {
	t.Parallel()
	assert.NoError(t, rawcheck.Validate(makeRefRaws(func(r *rawschema.Raws) {
		(*r.Regions)[0].Lake = &rawschema.TerrainLake{Threshold: 0.5, Water: validWater()}
		(*r.Regions)[0].Forest = &rawschema.TerrainForest{Threshold: 0.5, Scatter: "meadow"}
	})))
}

func TestValidate_移動コストを0で書くと位置で返す(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func(*rawschema.Raws)
		want   string
	}{
		{name: "置物", mutate: func(r *rawschema.Raws) {
			(*r.Props)[0].Passable = &rawschema.Passable{Cost: new(0)}
		}, want: "props.0.passable.cost"},
		{name: "タイル", mutate: func(r *rawschema.Raws) {
			(*r.Tiles)[0].Passable = &rawschema.Passable{Cost: new(0)}
		}, want: "tiles.0.passable.cost"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var ce *rawcheck.Error
			require.ErrorAs(t, rawcheck.Validate(makeRefRaws(tt.mutate)), &ce)
			assert.Equal(t, []string{tt.want}, ce.Paths())
		})
	}
}

func TestValidate_背を壁に向けて立つ置物を通れるようにすると位置で返す(t *testing.T) {
	t.Parallel()
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(makeRefRaws(func(r *rawschema.Raws) {
		(*r.Props)[0].SpriteRender.Shape = new(rawschema.Facing)
		(*r.Props)[0].Passable = &rawschema.Passable{}
	})), &ce)
	assert.Equal(t, []string{"props.0.passableAbsent"}, ce.Paths())
}

func TestValidate_水の深さは水のタイルにだけ書ける(t *testing.T) {
	t.Parallel()
	raws := makeRefRaws(func(r *rawschema.Raws) {
		(*r.Tiles)[0].Immersion = new(rawschema.NeedRatio(0.3))
	})
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(raws), &ce)
	assert.Equal(t, []string{"tiles.0.immersion_water"}, ce.Paths())

	(*raws.Tiles)[0].Water = new(true)
	require.NoError(t, rawcheck.Validate(raws), "水のタイルなら通る")
}

func TestValidate_乾いた段階のfromは0だけ(t *testing.T) {
	t.Parallel()
	raws := makeRefRaws(func(r *rawschema.Raws) {
		r.WetnessStages = &[]rawschema.WetnessStage{{Id: rawschema.WetnessStageIdDry, Name: "Dry", From: 0.2, Dry: new(true)}}
	})
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(raws), &ce)
	assert.Equal(t, []string{"wetnessStages.0.dry_from"}, ce.Paths())

	(*raws.WetnessStages)[0].From = 0
	require.NoError(t, rawcheck.Validate(raws), "from が 0 なら通る")
}
