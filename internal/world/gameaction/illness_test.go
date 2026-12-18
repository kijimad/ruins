package gameaction

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestContractIllness(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	contracted := ContractIllness(world, player, gc.ConditionType("liver_illness"))
	assert.True(t, contracted, "発症する")
	cond := world.Components.HealthStatus.Get(player).Parts[gc.BodyPartWholeBody].GetCondition(gc.ConditionType("liver_illness"))
	require.NotNil(t, cond, "全身に病気が付く")
	assert.True(t, cond.IsActive(), "発症済みで即座に効く")
	assert.True(t, world.Components.StatsChanged.Has(player), "StatsChanged を立てる")

	// 既に罹患していれば重ねて発症させない
	again := ContractIllness(world, player, gc.ConditionType("liver_illness"))
	assert.False(t, again, "二重発症しない")
}

func TestContractIllness_発症が終わって残った病気はかかり直す(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	require.True(t, ContractIllness(world, player, gc.ConditionType("venom")))
	part := &world.Components.HealthStatus.Get(player).Parts[gc.BodyPartWholeBody]
	part.GetCondition(gc.ConditionType("venom")).Timer = 10

	assert.True(t, ContractIllness(world, player, gc.ConditionType("venom")))
	cond := world.Components.HealthStatus.Get(player).Parts[gc.BodyPartWholeBody].GetCondition(gc.ConditionType("venom"))
	require.NotNil(t, cond)
	assert.Equal(t, gc.HealthCondition{Type: "venom", Timer: illnessOnsetTimer, Severity: gc.TimerToSeverity(illnessOnsetTimer)}, *cond)
	assert.Len(t, world.Components.HealthStatus.Get(player).Parts[gc.BodyPartWholeBody].Conditions, 1)
}

func TestContractIllness_部位を書いた不調はその部位に付ける(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	require.True(t, ContractIllness(world, player, gc.ConditionType("daze")))

	hs := world.Components.HealthStatus.Get(player)
	assert.NotNil(t, hs.Parts[gc.BodyPartHead].GetCondition(gc.ConditionType("daze")))
	assert.Nil(t, hs.Parts[gc.BodyPartWholeBody].GetCondition(gc.ConditionType("daze")))
}

func TestContractIllness_StatsChangedが無ければ付与する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	entity := world.ECS.NewEntity()
	world.Components.HealthStatus.Add(entity, &gc.HealthStatus{})
	require.False(t, world.Components.StatsChanged.Has(entity), "前提として StatsChanged を持たない")

	contracted := ContractIllness(world, entity, gc.ConditionType("liver_illness"))
	assert.True(t, contracted, "発症する")
	assert.True(t, world.Components.StatsChanged.Has(entity), "StatsChanged を持たない対象にも新たに付与する")
	cond := world.Components.HealthStatus.Get(entity).Parts[gc.BodyPartWholeBody].GetCondition(gc.ConditionType("liver_illness"))
	require.NotNil(t, cond, "全身に病気が付く")
}

func TestContractIllness_HealthStatusなしは何もしない(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	entity := world.ECS.NewEntity()
	assert.False(t, ContractIllness(world, entity, gc.ConditionType("liver_illness")))
	assert.False(t, world.Components.StatsChanged.Has(entity))
}
