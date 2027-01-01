package states

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/widgets/entityspec"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCraftMenuState_OnStart(t *testing.T) {
	t.Parallel()

	state := &CraftMenuState{}
	world := testutil.InitTestWorld(t)

	err := state.OnStart(world)
	require.NoError(t, err)
	assert.False(t, state.detail.Active(), "初期状態で詳細モーダルは閉じている")
	assert.False(t, state.result.Active(), "初期状態で結果モーダルは閉じている")
}

func TestCraftMenuState_FetchProps(t *testing.T) {
	t.Parallel()

	state := &CraftMenuState{}
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)
	require.NoError(t, state.OnStart(world))

	props, err := state.Fetch(world)
	require.NoError(t, err)

	assert.Len(t, props.Tabs, 3, "タブは3つ（道具、武器、防具）")
	assert.Equal(t, "consumables", props.Tabs[0].ID)
	assert.Equal(t, "weapons", props.Tabs[1].ID)
	assert.Equal(t, "wearables", props.Tabs[2].ID)
}

func TestCraftMenuState_DoAction_Cancel(t *testing.T) {
	t.Parallel()

	state := &CraftMenuState{}
	world := testutil.InitTestWorld(t)
	require.NoError(t, state.OnStart(world))

	transition, err := state.DoAction(world, inputmapper.ActionMenuCancel)
	require.NoError(t, err)
	assert.Equal(t, es.TransPop, transition.Type, "キャンセルでTransPop")
}

func TestCraftMenuState_DoAction_CloseMenu(t *testing.T) {
	t.Parallel()

	state := &CraftMenuState{}
	world := testutil.InitTestWorld(t)
	require.NoError(t, state.OnStart(world))

	transition, err := state.DoAction(world, inputmapper.ActionCloseMenu)
	require.NoError(t, err)
	assert.Equal(t, es.TransPop, transition.Type, "CloseMenuでTransPop")
}

func TestCraftMenuState_DoAction_未選択のSelectはクラフトせず何もしない(t *testing.T) {
	t.Parallel()

	state := &CraftMenuState{}
	world := testutil.InitTestWorld(t)
	require.NoError(t, state.OnStart(world))

	// Update を回していないのでカーソルは未確定。未選択の Select はクラフトせず結果モーダルも開かない。
	// カーソルを載せてからのクラフトの副作用は結合テストで別途検証する
	transition, err := state.DoAction(world, inputmapper.ActionMenuSelect)
	require.NoError(t, err)
	assert.Equal(t, es.TransNone, transition.Type, "未選択の選択はTransNone")
	assert.False(t, state.result.Active(), "クラフトできなければ結果モーダルは開かない")
}

func TestCraftMenuState_detailContent_選択なしは表示しない(t *testing.T) {
	t.Parallel()

	state := &CraftMenuState{}
	world := testutil.InitTestWorld(t)
	require.NoError(t, state.OnStart(world))

	_, ok := state.detailContent(world)
	assert.False(t, ok, "レシピ未選択では詳細モーダルを出さない")
}

func TestCraftMenuState_detailContent_材料と要る道具の行を出す(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t, testutil.WithUI())
	raws := world.Resources.RawMaster
	raws.Recipes = &[]rawschema.Recipe{{
		Id: "smoked_fish", Name: "Smoked Fish",
		Requires: rawschema.Requirements{
			Inputs: &[]rawschema.RecipeInput{{Id: "salmon", Amount: 1}},
			Tools:  &[]rawschema.ToolRequirement{{Category: "mining", Grade: 1}, {Category: "chopping", Grade: 1}},
		},
	}}
	world.Resources.RawMaster = raws
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnItemInBackpack(world, "hammer", 1, player)
	require.NoError(t, err)
	salmon, err := lifecycle.SpawnItemInBackpack(world, "salmon", 1, player)
	require.NoError(t, err)
	perishable := world.Components.Perishable.Get(salmon)
	perishable.RotAccrued = perishable.StageLength * 100

	state := &CraftMenuState{}
	require.NoError(t, state.OnStart(world))
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return "", false }
	_, err = state.screen.Update(world)
	require.NoError(t, err)

	content, ok := state.detailContent(world)
	require.True(t, ok)
	type row struct{ label, value string }
	got := make([]row, 0, 5)
	for _, r := range content.Rows[:5] {
		got = append(got, row{r.Label, r.Value})
	}
	assert.Equal(t, []row{
		{"Materials", ""},
		{query.T(world, raw.ItemName(world.Resources.RawMaster, "salmon")), "1 / 0"},
		{"Tools", ""},
		{"Mining", "1 / 1"},
		{"Chopping", "1 / 0"},
	}, got, "腐った材料は持っている数に入れず、道具は手の届く段を出す")
}

func TestCraftMenuState_detailContent_道具の要らないレシピは材料の行と性能の行を出す(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t, testutil.WithUI())
	raws := world.Resources.RawMaster
	raws.Recipes = &[]rawschema.Recipe{{Id: "smoked_fish", Name: "Smoked Fish", Requires: rawschema.Requirements{Inputs: &[]rawschema.RecipeInput{{Id: "salmon", Amount: 1}}}}}
	world.Resources.RawMaster = raws
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnItemInBackpack(world, "salmon", 1, player)
	require.NoError(t, err)

	state := &CraftMenuState{}
	require.NoError(t, state.OnStart(world))
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return "", false }
	_, err = state.screen.Update(world)
	require.NoError(t, err)

	content, ok := state.detailContent(world)
	require.True(t, ok)
	spec, err := raw.NewRecipeSpec(world.Resources.RawMaster, "smoked_fish")
	require.NoError(t, err)
	specRows := entityspec.SpecRowsFromSpec(world, spec)
	want := make([]string, 0, 2+len(specRows))
	want = append(want, "Materials", query.T(world, raw.ItemName(world.Resources.RawMaster, "salmon")))
	for _, r := range specRows {
		want = append(want, r.Label)
	}
	got := make([]string, 0, len(content.Rows))
	for _, r := range content.Rows {
		got = append(got, r.Label)
	}
	assert.Equal(t, want, got)
}

func TestCraftMenuState_resultDetailContent_クラフト前は表示しない(t *testing.T) {
	t.Parallel()

	state := &CraftMenuState{}
	world := testutil.InitTestWorld(t)
	require.NoError(t, state.OnStart(world))

	state.result.Open(world)
	assert.False(t, state.result.Active(), "クラフト前は結果モーダルを出さない")
}

func TestNewCraftMenuState(t *testing.T) {
	t.Parallel()

	factory := NewCraftMenuState
	state, err := factory()
	require.NoError(t, err)
	assert.NotNil(t, state, "Stateが作成される")
	_, ok := state.(*CraftMenuState)
	assert.True(t, ok, "CraftMenuState型である")
}
