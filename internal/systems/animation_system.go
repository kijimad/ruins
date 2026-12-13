package systems

import (
	gc "github.com/kijimaD/ruins/internal/components"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

const (
	// TotalAnimationDuration はアニメーション全体の時間（フレーム数）
	// 120フレーム = 60FPSで2秒
	TotalAnimationDuration = 120
)

// AnimationSystem は全エンティティのスプライトアニメーションを更新する
type AnimationSystem struct {
	animationCounter int64
}

// NewAnimationSystem はAnimationSystemを初期化する
func NewAnimationSystem() *AnimationSystem {
	return &AnimationSystem{}
}

// String はシステム名を返す
// w.Updater interfaceを実装
func (sys AnimationSystem) String() string {
	return "AnimationSystem"
}

// Update は全エンティティのスプライトアニメーションを更新する
// w.Updater interfaceを実装
func (sys *AnimationSystem) Update(world w.World) error {
	if world.Resources.Config.DisableAnimation {
		return nil
	}

	sys.animationCounter++

	spriteQuery := query.ActiveFilter1[gc.SpriteRender](world).Query()
	for spriteQuery.Next() {
		entity := spriteQuery.Entity()
		spriteRender := world.Components.SpriteRender.Get(entity)

		if len(spriteRender.AnimKeys) > 0 {
			spriteRender.SpriteKey = sys.frameOf(spriteRender.AnimKeys)
		}
		if len(spriteRender.WorkingAnimKeys) > 0 {
			spriteRender.WorkingKey = sys.frameOf(spriteRender.WorkingAnimKeys)
		}
	}
	return nil
}

// frameOf は keys のうち今のフレームで描くキーを返す。総時間を固定してフレーム数で割る
func (sys *AnimationSystem) frameOf(keys []string) string {
	numFrames := int64(len(keys))
	frameInterval := TotalAnimationDuration / numFrames
	return keys[(sys.animationCounter/frameInterval)%numFrames]
}
