package raw_test

import (
	"math/rand/v2"
	"testing"

	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSelectCalamitySpawner_災厄の重みを持つスポナーだけから引く(t *testing.T) {
	t.Parallel()
	nest := rawschema.EnemySpawnerRaw{EnemyTable: "nest", Facility: "nest", CalamityWeight: new(rawschema.EntryWeight(1))}
	raws := rawschema.Raws{Props: &[]rawschema.Prop{
		{Id: "crate"},
		{Id: "nest_only", EnemySpawner: &rawschema.EnemySpawnerRaw{EnemyTable: "nest", Facility: "nest"}},
		{Id: "zero", EnemySpawner: &rawschema.EnemySpawnerRaw{EnemyTable: "nest", Facility: "nest", CalamityWeight: new(rawschema.EntryWeight(0))}},
		{Id: "calamity", EnemySpawner: &nest},
	}}

	got, ok := raw.SelectCalamitySpawner(raws, rand.New(rand.NewPCG(1, 2)))
	require.True(t, ok)
	assert.Equal(t, rawschema.Prop{Id: "calamity", EnemySpawner: &nest}, got)
}

func TestSelectCalamitySpawner_災厄の重みを持つスポナーが無ければ引かない(t *testing.T) {
	t.Parallel()
	raws := rawschema.Raws{Props: &[]rawschema.Prop{
		{Id: "nest_only", EnemySpawner: &rawschema.EnemySpawnerRaw{EnemyTable: "nest", Facility: "nest"}},
	}}

	_, ok := raw.SelectCalamitySpawner(raws, rand.New(rand.NewPCG(1, 2)))
	assert.False(t, ok)
}
