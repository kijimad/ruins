package systems

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/kijimaD/ruins/internal/colors"
	"github.com/kijimaD/ruins/internal/widgets/hud"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// SleepScreenSystem はプレイヤーが眠っているあいだ、画面を暗くして眠っていることを文字で出す。
// 眠りは複数のターンを早送りで進めるので、表示が無いと画面が止まったように見える。
// HUD より先に描き、時計と疲労の進みが幕の上に見えるようにする
type SleepScreenSystem struct{}

// sleepVeil は眠っているあいだに画面へかける幕の色
var sleepVeil = colors.WithAlpha(colors.Black, 160)

// String はシステム名を返す
func (sys SleepScreenSystem) String() string {
	return "SleepScreenSystem"
}

// Draw は w.Renderer を満たす
func (sys *SleepScreenSystem) Draw(world w.World, screen *ebiten.Image) error {
	label, ok := sleepLabel(world)
	if !ok {
		return nil
	}
	b := screen.Bounds()
	vector.FillRect(screen, 0, 0, float32(b.Dx()), float32(b.Dy()), sleepVeil, false)

	tr := world.Resources.UIResources.Text
	if tr == nil {
		return nil
	}
	tw, th := uicore.MeasureText(label, tr.SplashFontFace)
	pos := image.Pt((b.Dx()-tw)/2, (b.Dy()-th)/2)
	hud.OutlinedText(uicore.NewEbitenCanvas(screen), label, tr.SplashFontFace, pos, colors.White, theme.HUDTextOutline)
	return nil
}

// sleepLabel はプレイヤーが眠っていれば画面に出す文字を返す。起きていれば ok は偽
func sleepLabel(world w.World) (string, bool) {
	player, err := query.GetPlayerEntity(world)
	if err != nil || !world.Components.Sleeping.Has(player) {
		return "", false
	}
	return query.T(world, "Sleeping..."), true
}
