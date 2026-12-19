package resources

import (
	"image"
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/components"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newSpriteStore(t *testing.T, sheets map[string]components.SpriteSheet) *SpriteStore {
	t.Helper()
	s := NewSpriteStore()
	s.SetSheets(sheets)
	return s
}

func TestSpriteStoreImage_解決できなければnil(t *testing.T) {
	t.Parallel()

	t.Run("SpriteRenderがnil", func(t *testing.T) {
		t.Parallel()
		s := newSpriteStore(t, map[string]components.SpriteSheet{})
		assert.Nil(t, s.Image(nil))
	})

	t.Run("シートが見つからない", func(t *testing.T) {
		t.Parallel()
		s := newSpriteStore(t, map[string]components.SpriteSheet{})
		sr := &components.SpriteRender{SpriteSheetName: "missing", SpriteKey: "a"}
		assert.Nil(t, s.Image(sr))
	})

	t.Run("キーが見つからない", func(t *testing.T) {
		t.Parallel()
		s := newSpriteStore(t, map[string]components.SpriteSheet{
			"sheet": {
				Texture: components.Texture{Image: ebiten.NewImage(10, 10)},
				Sprites: map[string]components.Sprite{},
			},
		})
		sr := &components.SpriteRender{SpriteSheetName: "sheet", SpriteKey: "missing"}
		assert.Nil(t, s.Image(sr))
	})

	t.Run("テクスチャ画像が無い", func(t *testing.T) {
		t.Parallel()
		s := newSpriteStore(t, map[string]components.SpriteSheet{
			"sheet": {
				Texture: components.Texture{Image: nil},
				Sprites: map[string]components.Sprite{"key": {X: 0, Y: 0, Width: 4, Height: 4}},
			},
		})
		sr := &components.SpriteRender{SpriteSheetName: "sheet", SpriteKey: "key"}
		assert.Nil(t, s.Image(sr))
	})
}

func TestSpriteStoreImage_矩形どおりに切り出す(t *testing.T) {
	t.Parallel()
	s := newSpriteStore(t, map[string]components.SpriteSheet{
		"sheet": {
			Texture: components.Texture{Image: ebiten.NewImage(20, 20)},
			Sprites: map[string]components.Sprite{"key": {X: 2, Y: 3, Width: 5, Height: 6}},
		},
	})
	sr := &components.SpriteRender{SpriteSheetName: "sheet", SpriteKey: "key"}

	img := s.Image(sr)

	require.NotNil(t, img)
	assert.Equal(t, 5, img.Bounds().Dx())
	assert.Equal(t, 6, img.Bounds().Dy())
}

func TestSpriteStoreImage_テクスチャ範囲をはみ出す矩形はクランプされる(t *testing.T) {
	t.Parallel()
	s := newSpriteStore(t, map[string]components.SpriteSheet{
		"sheet": {
			Texture: components.Texture{Image: ebiten.NewImage(10, 10)},
			Sprites: map[string]components.Sprite{"key": {X: -5, Y: -5, Width: 20, Height: 20}},
		},
	})
	sr := &components.SpriteRender{SpriteSheetName: "sheet", SpriteKey: "key"}

	img := s.Image(sr)

	require.NotNil(t, img)
	assert.Equal(t, 10, img.Bounds().Dx())
	assert.Equal(t, 10, img.Bounds().Dy())
}

func TestSpriteStoreImage_右端だけはみ出す矩形は右端だけクランプされる(t *testing.T) {
	t.Parallel()
	s := newSpriteStore(t, map[string]components.SpriteSheet{
		"sheet": {
			Texture: components.Texture{Image: ebiten.NewImage(10, 10)},
			Sprites: map[string]components.Sprite{"key": {X: 5, Y: 0, Width: 20, Height: 4}},
		},
	})
	sr := &components.SpriteRender{SpriteSheetName: "sheet", SpriteKey: "key"}

	img := s.Image(sr)

	require.NotNil(t, img)
	assert.Equal(t, 5, img.Bounds().Dx())
	assert.Equal(t, 4, img.Bounds().Dy())
}

func TestSpriteStoreImage_同じキーは同じ画像を返す(t *testing.T) {
	t.Parallel()
	s := newSpriteStore(t, map[string]components.SpriteSheet{
		"sheet": {
			Texture: components.Texture{Image: ebiten.NewImage(20, 20)},
			Sprites: map[string]components.Sprite{"key": {X: 0, Y: 0, Width: 8, Height: 8}},
		},
	})
	sr := &components.SpriteRender{SpriteSheetName: "sheet", SpriteKey: "key"}

	// 2度目はキャッシュから同じインスタンスが返る
	first := s.Image(sr)
	assert.Same(t, first, s.Image(sr))
}

func TestSpriteStoreSized_収まっていれば等倍の部分画像を返す(t *testing.T) {
	t.Parallel()
	s := newSpriteStore(t, map[string]components.SpriteSheet{
		"sheet": {
			Texture: components.Texture{Image: ebiten.NewImage(20, 20)},
			Sprites: map[string]components.Sprite{"key": {X: 0, Y: 0, Width: 8, Height: 8}},
		},
	})
	sr := &components.SpriteRender{SpriteSheetName: "sheet", SpriteKey: "key"}

	// 8x8 は size=16 に収まるので、縮小せず元の寸法で返る
	img := s.Sized(sr, 16)

	require.NotNil(t, img)
	assert.Equal(t, 8, img.Bounds().Dx())
	assert.Equal(t, 8, img.Bounds().Dy())
}

func TestSpriteStoreSized_サイズが0以下ならnil(t *testing.T) {
	t.Parallel()
	s := newSpriteStore(t, map[string]components.SpriteSheet{})
	sr := &components.SpriteRender{SpriteSheetName: "sheet", SpriteKey: "key"}
	assert.Nil(t, s.Sized(sr, 0))
}

func TestSpriteStoreSized_同じキーは同じ画像を返す(t *testing.T) {
	t.Parallel()
	s := newSpriteStore(t, map[string]components.SpriteSheet{
		"sheet": {
			Texture: components.Texture{
				Image:  ebiten.NewImage(40, 40),
				Source: image.NewRGBA(image.Rect(0, 0, 40, 40)),
			},
			Sprites: map[string]components.Sprite{"key": {X: 0, Y: 0, Width: 40, Height: 40}},
		},
	})
	sr := &components.SpriteRender{SpriteSheetName: "sheet", SpriteKey: "key"}

	first := s.Sized(sr, 20)
	require.NotNil(t, first)

	// 2度目はキャッシュから同じインスタンスが返る
	assert.Same(t, first, s.Sized(sr, 20))
}

func TestSpriteStoreSized_矩形が解決できなければnil(t *testing.T) {
	t.Parallel()
	s := newSpriteStore(t, map[string]components.SpriteSheet{})
	sr := &components.SpriteRender{SpriteSheetName: "missing", SpriteKey: "key"}

	assert.Nil(t, s.Sized(sr, 16))
}

func TestSpriteStoreSized_矩形の幅が0なら面積0でnil(t *testing.T) {
	t.Parallel()
	// Width=0のスプライトはspriteRectでMin.X==Max.Xの矩形になり、shrinkToFitが面積0として扱う
	s := newSpriteStore(t, map[string]components.SpriteSheet{
		"sheet": {
			Texture: components.Texture{Image: ebiten.NewImage(10, 10)},
			Sprites: map[string]components.Sprite{"key": {X: 3, Y: 0, Width: 0, Height: 5}},
		},
	})
	sr := &components.SpriteRender{SpriteSheetName: "sheet", SpriteKey: "key"}

	assert.Nil(t, s.Sized(sr, 16))
}

func TestSpriteStoreImage_等倍と縮小は別のキーで共存する(t *testing.T) {
	t.Parallel()
	s := newSpriteStore(t, map[string]components.SpriteSheet{
		"sheet": {
			Texture: components.Texture{
				Image: ebiten.NewImage(40, 40),
				// Source は CPU 側の画像。縮小は At で画素を読むので image.RGBA を渡す
				Source: image.NewRGBA(image.Rect(0, 0, 40, 40)),
			},
			Sprites: map[string]components.Sprite{"key": {X: 0, Y: 0, Width: 40, Height: 40}},
		},
	})
	sr := &components.SpriteRender{SpriteSheetName: "sheet", SpriteKey: "key"}

	full := s.Image(sr)
	small := s.Sized(sr, 20)

	require.NotNil(t, full)
	require.NotNil(t, small)
	assert.Equal(t, 40, full.Bounds().Dx())
	assert.Equal(t, 20, small.Bounds().Dx())
}

func TestSpriteRect_SpriteRenderがnilならエラー(t *testing.T) {
	t.Parallel()

	_, _, err := spriteRect(map[string]components.SpriteSheet{}, nil)

	require.ErrorIs(t, err, errNilSpriteRender)
}

func TestSpriteStoreSized_縦長の矩形は縦を基準に縮める(t *testing.T) {
	t.Parallel()
	// 幅20・高さ40の縦長矩形をsize=20へ収める。高さ>=幅なので高さ基準でアスペクト比を保って縮める
	s := newSpriteStore(t, map[string]components.SpriteSheet{
		"sheet": {
			Texture: components.Texture{
				Image:  ebiten.NewImage(20, 40),
				Source: image.NewRGBA(image.Rect(0, 0, 20, 40)),
			},
			Sprites: map[string]components.Sprite{"key": {X: 0, Y: 0, Width: 20, Height: 40}},
		},
	})
	sr := &components.SpriteRender{SpriteSheetName: "sheet", SpriteKey: "key"}

	img := s.Sized(sr, 20)

	require.NotNil(t, img)
	assert.Equal(t, 20, img.Bounds().Dy())
	assert.Equal(t, 10, img.Bounds().Dx())
}

func TestSilhouetteOf_透明でない画素を不透明な白にする(t *testing.T) {
	t.Parallel()
	src := image.NewNRGBA(image.Rect(4, 2, 7, 3))
	src.SetNRGBA(4, 2, color.NRGBA{R: 200, G: 10, B: 30, A: 255})
	src.SetNRGBA(6, 2, color.NRGBA{R: 1, G: 2, B: 3, A: 10})

	got := silhouetteOf(src)
	assert.Equal(t, image.Rect(0, 0, 3, 1), got.Bounds())
	assert.Equal(t, []uint8{255, 255, 255, 255, 0, 0, 0, 0, 255, 255, 255, 255}, got.Pix)
}

func TestSilhouetteOf_NRGBAでない画像も同じ形にする(t *testing.T) {
	t.Parallel()
	src := image.NewRGBA(image.Rect(4, 2, 7, 3))
	src.SetRGBA(5, 2, color.RGBA{R: 10, G: 20, B: 30, A: 255})

	got := silhouetteOf(src)
	assert.Equal(t, []uint8{0, 0, 0, 0, 255, 255, 255, 255, 0, 0, 0, 0}, got.Pix)
}

func TestSpriteStoreSilhouette_同じシートは作り直さずシートを差し替えると作り直す(t *testing.T) {
	t.Parallel()
	sheets := map[string]components.SpriteSheet{"field": {Name: "field", Texture: components.Texture{Source: image.NewNRGBA(image.Rect(0, 0, 2, 2))}}}
	s := NewSpriteStore()
	s.SetSheets(sheets)
	first := s.Silhouette("field")
	again := s.Silhouette("field")
	s.SetSheets(sheets)
	rebuilt := s.Silhouette("field")
	assert.Equal(t, [2]bool{true, false}, [2]bool{first == again, first == rebuilt})
}

func TestSpriteStoreSilhouette_CPU側の画像が無いシートはnil(t *testing.T) {
	t.Parallel()
	s := NewSpriteStore()
	s.SetSheets(map[string]components.SpriteSheet{"field": {Name: "field"}})
	assert.Equal(t, []*ebiten.Image{nil, nil}, []*ebiten.Image{s.Silhouette("field"), s.Silhouette("none")})
}
