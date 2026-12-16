package systems

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnimationSystem_Update_DisableAnimationなら何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Resources.Config.DisableAnimation = true

	e := world.ECS.NewEntity()
	world.Components.SpriteRender.Add(e, &gc.SpriteRender{SpriteKey: "init", AnimKeys: []string{"a", "b", "c"}})

	sys := NewAnimationSystem()
	for range 50 {
		require.NoError(t, sys.Update(world))
	}

	assert.Equal(t, "init", world.Components.SpriteRender.Get(e).SpriteKey, "無効化中はSpriteKeyが進まない")
}

func TestAnimationSystem_Update_AnimKeysが空ならスキップ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.SpriteRender.Add(e, &gc.SpriteRender{SpriteKey: "fixed"})

	sys := NewAnimationSystem()
	for range 200 {
		require.NoError(t, sys.Update(world))
	}

	assert.Equal(t, "fixed", world.Components.SpriteRender.Get(e).SpriteKey, "AnimKeysが空なら書き換えない")
}

func TestAnimationSystem_Update_フレームインデックスがアニメーションカウンタに応じて進む(t *testing.T) {
	t.Parallel()

	// AnimKeys 3個、TotalAnimationDuration=120なのでframeInterval=40。
	// カウンタが40進むごとにframeIndexが1つ進み、120で1周して0へ戻る
	tests := []struct {
		name    string
		updates int
		want    string
	}{
		{"1回目はindex0", 1, "k0"},
		{"39回目はまだindex0", 39, "k0"},
		{"40回目でindex1に進む", 40, "k1"},
		{"80回目でindex2に進む", 80, "k2"},
		{"120回目でindex0に1周する", 120, "k0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			e := world.ECS.NewEntity()
			world.Components.SpriteRender.Add(e, &gc.SpriteRender{SpriteKey: "init", AnimKeys: []string{"k0", "k1", "k2"}})

			sys := NewAnimationSystem()
			for range tt.updates {
				require.NoError(t, sys.Update(world))
			}

			assert.Equal(t, tt.want, world.Components.SpriteRender.Get(e).SpriteKey)
		})
	}
}

func TestAnimationSystem_Update_Suspendedエンティティは対象外(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	active := world.ECS.NewEntity()
	world.Components.SpriteRender.Add(active, &gc.SpriteRender{SpriteKey: "init", AnimKeys: []string{"k0", "k1"}})
	suspended := world.ECS.NewEntity()
	world.Components.SpriteRender.Add(suspended, &gc.SpriteRender{SpriteKey: "init", AnimKeys: []string{"k0", "k1"}})
	world.Components.Suspended.Add(suspended, &gc.Suspended{})

	sys := NewAnimationSystem()
	for range 60 {
		require.NoError(t, sys.Update(world))
	}

	assert.Equal(t, "k1", world.Components.SpriteRender.Get(active).SpriteKey)
	assert.Equal(t, "init", world.Components.SpriteRender.Get(suspended).SpriteKey)
}
