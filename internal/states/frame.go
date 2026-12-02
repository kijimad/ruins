package states

import (
	"image"

	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/widgets/hud"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// frameOf は world から menuframe に渡す値を作る。menuframe に渡すメッセージ欄の高さを読むのはここだけにする。
// メッセージ欄を描く systems の hud_extractor も同じ hud.DefaultMessageAreaConfig を読むので、メニューとメッセージ欄が重ならない
func frameOf(world w.World) menuframe.Frame {
	sd := world.Resources.ScreenDimensions
	return menuframe.Frame{
		UI:                world.Resources.UIResources,
		Size:              image.Pt(sd.Width, sd.Height),
		MessageAreaHeight: hud.DefaultMessageAreaConfig.Height(),
	}
}

// envOf は world から menuloop に渡す値を作る
func envOf(world w.World) menuloop.Env {
	return menuloop.Env{
		Frame:        frameOf(world),
		Translate:    query.Translator(world),
		Input:        world.Resources.Input,
		KeyHelpTitle: query.T(world, "Key bindings"),
	}
}
