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
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/kijimaD/ruins/internal/world/stage"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRefillTargets_手が届くためる物のうち入れ物でない物を満タンの物も含めて並べる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	used, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(used).Amount = 100
	full, err := lifecycle.SpawnBackpackItem(world, "flashlight", 1)
	require.NoError(t, err)
	torch, err := lifecycle.SpawnBackpackItem(world, "torch", 1)
	require.NoError(t, err)
	_, err = lifecycle.SpawnBackpackItem(world, "lamp_oil", 1)
	require.NoError(t, err)
	near, err := lifecycle.SpawnFieldItem(world, "hand_lantern", 6, 5, 1)
	require.NoError(t, err)
	_, err = lifecycle.SpawnFieldItem(world, "hand_lantern", 7, 5, 1)
	require.NoError(t, err)
	hearth, err := lifecycle.SpawnProp(world, "brazier", 5, 4)
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 4, Y: 6})
	require.NoError(t, err)

	assert.ElementsMatch(t, []ecs.Entity{used, full, torch, near, hearth, cube}, refillTargets(world),
		"持っている物と、足元か隣の灯り・炉・キューブを並べる。入れ物の灯油と2マス先の灯りは並べない")
}

func TestRefillTargets_運転している間もキューブを並べる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})
	cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	hearth, err := lifecycle.SpawnProp(world, "brazier", 11, 10)
	require.NoError(t, err)
	lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	lifecycle.StartDriving(world, cube)

	require.True(t, query.PlayerOnCubeControls(world, cube))
	assert.ElementsMatch(t, []ecs.Entity{cube, hearth, lantern}, refillTargets(world))
}

func TestRefillTargets_同じ所にある同じ物は1行にまとめる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	_, err := lifecycle.SpawnFieldItem(world, "hand_lantern", 6, 5, 3)
	require.NoError(t, err)
	_, err = lifecycle.SpawnBackpackItem(world, "hand_lantern", 2)
	require.NoError(t, err)

	assert.Len(t, refillTargets(world), 2, "床の3つと持っている2つが、それぞれ1行になる")
}

func TestStoreFillSink_油をためる物は同じ種別の入れ物からだけ入れられる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
	lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	sink := StoreFillSink(world, lantern)
	tests := []struct {
		rawID string
		want  bool
	}{
		{rawID: "lamp_oil", want: true},
		{rawID: "battery", want: false},
		{rawID: "firewood", want: false},
	}
	for _, tt := range tests {
		fuel, err := lifecycle.SpawnBackpackItem(world, rawschema.ItemId(tt.rawID), 1)
		require.NoError(t, err)
		assert.Equal(t, tt.want, sink.accepts(world, fuel), tt.rawID)
	}
}

func TestStoreFillSink_満タンになったら閉じてよい(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
	lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(lantern).Amount = gc.EnergyAmount(0)
	oil, err := lifecycle.SpawnBackpackItem(world, "lamp_oil", 1)
	require.NoError(t, err)
	sink := StoreFillSink(world, lantern)
	require.False(t, sink.done(world))

	require.NoError(t, sink.feed(world, oil))
	assert.True(t, sink.done(world), "満タンの燃料1つで満タンになる")
}

func TestStoreFillSink_燃料の残りが足りなければ満タンにならず閉じない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
	lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(lantern).Amount = gc.EnergyAmount(0)
	oil, err := lifecycle.SpawnBackpackItem(world, "lamp_oil", 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(oil).Amount = gc.EnergyAmount(400)
	sink := StoreFillSink(world, lantern)
	assert.Equal(t, "400", sink.gain(world, oil), "増える量は燃料の残り")

	require.NoError(t, sink.feed(world, oil))
	assert.Equal(t, gc.EnergyAmount(400), world.Components.EnergyStore.Get(lantern).Amount)
	assert.False(t, sink.done(world))
}

func TestFeedFuelMenuState_灯りを満タンにしたら閉じる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
	lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(lantern).Amount = gc.EnergyAmount(0)
	_, err = lifecycle.SpawnBackpackItem(world, "lamp_oil", 2)
	require.NoError(t, err)
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return "", false }
	st := &FeedFuelMenuState{sink: StoreFillSink(world, lantern)}
	require.NoError(t, st.OnStart(world))
	_, err = st.Update(world)
	require.NoError(t, err)

	tr, err := st.DoAction(world, inputmapper.ActionMenuSelect)
	require.NoError(t, err)
	assert.Equal(t, es.TransPop, tr.Type)
	assert.Equal(t, gc.EnergyAmount(1500), world.Components.EnergyStore.Get(lantern).Amount)
}

func TestStoreFillSink_満タンなら燃料を使わずログだけ出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
	lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	oil, err := lifecycle.SpawnBackpackItem(world, "lamp_oil", 1)
	require.NoError(t, err)
	sink := StoreFillSink(world, lantern)
	assert.Equal(t, "0", sink.gain(world, oil), "満タンなら増える量は0")

	require.NoError(t, sink.feed(world, oil))
	assert.True(t, world.ECS.Alive(oil), "燃料は使わない")
	assert.Equal(t, query.T(world, "It is already full."), query.GetGameLog(world).GetRecentEntries(1)[0].Text())
}

func TestStoreDrainSink_空の燃料へ抜いてログを出し灯りが0になれば閉じてよい(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
	lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(lantern).Amount = gc.EnergyAmount(600)
	oil, err := lifecycle.SpawnBackpackItem(world, "lamp_oil", 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(oil).Amount = gc.EnergyAmount(0)
	sink := StoreDrainSink(world, lantern)
	require.True(t, sink.accepts(world, oil))
	assert.Equal(t, "600", sink.gain(world, oil), "抜ける量は灯りの残量")

	require.NoError(t, sink.feed(world, oil))

	assert.Equal(t, gc.EnergyAmount(600), world.Components.EnergyStore.Get(oil).Amount)
	assert.True(t, sink.done(world))
	assert.Equal(t, query.T(world, "Drained %s into %s.", "Hand Lantern", "Lamp Oil"), query.GetGameLog(world).GetRecentEntries(1)[0].Text())
}

func TestStoreDrainSink_抜く先が満タンになって無くなれば閉じてよい(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
	lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	oil, err := lifecycle.SpawnBackpackItem(world, "lamp_oil", 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(oil).Amount = gc.EnergyAmount(1125)
	sink := StoreDrainSink(world, lantern)

	require.NoError(t, sink.feed(world, oil))

	assert.Equal(t, gc.EnergyAmount(1125), world.Components.EnergyStore.Get(lantern).Amount, "灯りには抜ききれない分が残る")
	assert.True(t, sink.done(world))
}

func TestRefillMenuState_Fetch(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		light         int
		fuel          int
		fillDisabled  bool
		drainDisabled bool
	}{
		{name: "燃料を持たなければどちらも選べない", light: 600, fuel: -1, fillDisabled: true, drainDisabled: true},
		{name: "減っていて使いかけの燃料を持てばどちらも選べる", light: 600, fuel: 700},
		{name: "満タンなら満たせず満タンでない燃料へ抜ける", light: 1500, fuel: 700, fillDisabled: true},
		{name: "空の燃料では満たせないが抜ける", light: 600, fuel: 0, fillDisabled: true},
		{name: "満タンの燃料へは抜けない", light: 600, fuel: 1500, drainDisabled: true},
		{name: "残量0の灯りからは抜けない", light: 0, fuel: 0, fillDisabled: true, drainDisabled: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
			lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
			require.NoError(t, err)
			world.Components.EnergyStore.Get(lantern).Amount = gc.EnergyAmount(tt.light)
			if tt.fuel >= 0 {
				oil, err := lifecycle.SpawnBackpackItem(world, "lamp_oil", 1)
				require.NoError(t, err)
				world.Components.EnergyStore.Get(oil).Amount = gc.EnergyAmount(tt.fuel)
			}
			expected := []refillRow{{Entity: lantern, Disabled: tt.fillDisabled}, {Entity: lantern, Disabled: tt.drainDisabled}}

			props, err := (&RefillMenuState{}).Fetch(world)
			require.NoError(t, err)

			labels := make([]string, 0, len(props.Tabs))
			got := make([]refillRow, 0, len(props.Tabs))
			for _, tab := range props.Tabs {
				labels = append(labels, tab.Label)
				require.Len(t, tab.Items, 1)
				got = append(got, tab.Items[0])
			}
			assert.Equal(t, []string{query.T(world, "Fill"), query.T(world, "Drain")}, labels)
			assert.Equal(t, expected, got)
		})
	}
}

func TestRefillMenuState_灯りを持たなければどのタブも空(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})

	props, err := (&RefillMenuState{}).Fetch(world)

	require.NoError(t, err)
	require.Len(t, props.Tabs, 2)
	assert.Empty(t, props.Tabs[0].Items)
	assert.Empty(t, props.Tabs[1].Items)
}

func TestRefillMenuState_選べる灯りを選ぶと給油メニューへ進み選べない灯りでは進まない(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		tab   int
		light int
		fuel  int
		want  es.TransType
	}{
		{name: "満たせる灯り", tab: 0, light: 600, fuel: 700, want: es.TransPush},
		{name: "残量のある燃料が無ければ満たせない", tab: 0, light: 600, fuel: 0, want: es.TransNone},
		{name: "満タンの灯りは満たせない", tab: 0, light: 1500, fuel: 700, want: es.TransNone},
		{name: "抜ける灯り", tab: 1, light: 600, fuel: 700, want: es.TransPush},
		{name: "残量0の灯りからは抜けない", tab: 1, light: 0, fuel: 700, want: es.TransNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t, testutil.WithUI())
			world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
			lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
			require.NoError(t, err)
			world.Components.EnergyStore.Get(lantern).Amount = gc.EnergyAmount(tt.light)
			oil, err := lifecycle.SpawnBackpackItem(world, "lamp_oil", 1)
			require.NoError(t, err)
			world.Components.EnergyStore.Get(oil).Amount = gc.EnergyAmount(tt.fuel)
			world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return "", false }
			st := &RefillMenuState{}
			require.NoError(t, st.OnStart(world))
			_, err = st.Update(world)
			require.NoError(t, err)
			st.screen.SetTab(tt.tab)
			_, err = st.Update(world)
			require.NoError(t, err)

			tr, err := st.DoAction(world, inputmapper.ActionMenuSelect)

			require.NoError(t, err)
			assert.Equal(t, tt.want, tr.Type)
		})
	}
}

func TestRefillMenuState_同じ世界から作ったpropsは等しい(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
	_, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	st := &RefillMenuState{}

	first, err := st.Fetch(world)
	require.NoError(t, err)
	second, err := st.Fetch(world)
	require.NoError(t, err)

	assert.Equal(t, first, second, "props が関数を持つと毎フレーム変わったと判定され、描き直しが止まらない")
}

func TestRefillMenuState_上の灯りが選べなければ下の灯りにカーソルが止まり選ぶと進む(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
	// 名前の順で Flashlight が上、Hand Lantern が下に並ぶ。満タンの懐中電灯は満たせない
	_, err := lifecycle.SpawnBackpackItem(world, "flashlight", 1)
	require.NoError(t, err)
	lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(lantern).Amount = gc.EnergyAmount(600)
	_, err = lifecycle.SpawnBackpackItem(world, "lamp_oil", 1)
	require.NoError(t, err)
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return "", false }
	st := &RefillMenuState{}
	require.NoError(t, st.OnStart(world))
	_, err = st.Update(world)
	require.NoError(t, err)

	got, ok := st.selectedEntity()
	require.True(t, ok)
	assert.Equal(t, lantern, got)
	tr, err := st.DoAction(world, inputmapper.ActionMenuSelect)
	require.NoError(t, err)
	assert.Equal(t, es.TransPush, tr.Type)
}

func TestRefillMenuState_すべての行が選べなくても詳細はカーソルの灯りを見せる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
	lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return "", false }
	st := &RefillMenuState{}
	require.NoError(t, st.OnStart(world))
	_, err = st.Update(world)
	require.NoError(t, err)

	got, ok := st.selectedEntity()
	require.True(t, ok)
	assert.Equal(t, lantern, got, "燃料を持たないので行は選べないが、詳細の対象はカーソルの灯り")
	tr, err := st.DoAction(world, inputmapper.ActionMenuSelect)
	require.NoError(t, err)
	assert.Equal(t, es.TransNone, tr.Type)
}

func TestStoreFillSink_熱をためる炉は燃やせる物を何でも受け入れても点かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
	hearth, err := lifecycle.SpawnProp(world, "brazier", 6, 5)
	require.NoError(t, err)
	firewood, err := lifecycle.SpawnBackpackItem(world, "firewood", 1)
	require.NoError(t, err)
	oil, err := lifecycle.SpawnBackpackItem(world, "lamp_oil", 1)
	require.NoError(t, err)
	battery, err := lifecycle.SpawnBackpackItem(world, "battery", 1)
	require.NoError(t, err)
	sink := StoreFillSink(world, hearth)
	assert.Equal(t, []bool{true, true, false}, []bool{sink.accepts(world, firewood), sink.accepts(world, oil), sink.accepts(world, battery)}, "燃えない電池は受けない")
	heat := gc.EnergyAmount(query.HeatContent(world, firewood))

	require.NoError(t, sink.feed(world, firewood))
	assert.Equal(t, []any{heat, false, false}, []any{world.Components.EnergyStore.Get(hearth).Amount, query.IsSwitchedOn(world, hearth), sink.done(world)}, "上限が無いので閉じない")
}

func TestRefillMenuState_隣の燃料の蓄えから携行缶へ詰めると蓄えが減る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	reserve, err := lifecycle.SpawnProp(world, "fuel_reserve", 6, 5)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(reserve).Amount = 10000
	can, err := lifecycle.SpawnBackpackItem(world, "fuel_can", 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(can).Amount = 1000

	st := &RefillMenuState{}
	props, err := st.Fetch(world)
	require.NoError(t, err)
	require.Equal(t, []refillRow{{Entity: reserve}}, props.Tabs[0].Items, "満たすタブにも隣の蓄えが選べる行で並ぶ")
	require.Equal(t, []refillRow{{Entity: reserve}}, props.Tabs[1].Items, "抜くタブに隣の蓄えが選べる行で並ぶ")

	sink := StoreDrainSink(world, reserve)
	assert.Equal(t, "5000", sink.gain(world, can), "携行缶の空きの分だけ詰める")
	require.NoError(t, sink.feed(world, can))

	assert.Equal(t, gc.EnergyAmount(5000), world.Components.EnergyStore.Get(reserve).Amount)
	assert.Equal(t, gc.EnergyAmount(6000), world.Components.EnergyStore.Get(can).Amount)
	assert.True(t, sink.done(world), "満ちた携行缶のほかに詰める先が無いので閉じる")
}

func TestStoreDrainSink_燃料の蓄えは尽きたら閉じる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
	reserve, err := lifecycle.SpawnProp(world, "fuel_reserve", 6, 5)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(reserve).Amount = 2000
	can, err := lifecycle.SpawnBackpackItem(world, "fuel_can", 1)
	require.NoError(t, err)
	sink := StoreDrainSink(world, reserve)

	require.NoError(t, sink.feed(world, can))

	assert.Equal(t, gc.EnergyAmount(0), world.Components.EnergyStore.Get(reserve).Amount)
	assert.Equal(t, gc.EnergyAmount(2000), world.Components.EnergyStore.Get(can).Amount)
	assert.True(t, sink.done(world))
}

func TestStoreFillSink_携行缶の油を燃料の蓄えへ戻し満ちたら閉じる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
	reserve, err := lifecycle.SpawnProp(world, "fuel_reserve", 6, 5)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(reserve).Amount = 23000
	can, err := lifecycle.SpawnBackpackItem(world, "fuel_can", 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(can).Amount = 6000
	sink := StoreFillSink(world, reserve)
	require.True(t, sink.accepts(world, can))
	assert.Equal(t, "1000", sink.gain(world, can), "蓄えの空きの分だけ戻す")

	require.NoError(t, sink.feed(world, can))

	assert.Equal(t, gc.EnergyAmount(24000), world.Components.EnergyStore.Get(reserve).Amount)
	assert.Equal(t, gc.EnergyAmount(5000), world.Components.EnergyStore.Get(can).Amount)
	assert.True(t, sink.done(world))
}

func TestRefillTargets_拾った灯りは拾ったステージを離れても並べる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	first, second := gc.NewDungeonStage("テスト遺跡", 1), gc.NewDungeonStage("テスト遺跡", 2)
	query.GetDungeon(world).CurrentStage = first
	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 3}})
	carried, err := lifecycle.SpawnFieldItem(world, "hand_lantern", 3, 3, 1)
	require.NoError(t, err)
	_, err = lifecycle.SpawnFieldItem(world, "torch", 4, 3, 1)
	require.NoError(t, err)
	stage.Bind(world, first)
	require.NoError(t, lifecycle.MoveToBackpack(world, carried, player))
	require.NoError(t, stage.SwapTo(world, second, func(w.World, gc.StageKey) error { return nil }))
	require.True(t, world.Components.Suspended.Has(carried), "持ち物が拾ったステージと一緒に退避された状態で確かめる")

	assert.Equal(t, []ecs.Entity{carried}, refillTargets(world), "持っている灯りは並べ、前のステージの隣に残した松明は並べない")
}
