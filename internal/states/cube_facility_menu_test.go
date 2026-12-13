package states

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/widgets/hud"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// parkedFacilityState は停めたキューブと設備画面ステートを用意する。操縦盤は(10,10)で、車体は x 8..10、y 10..13。
func parkedFacilityState(t *testing.T) (w.World, *CubeFacilityMenuState, ecs.Entity) {
	t.Helper()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	return world, &CubeFacilityMenuState{cube: cube, moving: gc.InvalidEntity}, cube
}

func TestCubeFacilityMenu_moveCursorは範囲でクランプする(t *testing.T) {
	t.Parallel()
	world, st, _ := parkedFacilityState(t)

	st.moveCursor(world, 1, 0)
	got := make([]consts.Coord[consts.Tile], 0, 3)
	got = append(got, st.cursor)
	st.moveCursor(world, 1, 0)
	got = append(got, st.cursor)
	for range 5 {
		st.moveCursor(world, -1, 0)
	}
	got = append(got, st.cursor)
	assert.Equal(t, []consts.Coord[consts.Tile]{{X: 1}, {X: 1}, {X: -3}}, got, "車体と、その外周の1マスより外へは出ない")
}

func TestCubeFacilityMenu_cellKindAtがマス種別を分ける(t *testing.T) {
	t.Parallel()
	world, st, cube := parkedFacilityState(t)
	base := world.Components.GridElement.Get(cube).Coord

	kind, seat := st.cellKindAt(world, query.NewBodyView(world, st.cube), base)
	assert.Equal(t, hud.FacilityCellUsed, kind, "キューブの位置は操縦盤のマス")
	assert.True(t, world.Components.CubeControls.Has(seat))

	empty := base.Add(consts.Coord[consts.Tile]{X: -1, Y: 1})
	kind, _ = st.cellKindAt(world, query.NewBodyView(world, st.cube), empty)
	assert.Equal(t, hud.FacilityCellEmpty, kind)

	blocked := base.Add(consts.Coord[consts.Tile]{X: -1, Y: 2})
	wall := world.ECS.NewEntity()
	world.Components.GridElement.Add(wall, &gc.GridElement{Coord: blocked})
	world.Components.Tile.Add(wall, &gc.Tile{})
	world.Components.Passage.Add(wall, &gc.Passage{})
	world.Components.Visibility.Add(wall, &gc.Visibility{})
	query.InvalidateSpatialIndex(world)
	kind, _ = st.cellKindAt(world, query.NewBodyView(world, st.cube), blocked)
	assert.Equal(t, hud.FacilityCellBlocked, kind)

	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	used := base.Add(consts.Coord[consts.Tile]{X: -2, Y: 1})
	_, err = lifecycle.PlaceFacility(world, cube, item, used)
	require.NoError(t, err)
	kind, facility := st.cellKindAt(world, query.NewBodyView(world, st.cube), used)
	assert.Equal(t, hud.FacilityCellUsed, kind)
	assert.Equal(t, item, facility, "Used のとき装着されている設備を併せて返す")
}

func TestCubeFacilityMenu_cursorContentがマスの内容名を返す(t *testing.T) {
	t.Parallel()
	world, st, cube := parkedFacilityState(t)
	base := world.Components.GridElement.Get(cube).Coord
	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	used := base.Add(consts.Coord[consts.Tile]{X: -2, Y: 1})
	_, err = lifecycle.PlaceFacility(world, cube, item, used)
	require.NoError(t, err)

	got := map[string]string{
		"操縦盤": st.cursorContent(world, query.NewBodyView(world, st.cube), base),
		"空き":  st.cursorContent(world, query.NewBodyView(world, st.cube), base.Add(consts.Coord[consts.Tile]{X: -1, Y: 1})),
		"外":   st.cursorContent(world, query.NewBodyView(world, st.cube), base.Add(consts.Coord[consts.Tile]{X: 1, Y: 0})),
		"設備":  st.cursorContent(world, query.NewBodyView(world, st.cube), used),
	}
	seat, ok := query.FacilityAt(world, base)
	require.True(t, ok)
	assert.Equal(t, map[string]string{
		"操縦盤": query.GetEntityName(seat, world),
		"空き":  query.T(world, "Empty"),
		"外":   query.T(world, "A frame can be placed here"),
		"設備":  query.GetEntityName(item, world),
	}, got)
}

func TestCubeFacilityMenu_doActionが入力を捌く(t *testing.T) {
	t.Parallel()
	world, st, _ := parkedFacilityState(t)

	trans, err := st.doAction(world, inputmapper.ActionMenuCancel)
	require.NoError(t, err)
	assert.Equal(t, es.TransPop, trans.Type, "キャンセルで閉じる")

	st.cursor = consts.Coord[consts.Tile]{X: 0, Y: 0}
	_, err = st.doAction(world, inputmapper.ActionMenuRight)
	require.NoError(t, err)
	assert.Equal(t, consts.Coord[consts.Tile]{X: 1, Y: 0}, st.cursor, "方向キーでカーソルが動く")

	trans, err = st.doAction(world, inputmapper.ActionOpenKeyHelp)
	require.NoError(t, err)
	assert.Equal(t, es.TransPush, trans.Type, "? でキーの一覧を重ねる")
}

func TestCubeFacilityMenu_selectCellの空きマスは装着選択へ進む(t *testing.T) {
	t.Parallel()
	world, st, _ := parkedFacilityState(t)
	// 装着する候補をバックパックに用意する。無いとログのみで進まない
	_, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	st.cursor = consts.Coord[consts.Tile]{X: -1, Y: 1}

	trans, err := st.selectCell(world)
	require.NoError(t, err)
	assert.Equal(t, es.TransPush, trans.Type, "空きマスで決定すると装着アイテム選択へ進む")
}

func TestPlaceFacilityChoice_範囲内は装着し範囲外は何もしない(t *testing.T) {
	t.Parallel()
	world, _, cube := parkedFacilityState(t)
	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	coord := world.Components.GridElement.Get(cube).Add(consts.Coord[consts.Tile]{X: -1, Y: 1})

	// 範囲外は装着しない
	require.NoError(t, placeFacilityChoice(world, cube, coord, []ecs.Entity{item}, 5))
	assert.True(t, world.Components.LocationInBackpack.Has(item), "範囲外の idx では装着しない")

	// 範囲内は装着する
	require.NoError(t, placeFacilityChoice(world, cube, coord, []ecs.Entity{item}, 0))
	assert.True(t, world.Components.LocationOnField.Has(item), "範囲内の idx で装着する")
}

func TestCubeFacilityMenu_Updateは運転している間は閉じる(t *testing.T) {
	t.Parallel()
	world, st, cube := parkedFacilityState(t)
	lifecycle.StartDriving(world, cube)

	trans, err := st.Update(world)
	require.NoError(t, err)
	assert.Equal(t, es.TransPop, trans.Type)
}

func TestCubeFacilityMenu_操縦盤を選ぶと空きマスへ移す(t *testing.T) {
	t.Parallel()
	world, st, cube := parkedFacilityState(t)
	base := world.Components.GridElement.Get(cube).Coord
	seat, ok := query.FacilityAt(world, base)
	require.True(t, ok)

	_, err := st.selectCell(world)
	require.NoError(t, err)
	require.Equal(t, seat, st.moving, "操縦盤を選ぶと移し始める")
	trans, err := st.doAction(world, inputmapper.ActionMenuCancel)
	require.NoError(t, err)
	assert.Equal(t, []any{es.TransNone, gc.InvalidEntity}, []any{trans.Type, st.moving}, "キャンセルは移すのをやめるだけで閉じない")

	_, err = st.selectCell(world)
	require.NoError(t, err)
	st.cursor = consts.Coord[consts.Tile]{X: -1, Y: 1}
	_, err = st.selectCell(world)
	require.NoError(t, err)

	assert.Equal(t, base.Add(consts.Coord[consts.Tile]{X: -1, Y: 1}), world.Components.GridElement.Get(seat).Coord)
	assert.Equal(t, gc.InvalidEntity, st.moving, "移したら選び終える")
}

func TestCubeFacilitySelect_Fetchが装着候補を返す(t *testing.T) {
	t.Parallel()
	world, _, cube := parkedFacilityState(t)
	_, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)

	st := &CubeFacilitySelectState{cube: cube, coord: consts.Coord[consts.Tile]{X: 9, Y: 11}}
	props, err := st.Fetch(world)
	require.NoError(t, err)
	assert.Len(t, props.Candidates, 1, "バックパックの装着アイテムを候補に出す")
}

func TestCubeFacilitySelect_Fetchはプレイヤー不在でエラー(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	st := &CubeFacilitySelectState{cube: world.ECS.NewEntity()}
	_, err := st.Fetch(world)
	require.Error(t, err, "プレイヤー不在は握りつぶさず error")
}

func TestCubeFacilityMenu_selectCellの設備マスは点け消しするか外すかを選ぶ(t *testing.T) {
	t.Parallel()
	world, st, cube := parkedFacilityState(t)
	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	coord := world.Components.GridElement.Get(cube).Add(consts.Coord[consts.Tile]{X: -1, Y: 1})
	_, err = lifecycle.PlaceFacility(world, cube, item, coord)
	require.NoError(t, err)
	st.cursor = consts.Coord[consts.Tile]{X: -1, Y: 1}

	trans, err := st.selectCell(world)
	require.NoError(t, err)
	assert.Equal(t, es.TransPush, trans.Type)
}

func TestCubeFacilityCellMenu_スイッチを持つ設備だけ点け消しを出す(t *testing.T) {
	t.Parallel()
	world, _, cube := parkedFacilityState(t)
	place := func(name string, dx consts.Tile) ecs.Entity {
		item, err := lifecycle.SpawnBackpackItem(world, name, 1)
		require.NoError(t, err)
		coord := world.Components.GridElement.Get(cube).Add(consts.Coord[consts.Tile]{X: dx, Y: 1})
		_, err = lifecycle.PlaceFacility(world, cube, item, coord)
		require.NoError(t, err)
		return item
	}
	storage := place("deployable_storage", -1)
	lamp := place("deployable_lamp", -2)
	choices := func(facility ecs.Entity) []Choice {
		st, err := newCubeFacilityCellMenuState(facility)()
		require.NoError(t, err)
		menu, ok := st.(*ChoiceMenuState)
		require.True(t, ok)
		_, cs := menu.provide(world)
		return cs
	}
	labels := func(facility ecs.Entity) []string {
		cs := choices(facility)
		out := make([]string, len(cs))
		for i, c := range cs {
			out[i] = c.Label
		}
		return out
	}

	storageLabels := labels(storage)
	off := labels(lamp)
	world.Components.FacilitySwitch.Get(lamp).On = true
	on := labels(lamp)

	assert.Equal(t, [][]string{
		{query.T(world, "Remove facility"), query.T(world, "Close")},
		{query.T(world, "Switch on"), query.T(world, "Remove facility"), query.T(world, "Close")},
		{query.T(world, "Switch off"), query.T(world, "Remove facility"), query.T(world, "Close")},
	}, [][]string{storageLabels, off, on})
}

func TestCubeFacilityCellMenu_点けると外す(t *testing.T) {
	t.Parallel()
	world, _, cube := parkedFacilityState(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	lamp, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	coord := world.Components.GridElement.Get(cube).Add(consts.Coord[consts.Tile]{X: -1, Y: 1})
	_, err = lifecycle.PlaceFacility(world, cube, lamp, coord)
	require.NoError(t, err)
	choices := func(facility ecs.Entity) []Choice {
		st, err := newCubeFacilityCellMenuState(facility)()
		require.NoError(t, err)
		menu, ok := st.(*ChoiceMenuState)
		require.True(t, ok)
		_, cs := menu.provide(world)
		return cs
	}
	run := func(label string) {
		for _, c := range choices(lamp) {
			if c.Label == label {
				_, err := c.Run(world)
				require.NoError(t, err)
				return
			}
		}
		require.FailNow(t, "choice not found", label)
	}

	run(query.T(world, "Switch on"))
	switchedOn := query.IsSwitchedOn(world, lamp)
	run(query.T(world, "Remove facility"))

	assert.True(t, switchedOn)
	assert.Equal(t, player, world.Components.LocationInBackpack.Get(lamp).Owner)
}

func TestCubeFacilityMenu_車体の隣を選ぶと枠を置き足す(t *testing.T) {
	t.Parallel()
	world, st, cube := parkedFacilityState(t)
	_, err := lifecycle.SpawnBackpackItem(world, "cube_frame", 1)
	require.NoError(t, err)
	base := world.Components.GridElement.Get(cube).Coord
	st.cursor = consts.Coord[consts.Tile]{X: 1, Y: 0}

	_, err = st.selectCell(world)
	require.NoError(t, err)

	assert.True(t, query.InCubeBody(world, cube, base.Add(consts.Coord[consts.Tile]{X: 1})), "隣のマスが車体になる")
}

func TestCubeTileMenu_空きマスでは設備を置くか枠を外すかを選ぶ(t *testing.T) {
	t.Parallel()
	world, _, cube := parkedFacilityState(t)
	_, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	labels := func(coord consts.Coord[consts.Tile]) []string {
		st, err := newCubeTileMenuState(cube, coord)()
		require.NoError(t, err)
		menu, ok := st.(*ChoiceMenuState)
		require.True(t, ok)
		_, choices := menu.provide(world)
		out := make([]string, len(choices))
		for i, c := range choices {
			out[i] = c.Label
		}
		return out
	}

	removable := labels(consts.Coord[consts.Tile]{X: 9, Y: 13})
	// 2列目の両端を外すと、真ん中のマスだけが前と後ろをつなぐ
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	for _, c := range []consts.Coord[consts.Tile]{{X: 8, Y: 11}, {X: 10, Y: 11}} {
		require.NoError(t, lifecycle.RemoveFrame(world, cube, c, player))
	}
	bridge := labels(consts.Coord[consts.Tile]{X: 9, Y: 11})

	assert.Equal(t, [][]string{
		{query.T(world, "Place facility"), query.T(world, "Remove frame"), query.T(world, "Close")},
		{query.T(world, "Place facility"), query.T(world, "Close")},
	}, [][]string{removable, bridge}, "外しても車体がつながるマスは外せ、外すと車体が分かれるマスは外せない")
}

func TestCubeFacilityCellMenu_中身の残る収納は外さずログに出す(t *testing.T) {
	t.Parallel()
	world, _, cube := parkedFacilityState(t)
	storage, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	coord := world.Components.GridElement.Get(cube).Add(consts.Coord[consts.Tile]{X: -1, Y: 1})
	_, err = lifecycle.PlaceFacility(world, cube, storage, coord)
	require.NoError(t, err)
	_, err = lifecycle.SpawnStorageItem(world, "stone", 1, storage)
	require.NoError(t, err)
	st, err := newCubeFacilityCellMenuState(storage)()
	require.NoError(t, err)
	menu, ok := st.(*ChoiceMenuState)
	require.True(t, ok)
	_, choices := menu.provide(world)

	var removed bool
	for _, c := range choices {
		if c.Label == query.T(world, "Remove facility") {
			_, err := c.Run(world)
			require.NoError(t, err)
			removed = true
		}
	}
	require.True(t, removed)

	assert.True(t, world.Components.Prop.Has(storage), "置物のまま残る")
	entries := query.GetGameLog(world).GetRecentEntries(1)
	require.Len(t, entries, 1)
	assert.Equal(t, query.T(world, "Cannot remove: empty its contents first."), entries[0].Text())
}
