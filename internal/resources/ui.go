package resources

import (
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/kijimaD/ruins/internal/widgets/uiresource"
)

// NewUIResources は新しいUIリソースを作成する。フォントと直接描画の素材だけを読み込む
func NewUIResources(sources []*text.GoTextFaceSource) (uiresource.UIResources, error) {
	fonts, err := loadFonts(sources)
	if err != nil {
		return uiresource.UIResources{}, err
	}

	gradientLine, err := newImageFromFile("assets/graphics/gradient-line.png")
	if err != nil {
		return uiresource.UIResources{}, err
	}

	gaugeFill, err := newImageFromFile("assets/graphics/gauge-fill.png")
	if err != nil {
		return uiresource.UIResources{}, err
	}

	// 窓・タイトルバー・選択バーは中央サイズから対称に分割する
	windowBG, err := newNineSliceTex("assets/graphics/list-idle-trans.png", 40, 40)
	if err != nil {
		return uiresource.UIResources{}, err
	}
	panelBG, err := newNineSliceTex("assets/graphics/panel-idle.png", 40, 40)
	if err != nil {
		return uiresource.UIResources{}, err
	}
	titleBar, err := newNineSliceTex("assets/graphics/titlebar-idle.png", 40, 24)
	if err != nil {
		return uiresource.UIResources{}, err
	}
	selectionBar, err := newNineSliceTex("assets/graphics/selection-bar.png", 56, 10)
	if err != nil {
		return uiresource.UIResources{}, err
	}
	// 入力枠は左右非対称の分割。枠の飾りを歪ませないよう左右で幅を変える
	inputImg, err := newImageFromFile("assets/graphics/text-input-idle.png")
	if err != nil {
		return uiresource.UIResources{}, err
	}
	inputBG := &uiresource.NineSliceTex{Image: inputImg, BX: [3]int{9, 14, 6}, BY: [3]int{9, 14, 6}}

	return uiresource.UIResources{
		GradientLine: gradientLine,
		GaugeFill:    gaugeFill,

		WindowBG:     windowBG,
		PanelBG:      panelBG,
		TitleBar:     titleBar,
		InputBG:      inputBG,
		SelectionBar: selectionBar,

		Text: &uiresource.TextResources{
			SmallFace:      fonts.smallFace,
			BodyFace:       fonts.bodyFace,
			KeycapFace:     fonts.keycapFace,
			TitleFontFace:  fonts.titleFontFace,
			SplashFontFace: fonts.splashFontFace,
		},
	}, nil
}
