// Package world はゲームワールドの実装を提供する。
package world

import (
	"fmt"
	"time"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/config"
	"github.com/kijimaD/ruins/internal/engine/schedule"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/resources"
	"github.com/mlange-42/ark/ecs"
)

// Pass は更新のシステムを回す段
type Pass int

// 更新の段
const (
	// PassFrame は探索の画面で毎フレーム回す
	PassFrame Pass = iota
	// PassTurnEnd はターンの終わりに回す
	PassTurnEnd
	// PassDerive は派生の値を作り直す。メニューの画面が毎フレーム回す
	PassDerive
	// PassRefocus はプレイヤーが跳んだ後に、視界とカメラを合わせ直す
	PassRefocus
)

// String はトレースの区切りの前置きになる段の名前を返す
func (p Pass) String() string {
	switch p {
	case PassFrame:
		return "frame"
	case PassTurnEnd:
		return "turnend"
	case PassDerive:
		return "derive"
	case PassRefocus:
		return "refocus"
	}
	return fmt.Sprintf("Pass(%d)", int(p))
}

// DrawPass は描画のシステムを回す段
type DrawPass int

// 描画の段
const (
	// DrawField は探索の画面で、世界を真上から描く
	DrawField DrawPass = iota
	// DrawOverlay は探索の画面で、世界の上に天候・HUD・視覚効果を重ねる
	DrawOverlay
	// DrawSprites は地図生成の可視化でスプライトを描く
	DrawSprites
)

// String はトレースの区切りの前置きになる段の名前を返す
func (p DrawPass) String() string {
	switch p {
	case DrawField:
		return "field"
	case DrawOverlay:
		return "draw"
	case DrawSprites:
		return "sprites"
	}
	return fmt.Sprintf("DrawPass(%d)", int(p))
}

// World はゲーム全体に必要な情報を保持する
type World struct {
	ECS        *ecs.World
	Components *gc.Components
	Resources  *resources.Resources
	// Schedule は更新の段の並び。maingame が組む。段を回すテストは自分で組んで入れる
	Schedule *schedule.Schedule[World, Pass]
	// Drawing は描画の段の並び。Schedule と一緒に組む
	Drawing *schedule.Drawing[World, DrawPass]
}

// InitWorld は初期化する。config はシングルトンの初期化で読むので、構築前に渡す。
func InitWorld(c *gc.Components, cfg *config.Config) (World, error) {
	arkWorld := ecs.NewWorld()
	if err := c.InitializeComponents(arkWorld); err != nil {
		return World{}, err
	}

	world := World{
		ECS:        arkWorld,
		Components: c,
		Resources:  resources.InitGameResources(),
	}
	world.Resources.Config = cfg

	world.InitSingleton()

	return world, nil
}

// InitSingleton はシングルトンエンティティを新規作成してIDを保存する
func (world World) InitSingleton() {
	singleton := world.ECS.NewEntity()
	world.Components.GameLog.Add(singleton, &gc.GameLog{
		Store: gamelog.NewSafeSlice(gamelog.GameLogMaxSize),
	})
	world.Components.Dungeon.Add(singleton, gc.NewDungeon())
	world.Components.DungeonVisit.Add(singleton, &gc.DungeonVisit{})
	world.Components.TurnState.Add(singleton, gc.NewTurnState())
	world.Components.SpatialIndex.Add(singleton, gc.NewSpatialIndex())
	world.Components.RaidDistanceMap.Add(singleton, gc.NewRaidDistanceMap())
	world.Components.HandSelection.Add(singleton, &gc.HandSelection{Slot: gc.SlotHand1})
	world.Components.GameTime.Add(singleton, &gc.GameTime{})
	world.Components.Weather.Add(singleton, &gc.Weather{Current: gc.WeatherCloudy, UntilTurn: gc.InitialWeatherSpellTurns})
	world.Components.PlayTime.Add(singleton, &gc.PlayTime{})
	world.Components.VisionState.Add(singleton, gc.NewVisionState())
	// config は構築時に渡されているので、設定言語をそのまま種にする。
	world.Components.UserSettings.Add(singleton, gc.NewUserSettings(world.Resources.Config.User.Language))
	world.Components.RunStats.Add(singleton, &gc.RunStats{})
	world.Resources.SingletonEntity = singleton
}

// ResetForNewGame は前のゲームの全実体を消し、シングルトンを作り直す。
// 新しいゲームを始める経路が呼ぶ。ロードは save 側の ECS.Reset が同じ役目を担う
func (world World) ResetForNewGame() {
	var clearEntities []ecs.Entity
	clearQuery := ecs.NewUnsafeFilter(world.ECS).Query()
	for clearQuery.Next() {
		clearEntities = append(clearEntities, clearQuery.Entity())
	}
	for _, e := range clearEntities {
		world.ECS.RemoveEntity(e)
	}
	world.InitSingleton()
	// 新規ランは計測基準を今に置く。InitSingleton の PlayTime は Total=0
	world.Components.PlayTime.Get(world.Resources.SingletonEntity).Start(0, time.Now())
}

// GetWorld は entities.World インターフェースを満たすためのメソッド
func (world World) GetWorld() *ecs.World {
	return world.ECS
}
