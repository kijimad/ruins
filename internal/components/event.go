package components

import (
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/mlange-42/ark/ecs"
)

// StatePayload はステート遷移リクエストのペイロード。
// 種別ごとに専用の型を持ち、DungeonState が型スイッチで処理する。
// 非公開メソッドで実装先をこのパッケージ内に限定する。
type StatePayload interface{ isStatePayload() }

// WarpDescend は下り階段による1つ下の階への移動
type WarpDescend struct{}

// WarpAscend は上り階段による1つ上の階への移動
type WarpAscend struct{}

// WarpDungeonEnter は遺跡入口からの遺跡進入
type WarpDungeonEnter struct {
	// DefinitionName は進入する遺跡の定義名
	DefinitionName string
	// PlannerID は生成に使う間取りの id。空なら遺跡定義のプールから選ぶ。
	// デバッグでプランナーを固定してフロアを試すときだけ指定する。
	// プランナー型そのものでなく名前で運ぶのは、mapplanner が components を import しており
	// 逆向きの依存を持てないため。名前から型への解決は states 側で行う
	PlannerID rawschema.LayoutId
}

// ShowDialog は会話メッセージの表示
type ShowDialog struct {
	MessageKey    string
	SpeakerEntity ecs.Entity
}

// OpenStorage は収納メニューを開く。収納を開ける経路は拾うメニューだけなので、受ける側は拾うメニューの上に開く。
// ほかの経路を足すときは戻る先を決め直す
type OpenStorage struct {
	StorageEntity ecs.Entity // 収納コンテナのエンティティ
}

// OpenCubeMenu は移動拠点キューブのメニューを開く。対象のキューブ Cube を運ぶ
type OpenCubeMenu struct {
	Cube ecs.Entity // メニューを開くキューブ
}

// DebugJumpToDistrict はデバッグで、プレイヤーの北で一番近い種類 DistrictID の区域の手前まで帯を進める
type DebugJumpToDistrict struct {
	DistrictID rawschema.DistrictId
}

// DebugRegenerateBand はデバッグで、帯の生成の調整値を Params に変えて今の帯を作り直す
type DebugRegenerateBand struct {
	Params GenParams
}

func (WarpDescend) isStatePayload()         {}
func (WarpAscend) isStatePayload()          {}
func (WarpDungeonEnter) isStatePayload()    {}
func (ShowDialog) isStatePayload()          {}
func (OpenStorage) isStatePayload()         {}
func (OpenCubeMenu) isStatePayload()        {}
func (Escape) isStatePayload()              {}
func (DebugJumpToDistrict) isStatePayload() {}
func (DebugRegenerateBand) isStatePayload() {}

// Escape は惑星を脱出してクリアの画面へ移る
type Escape struct{}

// StateChangeRequest はステート遷移リクエストを運ぶコンポーネント。
// Ark は具体型でコンポーネントを格納するため、Payload interface を包む薄いラッパーにする。
// 一時イベントで保存対象外（skipComponents）のため interface フィールドを持てる。
type StateChangeRequest struct {
	Payload StatePayload
}

// WarpDescendEvent は下り階段による移動リクエストを生成する
func WarpDescendEvent() StateChangeRequest { return StateChangeRequest{Payload: WarpDescend{}} }

// WarpAscendEvent は上り階段による移動リクエストを生成する
func WarpAscendEvent() StateChangeRequest { return StateChangeRequest{Payload: WarpAscend{}} }

// WarpDungeonEnterEvent は遺跡進入リクエストを生成する。プランナーは遺跡定義のプールから選ぶ
func WarpDungeonEnterEvent(definitionName string) StateChangeRequest {
	return StateChangeRequest{Payload: WarpDungeonEnter{DefinitionName: definitionName}}
}

// WarpDungeonEnterWithPlannerEvent はプランナーを固定した遺跡進入リクエストを生成する。
// デバッグでプランナー単位にフロアを生成して試すときに使う
func WarpDungeonEnterWithPlannerEvent(definitionName string, plannerID rawschema.LayoutId) StateChangeRequest {
	return StateChangeRequest{Payload: WarpDungeonEnter{DefinitionName: definitionName, PlannerID: plannerID}}
}

// EscapeEvent は脱出のリクエストを生成する
func EscapeEvent() StateChangeRequest { return StateChangeRequest{Payload: Escape{}} }

// ShowDialogEvent は会話メッセージ表示リクエストを生成する
func ShowDialogEvent(messageKey string, speaker ecs.Entity) StateChangeRequest {
	return StateChangeRequest{Payload: ShowDialog{MessageKey: messageKey, SpeakerEntity: speaker}}
}

// OpenStorageEvent は収納メニューを開くリクエストを生成する
func OpenStorageEvent(storage ecs.Entity) StateChangeRequest {
	return StateChangeRequest{Payload: OpenStorage{StorageEntity: storage}}
}

// OpenCubeMenuEvent は移動拠点キューブのメニューを開くリクエストを生成する
func OpenCubeMenuEvent(cube ecs.Entity) StateChangeRequest {
	return StateChangeRequest{Payload: OpenCubeMenu{Cube: cube}}
}

// DebugJumpToDistrictEvent は区域の手前まで帯を進めるデバッグのリクエストを生成する
func DebugJumpToDistrictEvent(districtID rawschema.DistrictId) StateChangeRequest {
	return StateChangeRequest{Payload: DebugJumpToDistrict{DistrictID: districtID}}
}

// DebugRegenerateBandEvent は帯の生成の調整値を変えて作り直すデバッグのリクエストを生成する
func DebugRegenerateBandEvent(params GenParams) StateChangeRequest {
	return StateChangeRequest{Payload: DebugRegenerateBand{Params: params}}
}
