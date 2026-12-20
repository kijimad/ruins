package query

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildDistanceMap(t *testing.T) {
	t.Parallel()
	at := func(x, y int) plane.Coord[consts.Tile] {
		return plane.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}
	}

	t.Run("HP を持つ通れない置物は重く、壁は通れない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		si := GetSpatialIndex(world)
		si.Built, si.MapWidth, si.MapHeight = true, 6, 1
		si.Blocked = map[gc.GridElement]bool{{Coord: at(2, 0)}: true, {Coord: at(4, 0)}: true}
		si.Characters = map[gc.GridElement]ecs.Entity{}
		door := world.ECS.NewEntity()
		world.Components.Prop.Add(door, &gc.Prop{})
		world.Components.HP.Add(door, &gc.HP{})
		world.Components.GridElement.Add(door, &gc.GridElement{Coord: at(2, 0)})

		m := &plane.DistanceMap[consts.Tile]{}
		buildDistanceMap(world, m, []plane.Coord[consts.Tile]{at(0, 0)})
		d, ok := m.Dist(at(3, 0))
		require.True(t, ok)
		assert.Equal(t, int32(1+gc.DistanceMapObstacleCost+1), d, "扉を壊して抜ける")
		_, ok = m.Dist(at(5, 0))
		assert.False(t, ok, "壁の向こうは届かない")
	})

	t.Run("道具の要らない生け垣は殴れば通れるマスとして重く数える", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		si := GetSpatialIndex(world)
		si.Built, si.MapWidth, si.MapHeight = true, 3, 1
		si.Blocked = map[gc.GridElement]bool{{Coord: at(1, 0)}: true}
		si.Characters = map[gc.GridElement]ecs.Entity{}
		hedge := world.ECS.NewEntity()
		world.Components.Prop.Add(hedge, &gc.Prop{})
		world.Components.HP.Add(hedge, &gc.HP{})
		world.Components.PropSource.Add(hedge, &gc.PropSource{ID: "hedge"})
		world.Components.GridElement.Add(hedge, &gc.GridElement{Coord: at(1, 0)})

		m := &plane.DistanceMap[consts.Tile]{}
		buildDistanceMap(world, m, []plane.Coord[consts.Tile]{at(0, 0)})
		d, ok := m.Dist(at(2, 0))
		require.True(t, ok)
		assert.Equal(t, int32(gc.DistanceMapObstacleCost+1), d, "生け垣を壊して抜ける")
	})

	t.Run("道具が無いと削れない置物は HP を持っていても壁として数え、群れは回り道を下る", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		si := GetSpatialIndex(world)
		si.Built, si.MapWidth, si.MapHeight = true, 3, 2
		si.Blocked = map[gc.GridElement]bool{{Coord: at(1, 0)}: true}
		si.Characters = map[gc.GridElement]ecs.Entity{}
		fence := world.ECS.NewEntity()
		world.Components.Prop.Add(fence, &gc.Prop{})
		world.Components.HP.Add(fence, &gc.HP{})
		world.Components.PropSource.Add(fence, &gc.PropSource{ID: "chain_link_fence"})
		world.Components.GridElement.Add(fence, &gc.GridElement{Coord: at(1, 0)})

		m := &plane.DistanceMap[consts.Tile]{}
		buildDistanceMap(world, m, []plane.Coord[consts.Tile]{at(0, 0)})
		_, ok := m.Dist(at(1, 0))
		assert.False(t, ok, "金網のマスは道に入らない")
		d, ok := m.Dist(at(2, 0))
		require.True(t, ok)
		assert.Equal(t, int32(2), d, "下の段を回り道して着く")
	})

	t.Run("据え付けた設備は置物の行を引かず、殴れば通れるマスとして重く数える", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		si := GetSpatialIndex(world)
		si.Built, si.MapWidth, si.MapHeight = true, 3, 1
		si.Blocked = map[gc.GridElement]bool{{Coord: at(1, 0)}: true}
		si.Characters = map[gc.GridElement]ecs.Entity{}
		heater := world.ECS.NewEntity()
		world.Components.Prop.Add(heater, &gc.Prop{})
		world.Components.Deployable.Add(heater, &gc.Deployable{})
		world.Components.HP.Add(heater, &gc.HP{})
		world.Components.ItemSource.Add(heater, &gc.ItemSource{ID: "deployable_heater"})
		world.Components.GridElement.Add(heater, &gc.GridElement{Coord: at(1, 0)})

		m := &plane.DistanceMap[consts.Tile]{}
		buildDistanceMap(world, m, []plane.Coord[consts.Tile]{at(0, 0)})
		d, ok := m.Dist(at(2, 0))
		require.True(t, ok)
		assert.Equal(t, int32(gc.DistanceMapObstacleCost+1), d, "設備を壊して抜ける")
	})

	t.Run("硬い置物は削れない敵もいるので壁として数え、群れは回り道を下る", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		si := GetSpatialIndex(world)
		si.Built, si.MapWidth, si.MapHeight = true, 3, 2
		si.Blocked = map[gc.GridElement]bool{{Coord: at(1, 0)}: true}
		si.Characters = map[gc.GridElement]ecs.Entity{}
		machine := world.ECS.NewEntity()
		world.Components.Prop.Add(machine, &gc.Prop{})
		world.Components.HP.Add(machine, &gc.HP{})
		world.Components.PropSource.Add(machine, &gc.PropSource{ID: "vending_machine"})
		world.Components.GridElement.Add(machine, &gc.GridElement{Coord: at(1, 0)})

		m := &plane.DistanceMap[consts.Tile]{}
		buildDistanceMap(world, m, []plane.Coord[consts.Tile]{at(0, 0)})
		_, ok := m.Dist(at(1, 0))
		assert.False(t, ok, "自販機のマスは道に入らない")
		d, ok := m.Dist(at(2, 0))
		require.True(t, ok)
		assert.Equal(t, int32(2), d, "下の段を回り道して着く")
	})

	t.Run("スポナーは HP を持っていても壁として数え、群れは回り道を下る", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		si := GetSpatialIndex(world)
		si.Built, si.MapWidth, si.MapHeight = true, 3, 2
		si.Blocked = map[gc.GridElement]bool{{Coord: at(1, 0)}: true}
		si.Characters = map[gc.GridElement]ecs.Entity{}
		spawner := world.ECS.NewEntity()
		world.Components.Prop.Add(spawner, &gc.Prop{})
		world.Components.HP.Add(spawner, &gc.HP{})
		world.Components.EnemySpawner.Add(spawner, &gc.EnemySpawner{})
		world.Components.GridElement.Add(spawner, &gc.GridElement{Coord: at(1, 0)})

		m := &plane.DistanceMap[consts.Tile]{}
		buildDistanceMap(world, m, []plane.Coord[consts.Tile]{at(0, 0)})
		_, ok := m.Dist(at(1, 0))
		assert.False(t, ok, "スポナーのマスは道に入らない")
		d, ok := m.Dist(at(2, 0))
		require.True(t, ok)
		assert.Equal(t, int32(2), d, "下の段を回り道して着く")
		assert.Equal(t, []plane.Coord[consts.Tile]{at(1, 1)}, m.Steps(at(2, 0), nil), "スポナーの奥から下る一歩は回り道の側")
	})

	t.Run("襲撃の敵の規則では、狙うプレイヤー側のマスは軽く、敵同士と中立のマスは重い", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		ally := world.ECS.NewEntity()
		world.Components.FactionAlly.Add(ally, &gc.FactionAlly{})
		beast := world.ECS.NewEntity()
		world.Components.FactionNeutral.Add(beast, &gc.FactionNeutral{})
		enemy := world.ECS.NewEntity()
		world.Components.FactionEnemy.Add(enemy, &gc.FactionEnemy{})
		si := GetSpatialIndex(world)
		si.Built, si.MapWidth, si.MapHeight = true, 3, 2
		si.Blocked = map[gc.GridElement]bool{}
		si.Characters = map[gc.GridElement]ecs.Entity{{Coord: at(1, 0)}: ally, {Coord: at(1, 1)}: beast, {Coord: at(0, 1)}: enemy}

		m := &plane.DistanceMap[consts.Tile]{}
		buildDistanceMap(world, m, []plane.Coord[consts.Tile]{at(0, 0)})
		dAlly, _ := m.Dist(at(1, 0))
		dBeast, _ := m.Dist(at(1, 1))
		dEnemy, _ := m.Dist(at(0, 1))
		assert.Equal(t, []int32{1, gc.DistanceMapObstacleCost, gc.DistanceMapObstacleCost}, []int32{dAlly, dBeast, dEnemy})
	})
}

func TestGetRaidDistanceMap_引いたときに作り無効化で捨てる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	m := GetSingleton[gc.RaidDistanceMap](world, world.Components.RaidDistanceMap)
	require.False(t, m.Built, "前提: 作られる前")

	assert.Same(t, &m.DistanceMap, GetRaidDistanceMap(world))
	assert.True(t, m.Built, "引いたときに作る")
	InvalidateRaidDistanceMap(world)
	assert.False(t, m.Built, "無効化で捨てる")
}

// BenchmarkBuildDistanceMap は15×15チャンクの帯の全体へ、距離の地図を1回作る時間を測る
func BenchmarkBuildDistanceMap(b *testing.B) {
	world := testutil.InitTestWorld(b)
	si := GetSpatialIndex(world)
	const size = 15 * 24
	si.Built, si.MapWidth, si.MapHeight = true, size, size
	si.Blocked = map[gc.GridElement]bool{}
	si.Characters = map[gc.GridElement]ecs.Entity{}
	for y := 0; y < size; y += 6 {
		for x := range size - 3 {
			si.Blocked[gc.GridElement{Coord: plane.Coord[consts.Tile]{X: consts.Tile(x + y%12/6*3), Y: consts.Tile(y)}}] = true
		}
	}
	targets := []plane.Coord[consts.Tile]{{X: size / 2, Y: size / 2}}
	m := &plane.DistanceMap[consts.Tile]{}
	buildDistanceMap(world, m, targets)
	b.ResetTimer()
	for b.Loop() {
		buildDistanceMap(world, m, targets)
	}
}
