package states

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/input"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMenuSelectAmount_ShiftEnterは個数を選び素のEnterは決める(t *testing.T) {
	t.Parallel()
	table := keybind.MustMerge(keybind.MenuSelectAmount, keybind.MenuCommon)

	enter := input.NewMockKeyboardInput()
	enter.SimulateEnterPressRelease()
	got, ok := keybind.Convert(enter, table)
	require.True(t, ok)
	assert.Equal(t, inputmapper.ActionMenuSelect, got)

	shiftEnter := input.NewMockKeyboardInput()
	shiftEnter.SetKeyPressed(ebiten.KeyShift, true)
	shiftEnter.SimulateEnterPressRelease()
	got, ok = keybind.Convert(shiftEnter, table)
	require.True(t, ok)
	assert.Equal(t, inputmapper.ActionMenuSelectAmount, got)
}

func TestItemActionState_ShiftEnterで束から選んだ数だけ置く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnBackpackItem(world, "healing_potion", 5)
	require.NoError(t, err)

	st := &ItemActionState{initialVerb: verbPlace}
	require.NoError(t, st.OnStart(world))
	// 出現時の持ち物は包帯・回復薬・添え木の順に並ぶので、回復薬の行へ1つ下げる
	actions := []inputmapper.ActionID{"", inputmapper.ActionMenuDown, inputmapper.ActionMenuSelectAmount, inputmapper.ActionMenuLeft, inputmapper.ActionMenuSelect}
	world.Resources.InputSource = func() (inputmapper.ActionID, bool) {
		a := actions[0]
		actions = actions[1:]
		return a, a != ""
	}
	var tr es.Transition[w.World]
	for range 5 {
		tr, err = st.screen.Update(world)
		require.NoError(t, err)
	}

	assert.Equal(t, es.TransPop, tr.Type, "置いたらダンジョンへ戻る")
	assert.Len(t, query.PickablesAt(world, world.Components.GridElement.Get(player).Coord), 4, "足元に4個置く")
	left, ok := query.FindStackInInventory(world, "healing_potion")
	require.True(t, ok)
	assert.Equal(t, 1, query.GetEntityCount(world, left), "バックパックに1個残る")
}

func TestStorageMenuState_ShiftEnterの上限は収納に入る数(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)
	rep, err := lifecycle.SpawnBackpackItem(world, "healing_potion", 5)
	require.NoError(t, err)
	storage := world.ECS.NewEntity()
	// 3個ぶんの重さだけ入る
	world.Components.WeightCapacity.Add(storage, &gc.WeightCapacity{Max: query.GetEntityWeight(world, rep) * 3})

	st := &StorageMenuState{storageEntity: storage}
	require.NoError(t, st.OnStart(world))
	// 入れるタブの持ち物は包帯・回復薬・添え木の順に並ぶので、回復薬の行へ1つ下げる
	actions := []inputmapper.ActionID{"", inputmapper.ActionMenuTabNext, inputmapper.ActionMenuDown, inputmapper.ActionMenuSelectAmount, inputmapper.ActionMenuRight, inputmapper.ActionMenuSelect}
	world.Resources.InputSource = func() (inputmapper.ActionID, bool) {
		a := actions[0]
		actions = actions[1:]
		return a, a != ""
	}
	for range 6 {
		_, err = st.screen.Update(world)
		require.NoError(t, err)
	}

	assert.Len(t, query.GetStorageItems(world, storage), 3, "上限の3個を超えて増やせず、3個入る")
	left, ok := query.FindStackInInventory(world, "healing_potion")
	require.True(t, ok)
	assert.Equal(t, 2, query.GetEntityCount(world, left), "バックパックに2個残る")
}

func TestStorageMenuState_ShiftEnterで1個しか入らなければ窓を開かずに入れる(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		fits   int
		stored int
	}{
		{name: "1個ぶん入るならそのまま1個入れる", fits: 1, stored: 1},
		{name: "1個も入らなければ何もしない", fits: 0, stored: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t, testutil.WithUI())
			_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
			require.NoError(t, err)
			rep, err := lifecycle.SpawnBackpackItem(world, "healing_potion", 5)
			require.NoError(t, err)
			storage := world.ECS.NewEntity()
			world.Components.WeightCapacity.Add(storage, &gc.WeightCapacity{Max: query.GetEntityWeight(world, rep) * consts.Milligram(tt.fits)})

			st := &StorageMenuState{storageEntity: storage}
			require.NoError(t, st.OnStart(world))
			// 入れるタブの持ち物は包帯・回復薬・添え木の順に並ぶので、回復薬の行へ1つ下げる
			actions := []inputmapper.ActionID{"", inputmapper.ActionMenuTabNext, inputmapper.ActionMenuDown, inputmapper.ActionMenuSelectAmount}
			world.Resources.InputSource = func() (inputmapper.ActionID, bool) {
				a := actions[0]
				actions = actions[1:]
				return a, a != ""
			}
			for range 4 {
				_, err = st.screen.Update(world)
				require.NoError(t, err)
			}

			assert.False(t, st.amount.Active(), "窓は開かない")
			assert.Len(t, query.GetStorageItems(world, storage), tt.stored)
		})
	}
}

func TestShopMenuState_ShiftEnterの上限は払える数(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)
	merchant := world.ECS.NewEntity()
	rep, err := lifecycle.SpawnStorageItem(world, "wooden_sword", 5, merchant)
	require.NoError(t, err)
	// 2個ぶんだけ払える
	world.Components.Wallet.Get(player).Currency = query.BuyPrice(world, player, rep, 2)

	st := &ShopMenuState{merchant: merchant}
	require.NoError(t, st.OnStart(world))
	actions := []inputmapper.ActionID{"", inputmapper.ActionMenuSelectAmount, inputmapper.ActionMenuRight, inputmapper.ActionMenuSelect}
	world.Resources.InputSource = func() (inputmapper.ActionID, bool) {
		a := actions[0]
		actions = actions[1:]
		return a, a != ""
	}
	for range 4 {
		_, err = st.screen.Update(world)
		require.NoError(t, err)
	}

	assert.Len(t, query.GetStorageItems(world, merchant), 3, "在庫に3個残る")
	got, ok := query.FindStackInInventory(world, "wooden_sword")
	require.True(t, ok)
	assert.Equal(t, 2, query.GetEntityCount(world, got), "払える2個を買う")
	assert.Equal(t, consts.Currency(0), query.GetCurrency(world, player))
}

func TestPickupChoices_ShiftEnterで束から選んだ数だけ拾う(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnFieldItem(world, "healing_potion", 5, 5, 5)
	require.NoError(t, err)

	st := NewChoiceMenu(pickupChoices)
	require.NoError(t, st.OnStart(world))
	actions := []inputmapper.ActionID{"", inputmapper.ActionMenuSelectAmount, inputmapper.ActionMenuLeft, inputmapper.ActionMenuLeft, inputmapper.ActionMenuSelect}
	world.Resources.InputSource = func() (inputmapper.ActionID, bool) {
		a := actions[0]
		actions = actions[1:]
		return a, a != ""
	}
	var tr es.Transition[w.World]
	for range 5 {
		tr, err = st.screen.Update(world)
		require.NoError(t, err)
	}

	assert.Equal(t, es.TransNone, tr.Type, "床に残りがあるのでメニューに留まる")
	assert.Len(t, query.PickablesAt(world, consts.Coord[consts.Tile]{X: 5, Y: 5}), 2, "床に2個残る")
	got, ok := query.FindStackInInventory(world, "healing_potion")
	require.True(t, ok)
	assert.Equal(t, 3, query.GetEntityCount(world, got), "3個拾う")
}

func TestChoiceMenuState_数を選ぶ関数の無い行はShiftEnterでRunを呼ぶ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	ran := 0
	st := NewChoiceMenu(func(_ w.World) (string, []Choice) {
		return "Menu", []Choice{{Label: "Rest", Run: func(_ w.World) (es.Transition[w.World], error) {
			ran++
			return es.Transition[w.World]{Type: es.TransPop}, nil
		}}}
	})
	require.NoError(t, st.OnStart(world))
	actions := []inputmapper.ActionID{"", inputmapper.ActionMenuSelectAmount}
	world.Resources.InputSource = func() (inputmapper.ActionID, bool) {
		a := actions[0]
		actions = actions[1:]
		return a, a != ""
	}
	var tr es.Transition[w.World]
	var err error
	for range 2 {
		tr, err = st.screen.Update(world)
		require.NoError(t, err)
	}

	assert.Equal(t, 1, ran)
	assert.Equal(t, es.TransPop, tr.Type)
	assert.False(t, st.amount.Active(), "窓は開かない")
}

func TestPickupChoices_数を選ぶ窓の見出しは品物の名前(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	item, err := lifecycle.SpawnFieldItem(world, "healing_potion", 5, 5, 5)
	require.NoError(t, err)

	st := NewChoiceMenu(pickupChoices)
	require.NoError(t, st.OnStart(world))
	actions := []inputmapper.ActionID{"", inputmapper.ActionMenuSelectAmount}
	world.Resources.InputSource = func() (inputmapper.ActionID, bool) {
		a := actions[0]
		actions = actions[1:]
		return a, a != ""
	}
	for range 2 {
		_, err = st.screen.Update(world)
		require.NoError(t, err)
	}

	require.True(t, st.amount.Active())
	tree := st.amount.RenderOverlay(world, image.Rect(0, 0, 400, 400))
	labels := uicore.CollectLabels(uicore.Placeable([]uicore.Drawable{tree})[0])
	assert.Equal(t, []string{query.GetEntityName(item, world), "< 5 / 5 >", "Left/Right: 1  Up/Down: 10"}, labels)
}

func TestChoiceMenuState_KeyBindingsは個数を選べる行があるときだけShiftEnterを足す(t *testing.T) {
	t.Parallel()
	run := func(_ w.World) (es.Transition[w.World], error) { return es.Transition[w.World]{}, nil }
	tests := []struct {
		name    string
		choices []Choice
		want    []keybind.Binding
	}{
		{name: "個数を選べる行がある", choices: []Choice{{Label: "Rest", Run: run}, {Label: "Potion", Run: run, Amount: &ChoiceAmount{Title: "Potion", Limit: 3}}}, want: keybind.MenuSelectAmount},
		{name: "個数を選べる行が無い", choices: []Choice{{Label: "Rest", Run: run}}, want: nil},
		{name: "個数を選べる行がどれも1個", choices: []Choice{{Label: "Potion", Run: run, Amount: &ChoiceAmount{Title: "Potion", Limit: 1}}}, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t, testutil.WithUI())
			st := NewChoiceMenu(func(_ w.World) (string, []Choice) { return "Menu", tt.choices })

			require.NoError(t, st.OnStart(world))

			assert.Equal(t, tt.want, st.KeyBindings())
		})
	}
}
