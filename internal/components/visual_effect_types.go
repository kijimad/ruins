package components

import (
	"fmt"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/kijimaD/ruins/internal/colors"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// SplashTextEffect はダンジョン開始時などに画面中央にスプラッシュ表示するエフェクト。
// 指定フォントで描画し、テキストの下に水平線を付ける
type SplashTextEffect struct {
	FadeAnimation
	TextProperties

	Face      text.Face // 描画に使用するフォント
	LineWidth float64   // テキスト下の水平線の幅
}

// DamageTextEffect はエンティティ座標で浮遊テキストを表示するエフェクト。
// ダメージ、回復、ミス、ヒットなどに使用する
type DamageTextEffect struct {
	FadeAnimation
	TextProperties

	VelocityY float64 // Y方向の速度（上に浮かぶ効果用）
}

// Update はフェードアニメーションを進めつつY座標を移動させる
func (e *DamageTextEffect) Update(deltaMs float64) bool {
	e.Offset.Y += e.VelocityY
	return e.FadeAnimation.Update(deltaMs)
}

// NewSplashTextEffect はダンジョン開始時などのスプラッシュエフェクトを作成する
func NewSplashTextEffect(textStr string, face text.Face, screenW, screenH int) *SplashTextEffect {
	fadeInMs := 800.0
	holdMs := 1600.0
	fadeOutMs := 800.0
	totalMs := fadeInMs + holdMs + fadeOutMs

	return &SplashTextEffect{
		FadeAnimation: FadeAnimation{
			FadeInMs:    fadeInMs,
			HoldMs:      holdMs,
			FadeOutMs:   fadeOutMs,
			TotalMs:     totalMs,
			RemainingMs: totalMs,
			Alpha:       0.0,
		},
		TextProperties: TextProperties{
			Offset: plane.Coord[float64]{X: float64(screenW) / 2, Y: float64(screenH) * 2 / 5},
			Text:   textStr,
			Color:  splashTextColor,
		},
		Face:      face,
		LineWidth: float64(screenW) * 0.7,
	}
}

// NewDamageEffect はダメージ数値表示エフェクトを作成する。数字は攻撃の属性の色で出し、
// 属性の倍率 elementMult で減ったら RESIST、増えたら WEAK を添える
func NewDamageEffect(damage int, element rawschema.Element, elementMult consts.Percent) *DamageTextEffect {
	text := fmt.Sprintf("%d", damage)
	switch {
	case elementMult < consts.PercentBase:
		text += " RESIST"
	case elementMult > consts.PercentBase:
		text += " WEAK"
	}
	totalMs := 800.0
	return &DamageTextEffect{
		FadeAnimation: FadeAnimation{
			FadeInMs:    100,
			HoldMs:      500,
			FadeOutMs:   200,
			TotalMs:     totalMs,
			RemainingMs: totalMs,
			Alpha:       0.0,
		},
		TextProperties: TextProperties{
			Offset: plane.Coord[float64]{X: 0, Y: -8},
			Text:   text,
			Color:  elementDamageColor(element),
		},
		VelocityY: -0.5,
	}
}

// 画面に浮かぶ文字の色
var (
	// splashTextColor は画面の中央に出す見出しの文字色
	splashTextColor = colors.White
	// damageMissColor は攻撃が外れた時の文字色
	damageMissColor = colors.Gray6
	// damageHealColor は回復量の文字色
	damageHealColor = colors.Green3
	// damageConditionColor は不調で削れた HP の文字色。攻撃のダメージと見分ける
	damageConditionColor = colors.Purple3
	// elementNoneColor は無属性のダメージの文字色
	elementNoneColor = colors.Red4
	// elementFireColor は炎属性のダメージの文字色
	elementFireColor = colors.Orange4
	// elementThunderColor は雷属性のダメージの文字色
	elementThunderColor = colors.Yellow3
	// elementChillColor は冷気属性のダメージの文字色
	elementChillColor = colors.Blue5
	// elementPhotonColor は光子属性のダメージの文字色
	elementPhotonColor = colors.Yellow5
)

// elementDamageColor は属性ごとのダメージの数字の色を返す。無属性は赤
func elementDamageColor(element rawschema.Element) color.RGBA {
	switch element {
	case rawschema.ElementNONE:
		return elementNoneColor
	case rawschema.ElementFIRE:
		return elementFireColor
	case rawschema.ElementTHUNDER:
		return elementThunderColor
	case rawschema.ElementCHILL:
		return elementChillColor
	case rawschema.ElementPHOTON:
		return elementPhotonColor
	}
	return elementNoneColor
}

// NewConditionDamageEffect は失血や低体温など不調で削れた HP の数字を、攻撃のダメージと見分けられる紫で浮かべる
func NewConditionDamageEffect(damage int) *DamageTextEffect {
	effect := NewDamageEffect(damage, rawschema.ElementNONE, consts.PercentBase)
	effect.Color = damageConditionColor
	return effect
}

// NewMissEffect はミス表示エフェクトを作成する
func NewMissEffect() *DamageTextEffect {
	totalMs := 600.0
	return &DamageTextEffect{
		FadeAnimation: FadeAnimation{
			FadeInMs:    50,
			HoldMs:      400,
			FadeOutMs:   150,
			TotalMs:     totalMs,
			RemainingMs: totalMs,
			Alpha:       0.0,
		},
		TextProperties: TextProperties{
			Offset: plane.Coord[float64]{X: 0, Y: -8},
			Text:   "MISS",
			Color:  damageMissColor,
		},
		VelocityY: -0.3,
	}
}

// NewHealEffect は回復数値表示エフェクトを作成する
func NewHealEffect(amount int) *DamageTextEffect {
	totalMs := 800.0
	return &DamageTextEffect{
		FadeAnimation: FadeAnimation{
			FadeInMs:    100,
			HoldMs:      500,
			FadeOutMs:   200,
			TotalMs:     totalMs,
			RemainingMs: totalMs,
			Alpha:       0.0,
		},
		TextProperties: TextProperties{
			Offset: plane.Coord[float64]{X: 0, Y: -8},
			Text:   fmt.Sprintf("+%d", amount),
			Color:  damageHealColor,
		},
		VelocityY: -0.5,
	}
}
