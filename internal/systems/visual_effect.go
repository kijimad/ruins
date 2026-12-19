package systems

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/kijimaD/ruins/internal/colors"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/tileview"
	"github.com/kijimaD/ruins/internal/widgets/hud"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// VisualEffectSystem はビジュアルエフェクトを管理するシステム
type VisualEffectSystem struct{}

// String はシステム名を返す
func (sys VisualEffectSystem) String() string {
	return "VisualEffectSystem"
}

// Update はエフェクトを更新する
func (sys *VisualEffectSystem) Update(world w.World) error {
	var entitiesToDelete []ecs.Entity

	collectQuery := query.ActiveFilter1[gc.VisualEffects](world).Query()
	for collectQuery.Next() {
		entity := collectQuery.Entity()
		entitiesToDelete = append(entitiesToDelete, entity)
	}

	// アニメーション無効時は即座に削除
	if world.Resources.Config.DisableAnimation {
		for _, entity := range entitiesToDelete {
			world.ECS.RemoveEntity(entity)
		}
		return nil
	}

	// アニメーション有効時は通常の更新処理
	const deltaMs = 1000.0 / 60.0 // 1フレームあたりの時間（60FPS想定）
	entitiesToDelete = entitiesToDelete[:0]

	updateQuery := query.ActiveFilter1[gc.VisualEffects](world).Query()
	for updateQuery.Next() {
		entity := updateQuery.Entity()
		ve := world.Components.VisualEffects.Get(entity)

		// エフェクトを更新
		activeEffects := ve.Effects[:0]
		for _, effect := range ve.Effects {
			// まだ継続中のエフェクトは保持する
			if effect.Update(deltaMs) {
				activeEffects = append(activeEffects, effect)
			}
		}
		ve.Effects = activeEffects

		// エフェクトがなくなったらエンティティを削除する
		if len(ve.Effects) == 0 {
			entitiesToDelete = append(entitiesToDelete, entity)
		}
	}

	// エフェクト専用エンティティを削除
	for _, entity := range entitiesToDelete {
		world.ECS.RemoveEntity(entity)
	}

	return nil
}

// Draw はエフェクトを描画する
func (sys *VisualEffectSystem) Draw(world w.World, screen *ebiten.Image) error {
	if world.Resources.UIResources.Text == nil {
		return nil
	}
	face := world.Resources.UIResources.Text.TitleFontFace
	smallFace := world.Resources.UIResources.Text.SmallFace
	if face == nil || smallFace == nil {
		return nil
	}

	// 投影はフレーム内で不変。ここで1回だけ組み、エンティティごとの描画へ渡す
	projector, err := tileview.WorldPerspectiveProjector(world)
	if err != nil {
		return err
	}

	drawQuery := query.ActiveFilter1[gc.VisualEffects](world).Query()
	for drawQuery.Next() {
		entity := drawQuery.Entity()
		ve := world.Components.VisualEffects.Get(entity)
		for _, effect := range ve.Effects {
			switch e := effect.(type) {
			case *gc.SplashTextEffect:
				sys.drawSplashText(world, screen, e)
			case *gc.DamageTextEffect:
				if world.Components.GridElement.Has(entity) {
					gridElement := world.Components.GridElement.Get(entity)
					sys.drawDamageText(screen, projector, smallFace, gridElement, e)
				}
			}
		}
	}
	return nil
}

// drawSplashText はスプラッシュテキストを画面座標で描画する。
// テキストとラインをオフスクリーンバッファにフル不透明で描画し、
// バッファごとアルファを適用することでフェードタイミングを一致させる
func (sys *VisualEffectSystem) drawSplashText(world w.World, screen *ebiten.Image, effect *gc.SplashTextEffect) {
	if effect.Alpha <= 0 {
		return
	}

	screenW, screenH := screen.Bounds().Dx(), screen.Bounds().Dy()
	buf := ebiten.NewImage(screenW, screenH)

	// テキストサイズを測定して中央揃え
	textWidth, textHeight := uicore.MeasureText(effect.Text, effect.Face)
	x := effect.Offset.X - float64(textWidth)/2
	y := effect.Offset.Y - float64(textHeight)/2

	// フル不透明でバッファに描画する
	textColor := effect.Color
	outlineColor := theme.HUDTextOutline

	// グラデーション影を描画する。遠いレイヤーから順に描画して近いレイヤーで上書きする
	shadowLayers := [...]struct {
		offset float64
		alpha  uint8
	}{
		{5, 30},
		{4, 50},
		{3, 80},
		{2, 120},
		{1, 160},
	}
	shadowOp := &text.DrawOptions{}
	for _, layer := range shadowLayers {
		shadowOp.GeoM.Reset()
		shadowOp.GeoM.Translate(x+layer.offset, y+layer.offset)
		shadowOp.ColorScale.Reset()
		shadowOp.ColorScale.ScaleWithColor(colors.WithAlpha(colors.Black, layer.alpha))
		text.Draw(buf, effect.Text, effect.Face, shadowOp)
	}

	hud.OutlinedText(uicore.NewEbitenCanvas(buf), effect.Text, effect.Face, image.Pt(int(x), int(y)), textColor, outlineColor)

	if effect.LineWidth > 0 {
		lineY := y + float64(textHeight) + 2
		lineLeft := effect.Offset.X - effect.LineWidth/2
		sys.drawHorizontalLine(world, buf, lineLeft, lineY, int(effect.LineWidth), effect.Color)
	}

	// バッファ全体にアルファを適用して画面に合成する
	op := &ebiten.DrawImageOptions{}
	op.ColorScale.ScaleAlpha(float32(effect.Alpha))
	screen.DrawImage(buf, op)
}

// drawDamageText はエンティティの立て板の頭にダメージテキストを描画する。
// Offset は投影後の画面座標へ足す。浮き上がる量は演出であって世界の長さではないので、
// カメラの遠近やズームで速さが変わらないようにする。
func (sys *VisualEffectSystem) drawDamageText(screen *ebiten.Image, projector tileview.PerspectiveProjector, face text.Face, gridElement *gc.GridElement, effect *gc.DamageTextEffect) {
	anchor, ok := projector.BillboardTop(gridElement.Coord)
	if !ok {
		return
	}
	screenX := float64(anchor.X) + effect.Offset.X
	screenY := float64(anchor.Y) + effect.Offset.Y

	// テキストサイズを測定して中央揃え
	textWidth := uicore.MeasureTextWidth(effect.Text, face)
	x := screenX - float64(textWidth)/2
	y := screenY

	// 透明度を適用した色
	alpha := uint8(effect.Alpha * 255)
	textColor := colors.WithAlpha(effect.Color, alpha)
	outlineColor := colors.WithAlpha(theme.HUDTextOutline, alpha)

	// アウトライン付きテキストを描画
	hud.OutlinedText(uicore.NewEbitenCanvas(screen), effect.Text, face, image.Pt(int(x), int(y)), textColor, outlineColor)
}

// drawHorizontalLine は両端がグラデーションで透明になる水平線を描画する
func (sys *VisualEffectSystem) drawHorizontalLine(world w.World, screen *ebiten.Image, x, y float64, width int, clr color.RGBA) {
	if width <= 0 {
		return
	}

	img := world.Resources.UIResources.GradientLine
	if img == nil {
		return
	}

	op := &ebiten.DrawImageOptions{}
	srcWidth := float64(img.Bounds().Dx())
	op.GeoM.Scale(float64(width)/srcWidth, 1)
	op.GeoM.Translate(x, y)
	op.ColorScale.ScaleWithColor(clr)
	screen.DrawImage(img, op)
}
