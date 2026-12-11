package components

import (
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/mlange-42/ark/ecs"
)

// ActivityState はアクティビティの実行状態を表す
type ActivityState int

const (
	// ActivityStateRunning はアクティビティが実行中であることを表す
	ActivityStateRunning ActivityState = iota
	// ActivityStatePaused はアクティビティが一時停止中であることを表す
	ActivityStatePaused
	// ActivityStateCompleted はアクティビティが完了したことを表す
	ActivityStateCompleted
	// ActivityStateCanceled はアクティビティがキャンセルされたことを表す
	ActivityStateCanceled
)

// String はActivityStateの文字列表現を返す
func (s ActivityState) String() string {
	switch s {
	case ActivityStateRunning:
		return "Running"
	case ActivityStatePaused:
		return "Paused"
	case ActivityStateCompleted:
		return "Completed"
	case ActivityStateCanceled:
		return "Canceled"
	default:
		return "Unknown"
	}
}

// BehaviorName はアクティビティの種類を表す列挙型
type BehaviorName string

// BehaviorName の定義
const (
	BehaviorMove BehaviorName = "Move"
	// BehaviorDrive は運転しているキューブを1歩動かす
	BehaviorDrive     BehaviorName = "Drive"
	BehaviorMelee     BehaviorName = "Melee"
	BehaviorRest      BehaviorName = "Rest"
	BehaviorWait      BehaviorName = "Wait"
	BehaviorPickup    BehaviorName = "Pickup"
	BehaviorDrop      BehaviorName = "Drop"
	BehaviorUseItem   BehaviorName = "UseItem"
	BehaviorEatItem   BehaviorName = "EatItem"
	BehaviorTalk      BehaviorName = "Talk"
	BehaviorOpenDoor  BehaviorName = "OpenDoor"
	BehaviorCloseDoor BehaviorName = "CloseDoor"
	BehaviorPortal    BehaviorName = "Portal"
	BehaviorStorage   BehaviorName = "Storage"
	BehaviorRead      BehaviorName = "Read"
	BehaviorShoot     BehaviorName = "Shoot"
	BehaviorThrow     BehaviorName = "Throw"
	BehaviorReload    BehaviorName = "Reload"
	// BehaviorIgnite は火種で隣接の燃焼物に火をつけて焚き火を熾す。ExecuteInteraction が直接処理する
	BehaviorIgnite BehaviorName = "Ignite"
	// BehaviorFeedFuel は隣接の火へ燃料をくべる給油メニューを開く。ExecuteInteraction が直接処理する
	BehaviorFeedFuel BehaviorName = "FeedFuel"
	// BehaviorSleep は疲労が抜けるまで眠り続ける。外因で中断される
	BehaviorSleep BehaviorName = "Sleep"
	// BehaviorDisassemble は所持品のアイテムを材質の素材に戻す
	BehaviorDisassemble BehaviorName = "Disassemble"
	// BehaviorSearch はまだ探していない収納を探し、終えると収納を開く
	BehaviorSearch BehaviorName = "Search"
	// BehaviorToggle は持っている物のスイッチを点け消しする
	BehaviorToggle BehaviorName = "Toggle"
)

// Activity は実行中のアクティビティを保持するコンポーネント
// 1エンティティにつき最大1つのアクティビティを持つ
type Activity struct {
	BehaviorName BehaviorName   // アクティビティの種類
	State        ActivityState  // 実行状態
	Progress     IntPool        // Max=完了に必要な総量、Current=注ぎ込んだ総量。Current>=Max で完了。初回ステップで満ちれば即時アクションになる
	Params       ActivityParams // 各アクティビティ固有のパラメータ。無いアクションは nil
	CancelReason i18n.Msgid     // キャンセル理由
}

// ActivityParams は各アクティビティ固有のパラメータを表すマーカーインターフェース。
// Activity は serde の skip 対象なので、interface を保持しても保存互換に影響しない。
// VisualEffect と同じく、依存の無いデータだけを components 層の interface として持つ。
// 実行ロジックを持つ Behavior は w.World に依存するため activity 層に置く。
//
// 型の分け方: 対象が1エンティティでも意味が behavior ごとに違うものは共有せず専用型に分ける。
// 攻撃対象と会話相手は同じ ecs.Entity だが意味が違うので MeleeParams などに分ける。
// 一方 PlaceParams のように共有ヘルパを介して同じ形を使い回すものは共有型のままにする。
type ActivityParams interface {
	isActivityParams()
}

// MoveParams は移動アクションのパラメータ。
type MoveParams struct {
	Destination GridElement // 移動先タイル
}

func (*MoveParams) isActivityParams() {}

// MeleeParams は近接攻撃のパラメータ。
type MeleeParams struct {
	Target ecs.Entity // 攻撃対象のエンティティ
}

func (*MeleeParams) isActivityParams() {}

// TalkParams は会話のパラメータ。
type TalkParams struct {
	Target ecs.Entity // 会話相手のエンティティ
}

func (*TalkParams) isActivityParams() {}

// OpenDoorParams は扉を開くアクションのパラメータ。
type OpenDoorParams struct {
	Target ecs.Entity // 開く扉のエンティティ
}

func (*OpenDoorParams) isActivityParams() {}

// CloseDoorParams は扉を閉じるアクションのパラメータ。
type CloseDoorParams struct {
	Target ecs.Entity // 閉じる扉のエンティティ
}

func (*CloseDoorParams) isActivityParams() {}

// DriveParams はキューブを運転する1歩のパラメータ。
type DriveParams struct {
	Cube ecs.Entity                // 運転しているキューブ
	Dir  consts.Coord[consts.Tile] // 動かす向き。Turn なら向き直る先の向き
	Turn bool                      // 動かずに、運転席を中心に Dir の向きへ90度向き直る
}

func (*DriveParams) isActivityParams() {}

// ShootParams は射撃のパラメータ。
type ShootParams struct {
	Target ecs.Entity // 射撃対象のエンティティ
}

func (*ShootParams) isActivityParams() {}

// ThrowParams は投げるのパラメータ
type ThrowParams struct {
	Item   ecs.Entity // 投げる物。バックパックのスタックの代表
	Target ecs.Entity // 狙う敵
}

func (*ThrowParams) isActivityParams() {}

// ConsumeParams は物を食べる・使う行動のパラメータ。点け消しも持ち物の「使う」から入るので、同じ形で物を指す。
type ConsumeParams struct {
	Target ecs.Entity // 使用するアイテムのエンティティ
}

func (*ConsumeParams) isActivityParams() {}

// ReadParams は読書のパラメータ。
type ReadParams struct {
	Target ecs.Entity // 読む本のエンティティ
}

func (*ReadParams) isActivityParams() {}

// DisassembleParams はアイテムの分解のパラメータ。
type DisassembleParams struct {
	Target ecs.Entity // 分解するアイテムのエンティティ
}

func (*DisassembleParams) isActivityParams() {}

// SearchParams は収納を探すアクティビティのパラメータ。
type SearchParams struct {
	Target ecs.Entity // 探す収納のエンティティ
}

func (*SearchParams) isActivityParams() {}

// PlaceParams は対象と操作先を取るアクションのパラメータ。ドロップが使う。
type PlaceParams struct {
	Target      ecs.Entity  // 操作対象のエンティティ。束の代表
	Destination GridElement // 操作先タイル
	Count       int         // 束から動かす個数
}

func (*PlaceParams) isActivityParams() {}

// PickupParams は拾得アクションのパラメータ。拾う対象は呼び出し側が確定して渡す。
// 単一のアイテムでも足元一掃でも、拾うエンティティの並びを Targets として同じ形で持つ。
// タイル上の何を拾うかという決定は behavior でなく構築側にあり、標識に頼らない。
type PickupParams struct {
	Targets []ecs.Entity // 拾うエンティティ。空なら検証で弾く
}

func (*PickupParams) isActivityParams() {}

// LastActivity は直近のアクティビティ実行結果を保持するコンポーネント
type LastActivity struct {
	BehaviorName BehaviorName  // 実行されたアクティビティ名
	State        ActivityState // アクティビティの終了状態
	Success      bool          // 成功/失敗
	Message      string        // 結果メッセージ
}
