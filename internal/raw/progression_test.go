package raw

import (
	"maps"
	"slices"
	"testing"

	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// craftableFrom は have の素材から、レシピを繰り返し作って得られる物の id を作った順に返す
func craftableFrom(raws rawschema.Raws, materials map[rawschema.ItemId]bool) []rawschema.ItemId {
	have := maps.Clone(materials)
	var made []rawschema.ItemId
	for changed := true; changed; {
		changed = false
		for _, r := range PtrSlice(raws.Recipes) {
			missing := slices.ContainsFunc(PtrSlice(r.Requires.Inputs), func(in rawschema.RecipeInput) bool { return !have[in.Id] })
			if have[r.Id] || missing {
				continue
			}
			have[r.Id] = true
			made = append(made, r.Id)
			changed = true
		}
	}
	return made
}

func TestRecipes_道具の分類が無い分解の素材から木刀まで作れる(t *testing.T) {
	t.Parallel()
	raws := loadTestRaws(t)

	have := map[rawschema.ItemId]bool{}
	for _, p := range PtrSlice(raws.Props) {
		if p.Disassembly == nil || p.Disassembly.ToolCategory != nil {
			continue
		}
		for _, y := range p.Disassembly.Yields {
			have[y.Id] = true
		}
	}

	assert.Equal(t, []rawschema.ItemId{"wooden_stick", "wooden_sword"}, craftableFrom(raws, have))
}

// tableItemIDs は表 table から出うるアイテムの id を返す
func tableItemIDs(raws rawschema.Raws, table rawschema.ItemTableId) []rawschema.ItemId {
	members := map[rawschema.ItemGroupId][]rawschema.ItemId{}
	for _, g := range PtrSlice(raws.ItemGroups) {
		for _, e := range g.Entries {
			members[g.Id] = append(members[g.Id], e.Id)
		}
	}
	for _, c := range PtrSlice(raws.ItemCollections) {
		for _, e := range c.Entries {
			members[c.Id] = append(members[c.Id], e.Id)
		}
	}
	var ids []rawschema.ItemId
	for _, tb := range PtrSlice(raws.ItemTables) {
		if tb.Id != table {
			continue
		}
		for _, e := range tb.Entries {
			ids = append(ids, members[e.Id]...)
		}
	}
	return ids
}

// toolCategoriesOf は表 table から出うるアイテムの道具の分類を返す
func toolCategoriesOf(raws rawschema.Raws, table rawschema.ItemTableId) []rawschema.ToolCategoryId {
	all := PtrSlice(raws.Items)
	items := map[rawschema.ItemId]*rawschema.Item{}
	for i := range all {
		items[all[i].Id] = &all[i]
	}
	var cats []rawschema.ToolCategoryId
	for _, id := range tableItemIDs(raws, table) {
		if it, ok := items[id]; ok && it.Tool != nil {
			cats = append(cats, it.Tool.Categories...)
		}
	}
	slices.Sort(cats)
	return slices.Compact(cats)
}

func TestItemTables_施設の表が序盤の道具を出しうる(t *testing.T) {
	t.Parallel()
	raws := loadTestRaws(t)

	tests := []struct {
		table rawschema.ItemTableId
		want  []rawschema.ToolCategoryId
	}{
		{"house_kitchen", []rawschema.ToolCategoryId{"chopping", "cookware"}},
		{"house_closet", []rawschema.ToolCategoryId{"chopping", "cookware", "mining", "prying"}},
		{"depot_storage", []rawschema.ToolCategoryId{"chopping", "mining", "prying", "welding"}},
	}
	for _, tt := range tests {
		t.Run(string(tt.table), func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, toolCategoriesOf(raws, tt.table))
		})
	}
}

func TestItemTables_通信施設の鍵と軍基地の部品から脱出の装置を直せる(t *testing.T) {
	t.Parallel()
	raws := loadTestRaws(t)

	key := tableItemIDs(raws, "comms_console")
	parts := tableItemIDs(raws, "military_parts_case")
	assert.ElementsMatch(t, []rawschema.ItemId{"broken_escape_core", "electric_wire", "cable_bundle", "ferrite_core", "energy_cell"}, key)
	assert.ElementsMatch(t, []rawschema.ItemId{"signal_amplifier", "power_cell"}, parts)

	have := map[rawschema.ItemId]bool{"electric_wire": true}
	for _, id := range append(key, parts...) {
		have[id] = true
	}
	assert.Equal(t, []rawschema.ItemId{"escape_core"}, craftableFrom(raws, have))
}

func TestRecipes_布と革の製品を分解した素材から包帯と革のブーツを作れる(t *testing.T) {
	t.Parallel()
	raws := loadTestRaws(t)
	defs, err := NewMaterialDefs(raws)
	require.NoError(t, err)

	type yield struct {
		id    rawschema.ItemId
		count int
	}
	got := map[rawschema.ItemId]yield{}
	for _, item := range []rawschema.ItemId{"cloth_shirt", "leather_gloves"} {
		spec, err := NewItemSpec(raws, item)
		require.NoError(t, err)
		id, count, ok := defs.DisassemblyOf(item, spec.Material.Kind, spec.Weight.Milligram)
		require.True(t, ok)
		got[item] = yield{id, count}
	}
	assert.Equal(t, map[rawschema.ItemId]yield{"cloth_shirt": {"rag", 3}, "leather_gloves": {"leather_scrap", 2}}, got)

	assert.Equal(t, []rawschema.ItemId{"leather_boots", "bandage"}, craftableFrom(raws, map[rawschema.ItemId]bool{"rag": true, "leather_scrap": true}))
}

func TestRecipes_熱を要るレシピは材料より栄養と日持ちと売り値が高く食中毒を起こしにくい物を作る(t *testing.T) {
	t.Parallel()
	raws := loadTestRaws(t)
	illness := func(it rawschema.Item) int {
		if it.EatIllnessChancePercent == nil {
			return 0
		}
		return *it.EatIllnessChancePercent
	}

	var cooking []rawschema.ItemId
	for _, r := range PtrSlice(raws.Recipes) {
		if !slices.ContainsFunc(PtrSlice(r.Requires.Tools), func(req rawschema.ToolRequirement) bool { return req.Category == "heating" }) {
			continue
		}
		cooking = append(cooking, r.Id)
		out, err := FindItem(raws, r.Id)
		require.NoError(t, err)
		require.NotNil(t, out.ProvidesNutrition, r.Id)
		require.NotNil(t, out.StageLength, r.Id)
		for _, in := range PtrSlice(r.Requires.Inputs) {
			src, err := FindItem(raws, in.Id)
			require.NoError(t, err)
			require.NotNil(t, src.ProvidesNutrition, in.Id)
			require.NotNil(t, src.StageLength, in.Id)
			assert.Greater(t, *out.ProvidesNutrition, *src.ProvidesNutrition, "%s の栄養が %s より高い", r.Id, in.Id)
			assert.Greater(t, *out.StageLength, *src.StageLength, "%s の stageLength が %s より長い", r.Id, in.Id)
			assert.Greater(t, out.Value, src.Value, "%s の value が %s より高い", r.Id, in.Id)
			assert.Less(t, illness(out), illness(src), "%s の eatIllnessChancePercent が %s より低い", r.Id, in.Id)
		}
	}
	assert.Equal(t, []rawschema.ItemId{"smoked_fish", "fried_chicken", "meatball"}, cooking)
}
