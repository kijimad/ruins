package systems

import (
	"github.com/kijimaD/ruins/internal/engine/schedule"
	w "github.com/kijimaD/ruins/internal/world"
)

// NewSchedule はシステムを1度ずつ作り、回す段に並べる。同じ実体を複数の段に並べてよい
func NewSchedule(world w.World) (*schedule.Schedule[w.World, w.Pass], *schedule.Drawing[w.World, w.DrawPass], error) {
	vision := NewVisionSystem()
	camera := &CameraSystem{}
	hud := NewHUDRenderingSystem(world)
	effect := &VisualEffectSystem{}
	stats := &StatsChangedSystem{}
	weight := &WeightDirtySystem{}
	deadCleanup := &DeadCleanupSystem{}
	debugInvincible := &DebugInvincibleSystem{}

	updates, err := schedule.New(
		schedule.Updates[w.World](w.PassFrame,
			NewAnimationSystem(),
			&TurnSystem{},
			// 死者回収は Dead マーカーの反応系。プレイヤーは1ターンに複数回行動できるので毎フレーム回す。
			// TurnSystem の後に置き、このフレームの AI ターンで死んだ敵も同フレームで撤去する
			deadCleanup,
			// 死の判定より前に、デバッグの無敵のプレイヤーを満たして起こす
			debugInvincible,
			vision,
			camera,
			hud,
			stats,
			weight,
			effect,
		),
		schedule.Updates[w.World](w.PassTurnEnd,
			&AutoInteractionSystem{},
			// 気温が天候を読むので TemperatureSystem より前に天候を進める
			&WeatherSystem{},
			// 濡れは天候で決まり体温に効くので、天候の後、体温の前に進める
			&WetnessSystem{},
			&TemperatureSystem{},
			&PerishSystem{},
			&HealthRegenSystem{},
			&ConditionSystem{},
			&CubeControlsSystem{},
			// 引き先のキューブを車体から導くので、操縦盤とキューブの位置を揃えた後に回す
			&EnergyUseSystem{},
			&EnemySpawnerSystem{},
			&RaidSystem{},
			// fast-forward は1フレームで複数ターンを回すので、各ターンで回収できるようここでも回す
			deadCleanup,
			debugInvincible,
			&AreaEntrySystem{},
		),
		schedule.Updates[w.World](w.PassDerive, stats, weight),
		schedule.Updates[w.World](w.PassRefocus, vision, camera),
	)
	if err != nil {
		return nil, nil, err
	}

	draws, err := schedule.NewDrawing(
		schedule.Draws[w.World](w.DrawField, &RenderSpriteSystem{}),
		schedule.Draws[w.World](w.DrawOverlay, &WeatherScreenSystem{}, hud, effect),
		schedule.Draws[w.World](w.DrawSprites, &RenderSpriteSystem{FollowCamera: true}),
	)
	if err != nil {
		return nil, nil, err
	}
	return updates, draws, nil
}
