package screeneffect

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
)

// RetroFilter はレトロゲーム風のエフェクトを適用するフィルタ
type RetroFilter struct {
	shader *ebiten.Shader
}

// NewRetroFilter はシェーダのソースをコンパイルしてレトロフィルタを作る
func NewRetroFilter(shaderSrc []byte) (*RetroFilter, error) {
	shader, err := ebiten.NewShader(shaderSrc)
	if err != nil {
		return nil, fmt.Errorf("failed to compile shader: %w", err)
	}

	return &RetroFilter{shader: shader}, nil
}

// Apply はFilterインターフェースの実装
// ソース画像にエフェクトを適用して描画先に出力する
func (f *RetroFilter) Apply(dst, src *ebiten.Image) {
	if f.shader == nil {
		dst.DrawImage(src, nil)
		return
	}

	bounds := src.Bounds()
	width := float32(bounds.Dx())
	height := float32(bounds.Dy())

	op := &ebiten.DrawRectShaderOptions{}
	op.Uniforms = map[string]any{
		"ScreenSize": []float32{width, height},
	}
	op.Images[0] = src

	dst.DrawRectShader(bounds.Dx(), bounds.Dy(), f.shader, op)
}
