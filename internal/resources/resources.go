package resources

import (
	"github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/config"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/input"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/widgets/uiresource"
	"github.com/mlange-42/ark/ecs"
)

// Resources はゲーム固有のリソース管理を担当する
// engine/resources.ResourceProviderインターフェースを実装する
type Resources struct {
	ScreenDimensions ScreenDimensions
	SpriteSheets     map[string]components.SpriteSheet
	Sprites          *SpriteStore // スプライトから解決した画像のキャッシュ。等倍と縮小の両方を持つ
	UIResources      uiresource.UIResources
	RawMaster        rawschema.Raws
	ConditionDefs    components.ConditionDefs
	SkillDefs        components.SkillDefs
	WeatherDefs      components.WeatherDefs
	TileEnvDefs      components.TileEnvDefs
	NeedDefs         components.NeedDefs
	MaterialDefs     components.MaterialDefs
	CalendarDefs     components.CalendarDefs
	I18N             i18n.Catalog   // 国際化のマスタ。全言語の訳を持つ読み取り専用データ。現在言語は UserSettings が持ち query.T が引く
	Config           *config.Config // 実行設定。起動時に注入する
	SingletonEntity  ecs.Entity     // シングルトンエンティティIDキャッシュ

	// Input は1フレームぶんの入力を読む元。再生ドライバだけが Action 列を返す Source を差し、
	// キー入力を経由せず本番フローを駆動する。Keyboard は Source の有無によらず常に入れる。
	// 画面によらず読むキーは Source を見ずに Keyboard を読む。
	// world 単位で持つことでグローバル可変状態を作らず、押し込んだ先の state にも同じ源が効く
	Input keybind.Input
}

// ScreenDimensions contains current screen dimensions
type ScreenDimensions struct {
	Width  int
	Height int
}

// GetScreenDimensions はスクリーン寸法を取得する
func (r *Resources) GetScreenDimensions() (width, height int) {
	return r.ScreenDimensions.Width, r.ScreenDimensions.Height
}

// SetScreenDimensions はスクリーン寸法を設定する
func (r *Resources) SetScreenDimensions(width, height int) {
	r.ScreenDimensions.Width = width
	r.ScreenDimensions.Height = height
}

// SetSpriteSheets はスプライトシートを設定し、解決キャッシュにも同じシートを渡す。
// 元画像と解決キャッシュがずれないよう、設定はこの1経路にまとめる。
func (r *Resources) SetSpriteSheets(sheets map[string]components.SpriteSheet) {
	r.SpriteSheets = sheets
	r.Sprites.SetSheets(sheets)
}

// InitializeResources は engine/resources.ResourceInitializer インターフェースを実装する
func (r *Resources) InitializeResources() error {
	*r = *InitGameResources()
	return nil
}

// InitGameResources はゲームリソースを初期化する
func InitGameResources() *Resources {
	return &Resources{
		SpriteSheets: map[string]components.SpriteSheet{},
		UIResources:  uiresource.UIResources{},
		Sprites:      NewSpriteStore(),
		// 全言語の訳を持つ不変マスタを常に持たせる。どのワールドでも res.I18N が非 nil になる。
		I18N:  i18n.NewCatalog(),
		Input: keybind.Input{Keyboard: input.EbitenKeyboard{}},
	}
}
