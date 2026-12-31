package states

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/widgets/hud"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// parkedFacilityState は停めた乗り物と設備画面ステートを用意する。操縦盤は(10,10)で、車体は x 8..10、y 10..13。
func parkedFacilityState(t *testing.T) (w.World, *VehicleFacilityMenuState, ecs.Entity) {
	t.Helper()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	return world, &VehicleFacilityMenuState{vehicle: vehicle, moving: gc.InvalidEntity}, vehicle
}

func TestVehicleFacilityMenu_moveCursorは範囲でクランプする(t *testing.T) {
	t.Parallel()
	world, st, _ := parkedFacilityState(t)

	st.moveCursor(world, 1, 0)
	got := make([]plane.Coord[consts.Tile], 0, 3)
	got = append(got, st.cursor)
	st.moveCursor(world, 1, 0)
	got = append(got, st.cursor)
	for range 5 {
		st.moveCursor(world, -1, 0)
	}
	got = append(got, st.cursor)
	assert.Equal(t, []plane.Coord[consts.Tile]{{X: 1}, {X: 1}, {X: -3}}, got, "車体と、その外周の1マスより外へは出ない")
}

func TestVehicleFacilityMenu_cellKindAtがマス種別を分ける(t *testing.T) {
	t.Parallel()
	world, st, vehicle := parkedFacilityState(t)
	base := world.Components.GridElement.Get(vehicle).Coord

	kind, seat := st.cellKindAt(world, query.NewBodyView(world, st.vehicle), base)
	assert.Equal(t, hud.FacilityCellUsed, kind, "乗り物の位置は操縦盤のマス")
	assert.True(t, world.Components.VehicleControls.Has(seat))

	empty := base.Add(plane.Coord[consts.Tile]{X: -1, Y: 1})
	kind, _ = st.cellKindAt(world, query.NewBodyView(world, st.vehicle), empty)
	assert.Equal(t, hud.FacilityCellEmpty, kind)

	blocked := base.Add(plane.Coord[consts.Tile]{X: -1, Y: 2})
	wall := world.ECS.NewEntity()
	world.Components.GridElement.Add(wall, &gc.GridElement{Coord: blocked})
	world.Components.Tile.Add(wall, &gc.Tile{})
	world.Components.Passage.Add(wall, &gc.Passage{})
	world.Components.Visibility.Add(wall, &gc.Visibility{})
	query.InvalidateSpatialIndex(world)
	kind, _ = st.cellKindAt(world, query.NewBodyView(world, st.vehicle), blocked)
	assert.Equal(t, hud.FacilityCellBlocked, kind)

	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	used := base.Add(plane.Coord[consts.Tile]{X: -2, Y: 1})
	_, err = lifecycle.PlaceFacility(world, vehicle, item, used)
	require.NoError(t, err)
	kind, facility := st.cellKindAt(world, query.NewBodyView(world, st.vehicle), used)
	assert.Equal(t, hud.FacilityCellUsed, kind)
	assert.Equal(t, item, facility, "Used のとき装着されている設備を併せて返す")
}

func TestVehicleFacilityMenu_cursorContentがマスの内容名を返す(t *testing.T) {
	t.Parallel()
	world, st, vehicle := parkedFacilityState(t)
	base := world.Components.GridElement.Get(vehicle).Coord
	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	used := base.Add(plane.Coord[consts.Tile]{X: -2, Y: 1})
	_, err = lifecycle.PlaceFacility(world, vehicle, item, used)
	require.NoError(t, err)

	got := map[string]string{
		"操縦盤": st.cursorContent(world, query.NewBodyView(world, st.vehicle), base),
		"空き":  st.cursorContent(world, query.NewBodyView(world, st.vehicle), base.Add(plane.Coord[consts.Tile]{X: -1, Y: 1})),
		"外":   st.cursorContent(world, query.NewBodyView(world, st.vehicle), base.Add(plane.Coord[consts.Tile]{X: 1, Y: 0})),
		"設備":  st.cursorContent(world, query.NewBodyView(world, st.vehicle), used),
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

func TestVehicleFacilityMenu_doActionが入力を捌く(t *testing.T) {
	t.Parallel()
	world, st, _ := parkedFacilityState(t)

	trans, err := st.doAction(world, inputmapper.ActionMenuCancel)
	require.NoError(t, err)
	assert.Equal(t, es.TransPop, trans.Type, "キャンセルで閉じる")

	st.cursor = plane.Coord[consts.Tile]{X: 0, Y: 0}
	_, err = st.doAction(world, inputmapper.ActionMenuRight)
	require.NoError(t, err)
	assert.Equal(t, plane.Coord[consts.Tile]{X: 1, Y: 0}, st.cursor, "方向キーでカーソルが動く")

	trans, err = st.doAction(world, inputmapper.ActionOpenKeyHelp)
	require.NoError(t, err)
	assert.Equal(t, es.TransPush, trans.Type, "? でキーの一覧を重ねる")
}

func TestVehicleFacilityMenu_selectCellの空きマスは装着選択へ進む(t *testing.T) {
	t.Parallel()
	world, st, _ := parkedFacilityState(t)
	// 装着する候補をバックパックに用意する。無いとログのみで進まない
	_, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	st.cursor = plane.Coord[consts.Tile]{X: -1, Y: 1}

	trans, err := st.selectCell(world)
	require.NoError(t, err)
	assert.Equal(t, es.TransPush, trans.Type, "空きマスで決定すると装着アイテム選択へ進む")
}

func TestPlaceFacilityChoice_範囲内は装着し範囲外は何もしない(t *testing.T) {
	t.Parallel()
	world, _, vehicle := parkedFacilityState(t)
	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	coord := world.Components.GridElement.Get(vehicle).Add(plane.Coord[consts.Tile]{X: -1, Y: 1})

	// 範囲外は装着しない
	require.NoError(t, placeFacilityChoice(world, vehicle, coord, []ecs.Entity{item}, 5))
	assert.True(t, world.Components.LocationInBackpack.Has(item), "範囲外の idx では装着しない")

	// 範囲内は装着する
	require.NoError(t, placeFacilityChoice(world, vehicle, coord, []ecs.Entity{item}, 0))
	assert.True(t, world.Components.LocationOnField.Has(item), "範囲内の idx で装着する")
}

func TestVehicleFacilityMenu_Updateは運転している間は閉じる(t *testing.T) {
	t.Parallel()
	world, st, vehicle := parkedFacilityState(t)
	lifecycle.StartDriving(world, vehicle)

	trans, err := st.Update(world)
	require.NoError(t, err)
	assert.Equal(t, es.TransPop, trans.Type)
}

func TestVehicleFacilityMenu_設備を移すを選ぶと空きマスへ移す(t *testing.T) {
	t.Parallel()
	world, st, vehicle := parkedFacilityState(t)
	base := world.Components.GridElement.Get(vehicle).Coord
	seat, ok := query.FacilityAt(world, base)
	require.True(t, ok)
	startMoving := func() {
		t.Helper()
		trans, err := st.selectCell(world)
		require.NoError(t, err)
		require.Equal(t, es.TransPush, trans.Type)
		menu, err := trans.NewStateFuncs[0]()
		require.NoError(t, err)
		choice, ok := menu.(*ChoiceMenuState)
		require.True(t, ok)
		_, cs := choice.provide(world)
		require.Equal(t, query.T(world, "Move facility"), cs[0].Label)
		_, err = cs[0].Run(world)
		require.NoError(t, err)
	}

	startMoving()
	require.Equal(t, seat, st.moving, "設備を移すを選ぶと移し始める")
	trans, err := st.doAction(world, inputmapper.ActionMenuCancel)
	require.NoError(t, err)
	assert.Equal(t, []any{es.TransNone, gc.InvalidEntity}, []any{trans.Type, st.moving}, "キャンセルは移すのをやめるだけで閉じない")

	startMoving()
	st.cursor = plane.Coord[consts.Tile]{X: -1, Y: 1}
	_, err = st.selectCell(world)
	require.NoError(t, err)

	to := base.Add(plane.Coord[consts.Tile]{X: -1, Y: 1})
	assert.Equal(t, []any{to, to, plane.Coord[consts.Tile]{}, gc.InvalidEntity},
		[]any{world.Components.GridElement.Get(seat).Coord, world.Components.GridElement.Get(vehicle).Coord, st.cursor, st.moving},
		"操縦盤を移すと乗り物の位置も移り、カーソルは移した先に来て、選び終える")
}

func TestVehicleFacilitySelect_Fetchが装着候補を返す(t *testing.T) {
	t.Parallel()
	world, _, vehicle := parkedFacilityState(t)
	_, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)

	st := &VehicleFacilitySelectState{vehicle: vehicle, coord: plane.Coord[consts.Tile]{X: 9, Y: 11}}
	props, err := st.Fetch(world)
	require.NoError(t, err)
	assert.Len(t, props.Candidates, 1, "バックパックの装着アイテムを候補に出す")
}

func TestVehicleFacilitySelect_Fetchはプレイヤー不在でエラー(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	st := &VehicleFacilitySelectState{vehicle: world.ECS.NewEntity()}
	_, err := st.Fetch(world)
	require.Error(t, err, "プレイヤー不在は握りつぶさず error")
}

func TestVehicleFacilityMenu_selectCellの設備マスは外すかを選ぶ(t *testing.T) {
	t.Parallel()
	world, st, vehicle := parkedFacilityState(t)
	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	coord := world.Components.GridElement.Get(vehicle).Add(plane.Coord[consts.Tile]{X: -1, Y: 1})
	_, err = lifecycle.PlaceFacility(world, vehicle, item, coord)
	require.NoError(t, err)
	st.cursor = plane.Coord[consts.Tile]{X: -1, Y: 1}

	trans, err := st.selectCell(world)
	require.NoError(t, err)
	assert.Equal(t, es.TransPush, trans.Type)
}

func TestVehicleFacilityCellMenu_点け消しを出さず外すと閉じるだけを出す(t *testing.T) {
	t.Parallel()
	world, _, vehicle := parkedFacilityState(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	place := func(name string, dx consts.Tile) ecs.Entity {
		item, err := lifecycle.SpawnBackpackItem(world, rawschema.ItemId(name), 1)
		require.NoError(t, err)
		coord := world.Components.GridElement.Get(vehicle).Add(plane.Coord[consts.Tile]{X: dx, Y: 1})
		_, err = lifecycle.PlaceFacility(world, vehicle, item, coord)
		require.NoError(t, err)
		return item
	}
	storage := place("deployable_storage", -1)
	lamp := place("deployable_lamp", -2)
	world.Components.Switch.Get(lamp).On = true
	choices := func(facility ecs.Entity) []Choice {
		st, err := newVehicleFacilityCellMenuState(facility, func() {})()
		require.NoError(t, err)
		menu, ok := st.(*ChoiceMenuState)
		require.True(t, ok)
		_, cs := menu.provide(world)
		return cs
	}
	labels := func(facility ecs.Entity) []string {
		cs := choices(facility)
		out := make([]string, 0, len(cs))
		for _, c := range cs {
			out = append(out, c.Label)
		}
		return out
	}
	want := []string{query.T(world, "Move facility"), query.T(world, "Remove facility"), query.T(world, "Close")}
	assert.Equal(t, [][]string{want, want}, [][]string{labels(storage), labels(lamp)}, "点け消しは隣に立って行う")

	_, err = choices(lamp)[1].Run(world)
	require.NoError(t, err)
	assert.Equal(t, []any{player, false}, []any{world.Components.LocationInBackpack.Get(lamp).Owner, query.IsSwitchedOn(world, lamp)}, "外すと消えて持ち物に戻る")
}
func TestVehicleFacilityMenu_車体の隣を選ぶと枠を置き足す(t *testing.T) {
	t.Parallel()
	world, st, vehicle := parkedFacilityState(t)
	_, err := lifecycle.SpawnBackpackItem(world, "cube_frame", 1)
	require.NoError(t, err)
	base := world.Components.GridElement.Get(vehicle).Coord
	st.cursor = plane.Coord[consts.Tile]{X: 1, Y: 0}

	_, err = st.selectCell(world)
	require.NoError(t, err)

	assert.True(t, query.InVehicleBody(world, vehicle, base.Add(plane.Coord[consts.Tile]{X: 1})), "隣のマスが車体になる")
}

func TestVehicleTileMenu_空きマスでは設備を置くか枠を外すかを選ぶ(t *testing.T) {
	t.Parallel()
	world, _, vehicle := parkedFacilityState(t)
	_, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	labels := func(coord plane.Coord[consts.Tile]) []string {
		st, err := newVehicleTileMenuState(vehicle, coord)()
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

	removable := labels(plane.Coord[consts.Tile]{X: 9, Y: 13})
	// 2列目の両端を外すと、真ん中のマスだけが前と後ろをつなぐ
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	for _, c := range []plane.Coord[consts.Tile]{{X: 8, Y: 11}, {X: 10, Y: 11}} {
		require.NoError(t, lifecycle.RemoveFrame(world, vehicle, c, player))
	}
	bridge := labels(plane.Coord[consts.Tile]{X: 9, Y: 11})

	assert.Equal(t, [][]string{
		{query.T(world, "Place facility"), query.T(world, "Remove frame"), query.T(world, "Close")},
		{query.T(world, "Place facility"), query.T(world, "Close")},
	}, [][]string{removable, bridge}, "外しても車体がつながるマスは外せ、外すと車体が分かれるマスは外せない")
}

func TestVehicleFacilityCellMenu_中身の残る収納は外さずログに出す(t *testing.T) {
	t.Parallel()
	world, _, vehicle := parkedFacilityState(t)
	storage, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	coord := world.Components.GridElement.Get(vehicle).Add(plane.Coord[consts.Tile]{X: -1, Y: 1})
	_, err = lifecycle.PlaceFacility(world, vehicle, storage, coord)
	require.NoError(t, err)
	_, err = lifecycle.SpawnStorageItem(world, "stone", 1, storage)
	require.NoError(t, err)
	st, err := newVehicleFacilityCellMenuState(storage, func() {})()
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
