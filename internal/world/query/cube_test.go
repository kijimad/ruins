package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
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

func TestDriveFuelCost(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		total consts.Milligram
		want  consts.Heat
	}{
		{"空のキューブは基準燃料だけかかる", 0, consts.DriveFuelBase},
		{"10kgに届かない重さは加算されない", consts.Milligram(9 * consts.MilligramPerKg), consts.DriveFuelBase},
		{"総重量10kgで基準に1加算される", consts.Milligram(10 * consts.MilligramPerKg), consts.DriveFuelBase + 1},
		{"総重量95kgで基準に9加算される", consts.Milligram(95 * consts.MilligramPerKg), consts.DriveFuelBase + 9},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, query.DriveFuelCost(tt.total))
		})
	}
}

func TestCubeFuelCapacity_基準に装着中モジュールのボーナスを足す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 3, Y: 3})
	require.NoError(t, err)
	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)
	for slot, id := range []string{"cube_fuel_module", "cube_fuel_module"} {
		m, err := lifecycle.SpawnBackpackItem(world, rawschema.ItemId(id), 1)
		require.NoError(t, err)
		lifecycle.MoveToInstalled(world, m, cube, slot)
	}

	// 燃料モジュールは raw で 1500。2つ付ければ足し合わせる
	assert.Equal(t, consts.CubeFuelCapacityBase+3000, query.CubeFuelCapacity(world, cube))
}

// addCubeStorageItem はキューブ収納に材質と重量を持つアイテムを1つ足す。
// 生エンティティで足りる query 層のユニットテスト用。
func addCubeStorageItem(t *testing.T, world w.World, cube ecs.Entity, kind rawschema.MaterialId, mg consts.Milligram) {
	t.Helper()
	e := world.ECS.NewEntity()
	world.Components.Material.Add(e, &gc.Material{Kind: kind})
	world.Components.Weight.Add(e, &gc.Weight{Milligram: mg})
	world.Components.LocationInStorage.Add(e, &gc.LocationInStorage{Owner: cube})
}

func TestCubeFuelTotal_燃料ポイントを返し収納の可燃物は数えない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 3, Y: 3})
	require.NoError(t, err)
	world.Components.EnergyStore.Get(cube).Amount = 1200
	addCubeStorageItem(t, world, cube, "coal", consts.Milligram(2*consts.MilligramPerKg))

	assert.Equal(t, consts.Heat(1200), query.CubeFuelTotal(world, cube))
}

func TestCubeWeight_空の収納は0(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube := world.ECS.NewEntity()

	assert.Equal(t, consts.Milligram(0), query.CubeWeight(world, cube))
}

func TestCubeWeight_収納の物を合算する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube := world.ECS.NewEntity()

	// 材質は重量に無関係。addCubeStorageItem は Weight と収納所属を付ける
	addCubeStorageItem(t, world, cube, "stone", consts.Milligram(2*consts.MilligramPerKg))
	addCubeStorageItem(t, world, cube, "stone", consts.Milligram(3*consts.MilligramPerKg))

	assert.Equal(t, consts.Milligram(5*consts.MilligramPerKg), query.CubeWeight(world, cube))
}

// attachCubeModule はテスト用に燃料タンクを広げるモジュールをキューブへ装着する。
func attachCubeModule(world w.World, cube ecs.Entity, bonus consts.Heat) ecs.Entity {
	m := world.ECS.NewEntity()
	world.Components.CubeModule.Add(m, &gc.CubeModule{FuelCapacityBonus: bonus})
	world.Components.LocationInstalled.Add(m, &gc.LocationInstalled{Owner: cube})
	return m
}

func TestGetCubeModules_装着したモジュールだけ返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube := world.ECS.NewEntity()
	other := world.ECS.NewEntity()

	m := attachCubeModule(world, cube, 1)
	attachCubeModule(world, other, 1)

	got := query.GetCubeModules(world, cube)
	assert.Equal(t, []ecs.Entity{m}, got, "このキューブに装着した1件だけ")
}

func TestBackpackCubeModules_バックパックのモジュールだけ返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player := world.ECS.NewEntity()
	other := world.ECS.NewEntity()

	m := world.ECS.NewEntity()
	world.Components.CubeModule.Add(m, &gc.CubeModule{FuelCapacityBonus: 1})
	world.Components.LocationInBackpack.Add(m, &gc.LocationInBackpack{Owner: player})
	// 別プレイヤーのモジュールと、モジュールでないバックパック品は除く
	m2 := world.ECS.NewEntity()
	world.Components.CubeModule.Add(m2, &gc.CubeModule{FuelCapacityBonus: 1})
	world.Components.LocationInBackpack.Add(m2, &gc.LocationInBackpack{Owner: other})
	nonmod := world.ECS.NewEntity()
	world.Components.LocationInBackpack.Add(nonmod, &gc.LocationInBackpack{Owner: player})

	assert.Equal(t, []ecs.Entity{m}, query.BackpackCubeModules(world, player), "このプレイヤーのモジュール1件だけ")
}

func TestBackpackDeployables_バックパックの装着アイテムだけ返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player := world.ECS.NewEntity()
	other := world.ECS.NewEntity()

	d := world.ECS.NewEntity()
	world.Components.Deployable.Add(d, &gc.Deployable{})
	world.Components.LocationInBackpack.Add(d, &gc.LocationInBackpack{Owner: player})
	// 別プレイヤーの装着と、装着でないバックパック品は除く
	d2 := world.ECS.NewEntity()
	world.Components.Deployable.Add(d2, &gc.Deployable{})
	world.Components.LocationInBackpack.Add(d2, &gc.LocationInBackpack{Owner: other})
	nondep := world.ECS.NewEntity()
	world.Components.LocationInBackpack.Add(nondep, &gc.LocationInBackpack{Owner: player})

	assert.Equal(t, []ecs.Entity{d}, query.BackpackDeployables(world, player), "このプレイヤーの装着アイテム1件だけ")
}

func TestFacilityAt_フィールドの装着設備だけを引く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)

	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	coord := plane.Coord[consts.Tile]{X: 9, Y: 11}
	_, err = lifecycle.PlaceFacility(world, cube, item, coord)
	require.NoError(t, err)

	got, ok := query.FacilityAt(world, coord)
	require.True(t, ok, "装着したマスの設備を引く")
	assert.Equal(t, item, got)

	// バックパックの装着は座標を持たないので引かれない。空きマスも引かれない
	_, err = lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	_, ok = query.FacilityAt(world, plane.Coord[consts.Tile]{X: 11, Y: 11})
	assert.False(t, ok, "設備が無いマスは引かない")
}

func TestCubeWeight_装着モジュールも合算する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube := world.ECS.NewEntity()

	m := attachCubeModule(world, cube, 1)
	world.Components.Weight.Add(m, &gc.Weight{Milligram: consts.Milligram(4 * consts.MilligramPerKg)})

	assert.Equal(t, consts.Milligram(4*consts.MilligramPerKg), query.CubeWeight(world, cube),
		"装着モジュールの重量が燃費に効く")
}

// TestDiscoveredChunks_北進ぶん絶対チャンク行をずらす は、探索済みタイルをチャンク粒度へ畳むとき
// X は有界なので列は割るだけ、Y は北進 NorthIndex ぶん絶対チャンク行を負へずらすことを固定する。
// マクロ地図フォグの座標の正確さに直結するので、NorthIndex>0 のシフト後を押さえる。
func TestDiscoveredChunks_北進ぶん絶対チャンク行をずらす(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	field := query.EnsureStageField(world, gc.NewOverworldStage())
	field.ExploredTiles = map[gc.GridElement]bool{
		{Coord: plane.Coord[consts.Tile]{X: 15, Y: 35}}: true,
		{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}}:   true,
	}
	sb := &gc.SeamlessBand{ChunkW: 10, ChunkH: 10, NorthIndex: 2}

	got := query.DiscoveredChunks(world, sb)

	// col = tileX/chunkW。row = tileY/chunkH - NorthIndex。北へ進んだぶん絶対チャンク行が負へずれる
	assert.True(t, got[plane.Coord[consts.Chunk]{X: 1, Y: 1}], "(15,35)は列1・行(3-2)=1")
	assert.True(t, got[plane.Coord[consts.Chunk]{X: 0, Y: -2}], "(5,5)は列0・行(0-2)=-2")
	assert.Len(t, got, 2, "探索済みタイルを含むチャンクだけ返す")
}

func TestCubeFuelTotal_キューブでなければ0(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	plain := world.ECS.NewEntity()
	light := world.ECS.NewEntity()
	world.Components.Charge.Add(light, &gc.Charge{Max: 1000, Current: 800})

	assert.Equal(t, []consts.Heat{0, 0}, []consts.Heat{query.CubeFuelTotal(world, plain), query.CubeFuelTotal(world, light)}, "残量を持つ灯りも燃料ポイントとして数えない")
}

func TestDiscoveredChunks_StageFieldが無ければnil(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetDungeon(world).CurrentStage = gc.NewDungeonStage("未生成の遺跡", 1)
	sb := &gc.SeamlessBand{ChunkW: 10, ChunkH: 10}

	got := query.DiscoveredChunks(world, sb)

	assert.Nil(t, got, "StageFieldを生成していないステージはnil")
}

func TestCubeWeight_別の収納の物は数えない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube := world.ECS.NewEntity()
	other := world.ECS.NewEntity()

	addCubeStorageItem(t, world, cube, "stone", consts.Milligram(2*consts.MilligramPerKg))
	addCubeStorageItem(t, world, other, "stone", consts.Milligram(9*consts.MilligramPerKg))

	assert.Equal(t, consts.Milligram(2*consts.MilligramPerKg), query.CubeWeight(world, cube), "別の収納の物は除外する")
}

// TestCubeTiles_キューブのタイル座標だけ集める は、Cube を持つ実体の座標だけが
// マクロ地図マーカー用に集まり、持たない実体は混ざらないことを固定する。
func TestCubeTiles_キューブのタイル座標だけ集める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 3, Y: 4})
	require.NoError(t, err)
	other := world.ECS.NewEntity()
	world.Components.GridElement.Add(other, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}})

	assert.Equal(t, []plane.Coord[consts.Tile]{{X: 3, Y: 4}}, query.CubeTiles(world))
}

func TestPlayerBandTile(t *testing.T) {
	t.Parallel()

	t.Run("プレイヤーがいなければfalse", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		_, ok := query.PlayerBandTile(world)
		assert.False(t, ok)
	})

	t.Run("プレイヤーの帯ローカル座標を返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 7, Y: 9}, "ash")
		require.NoError(t, err)

		coord, ok := query.PlayerBandTile(world)
		require.True(t, ok)
		assert.Equal(t, plane.Coord[consts.Tile]{X: 7, Y: 9}, coord)
	})
}

func TestHasParkedCube_DrivenCube_停めているか運転しているかで分ける(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, driven0 := query.DrivenCube(world)
	got := make([]bool, 0, 7)
	got = append(got, query.HasParkedCube(world), driven0)

	parked, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 3, Y: 3})
	require.NoError(t, err)
	_, driven1 := query.DrivenCube(world)
	got = append(got, query.HasParkedCube(world), driven1)

	lifecycle.StartDriving(world, parked)
	driven, driven2 := query.DrivenCube(world)
	got = append(got, query.HasParkedCube(world), driven2)
	assert.Equal(t, parked, driven)

	world.Components.Suspended.Add(parked, &gc.Suspended{})
	_, driven3 := query.DrivenCube(world)
	got = append(got, driven3)

	assert.Equal(t, []bool{false, false, true, false, false, true, false}, got,
		"キューブが無ければどちらも偽、作ったキューブは停めてあり、運転を始めると運転している。退避中のステージのキューブは数えない")
}

func TestActiveCube_運転しているキューブか無ければプレイヤーに一番近いキューブを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 20, Y: 10}, "ash")
	require.NoError(t, err)
	_, ok := query.ActiveCube(world)
	require.False(t, ok, "キューブがいなければ返さない")
	far, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 5, Y: 10})
	require.NoError(t, err)
	near, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 17, Y: 10})
	require.NoError(t, err)

	parked, ok := query.ActiveCube(world)
	require.True(t, ok)
	lifecycle.StartDriving(world, far)
	driven, ok := query.ActiveCube(world)
	require.True(t, ok)

	assert.Equal(t, []ecs.Entity{near, far}, []ecs.Entity{parked, driven})
}

func TestCubeWeight_車体の設備と容器の中身を合算する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{}, "ash")
	require.NoError(t, err)
	chest, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, chest, world.Components.GridElement.Get(cube).Add(plane.Coord[consts.Tile]{X: -2, Y: 3}))
	require.NoError(t, err)
	_, err = lifecycle.SpawnStorageItem(world, "garlic_bread", 1, chest)
	require.NoError(t, err)

	var want consts.Milligram
	for _, f := range query.BodyFacilities(world, cube) {
		want += query.GetEntityWeight(world, f)
		for _, item := range query.GetStorageItems(world, f) {
			want += query.GetEntityWeight(world, item)
		}
	}
	require.Positive(t, want, "前提: 操縦盤と容器と貨物に重さがある")
	assert.Equal(t, want, query.CubeWeight(world, cube))
}

func TestCanOpenCubeMenu_CanStartDriving_弾く理由を返す(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	onBody := center.Add(plane.Coord[consts.Tile]{X: -1})
	offBody := center.Add(plane.Coord[consts.Tile]{X: 1})
	tests := []struct {
		name      string
		coord     plane.Coord[consts.Tile]
		setup     func(t *testing.T, world w.World, cube ecs.Entity)
		wantMenu  error
		wantDrive error
	}{
		{name: "停めた車体の操縦盤の上", coord: center, setup: func(*testing.T, w.World, ecs.Entity) {}},
		{name: "停めた車体の操縦盤でないマス", coord: onBody, setup: func(*testing.T, w.World, ecs.Entity) {}, wantDrive: query.ErrNotOnCubeControls},
		{name: "車体の外", coord: offBody, setup: func(*testing.T, w.World, ecs.Entity) {}, wantMenu: query.ErrNotOnCubeBody, wantDrive: query.ErrNotOnCubeControls},
		{name: "このキューブを運転している", coord: center, setup: func(_ *testing.T, world w.World, cube ecs.Entity) {
			lifecycle.StartDriving(world, cube)
		}, wantMenu: query.ErrCubeDriving, wantDrive: query.ErrCubeDriving},
		{name: "ほかのキューブを運転している", coord: center, setup: func(t *testing.T, world w.World, _ ecs.Entity) {
			t.Helper()
			other, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 30, Y: 10})
			require.NoError(t, err)
			lifecycle.StartDriving(world, other)
		}, wantDrive: query.ErrAnotherCubeDriven},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			cube, err := lifecycle.SpawnCube(world, "cube", center)
			require.NoError(t, err)
			tt.setup(t, world, cube)

			for _, c := range []struct {
				got, want error
			}{
				{query.CanOpenCubeMenu(world, cube, tt.coord), tt.wantMenu},
				{query.CanStartDriving(world, cube, tt.coord), tt.wantDrive},
			} {
				if c.want == nil {
					require.NoError(t, c.got)
				} else {
					require.ErrorIs(t, c.got, c.want)
				}
			}
		})
	}
}

func TestBackpackFrames_バックパックの枠だけ返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	// 車体に置いた枠と、枠でない装着アイテムは除く
	placed, err := lifecycle.SpawnBackpackItem(world, "cube_frame", 1)
	require.NoError(t, err)
	require.NoError(t, lifecycle.PlaceFrame(world, cube, placed, plane.Coord[consts.Tile]{X: 11, Y: 10}))
	_, err = lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	frame, err := lifecycle.SpawnBackpackItem(world, "cube_frame", 1)
	require.NoError(t, err)
	enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 20, Y: 20}, "bat")
	require.NoError(t, err)
	enemysFrame, err := lifecycle.SpawnItemInBackpack(world, "cube_frame", 1, enemy)
	require.NoError(t, err)

	assert.Equal(t, []ecs.Entity{frame}, query.BackpackFrames(world, player), "別の持ち主の枠は返さない")
	assert.Equal(t, []ecs.Entity{enemysFrame}, query.BackpackFrames(world, enemy))
}

func TestCubesOnStage_退避中のステージのキューブは集めない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	require.Empty(t, query.CubesOnStage(world), "キューブが無ければ空")
	cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 3, Y: 3})
	require.NoError(t, err)
	assert.Equal(t, []ecs.Entity{cube}, query.CubesOnStage(world))

	require.NoError(t, stage.SwapTo(world, gc.NewDungeonStage("テスト遺跡", 1), func(w.World, gc.StageKey) error { return nil }))

	assert.Empty(t, query.CubesOnStage(world), "遺跡へ移ると地上のキューブは退避する")
}

func TestCubeHoldsBand(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(t *testing.T, world w.World)
		want  bool
	}{
		{"キューブが無ければ止めない", func(*testing.T, w.World) {}, false},
		{"停めたキューブだけなら止める", func(t *testing.T, world w.World) {
			t.Helper()
			_, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 3, Y: 3})
			require.NoError(t, err)
		}, true},
		{"運転しているキューブだけなら止めない", func(t *testing.T, world w.World) {
			t.Helper()
			cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 3, Y: 3})
			require.NoError(t, err)
			lifecycle.StartDriving(world, cube)
		}, false},
		{"停めたキューブがあっても運転しているキューブがあれば止めない", func(t *testing.T, world w.World) {
			t.Helper()
			_, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 3, Y: 3})
			require.NoError(t, err)
			driven, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 20, Y: 3})
			require.NoError(t, err)
			lifecycle.StartDriving(world, driven)
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			tt.setup(t, world)

			assert.Equal(t, tt.want, query.CubeHoldsBand(world))
		})
	}
}

func TestPlayerOnCubeControls(t *testing.T) {
	t.Parallel()
	seat := plane.Coord[consts.Tile]{X: 10, Y: 10}
	tests := []struct {
		name   string
		player *plane.Coord[consts.Tile]
		want   bool
	}{
		{"プレイヤーがいなければ偽", nil, false},
		{"操縦盤の上なら真", &seat, true},
		{"車体の操縦盤でないマスなら偽", &plane.Coord[consts.Tile]{X: 9, Y: 10}, false},
		{"車体の外なら偽", &plane.Coord[consts.Tile]{X: 11, Y: 10}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			if tt.player != nil {
				_, err := lifecycle.SpawnPlayer(world, *tt.player, "ash")
				require.NoError(t, err)
			}
			cube, err := lifecycle.SpawnCube(world, "cube", seat)
			require.NoError(t, err)

			assert.Equal(t, tt.want, query.PlayerOnCubeControls(world, cube))
		})
	}
}
