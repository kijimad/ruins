package states

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/input"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/widgets/theme"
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

	got, ok := keybind.Convert(input.MockKeyboard{ebiten.KeyEnter: 1}, table)
	require.True(t, ok)
	assert.Equal(t, inputmapper.ActionMenuSelect, got)

	got, ok = keybind.Convert(input.MockKeyboard{ebiten.KeyEnter: 1, ebiten.KeyShiftLeft: 1}, table)
	require.True(t, ok)
	assert.Equal(t, inputmapper.ActionMenuSelectAmount, got)
}

func TestItemActionState_ShiftEnterで束から選んだ数だけ置く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnBackpackItem(world, "healing_potion", 5)
	require.NoError(t, err)

	st := &ItemActionState{initialVerb: verbPlace}
	require.NoError(t, st.OnStart(world))
	// 出現時の持ち物は包帯・回復薬・添え木の順に並ぶので、回復薬の行へ1つ下げる
	actions := []inputmapper.ActionID{"", inputmapper.ActionMenuDown, inputmapper.ActionMenuSelectAmount, inputmapper.ActionMenuLeft, inputmapper.ActionMenuSelect}
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) {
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
	left, ok := query.FindStackInInventory(world, player, "healing_potion")
	require.True(t, ok)
	assert.Equal(t, 1, query.GetEntityCount(world, left), "バックパックに1個残る")
}

func TestStorageMenuState_ShiftEnterの上限は収納に入る数(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)
	rep, err := lifecycle.SpawnBackpackItem(world, "healing_potion", 5)
	require.NoError(t, err)
	storage := world.ECS.NewEntity()
	// 3個ぶんの重さだけ入る
	world.Components.StorageCapacity.Add(storage, &gc.StorageCapacity{Max: query.GetEntityWeight(world, rep) * 3})

	st := &StorageMenuState{storageEntity: storage}
	require.NoError(t, st.OnStart(world))
	// 入れるタブの持ち物は包帯・回復薬・添え木の順に並ぶので、回復薬の行へ1つ下げる
	actions := []inputmapper.ActionID{"", inputmapper.ActionMenuTabNext, inputmapper.ActionMenuDown, inputmapper.ActionMenuSelectAmount, inputmapper.ActionMenuRight, inputmapper.ActionMenuSelect}
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) {
		a := actions[0]
		actions = actions[1:]
		return a, a != ""
	}
	for range 6 {
		_, err = st.screen.Update(world)
		require.NoError(t, err)
	}

	assert.Len(t, query.GetStorageItems(world, storage), 3, "上限の3個を超えて増やせず、3個入る")
	left, ok := query.FindStackInInventory(world, player, "healing_potion")
	require.True(t, ok)
	assert.Equal(t, 2, query.GetEntityCount(world, left), "バックパックに2個残る")
}

func TestStorageMenuState_ShiftEnterで1個しか入らなければ窓を開かずに入れる(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		fits   int
		stored int
		log    []string
	}{
		{name: "1個ぶん入るならそのまま1個入れる", fits: 1, stored: 1, log: []string{}},
		{name: "1個も入らなければ入りきらないとログに出す", fits: 0, stored: 0, log: []string{"There is no room in the storage."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t, testutil.WithUI())
			_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
			require.NoError(t, err)
			rep, err := lifecycle.SpawnBackpackItem(world, "healing_potion", 5)
			require.NoError(t, err)
			storage := world.ECS.NewEntity()
			world.Components.StorageCapacity.Add(storage, &gc.StorageCapacity{Max: query.GetEntityWeight(world, rep) * consts.Milligram(tt.fits)})

			st := &StorageMenuState{storageEntity: storage}
			require.NoError(t, st.OnStart(world))
			// 入れるタブの持ち物は包帯・回復薬・添え木の順に並ぶので、回復薬の行へ1つ下げる
			actions := []inputmapper.ActionID{"", inputmapper.ActionMenuTabNext, inputmapper.ActionMenuDown, inputmapper.ActionMenuSelectAmount}
			world.Resources.Input.Source = func() (inputmapper.ActionID, bool) {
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
			assert.Equal(t, tt.log, query.GetGameLog(world).GetHistory())
		})
	}
}

func TestShopMenuState_ShiftEnterの上限は払える数(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)
	merchant := world.ECS.NewEntity()
	rep, err := lifecycle.SpawnStorageItem(world, "wooden_sword", 5, merchant)
	require.NoError(t, err)
	// 2個ぶんだけ払える
	world.Components.Wallet.Get(player).Currency = query.BuyPrice(world, player, rep, 2)

	st := &ShopMenuState{merchant: merchant}
	require.NoError(t, st.OnStart(world))
	actions := []inputmapper.ActionID{"", inputmapper.ActionMenuSelectAmount, inputmapper.ActionMenuRight, inputmapper.ActionMenuSelect}
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) {
		a := actions[0]
		actions = actions[1:]
		return a, a != ""
	}
	for range 4 {
		_, err = st.screen.Update(world)
		require.NoError(t, err)
	}

	assert.Len(t, query.GetStorageItems(world, merchant), 3, "在庫に3個残る")
	got, ok := query.FindStackInInventory(world, player, "wooden_sword")
	require.True(t, ok)
	assert.Equal(t, 2, query.GetEntityCount(world, got), "払える2個を買う")
	assert.Equal(t, consts.Currency(0), query.GetCurrency(world, player))
}

func TestShopMenuState_買値が0円ならShiftEnterの上限は束の数(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)
	// 交渉Lv60 で買値倍率が負になり、0円として扱う
	world.Components.Skills.Get(player).Get("negotiation").Value = 60
	world.Components.Wallet.Get(player).Currency = 0
	merchant := world.ECS.NewEntity()
	_, err = lifecycle.SpawnStorageItem(world, "wooden_sword", 5, merchant)
	require.NoError(t, err)

	st := &ShopMenuState{merchant: merchant}
	require.NoError(t, st.OnStart(world))
	actions := []inputmapper.ActionID{"", inputmapper.ActionMenuSelectAmount, inputmapper.ActionMenuSelect}
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) {
		a := actions[0]
		actions = actions[1:]
		return a, a != ""
	}
	for range 3 {
		_, err = st.screen.Update(world)
		require.NoError(t, err)
	}

	got, ok := query.FindStackInInventory(world, player, "wooden_sword")
	require.True(t, ok)
	assert.Equal(t, 5, query.GetEntityCount(world, got), "上限の束の数を買う")
}
func TestPickupMenuState_ShiftEnterで束から選んだ数だけ拾う(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnFieldItem(world, "healing_potion", 5, 5, 5)
	require.NoError(t, err)

	st := &PickupMenuState{}
	require.NoError(t, st.OnStart(world))
	actions := []inputmapper.ActionID{"", inputmapper.ActionMenuSelectAmount, inputmapper.ActionMenuLeft, inputmapper.ActionMenuLeft, inputmapper.ActionMenuSelect}
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) {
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
	assert.Len(t, query.PickablesAt(world, plane.Coord[consts.Tile]{X: 5, Y: 5}), 2, "床に2個残る")
	got, ok := query.FindStackInInventory(world, player, "healing_potion")
	require.True(t, ok)
	assert.Equal(t, 3, query.GetEntityCount(world, got), "3個拾う")
}

func TestPickupMenuState_1個の束はShiftEnterでも窓を開かずに拾う(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnFieldItem(world, "healing_potion", 5, 5, 1)
	require.NoError(t, err)

	st := &PickupMenuState{}
	require.NoError(t, st.OnStart(world))
	actions := []inputmapper.ActionID{"", inputmapper.ActionMenuSelectAmount}
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) {
		a := actions[0]
		actions = actions[1:]
		return a, a != ""
	}
	var tr es.Transition[w.World]
	for range 2 {
		tr, err = st.screen.Update(world)
		require.NoError(t, err)
	}

	assert.False(t, st.amount.Active(), "窓は開かない")
	assert.Equal(t, es.TransPop, tr.Type, "拾う物が無くなったので閉じる")
	assert.Empty(t, query.PickablesAt(world, plane.Coord[consts.Tile]{X: 5, Y: 5}))
}

func TestPickupMenuState_数を選ぶ窓は数と矢印とヘルプへの入口だけを出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnFieldItem(world, "healing_potion", 5, 5, 5)
	require.NoError(t, err)

	st := &PickupMenuState{}
	require.NoError(t, st.OnStart(world))
	actions := []inputmapper.ActionID{"", inputmapper.ActionMenuSelectAmount}
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) {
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
	assert.Equal(t, []string{theme.IconArrowLeft + " 5 / 5 " + theme.IconArrowRight, keybind.HelpHint(query.Translator(world))}, labels)
}

func TestPickupMenuState_収納の行はShiftEnterでもEnterと同じく開く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	crate, err := lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
	require.NoError(t, err)
	world.Components.Searched.Add(crate, &gc.Searched{})

	st := &PickupMenuState{}
	require.NoError(t, st.OnStart(world))
	actions := []inputmapper.ActionID{"", inputmapper.ActionMenuSelectAmount}
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) {
		a := actions[0]
		actions = actions[1:]
		return a, a != ""
	}
	var tr es.Transition[w.World]
	for range 2 {
		tr, err = st.screen.Update(world)
		require.NoError(t, err)
	}

	assert.False(t, st.amount.Active(), "窓は開かない")
	assert.Equal(t, es.TransPop, tr.Type)
	req := lifecycle.ConsumeStateChange(world)
	require.NotNil(t, req)
	assert.Equal(t, gc.OpenStorage{StorageEntity: crate}, req.Payload)
}

func TestStorageMenuState_Enterで束が丸ごと入らなければ入れずにログを出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)
	rep, err := lifecycle.SpawnBackpackItem(world, "healing_potion", 5)
	require.NoError(t, err)
	storage := world.ECS.NewEntity()
	world.Components.StorageCapacity.Add(storage, &gc.StorageCapacity{Max: query.GetEntityWeight(world, rep) * 3})

	st := &StorageMenuState{storageEntity: storage}
	require.NoError(t, st.OnStart(world))
	// 入れるタブの持ち物は包帯・回復薬・添え木の順に並ぶので、回復薬の行へ1つ下げる
	actions := []inputmapper.ActionID{"", inputmapper.ActionMenuTabNext, inputmapper.ActionMenuDown, inputmapper.ActionMenuSelect}
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) {
		a := actions[0]
		actions = actions[1:]
		return a, a != ""
	}
	for range 4 {
		_, err = st.screen.Update(world)
		require.NoError(t, err)
	}

	assert.Empty(t, query.GetStorageItems(world, storage), "丸ごとは入らないので入れない")
	assert.Equal(t, []string{"Not all of it fits in the storage."}, query.GetGameLog(world).GetHistory())
}
