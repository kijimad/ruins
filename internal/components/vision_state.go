package components

import "github.com/kijimaD/ruins/internal/consts"

// VisionState は視界計算の一時状態を保持するシングルトン。
// 毎フレーム・視界更新のたびに再構築されるので serde 対象外にする。
type VisionState struct {
	// VisibleTiles は現在フレームで実際に見えているタイル。struct キーのため serde 不可
	VisibleTiles map[GridElement]bool
	// LightSourceCache は視界内タイルの光源情報。視界更新のたびに再構築される
	LightSourceCache map[GridElement]LightInfo
	// inputs は前に視界を計算したときの入力
	inputs VisionInputs
	// computed は一度でも視界を計算したか。ロードと新しいゲームでは VisionState ごと作り直すので、最初のフレームで必ず計算する
	computed bool
}

// VisionInputs は視界を決める入力。前に計算したときと同じなら計算し直さない。
// タイルの見通しは含めない。タイルが変わるときは Stage か Player か Turn が同時に変わるか、変えた側が Invalidate を呼ぶ
type VisionInputs struct {
	Stage        StageKey
	Player       GridElement
	Turn         consts.Turn
	Ambient      float64
	AmbientColor [3]float64
	Radius       consts.Tile
	// Lights は点いた灯りの位置と光を畳んだ値
	Lights uint64
	// Opaque はタイル以外の見通せない物の位置を畳んだ値
	Opaque uint64
}

// NewVisionState は初期化された VisionState を返す
func NewVisionState() *VisionState {
	return &VisionState{
		VisibleTiles:     make(map[GridElement]bool),
		LightSourceCache: make(map[GridElement]LightInfo),
	}
}

// Invalidate は入力が同じでも次に視界を計算し直させる
func (vs *VisionState) Invalidate() {
	vs.computed = false
}

// ChangeInputs は入力を in に置き換え、前に計算したときから変わったかを返す。変わったときだけ視界を計算し直す
func (vs *VisionState) ChangeInputs(in VisionInputs) bool {
	if vs.computed && vs.inputs == in {
		return false
	}
	vs.inputs = in
	vs.computed = true
	return true
}
