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

func TestValidate_実りの濃さが0から1の外なら位置で返す(t *testing.T) {
	t.Parallel()
	for _, harvest := range []float64{-0.1, 1.5} {
		raws := rawschema.Raws{Biomes: &[]rawschema.Biome{{Id: "x", Color: "white", Harvest: harvest}}}
		var ce *rawcheck.Error
		require.ErrorAs(t, rawcheck.Validate(raws), &ce, harvest)
		assert.Equal(t, []string{"biomes.0.harvest"}, ce.Paths(), harvest)
	}
}

func TestValidate_地上の生成の調整値が生成を壊す値なら位置で返す(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		modify func(*rawschema.OverworldGen)
		want   []string
	}{
		{"量の倍率0は通す", func(g *rawschema.OverworldGen) { g.WideArea.LootMultiplier, g.Facility.EnemyMultiplier = 0, 0 }, nil},
		{"道沿いの半径0は通す", func(g *rawschema.OverworldGen) { g.WideArea.RoadsideRange = 0 }, nil},
		{"量の倍率が負", func(g *rawschema.OverworldGen) { g.Facility.LootMultiplier = -1 }, []string{"overworldGen.facility.lootMultiplier"}},
		{"道沿いの半径が負", func(g *rawschema.OverworldGen) { g.WideArea.RoadsideRange = -1 }, []string{"overworldGen.wideArea.roadsideRange"}},
		{"位相の法0", func(g *rawschema.OverworldGen) { g.WideArea.BigPhaseMod = 0 }, []string{"overworldGen.wideArea.bigPhaseMod"}},
		{"格子の間隔0", func(g *rawschema.OverworldGen) { g.WideArea.LakeCell = 0 }, []string{"overworldGen.wideArea.lakeCell"}},
		{"間隔の倍率0", func(g *rawschema.OverworldGen) { g.WideArea.SpacingMultiplier = 0 }, []string{"overworldGen.wideArea.spacingMultiplier"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			g := rawschema.OverworldGen{
				WideArea: rawschema.WideAreaGen{LootMultiplier: 1, EnemyMultiplier: 1, RoadsideRange: 1, BigPhaseMod: 3, ForestCell: 4, LakeCell: 3, SpacingMultiplier: 1},
				Facility: rawschema.FacilityGen{LootMultiplier: 1, EnemyMultiplier: 1},
			}
			tt.modify(&g)
			err := rawcheck.Validate(rawschema.Raws{OverworldGen: &g})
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

func TestValidate_食べたときの病気の確率は栄養を持つ物にだけ書ける(t *testing.T) {
	t.Parallel()
	raws := makeRefRaws(func(r *rawschema.Raws) { (*r.Items)[0].EatIllnessChancePercent = new(10) })
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(raws), &ce)
	assert.Equal(t, []string{"items.0.providesNutrition"}, ce.Paths())

	(*raws.Items)[0].ProvidesNutrition = new(10)
	require.NoError(t, rawcheck.Validate(raws), "栄養を持てば通る")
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

	(*raws.Dungeons)[0].Ground = new(rawschema.TileId("floor"))
	require.NoError(t, rawcheck.Validate(raws), "下地を持てば通る")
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

func TestValidate_装着する物は携行光源を持たない(t *testing.T) {
	t.Parallel()
	raws := makeRefRaws(func(r *rawschema.Raws) {
		*r.Items = append(*r.Items, rawschema.Item{
			Id: "heater", Name: "Heater", Description: "Heater", SpriteSheetName: "field", SpriteKey: "heater",
			Deployable:  &rawschema.Deployable{Location: rawschema.PartLocationCenter},
			Charge:      &rawschema.Charge{Max: 10},
			LightSource: &rawschema.LightSource{Radius: 4, Color: rawschema.PaletteColorWhite},
		})
	})
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(raws), &ce)
	assert.Equal(t, []string{"items.1.lightSourceAbsent"}, ce.Paths())

	(*raws.Items)[1].LightSource = nil
	require.NoError(t, rawcheck.Validate(raws), "携行光源を持たなければ通る")
}

func TestValidate_武器のアイテムは残量を持つ(t *testing.T) {
	t.Parallel()
	melee := rawschema.Melee{Accuracy: 100, Damage: 1, AttackCount: 1, AttackCategory: rawschema.AttackCategoryFist, Element: rawschema.ElementNONE, TargetGroup: rawschema.TargetGroupENEMY, TargetNum: rawschema.SINGLE}
	fire := rawschema.Fire{Accuracy: 100, Damage: 1, AttackCount: 1, AttackCategory: rawschema.AttackCategoryHandgun, Element: rawschema.ElementNONE, TargetGroup: rawschema.TargetGroupENEMY, TargetNum: rawschema.SINGLE, Cost: 100}
	tests := []struct {
		name string
		item func(it *rawschema.Item)
	}{
		{name: "近接攻撃", item: func(it *rawschema.Item) { it.Melee = &melee }},
		{name: "射撃", item: func(it *rawschema.Item) { it.Fire = &fire }},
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

func TestValidate_ためて使う物(t *testing.T) {
	t.Parallel()
	maxAmount, initial := 100, 200
	item := func(edit func(it *rawschema.Item)) rawschema.Item {
		it := rawschema.Item{
			Id: "lamp", Name: "Lamp", Description: "Lamp", SpriteSheetName: "field", SpriteKey: "lamp",
			Switch:         &rawschema.Switch{},
			EnergyStore:    &rawschema.EnergyStore{Kind: rawschema.EnergyKindOil, Max: &maxAmount},
			EnergyConsumer: &rawschema.EnergyConsumer{Kind: rawschema.EnergyKindOil, PerMinute: 1},
		}
		edit(&it)
		return it
	}
	tests := []struct {
		name string
		item rawschema.Item
		want []string
	}{
		{name: "同じ種別をためて使い点け消しする物は通る", item: item(func(_ *rawschema.Item) {}), want: nil},
		{name: "使う物はスイッチを持つ", item: item(func(it *rawschema.Item) { it.Switch = nil }), want: []string{"items.1.switch"}},
		{name: "ためずに使う物は車載の設備に限る", item: item(func(it *rawschema.Item) { it.EnergyStore = nil }), want: []string{"items.1.deployable"}},
		{name: "ためずに使う車載の設備は通る", item: item(func(it *rawschema.Item) {
			it.EnergyStore = nil
			it.Deployable = &rawschema.Deployable{Location: rawschema.PartLocationCenter}
			it.Charge = &rawschema.Charge{Max: 10}
		}), want: nil},
		{name: "ためる種別と使う種別は揃える", item: item(func(it *rawschema.Item) { it.EnergyConsumer.Kind = rawschema.EnergyKindElectric }), want: []string{"items.1.energyKind_match"}},
		{name: "生成時の量は上限を超えない", item: item(func(it *rawschema.Item) { it.EnergyStore.Initial = &initial }), want: []string{"items.1.deployable", "items.1.energyStore.initial_le_max"}},
		{name: "ためる物は耐久を持たない", item: item(func(it *rawschema.Item) { it.Charge = &rawschema.Charge{Max: 10} }), want: []string{"items.1.energyStore_absent"}},
		{name: "照らす設備は使う物を持つ", item: item(func(it *rawschema.Item) {
			it.EnergyStore, it.EnergyConsumer = nil, nil
			it.Charge = &rawschema.Charge{Max: 10}
			it.Deployable = &rawschema.Deployable{Location: rawschema.PartLocationCenter, LightSource: &rawschema.LightSource{Radius: 4, Color: rawschema.PaletteColorWhite}}
		}), want: []string{"items.1.energyConsumer"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			raws := makeRefRaws(func(r *rawschema.Raws) {
				*r.Items = append(*r.Items, tt.item)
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

func TestValidate_乗り物の燃料タンクは上限を持つ(t *testing.T) {
	t.Parallel()
	maxAmount := 100
	tests := []struct {
		name  string
		store *rawschema.EnergyStore
		want  []string
	}{
		{name: "上限のある燃料タンクは通る", store: &rawschema.EnergyStore{Kind: rawschema.EnergyKindHeat, Max: &maxAmount}, want: nil},
		{name: "燃料タンクの無い乗り物は通る", store: nil, want: nil},
		{name: "上限の無い燃料タンクは位置で返す", store: &rawschema.EnergyStore{Kind: rawschema.EnergyKindHeat}, want: []string{"vehicles.0.energyStore.max"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			raws := makeRefRaws(func(r *rawschema.Raws) {
				(*r.Vehicles)[0].EnergyStore = tt.store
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
			(*r.Districts)[0].Layers[0].Scatter = new(rawschema.ScatterZoneId("meadow"))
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

func TestValidate_床の模様の段に形を書くと位置で返す(t *testing.T) {
	t.Parallel()
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(makeRefRaws(func(r *rawschema.Raws) {
		(*r.Props)[0].SpriteRender.Depth = rawschema.SpriteDepthDecal
		(*r.Props)[0].SpriteRender.Shape = new(rawschema.Linked)
	})), &ce)
	assert.Equal(t, []string{"props.0.spriteRender.shapeAbsent"}, ce.Paths())
}

func TestValidate_レシピは材料を1つ以上持つ(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		inputs *[]rawschema.RecipeInput
	}{
		{name: "材料の欄が空", inputs: &[]rawschema.RecipeInput{}},
		{name: "材料の欄が無い", inputs: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var ce *rawcheck.Error
			require.ErrorAs(t, rawcheck.Validate(makeRefRaws(func(r *rawschema.Raws) {
				(*r.Recipes)[0].Requires.Inputs = tt.inputs
			})), &ce)
			assert.Equal(t, []string{"recipes.0.requires.inputs"}, ce.Paths())
		})
	}
}

func TestValidate_解体に使う分類の道具だけが近接の値を求められる(t *testing.T) {
	t.Parallel()
	raws := makeRefRaws(func(r *rawschema.Raws) {
		*r.ToolCategories = append(*r.ToolCategories, rawschema.ToolCategory{Id: "cookware", Name: "Cookware"})
		(*r.Props)[0].Disassembly.ToolCategory = new(rawschema.ToolCategoryId("mining"))
		*r.Items = append(*r.Items, rawschema.Item{
			Id: "tool", Name: "Tool", Description: "Tool", SpriteSheetName: "field", SpriteKey: "tool",
			Tool: &rawschema.Tool{Categories: []rawschema.ToolCategoryId{"mining"}, Grade: 1},
		})
	})
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(raws), &ce)
	assert.Equal(t, []string{"items.1.melee"}, ce.Paths())

	(*raws.Items)[1].Tool.Categories = []rawschema.ToolCategoryId{"cookware", "mining"}
	require.ErrorAs(t, rawcheck.Validate(raws), &ce, "解体に使う分類が1つでも混じれば近接の値が要る")
	assert.Equal(t, []string{"items.1.melee"}, ce.Paths())

	(*raws.Items)[1].Tool.Categories = []rawschema.ToolCategoryId{"cookware"}
	require.NoError(t, rawcheck.Validate(raws), "解体に使わない分類の道具は近接の値も耐久も持たずに通る")
}

func TestValidate_道具の要るレシピと道具を出す置物は通る(t *testing.T) {
	t.Parallel()
	assert.NoError(t, rawcheck.Validate(makeRefRaws(func(r *rawschema.Raws) {
		(*r.Recipes)[0].Requires.Tools = &[]rawschema.ToolRequirement{{Category: "mining", Grade: 1}}
		(*r.Props)[0].Tool = &rawschema.Tool{Categories: []rawschema.ToolCategoryId{"mining"}, Grade: 1}
	})))
}

func TestValidate_絵を切り替える置物はスイッチを持つ(t *testing.T) {
	t.Parallel()
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(makeRefRaws(func(r *rawschema.Raws) {
		(*r.Props)[0].SwitchSpriteKeys = &[]rawschema.SpriteKey{"hearth_on_0"}
	})), &ce)
	assert.Equal(t, []string{"props.0.switch"}, ce.Paths())
}

func TestValidate_絵を切り替える置物は絵を1つ以上並べる(t *testing.T) {
	t.Parallel()
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(makeRefRaws(func(r *rawschema.Raws) {
		(*r.Props)[0].Switch = &rawschema.Switch{}
		(*r.Props)[0].SwitchSpriteKeys = &[]rawschema.SpriteKey{}
	})), &ce)
	assert.Equal(t, []string{"props.0.switchSpriteKeys_nonEmpty"}, ce.Paths())
}

func TestValidate_硬さを持つ置物は耐久を持つ(t *testing.T) {
	t.Parallel()
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(makeRefRaws(func(r *rawschema.Raws) {
		(*r.Props)[0].Hp = nil
		(*r.Props)[0].Hardness = new(5)
	})), &ce)
	assert.Equal(t, []string{"props.0.hp"}, ce.Paths())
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

func TestError_Error(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		violations []rawcheck.Violation
		want       string
	}{
		{
			name:       "違反が無ければ空文字を返す",
			violations: nil,
			want:       "",
		},
		{
			name:       "1つの違反は位置と内容をコロンでつなぐ",
			violations: []rawcheck.Violation{{Path: "items.0.id", Message: "invalid value"}},
			want:       "items.0.id: invalid value",
		},
		{
			name: "複数の違反は並びを保って改行で区切る",
			violations: []rawcheck.Violation{
				{Path: "items.1.id", Message: "b"},
				{Path: "items.0.id", Message: "a"},
				{Path: "items.1.id", Message: "c"},
			},
			want: "items.1.id: b\nitems.0.id: a\nitems.1.id: c",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := &rawcheck.Error{Violations: tt.violations}
			assert.Equal(t, tt.want, e.Error())
		})
	}
}
