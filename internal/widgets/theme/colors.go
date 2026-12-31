package theme

import (
	"image/color"

	"github.com/kijimaD/ruins/internal/colors"
)

// ========== テキスト色 ==========

var (
	// TextPrimary は見出し・タイトルに使う白色
	TextPrimary = colors.Gray9
	// TextSecondary は補助テキストに使うグレー
	TextSecondary = colors.Gray6
	// TextAccent はアクセントカラーとして使う緑色
	TextAccent = colors.Green4
	// TextSelected は選択中の項目に使う明るい白
	TextSelected = colors.Yellow5
	// TextDisabled は無効状態のテキスト色。非選択の行の TextSecondary より暗い灰色にして選べないことを示す
	TextDisabled = colors.Gray4
)

// ========== カーソル色 ==========

var (
	// CursorShoot は射撃モードのカーソル色。赤色
	CursorShoot = colors.Red3
	// CursorLook は調査モードのカーソル色。白色
	CursorLook = colors.White
)

// ========== パネル色 ==========

var (
	// PanelBackground はパネルの背景色
	PanelBackground = colors.WithAlpha(colors.Slate1, 220)
	// PanelHighlight はパネル上辺のハイライト線
	PanelHighlight = colors.WithAlpha(colors.Slate3, 180)
	// PanelShadow はパネル下辺のシャドウ線
	PanelShadow = colors.WithAlpha(colors.Black, 200)
	// RowDivider はリスト項目の下に敷く薄い白の区切り線
	RowDivider = colors.WithAlpha(colors.White, 80)
	// Overlay はモーダル背景の半透明黒
	Overlay = colors.WithAlpha(colors.Black, 200)
	// ScreenBackground は画面クリア用の背景色
	ScreenBackground = colors.Gray2
	// Transparent は完全透明色。背景を敷かない箇所に使う
	Transparent = color.NRGBA{}
)

// ========== UI要素色 ==========

var (
	// ListSelectedBg はリスト選択項目の背景色
	ListSelectedBg = colors.Slate3
	// ListFocusedBg はリストフォーカス項目の背景色
	ListFocusedBg = colors.Slate2
	// InputCaret はテキスト入力のカーソル色
	InputCaret = colors.Amber3
)

// ========== メッセージウィンドウ色 ==========

var (
	// WindowBackground はメッセージウィンドウの背景色
	WindowBackground = colors.WithAlpha(colors.Slate1, 240)
	// WindowBorder はメッセージウィンドウの枠線色
	WindowBorder = colors.Slate4
	// WindowActionBg はアクション領域の背景色
	WindowActionBg = colors.Slate2
	// WindowActionText はアクション領域のテキスト色
	WindowActionText = colors.Slate5
	// ChoiceSelectedBg は選択肢の選択中背景色
	ChoiceSelectedBg = color.NRGBA(colors.WithAlpha(colors.Slate3, 100))
)

// ========== HUD色 ==========

var (
	// HUDSlotSelectedBorder は選択中スロットの枠線色
	HUDSlotSelectedBorder = colors.Yellow3
	// HUDSlotBorder は非選択スロットの枠線色
	HUDSlotBorder = colors.Gray7
	// HUDBadgeBg はバッジの背景色
	HUDBadgeBg = colors.Gray4
	// HUDGaugeBg はHPゲージの背景色
	HUDGaugeBg = colors.Red1
	// HUDGaugeBorder はHPゲージの白い枠線色
	HUDGaugeBorder = colors.WithAlpha(colors.Gray8, 230)
	// HUDTempNeutral は体温ゲージの平熱の色。ここを基準に寒暖へ寄る
	HUDTempNeutral = colors.Gray8
	// HUDTempCold は体温ゲージの冷えきった色
	HUDTempCold = colors.Blue2
	// HUDHealthFull はHPが十分あるときのゲージの塗り色
	HUDHealthFull = colors.Green3
	// HUDHealthHalf はHPが半分のときのゲージの塗り色。ここを境に緑と赤へ寄る
	HUDHealthHalf = colors.Yellow3
	// HUDHealthEmpty はHPが尽きかけたときのゲージの塗り色
	HUDHealthEmpty = colors.Red3
	// HUDFuelFull は燃料が十分あるときの燃料ゲージの塗り色。琥珀
	HUDFuelFull = colors.Amber3
	// HUDFuelEmpty は燃料が尽きかけたときの燃料ゲージの塗り色。赤
	HUDFuelEmpty = colors.Red3
	// SpecLabel は spec パネルのラベルと見出しの色
	SpecLabel = colors.White
	// HUDTextOutline はテキストのアウトライン色
	HUDTextOutline = colors.Black
	// HUDWeightDanger は重量超過時のテキスト色
	HUDWeightDanger = colors.Red3
	// HUDWeightWarning は重量警告時のテキスト色
	HUDWeightWarning = colors.Amber3
)

// ========== 気温と不調の色 ==========

var (
	// HUDAmbientNeutral は快適な気温の文字色
	HUDAmbientNeutral = colors.White
	// HUDAmbientCool は涼しい気温の文字色
	HUDAmbientCool = colors.Blue5
	// HUDAmbientCold は寒さが極まった気温の文字色。HUDAmbientCool からここへ寄る
	HUDAmbientCold = colors.Blue2
	// HUDAmbientWarm は暖かい気温の文字色
	HUDAmbientWarm = colors.Orange4
	// HUDAmbientHot は暑さが極まった気温の文字色。HUDAmbientWarm からここへ寄る
	HUDAmbientHot = colors.Red3
	// HUDColdBadge は冷えのバッジの色
	HUDColdBadge = colors.Blue3
	// HUDConditionBadge は不調のバッジの色
	HUDConditionBadge = colors.Red2
)

// ========== デバッグ表示の色 ==========

var (
	// DebugVisionCircle はデバッグ表示で視界の範囲を示す円の色
	DebugVisionCircle = colors.Green3
)

// ========== オーバーワールド俯瞰図色 ==========

var (
	// OverworldMapGlyphText はチャンクセルに重ねる種別記号の文字色
	OverworldMapGlyphText = colors.Gray1
	// OverworldMapVehicleMarker は乗り物のチャンク位置を示すマーカー色。blue_cube に寄せた水色。
	OverworldMapVehicleMarker = colors.Blue4
	// OverworldMapVehicleOutline は乗り物アイコンの縁取り色。地形を塗りつぶさず、アイコンだけに
	// 暗い縁を付けてどの地形色の上でも読めるようにする
	OverworldMapVehicleOutline = colors.Gray1
	// OverworldMapUnknownGlyph は色の割り当てが無い未知記号のフォールバック色
	OverworldMapUnknownGlyph = colors.Gray4
	// OverworldMapRoad はチャンクを通る道の線分色。舗装路に寄せた明るい暖灰。暗緑の荒れ地の上でも
	// 集落の黄の上でも読めるようにする
	OverworldMapRoad = colors.Tan4
	// OverworldMapMarkerFront は現在地マーカーの前方(針先)の色。向いている方向を示す。
	// 赤は羅針盤の北と誤読されるため暖色の金にする。マーカーの向きは北でなくプレイヤーの向き
	OverworldMapMarkerFront = colors.Amber3
	// OverworldMapMarkerBack は現在地マーカーの後方(尾)の色。前方の金に対し明るいシルバーで前後を分ける
	OverworldMapMarkerBack = colors.Gray8
)

// ========== ステータス色 ==========

var (
	// StatusSuccess は成功色
	StatusSuccess = colors.Green2
	// StatusDanger は危険色
	StatusDanger = colors.Red3
)

// HealthGaugeColor は HP のように減ると悪くなるゲージの塗り色を返す。半分を境に緑から黄、黄から赤へ寄る
func HealthGaugeColor(ratio float64) color.RGBA {
	if ratio > 0.5 {
		return colors.LerpColor(HUDHealthFull, HUDHealthHalf, (1.0-ratio)*2)
	}
	return colors.LerpColor(HUDHealthEmpty, HUDHealthHalf, ratio*2)
}
