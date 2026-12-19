package components

import (
	"bytes"
	"image"

	// テクスチャは PNG。image.Decode が読めるよう復号器を登録する
	_ "image/png"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/assets"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// SubImage は画像の部分矩形を切り出す。
// ebiten.Image.SubImage は image.Image を返すが実体は常に *ebiten.Image であり、
// 各所での未チェック型アサーションを避けるためここに集約する
func SubImage(img *ebiten.Image, r image.Rectangle) *ebiten.Image {
	sub, ok := img.SubImage(r).(*ebiten.Image)
	if !ok {
		panic("ebiten.Image.SubImage did not return *ebiten.Image")
	}
	return sub
}

// Sprite は1つ1つの意味をなす画像の位置を示す情報
// 1ファイルに対して複数のスプライトが定義されている
type Sprite struct {
	X      int
	Y      int
	Width  int
	Height int
}

// Texture は複数のスプライトが格納された画像ファイル
type Texture struct {
	Image *ebiten.Image
	// Source は復号したままの CPU 側の画像。GPU のテクスチャはゲームループが始まるまで
	// 画素を読み出せないため、縮小など画素を触る処理はこちらを源にする
	Source image.Image
}

// UnmarshalText fills structure fields from text data
func (t *Texture) UnmarshalText(text []byte) error {
	bs, err := assets.FS.ReadFile(string(text))
	if err != nil {
		return err
	}
	sourceImage, _, err := image.Decode(bytes.NewReader(bs))
	if err != nil {
		return err
	}
	// unmanaged にして内部テクスチャアトラスへ載せない。nearest サンプリングのテクセル境界の
	// 読み分けはアトラス上の配置座標に依存し、配置は画像の生成順で変わるため、managed のままだと
	// 同じ場面でも画素が揺れる。他の描画ソースの unmanaged 化もこの機構が理由で、説明はここへ集約する
	t.Image = ebiten.NewImageFromImageWithOptions(sourceImage, &ebiten.NewImageFromImageOptions{Unmanaged: true})
	t.Source = sourceImage
	return nil
}

// SpriteSheet は画像ファイルであるテクスチャと、その位置ごとの解釈であるスプライトのマッピング
type SpriteSheet struct {
	// スプライトシートのキー名
	Name string
	// 読み込んだ画像データ
	Texture Texture `toml:"texture_image"`
	// 画像に含まれるスプライト辞書
	Sprites map[string]Sprite
}

// SwitchSprite は点け消しで絵が切り替わる物に付く。働いている間は SpriteRender の絵の代わりに Key の絵を描く
type SwitchSprite struct {
	// 今描く絵のキー。AnimKeys があればアニメーションのシステムがコマを選ぶ
	Key string
	// コマ送りする絵のキーの一覧。空ならコマ送りしない
	AnimKeys []string
}

// IdleMotion は待機中に元の1枚の絵を描くときにずらして動かす揺れ方を持つ。揺れは描くときに今のフレームから導く
type IdleMotion struct {
	// Period は1周のフレーム数
	Period int
	// Wave は揺れの波形
	Wave rawschema.IdleWave
	// ShiftX は右へずらす最大の画素数
	ShiftX int
	// ShiftY は上へずらす最大の画素数
	ShiftY int
	// Swell は絵の中ほどの行より上を持ち上げる最大の画素数。足元は動かさない
	Swell int
}

// SpriteRender component
// コンポーネントはセーブ&ロード時のシリアライズが必要なので、ファイル類をそのまま保存できない
type SpriteRender struct {
	// スプライトシート名(画像データはResourcesから取得)
	SpriteSheetName string
	// スプライトキー名
	SpriteKey string
	// アニメーション用スプライトキー配列。空ならアニメーションなし
	AnimKeys []string
	// 描画の段。描く順は段の Rank で決まる
	Depth rawschema.SpriteDepth
	// 置物の形。空なら見えているマスにだけ絵をそのまま描く
	Shape rawschema.SpriteShape
	// Draw options（実行時の描画オプション。serde対象外）
	Options ebiten.DrawImageOptions `json:"-"`
}
