package theme

import "image/color"

// ========== ヘルパー ==========

// rgb はRGB値からcolor.RGBAを作成する
func rgb(v uint64) color.RGBA {
	return color.RGBA{
		R: uint8((v >> 16) & 0xFF),
		G: uint8((v >> 8) & 0xFF),
		B: uint8(v & 0xFF),
		A: 0xFF,
	}
}

// LerpColor は2色を t (0..1) で線形補間する。ゲージの塗りや気温表示の色を比率で連続に変えるのに使う。
func LerpColor(a, b color.RGBA, t float64) color.RGBA {
	lerp := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t) }
	return color.RGBA{lerp(a.R, b.R), lerp(a.G, b.G), lerp(a.B, b.B), 255}
}

// ========== テキスト色 ==========

var (
	// TextPrimary は見出し・タイトルに使う白色
	TextPrimary = Gray9
	// TextSecondary は補助テキストに使うグレー
	TextSecondary = Gray6
	// TextAccent はアクセントカラーとして使う緑色
	TextAccent = Green4
	// TextSelected は選択中の項目に使う明るい白
	TextSelected = Yellow5
	// TextDisabled は無効状態のテキスト色。非選択の行の TextSecondary より暗い灰色にして選べないことを示す
	TextDisabled = Gray4
)

// ========== カーソル色 ==========

var (
	// CursorShoot は射撃モードのカーソル色。赤色
	CursorShoot = Red3
	// CursorLook は調査モードのカーソル色。白色
	CursorLook = White
)

// ========== パネル色 ==========

var (
	// PanelBackground はパネルの背景色
	PanelBackground = WithAlpha(Slate1, 220)
	// PanelHighlight はパネル上辺のハイライト線
	PanelHighlight = WithAlpha(Slate3, 180)
	// PanelShadow はパネル下辺のシャドウ線
	PanelShadow = WithAlpha(Black, 200)
	// RowDivider はリスト項目の下に敷く薄い白の区切り線
	RowDivider = WithAlpha(White, 80)
	// Overlay はモーダル背景の半透明黒
	Overlay = WithAlpha(Black, 200)
	// ScreenBackground は画面クリア用の背景色
	ScreenBackground = Gray2
	// Transparent は完全透明色。背景を敷かない箇所に使う
	Transparent = color.NRGBA{}
)

// ========== UI要素色 ==========

var (
	// ListSelectedBg はリスト選択項目の背景色
	ListSelectedBg = Slate3
	// ListFocusedBg はリストフォーカス項目の背景色
	ListFocusedBg = Slate2
	// InputCaret はテキスト入力のカーソル色
	InputCaret = Amber3
)

// ========== メッセージウィンドウ色 ==========

var (
	// WindowBackground はメッセージウィンドウの背景色
	WindowBackground = WithAlpha(Slate1, 240)
	// WindowBorder はメッセージウィンドウの枠線色
	WindowBorder = Slate4
	// WindowActionBg はアクション領域の背景色
	WindowActionBg = Slate2
	// WindowActionText はアクション領域のテキスト色
	WindowActionText = Slate5
	// ChoiceSelectedBg は選択肢の選択中背景色
	ChoiceSelectedBg = color.NRGBA(WithAlpha(Slate3, 100))
)

// ========== HUD色 ==========

var (
	// HUDSlotSelectedBorder は選択中スロットの枠線色
	HUDSlotSelectedBorder = Yellow3
	// HUDSlotBorder は非選択スロットの枠線色
	HUDSlotBorder = Gray7
	// HUDBadgeBg はバッジの背景色
	HUDBadgeBg = Gray4
	// HUDGaugeBg はHPゲージの背景色
	HUDGaugeBg = Red1
	// HUDGaugeBorder はHPゲージの白い枠線色
	HUDGaugeBorder = WithAlpha(Gray8, 230)
	// HUDTempNeutral は体温ゲージの平熱の色。ここを基準に寒暖へ寄る
	HUDTempNeutral = Gray8
	// HUDTempCold は体温ゲージの冷えきった色
	HUDTempCold = Blue2
	// HUDHealthFull はHPが十分あるときのゲージの塗り色
	HUDHealthFull = Green3
	// HUDHealthHalf はHPが半分のときのゲージの塗り色。ここを境に緑と赤へ寄る
	HUDHealthHalf = Yellow3
	// HUDHealthEmpty はHPが尽きかけたときのゲージの塗り色
	HUDHealthEmpty = Red3
	// HUDFuelFull は燃料が十分あるときの燃料ゲージの塗り色。琥珀
	HUDFuelFull = Amber3
	// HUDFuelEmpty は燃料が尽きかけたときの燃料ゲージの塗り色。赤
	HUDFuelEmpty = Red3
	// SpecLabel は spec パネルのラベルと見出しの色
	SpecLabel = White
	// HUDTextOutline はテキストのアウトライン色
	HUDTextOutline = Black
	// HUDWeightDanger は重量超過時のテキスト色
	HUDWeightDanger = Red3
	// HUDWeightWarning は重量警告時のテキスト色
	HUDWeightWarning = Amber3
)

// ========== 気温と不調の色 ==========

var (
	// HUDAmbientNeutral は快適な気温の文字色
	HUDAmbientNeutral = White
	// HUDAmbientCool は涼しい気温の文字色
	HUDAmbientCool = Blue5
	// HUDAmbientCold は寒さが極まった気温の文字色。HUDAmbientCool からここへ寄る
	HUDAmbientCold = Blue2
	// HUDAmbientWarm は暖かい気温の文字色
	HUDAmbientWarm = Orange4
	// HUDAmbientHot は暑さが極まった気温の文字色。HUDAmbientWarm からここへ寄る
	HUDAmbientHot = Red3
	// HUDColdBadge は冷えのバッジの色
	HUDColdBadge = Blue3
	// HUDConditionBadge は不調のバッジの色
	HUDConditionBadge = Red2
)

// ========== 画面に浮かぶ文字の色 ==========

var (
	// SplashText は画面の中央に出す見出しの文字色
	SplashText = White
	// DamageMiss は攻撃が外れた時の文字色
	DamageMiss = Gray6
	// DamageHeal は回復量の文字色
	DamageHeal = Green3
	// DamageCondition は不調で削れた HP の文字色。攻撃のダメージと見分ける
	DamageCondition = Purple3
)

// ========== 地上の描画の色 ==========

var (
	// WallShadow は壁の足元に落とす影
	WallShadow = WithAlpha(Black, 80)
	// MoverShadow は動く物の足元に落とす影
	MoverShadow = WithAlpha(Black, 120)
	// DebugVisionCircle はデバッグ表示で視界の範囲を示す円の色
	DebugVisionCircle = Green3
	// DecorationMarker は地面に置く印の色
	DecorationMarker = Green3
	// DeployField は展開中のキューブの野営エリアを囲む壁の色
	DeployField = Blue4
	// Remembered は記憶のマスに掛けるセピアの色
	Remembered = Orange5
	// WeatherFlake は雪の粒の色
	WeatherFlake = White
	// WeatherFlakeShadow は雪の粒の右下に置く縁の色。灰色にすると灰に見えるので、冷たい青にする
	WeatherFlakeShadow = Blue5
	// WeatherStreak は雨の筋の色
	WeatherStreak = Slate5
	// WeatherVeil は吹雪の幕の色
	WeatherVeil = White
	// WeatherBolt は稲光の色
	WeatherBolt = White
)

// ========== メッセージの色 ==========

var (
	// MessageKeyword はメッセージで強調する語の文字色
	MessageKeyword = Red4
	// MessageKeywordBg はメッセージで強調する語の背景色
	MessageKeywordBg = WithAlpha(Red1, 180)
)

// ========== オーバーワールド俯瞰図色 ==========

var (
	// OverworldMapGlyphText はチャンクセルに重ねる種別記号の文字色
	OverworldMapGlyphText = Gray1
	// OverworldMapCubeMarker は移動拠点キューブのチャンク位置を示すマーカー色。blue_cube に寄せた水色。
	OverworldMapCubeMarker = Blue4
	// OverworldMapCubeOutline はキューブアイコンの縁取り色。地形を塗りつぶさず、アイコンだけに
	// 暗い縁を付けてどの地形色の上でも読めるようにする
	OverworldMapCubeOutline = Gray1
	// OverworldMapUnknownGlyph は色の割り当てが無い未知記号のフォールバック色
	OverworldMapUnknownGlyph = Gray4
	// OverworldMapRoad はチャンクを通る道の線分色。舗装路に寄せた明るい暖灰。暗緑の荒れ地の上でも
	// 集落の黄の上でも読めるようにする
	OverworldMapRoad = Tan4
	// OverworldMapMarkerFront は現在地マーカーの前方(針先)の色。向いている方向を示す。
	// 赤は羅針盤の北と誤読されるため暖色の金にする。マーカーの向きは北でなくプレイヤーの向き
	OverworldMapMarkerFront = Amber3
	// OverworldMapMarkerBack は現在地マーカーの後方(尾)の色。前方の金に対し明るいシルバーで前後を分ける
	OverworldMapMarkerBack = Gray8
)

// ========== ステータス色 ==========

var (
	// StatusSuccess は成功色
	StatusSuccess = Green2
	// StatusDanger は危険色
	StatusDanger = Red3
)

// ========== 属性色 ==========

var (
	// ElementFire は炎属性色
	ElementFire = Orange4
	// ElementThunder は雷属性色
	ElementThunder = Yellow3
	// ElementNone は無属性色
	ElementNone = Red4
	// ElementChill は冷気属性色
	ElementChill = Blue5
	// ElementPhoton は光子属性色
	ElementPhoton = Yellow5
)

// HealthGaugeColor は HP のように減ると悪くなるゲージの塗り色を返す。半分を境に緑から黄、黄から赤へ寄る
func HealthGaugeColor(ratio float64) color.RGBA {
	if ratio > 0.5 {
		return LerpColor(HUDHealthFull, HUDHealthHalf, (1.0-ratio)*2)
	}
	return LerpColor(HUDHealthEmpty, HUDHealthHalf, ratio*2)
}
