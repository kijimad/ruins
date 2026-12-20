package query

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetEntityID_どの表から生まれた実体もその行のidを返す(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		build func(world w.World, e ecs.Entity)
		want  string
	}{
		{"アイテム", func(world w.World, e ecs.Entity) { world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "sword"}) }, "sword"},
		{"置物", func(world w.World, e ecs.Entity) { world.Components.PropSource.Add(e, &gc.PropSource{ID: "door"}) }, "door"},
		{"タイル", func(world w.World, e ecs.Entity) { world.Components.TileSource.Add(e, &gc.TileSource{ID: "dirt"}) }, "dirt"},
		{"member", func(world w.World, e ecs.Entity) { world.Components.MemberSource.Add(e, &gc.MemberSource{ID: "bat"}) }, "bat"},
		{"地面の飾り", func(world w.World, e ecs.Entity) { world.Components.DecorSource.Add(e, &gc.DecorSource{ID: "grass"}) }, "grass"},
		{"キューブ", func(world w.World, e ecs.Entity) { world.Components.CubeSource.Add(e, &gc.CubeSource{ID: "cube"}) }, "cube"},
		{"行から生まれていない", func(w.World, ecs.Entity) {}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			e := world.ECS.NewEntity()
			tt.build(world, e)
			assert.Equal(t, tt.want, GetEntityID(world, e))
		})
	}
}

func TestGetEntityID_消えた実体は空文字(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	e := world.ECS.NewEntity()
	world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "sword"})
	world.ECS.RemoveEntity(e)
	assert.Empty(t, GetEntityID(world, e))
}

func TestItemIDOf_PropIDOf_据え付けた設備はアイテムの行のidだけを持つ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	e := world.ECS.NewEntity()
	world.Components.Prop.Add(e, &gc.Prop{})
	world.Components.Deployable.Add(e, &gc.Deployable{})
	world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "deployable_heater"})

	type found struct {
		Item   rawschema.ItemId
		ItemOK bool
		Prop   rawschema.PropId
		PropOK bool
	}
	item, itemOK := ItemIDOf(world, e)
	prop, propOK := PropIDOf(world, e)
	assert.Equal(t, found{Item: "deployable_heater", ItemOK: true}, found{item, itemOK, prop, propOK})
}

func TestCommandTableOf_DropTableOf_memberの行が無ければエラーを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Resources.RawMaster = rawschema.Raws{}
	e := world.ECS.NewEntity()
	world.Components.MemberSource.Add(e, &gc.MemberSource{ID: "ghost"})

	_, _, cmdErr := CommandTableOf(world, e)
	_, _, dropErr := DropTableOf(world, e)
	want := raw.KeyNotFoundError{Key: "ghost", Collection: "Members"}
	var got raw.KeyNotFoundError
	require.ErrorAs(t, cmdErr, &got)
	assert.Equal(t, want, got)
	require.ErrorAs(t, dropErr, &got)
	assert.Equal(t, want, got)
}

func TestCommandTableOf_DropTableOf_memberの行から導く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Resources.RawMaster = rawschema.Raws{Members: &[]rawschema.Member{
		{Id: "bat", CommandTableId: new(rawschema.CommandTableId("bat")), DropTableId: new(rawschema.DropTableId("bat_drop"))},
		{Id: "plain"},
	}}
	bat := world.ECS.NewEntity()
	world.Components.MemberSource.Add(bat, &gc.MemberSource{ID: "bat"})
	plain := world.ECS.NewEntity()
	world.Components.MemberSource.Add(plain, &gc.MemberSource{ID: "plain"})
	item := world.ECS.NewEntity()
	world.Components.ItemSource.Add(item, &gc.ItemSource{ID: "sword"})

	type found struct {
		Command   rawschema.CommandTableId
		CommandOK bool
		Drop      rawschema.DropTableId
		DropOK    bool
	}
	of := func(e ecs.Entity) found {
		c, cok, err := CommandTableOf(world, e)
		require.NoError(t, err)
		d, dok, err := DropTableOf(world, e)
		require.NoError(t, err)
		return found{c, cok, d, dok}
	}
	assert.Equal(t, []found{
		{Command: "bat", CommandOK: true, Drop: "bat_drop", DropOK: true},
		{},
		{},
	}, []found{of(bat), of(plain), of(item)}, "行の欄を持つ member だけが表を持つ")
}
