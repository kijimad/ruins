package uiresource

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// UIResources はUIリソースを管理する。フォントのフェイスと、直接描画で使う素材画像を持つ。
// ウィジェットの組み立ては uicore のツリーが担うので、ここは描画の土台になる
// フェイスと画像だけを提供する
type UIResources struct {
	GradientLine *ebiten.Image
	GaugeFill    *ebiten.Image

	// 9スライスで描く UI テクスチャ。ウィンドウ・タイトルバー・入力欄・選択バー・パネルの背景に使う。
	// plain な *ebiten.Image なので外部ライブラリに依存しない
	WindowBG     *NineSliceTex
	PanelBG      *NineSliceTex
	TitleBar     *NineSliceTex
	InputBG      *NineSliceTex
	SelectionBar *NineSliceTex

	Text *TextResources
}

// NineSliceTex は9スライス描画のためのテクスチャと分割幅。BX・BY はソースの左中右・上中下の幅。
type NineSliceTex struct {
	Image *ebiten.Image
	BX    [3]int
	BY    [3]int
}

// TextResources はテキスト描画に使うフェイス一式を管理する
type TextResources struct {
	SmallFace text.Face
	BodyFace  text.Face
	// KeycapFace はキーキャップの箱に描くグリフ専用のフェイス。本文よりひと回り大きい。
	// 大きいフェイスは行の高さも広げるため、通常の本文には使わないこと
	KeycapFace     text.Face
	TitleFontFace  text.Face
	SplashFontFace text.Face
}
