package menuloop

import (
	"image"

	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
)

// Layer はメニュー本体に重ねる小さな画面の共通契約。詳細モーダルやアクションの一覧が満たす。W はワールドの型で、menuloop は中身を知らずに渡す。
// Active なら入力を専有し、閉じるまで下位の overlay とメニュー本体の操作を止める。
// Screen は登録順を優先順位として、Active な最上位の表で入力を読んで操作を渡し、Active なものを重ねて描く。
// ? のキー一覧ヘルプは Screen が受け取り、その overlay の表から組む。
// 描画の手段は overlay ごとに WindowRenderer か ScreenRenderer のどちらかで表す。
type Layer[W any] interface {
	// Active は overlay を表示中かを返す
	Active() bool
	// KeyBindings は表示中に読む束縛表を返す。MustMerge 済みで、? のヘルプもこの表から組む
	KeyBindings() []keybind.Binding
	// HandleAction は表示中に読んだ操作を処理する。Screen は毎フレーム再構築するので dirty は返さない
	HandleAction(world W, action inputmapper.ActionID) error
}

// ScreenRenderer は自身を uicore のツリーとして描く overlay。Screen は本体を描いたあと、
// このツリーを画面の上へ重ねて描く。ツリーは rect に配置済みで返す。表示するものが無ければ nil を返す。
type ScreenRenderer[W any] interface {
	RenderOverlay(world W, rect image.Rectangle) uicore.Drawable
}
