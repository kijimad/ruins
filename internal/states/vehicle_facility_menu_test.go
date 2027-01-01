package states

import (
	"slices"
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

// parkedFacilityState は停めた乗り物と設備画面ステートを用意する。乗り物の位置は(10,10)で、車体は x 8..10、y 10..13。
func parkedFacilityState(t *testing.T) (w.World, *VehicleFacilityMenuState, ecs.Entity) {
	t.Helper()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", plane.Coord[consts.Tile]{X: 10, Y: 10})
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
	assert.Equal(t, []plane.Coord[consts.Tile]{{}, {}, {X: -2}}, got, "車体を囲む長方形より外へは出ない")
}

func TestVehicleFacilityMenu_cellKindAtがマス種別を分ける(t *testing.T) {
	t.Parallel()
	world, st, vehicle := parkedFacilityState(t)
	base := world.Components.GridElement.Get(vehicle).Coord

	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	storage, err := lifecycle.PlaceFacility(world, vehicle, item, base)
	require.NoError(t, err)
	kind, got := st.cellKindAt(world, query.NewBodyView(world, st.vehicle), base)
	assert.Equal(t, []any{hud.FacilityCellUsed, storage}, []any{kind, got}, "設備を置いたマスは使用中")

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

	other, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	used := base.Add(plane.Coord[consts.Tile]{X: -2, Y: 1})
	_, err = lifecycle.PlaceFacility(world, vehicle, other, used)
	require.NoError(t, err)
	kind, facility := st.cellKindAt(world, query.NewBodyView(world, st.vehicle), used)
	assert.Equal(t, hud.FacilityCellUsed, kind)
	assert.Equal(t, other, facility, "Used のとき装着されている設備を併せて返す")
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
		"位置": st.cursorContent(world, query.NewBodyView(world, st.vehicle), base),
		"空き": st.cursorContent(world, query.NewBodyView(world, st.vehicle), base.Add(plane.Coord[consts.Tile]{X: -1, Y: 1})),
		"外":  st.cursorContent(world, query.NewBodyView(world, st.vehicle), base.Add(plane.Coord[consts.Tile]{X: 1, Y: 0})),
		"設備": st.cursorContent(world, query.NewBodyView(world, st.vehicle), used),
	}
	assert.Equal(t, map[string]string{
		"位置": "Test Engine 100/100",
		"空き": query.T(world, "Empty"),
		"外":  "",
		"設備": query.GetEntityName(item, world) + " 60/60",
	}, got)
}

func TestVehicleFacilityMenu_doActionが入力を捌く(t *testing.T) {
	t.Parallel()
	world, st, _ := parkedFacilityState(t)

	trans, err := st.doAction(world, inputmapper.ActionMenuCancel)
	require.NoError(t, err)
	assert.Equal(t, es.TransPop, trans.Type, "キャンセルで閉じる")

	st.cursor = plane.Coord[consts.Tile]{X: -1, Y: 0}
	_, err = st.doAction(world, inputmapper.ActionMenuRight)
	require.NoError(t, err)
	assert.Equal(t, plane.Coord[consts.Tile]{X: 0, Y: 0}, st.cursor, "方向キーでカーソルが動く")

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

func TestVehicleFacilityMenu_部品を移すを選ぶと付く場所の空いたマスへ移す(t *testing.T) {
	t.Parallel()
	world, st, vehicle := parkedFacilityState(t)
	base := world.Components.GridElement.Get(vehicle).Coord
	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	seat, err := lifecycle.PlaceFacility(world, vehicle, item, base)
	require.NoError(t, err)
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
		i := slices.IndexFunc(cs, func(c Choice) bool { return c.Label == query.T(world, "Move %s", query.GetEntityName(item, world)) })
		require.NotEqual(t, -1, i)
		_, err = cs[i].Run(world)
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
	assert.Equal(t, []any{to, base, plane.Coord[consts.Tile]{X: -1, Y: 1}, gc.InvalidEntity},
		[]any{world.Components.GridElement.Get(seat).Coord, world.Components.GridElement.Get(vehicle).Coord, st.cursor, st.moving},
		"設備を移しても乗り物の位置は動かず、カーソルは移した先に来て、選び終える")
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

// tileMenuChoices は車体の coord のマスのメニューの選択肢を返す
func tileMenuChoices(t *testing.T, world w.World, vehicle ecs.Entity, coord plane.Coord[consts.Tile]) []Choice {
	t.Helper()
	st, err := newVehicleTileMenuState(vehicle, coord, func(ecs.Entity) {})()
	require.NoError(t, err)
	menu, ok := st.(*ChoiceMenuState)
	require.True(t, ok)
	_, cs := menu.provide(world)
	return cs
}

// choiceLabels は選択肢の文言を並べて返す
func choiceLabels(cs []Choice) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Label
	}
	return out
}

func TestVehicleTileMenu_部品ごとに外すと移すを出し点け消しは出さない(t *testing.T) {
	t.Parallel()
	world, _, vehicle := parkedFacilityState(t)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	place := func(name string, dx consts.Tile) (ecs.Entity, plane.Coord[consts.Tile]) {
		item, err := lifecycle.SpawnBackpackItem(world, rawschema.ItemId(name), 1)
		require.NoError(t, err)
		coord := world.Components.GridElement.Get(vehicle).Add(plane.Coord[consts.Tile]{X: dx, Y: 1})
		_, err = lifecycle.PlaceFacility(world, vehicle, item, coord)
		require.NoError(t, err)
		return item, coord
	}
	storage, storageAt := place("deployable_storage", -1)
	lamp, lampAt := place("deployable_lamp", -2)
	world.Components.Switch.Get(lamp).On = true
	want := func(e ecs.Entity) []string {
		name := query.GetEntityName(e, world)
		return []string{query.T(world, "Remove %s", name), query.T(world, "Move %s", name), query.T(world, "Close")}
	}

	assert.Equal(t, [][]string{want(storage), want(lamp)}, [][]string{choiceLabels(tileMenuChoices(t, world, vehicle, storageAt)), choiceLabels(tileMenuChoices(t, world, vehicle, lampAt))},
		"点け消しは隣に立って行う")
	_, err = tileMenuChoices(t, world, vehicle, lampAt)[0].Run(world)
	require.NoError(t, err)
	assert.Equal(t, []any{player, false}, []any{world.Components.LocationInBackpack.Get(lamp).Owner, query.IsSwitchedOn(world, lamp)}, "外すと消えて持ち物に戻る")
}

func TestVehicleTileMenu_部品の無いマスでは付けるを選ぶ(t *testing.T) {
	t.Parallel()
	world, _, vehicle := parkedFacilityState(t)
	_, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)

	assert.Equal(t, []string{query.T(world, "Install part"), query.T(world, "Close")}, choiceLabels(tileMenuChoices(t, world, vehicle, plane.Coord[consts.Tile]{X: 9, Y: 13})))
}

func TestVehicleTileMenu_中身の残る収納は外さずログに出す(t *testing.T) {
	t.Parallel()
	world, _, vehicle := parkedFacilityState(t)
	storage, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	coord := world.Components.GridElement.Get(vehicle).Add(plane.Coord[consts.Tile]{X: -1, Y: 1})
	_, err = lifecycle.PlaceFacility(world, vehicle, storage, coord)
	require.NoError(t, err)
	_, err = lifecycle.SpawnStorageItem(world, "stone", 1, storage)
	require.NoError(t, err)

	_, err = tileMenuChoices(t, world, vehicle, coord)[0].Run(world)
	require.NoError(t, err)

	assert.True(t, world.Components.Prop.Has(storage), "置物のまま残る")
	entries := query.GetGameLog(world).GetRecentEntries(1)
	require.Len(t, entries, 1)
	assert.Equal(t, query.T(world, "Cannot remove: empty its contents first."), entries[0].Text())
}

func TestVehicleTileMenu_部品を外して付け直し結果をログに出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetUserSettings(world).Language = "en"
	front := plane.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, front, "ash")
	require.NoError(t, err)
	bike, err := lifecycle.SpawnVehicle(world, "bicycle", front)
	require.NoError(t, err)
	wheel := query.PartsAt(world, bike, front)[0]
	world.Components.Charge.Get(wheel).Current = 10

	attached := tileMenuChoices(t, world, bike, front)
	_, err = attached[0].Run(world)
	require.NoError(t, err)
	_, err = lifecycle.SpawnItemInBackpack(world, "monkey_wrench", 1, player)
	require.NoError(t, err)
	_, err = attached[0].Run(world)
	require.NoError(t, err)
	missing := tileMenuChoices(t, world, bike, front)
	picker := &VehicleFacilitySelectState{vehicle: bike, coord: front}
	props, err := picker.Fetch(world)
	require.NoError(t, err)
	require.NoError(t, placeFacilityChoice(world, bike, front, props.Candidates, 0))

	assert.Equal(t, [][]string{{"Remove Bicycle Wheel", "Move Bicycle Wheel", "Repair Bicycle Wheel", "Close"}, {"Install part", "Close"}},
		[][]string{choiceLabels(attached), choiceLabels(missing)})
	assert.Equal(t, []string{
		"Not enough to remove Bicycle Wheel: Prying 0/1",
		"You removed Bicycle Wheel.",
		"You installed Bicycle Wheel.",
	}, query.GetGameLog(world).GetHistory())
	assert.Equal(t, []any{front, 10, true}, []any{world.Components.GridElement.Get(wheel).Coord, world.Components.Charge.Get(wheel).Current, query.Drivable(world, bike)},
		"外した車輪が耐久を持ったまま同じマスへ戻り、運転できる")
}
