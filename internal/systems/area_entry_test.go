package systems

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	mapplanner "github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAreaEntrySystem_observe_別の区域に入ったときだけ入ったとみなす(t *testing.T) {
	t.Parallel()

	townA := overworld.Area{Key: overworld.AreaKey{District: "town"}, Name: "Town"}
	townB := overworld.Area{Key: overworld.AreaKey{District: "town", Anchor: plane.Coord[consts.Chunk]{X: 9, Y: 9}}, Name: "Town"}
	wasteland := overworld.Area{Name: "Wasteland"}
	shrine := overworld.Area{Name: "Shrine"}

	sys := &AreaEntrySystem{}
	seq := []overworld.Area{townA, townA, wasteland, townA, wasteland, townA, townB, wasteland, shrine, townB, wasteland, townA}
	got := make([]bool, 0, len(seq))
	for i, a := range seq {
		got = append(got, sys.observe(a, consts.Turn(100+i)))
	}
	assert.Equal(t, []bool{
		false, // 最初に見たエリアは記憶するだけ
		false, // 同じ区域の中
		false, // 荒れ地に出た
		false, // 荒れ地から同じ町に戻った。境目を行き来しても出さない
		false, // また荒れ地に出た
		false, // また同じ町に戻った
		true,  // 同じ種類の別の区域に移った
		false, // 荒れ地に出た
		false, // 小さな場所に入った
		false, // 小さな場所から直前と同じ区域に戻った
		false, // 荒れ地に出た
		true,  // 荒れ地を通って別の区域に入った
	}, got)
}

func TestAreaEntrySystem_observe_ターンが続いていなければ別の区域でも入ったとみなさない(t *testing.T) {
	t.Parallel()

	townA := overworld.Area{Key: overworld.AreaKey{District: "town"}, Name: "Town"}
	townB := overworld.Area{Key: overworld.AreaKey{District: "town", Anchor: plane.Coord[consts.Chunk]{X: 9, Y: 9}}, Name: "Town"}

	sys := &AreaEntrySystem{}
	got := []bool{
		sys.observe(townA, 100),
		sys.observe(townB, 500), // 別のセーブを読み込んだ、あるいはダンジョンから戻った
		sys.observe(townA, 501),
	}
	assert.Equal(t, []bool{false, false, true}, got)
}

func TestAreaLabel_地上でなければ空(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	assert.Empty(t, areaLabel(world))
}

func TestAreaLabel_地上では現在地の名前を出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 1), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	assert.Equal(t, "Crash Site", areaLabel(world), "開始地点は墜落現場")
}

func TestFormatAreaLabel(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	assert.Equal(t, []string{"Town / Clinic", "Shrine"}, []string{
		formatAreaLabel(world, overworld.Area{Key: overworld.AreaKey{District: "town"}, Name: "Town", Building: "Clinic"}),
		formatAreaLabel(world, overworld.Area{Name: "Shrine"}),
	})
}

func TestPassTurnEnd_AreaEntrySystemが地上で回る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 1), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	var err error
	world.Schedule, world.Drawing, err = NewSchedule(world)
	require.NoError(t, err)
	var sys *AreaEntrySystem
	for _, s := range world.Schedule.Systems(w.PassTurnEnd) {
		if a, ok := s.(*AreaEntrySystem); ok {
			sys = a
		}
	}
	require.NotNil(t, sys, "ターンの終わりの段に並ぶ")

	require.NoError(t, world.Schedule.Run(world, w.PassTurnEnd))

	assert.True(t, sys.observed, "ターンの終わりにエリアを観測する")
}
