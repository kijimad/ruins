package activity

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMoveBehavior_Validate(t *testing.T) {
	t.Parallel()

	t.Run("有効な移動先の場合は成功", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		comp := &gc.Activity{
			BehaviorName: gc.BehaviorMove,
			Params:       &gc.MoveParams{Destination: gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 11, Y: 10}}},
		}

		ma := &MoveBehavior{}
		err = ma.Validate(comp, player, world)
		assert.NoError(t, err)
	})

	t.Run("移動先がnilの場合はエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		comp := &gc.Activity{
			BehaviorName: gc.BehaviorMove,
		}

		ma := &MoveBehavior{}
		err = ma.Validate(comp, player, world)
		assert.ErrorIs(t, err, ErrParamsTypeMismatch)
	})

	t.Run("位置情報がない場合はエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// 位置情報なしのプレイヤーを手動で作成
		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})

		comp := &gc.Activity{
			BehaviorName: gc.BehaviorMove,
			Params:       &gc.MoveParams{Destination: gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 11, Y: 10}}},
		}

		ma := &MoveBehavior{}
		err := ma.Validate(comp, player, world)
		assert.Error(t, err)
	})
}

func TestMoveBehavior_Info(t *testing.T) {
	t.Parallel()

	ma := &MoveBehavior{}
	info := ma.Info()

	assert.Equal(t, "Move", info.Name)
	assert.False(t, info.Interruptible)
	assert.False(t, info.Resumable)
}

func TestMoveBehavior_Name(t *testing.T) {
	t.Parallel()

	ma := &MoveBehavior{}
	assert.Equal(t, gc.BehaviorMove, ma.Name())
}

func TestMoveBehavior_DoTurn(t *testing.T) {
	t.Parallel()

	t.Run("正常に移動して完了する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		comp := &gc.Activity{
			BehaviorName: gc.BehaviorMove,
			State:        gc.ActivityStateRunning,
			Params:       &gc.MoveParams{Destination: gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 11, Y: 10}}},
		}

		ma := &MoveBehavior{}
		err = ma.DoTurn(comp, player, world)

		require.NoError(t, err)
		assert.Equal(t, gc.ActivityStateCompleted, comp.State)

		// 移動していることを確認
		gridElement := world.Components.GridElement.Get(player)
		assert.Equal(t, 11, int(gridElement.X))
		assert.Equal(t, 10, int(gridElement.Y))
	})

	t.Run("移動先がnilの場合はエラーを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		comp := &gc.Activity{
			BehaviorName: gc.BehaviorMove,
			State:        gc.ActivityStateRunning,
		}

		ma := &MoveBehavior{}
		err = ma.DoTurn(comp, player, world)

		require.Error(t, err)
		assert.Equal(t, gc.ActivityStateRunning, comp.State, "中断は呼び出し側が行う")
	})

	t.Run("位置情報がない場合はエラーを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// 位置情報なしのプレイヤーを手動で作成
		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})

		comp := &gc.Activity{
			BehaviorName: gc.BehaviorMove,
			State:        gc.ActivityStateRunning,
			Params:       &gc.MoveParams{Destination: gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 11, Y: 10}}},
		}

		ma := &MoveBehavior{}
		err := ma.DoTurn(comp, player, world)

		require.Error(t, err)
		assert.Equal(t, gc.ActivityStateRunning, comp.State, "中断は呼び出し側が行う")
	})

}

func TestCanMoveTo(t *testing.T) {
	t.Parallel()

	t.Run("壁がない方向への移動は可能", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		// プレイヤーの右側(11, 10)に壁を配置
		_, err = lifecycle.SpawnTile(world, "wall", 11, 10, nil)
		require.NoError(t, err)

		// プレイヤーの上側(10, 9)に壁を配置
		_, err = lifecycle.SpawnTile(world, "wall", 10, 9, nil)
		require.NoError(t, err)

		from := plane.Coord[consts.Tile]{X: 10, Y: 10}

		// 左側(9, 10)への移動は可能なはず
		canMove := query.CanMoveTo(world, plane.Coord[consts.Tile]{X: 9, Y: 10}, from, player)
		assert.True(t, canMove, "左側への移動は可能なはず")

		// 下側(10, 11)への移動は可能なはず
		canMove = query.CanMoveTo(world, plane.Coord[consts.Tile]{X: 10, Y: 11}, from, player)
		assert.True(t, canMove, "下側への移動は可能なはず")
	})

	t.Run("壁がある方向への移動は不可", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		// プレイヤーの右側(11, 10)に壁を配置
		_, err = lifecycle.SpawnTile(world, "wall", 11, 10, nil)
		require.NoError(t, err)

		// プレイヤーの上側(10, 9)に壁を配置
		_, err = lifecycle.SpawnTile(world, "wall", 10, 9, nil)
		require.NoError(t, err)

		from := plane.Coord[consts.Tile]{X: 10, Y: 10}

		// 右側(11, 10)への移動は壁によってブロックされるはず
		canMove := query.CanMoveTo(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, from, player)
		assert.False(t, canMove, "右側の壁に移動は不可なはず")

		// 上側(10, 9)への移動は壁によってブロックされるはず
		canMove = query.CanMoveTo(world, plane.Coord[consts.Tile]{X: 10, Y: 9}, from, player)
		assert.False(t, canMove, "上側の壁に移動は不可なはず")
	})

	t.Run("プレイヤーが壁に完全に囲まれた場合", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		// 全方向に壁を配置
		_, err = lifecycle.SpawnTile(world, "wall", 11, 10, nil) // 右
		require.NoError(t, err)
		_, err = lifecycle.SpawnTile(world, "wall", 10, 9, nil) // 上
		require.NoError(t, err)
		_, err = lifecycle.SpawnTile(world, "wall", 9, 10, nil) // 左
		require.NoError(t, err)
		_, err = lifecycle.SpawnTile(world, "wall", 10, 11, nil) // 下
		require.NoError(t, err)

		from := plane.Coord[consts.Tile]{X: 10, Y: 10}

		// 全方向への移動が不可能になるはず
		directions := []struct {
			name string
			to   plane.Coord[consts.Tile]
		}{
			{"右", plane.Coord[consts.Tile]{X: 11, Y: 10}},
			{"左", plane.Coord[consts.Tile]{X: 9, Y: 10}},
			{"上", plane.Coord[consts.Tile]{X: 10, Y: 9}},
			{"下", plane.Coord[consts.Tile]{X: 10, Y: 11}},
		}

		for _, dir := range directions {
			canMove := query.CanMoveTo(world, dir.to, from, player)
			assert.False(t, canMove, "Direction %s への移動は壁によってブロックされるはず", dir.name)
		}
	})

	t.Run("斜め移動で隣接2方向が両方壁なら移動不可", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		// 右(11,10)と上(10,9)に壁を配置
		_, err = lifecycle.SpawnTile(world, "wall", 11, 10, nil)
		require.NoError(t, err)
		_, err = lifecycle.SpawnTile(world, "wall", 10, 9, nil)
		require.NoError(t, err)

		// 右上(11,9)への斜め移動は不可（右と上の両方が壁）
		canMove := query.CanMoveTo(world, plane.Coord[consts.Tile]{X: 11, Y: 9}, plane.Coord[consts.Tile]{X: 10, Y: 10}, player)
		assert.False(t, canMove, "隣接2方向が両方壁なら斜め移動は不可")
	})

	t.Run("斜め移動で隣接1方向のみ壁なら移動可能", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		// 右(11,10)にだけ壁を配置
		_, err = lifecycle.SpawnTile(world, "wall", 11, 10, nil)
		require.NoError(t, err)

		// 右上(11,9)への斜め移動は可能（上方向は空いている）
		canMove := query.CanMoveTo(world, plane.Coord[consts.Tile]{X: 11, Y: 9}, plane.Coord[consts.Tile]{X: 10, Y: 10}, player)
		assert.True(t, canMove, "隣接1方向のみ壁なら斜め移動は可能")
	})
}

func TestMoveBehavior_手間取るマスのログ(t *testing.T) {
	t.Parallel()

	type prop struct {
		id string
		x  consts.Tile
	}
	tests := []struct {
		name  string
		tiles []prop
		props []prop
		path  []consts.Tile
		want  []string
	}{
		{
			name:  "地形の移動コストでも出す",
			tiles: []prop{{"water_shallow", 11}},
			path:  []consts.Tile{11},
			want:  []string{"Slowed by Shallow Water."},
		},
		{
			name:  "同じコストの物が重なると生まれた行の id の順で先の物を出す",
			tiles: []prop{{"water_shallow", 11}},
			props: []prop{{"chair", 11}},
			path:  []consts.Tile{11},
			want:  []string{"Slowed by Chair.", "Chair is here."},
		},
		{
			name:  "コストが下限以上のマスに入ると出す",
			props: []prop{{"moving_stone", 11}},
			path:  []consts.Tile{11},
			want:  []string{"Slowed by Moving Stone.", "Moving Stone is here."},
		},
		{
			name:  "同じ種別のマスを続けて渡ると初めの1回だけ出す",
			props: []prop{{"moving_stone", 11}, {"moving_stone", 12}},
			path:  []consts.Tile{11, 12},
			want:  []string{"Slowed by Moving Stone.", "Moving Stone is here.", "Moving Stone is here."},
		},
		{
			name:  "違う種別のマスへ移るとまた出す",
			props: []prop{{"moving_stone", 11}, {"crate", 12}},
			path:  []consts.Tile{11, 12},
			want:  []string{"Slowed by Moving Stone.", "Moving Stone is here.", "Slowed by Crate.", "Crate is here."},
		},
		{
			name:  "同じ種別でも間に別のマスを挟むとまた出す",
			props: []prop{{"moving_stone", 11}, {"moving_stone", 13}},
			path:  []consts.Tile{11, 12, 13},
			want:  []string{"Slowed by Moving Stone.", "Moving Stone is here.", "Slowed by Moving Stone.", "Moving Stone is here."},
		},
		{
			name:  "下限より小さい物でも重なって合計が下限以上なら一番大きい物を出す",
			props: []prop{{"wreck_debris", 11}, {"carpet", 11}},
			path:  []consts.Tile{11},
			want:  []string{"Slowed by Wreckage.", "Wreckage is here.", "Carpet is here."},
		},
		{
			name:  "下限以上のマスから下限未満のマスへ移ると出さない",
			props: []prop{{"moving_stone", 11}, {"carpet", 12}},
			path:  []consts.Tile{11, 12},
			want:  []string{"Slowed by Moving Stone.", "Moving Stone is here.", "Carpet is here."},
		},
		{
			name:  "コストが下限より小さいマスでは出さない",
			props: []prop{{"carpet", 11}},
			path:  []consts.Tile{11},
			want:  []string{"Carpet is here."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)

			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
			require.NoError(t, err)
			for _, p := range tt.tiles {
				_, err := lifecycle.SpawnTile(world, rawschema.TileId(p.id), p.x, 10, nil)
				require.NoError(t, err)
			}
			for _, p := range tt.props {
				_, err := lifecycle.SpawnProp(world, rawschema.PropId(p.id), p.x, 10)
				require.NoError(t, err)
			}

			for _, x := range tt.path {
				_, err = Execute(NewMoveActivity(gc.GridElement{Coord: plane.Coord[consts.Tile]{X: x, Y: 10}}), player, world)
				require.NoError(t, err)
			}

			assert.Equal(t, tt.want, query.GetGameLog(world).GetHistory())
		})
	}
}
