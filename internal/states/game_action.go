package states

import "github.com/kijimaD/ruins/internal/inputmapper"

// 移動系アクション。移動は4方向のみ
const (
	ActionMoveNorth inputmapper.ActionID = "move_north"
	ActionMoveSouth inputmapper.ActionID = "move_south"
	ActionMoveEast  inputmapper.ActionID = "move_east"
	ActionMoveWest  inputmapper.ActionID = "move_west"
	ActionWait      inputmapper.ActionID = "wait"
)

// 画面を開くアクション
const (
	ActionOpenInventory       inputmapper.ActionID = "open_inventory"
	ActionOpenEquipment       inputmapper.ActionID = "open_equipment"
	ActionOpenCraft           inputmapper.ActionID = "open_craft"
	ActionOpenShop            inputmapper.ActionID = "open_shop"
	ActionOpenDungeonMenu     inputmapper.ActionID = "open_dungeon_menu"
	ActionOpenDebugMenu       inputmapper.ActionID = "open_debug_menu"
	ActionOpenInteractionMenu inputmapper.ActionID = "open_interaction_menu"
	ActionOpenFieldInfo       inputmapper.ActionID = "open_field_info"
	ActionOpenOverworldMap    inputmapper.ActionID = "open_overworld_map"
	// ActionReloadRaws はデバッグで raw.toml を読み直して帯を作り直す
	ActionReloadRaws inputmapper.ActionID = "reload_raws"
)

// アイテム系アクション
const (
	// ActionPickup は近くの品物を拾う。品物が1つならすぐ束を丸ごと拾い、複数なら拾うメニューを開く
	ActionPickup inputmapper.ActionID = "pickup"
	// ActionPickupMenu は近くの品物を並べた拾うメニューを開く。行ごとに Enter で丸ごと、Shift+Enter で数を選んで拾う
	ActionPickupMenu inputmapper.ActionID = "pickup_menu"
	ActionDrop       inputmapper.ActionID = "drop"
	ActionUseItem    inputmapper.ActionID = "use_item"
	ActionEquip      inputmapper.ActionID = "equip"
	ActionUnequip    inputmapper.ActionID = "unequip"
)

// 動詞タブ画面を対応タブで開くアクション。ダンジョン・各メニューから直達する
const (
	ActionVerbExamine     inputmapper.ActionID = "verb_examine"     // 調べる
	ActionVerbPlace       inputmapper.ActionID = "verb_place"       // 置く
	ActionVerbConsume     inputmapper.ActionID = "verb_consume"     // 食べる。飲み物も含む
	ActionVerbRead        inputmapper.ActionID = "verb_read"        // 読む
	ActionVerbUse         inputmapper.ActionID = "verb_use"         // 使う
	ActionVerbDisassemble inputmapper.ActionID = "verb_disassemble" // 分解する
	ActionVerbThrow       inputmapper.ActionID = "verb_throw"       // 投げる
	ActionVerbWeld        inputmapper.ActionID = "verb_weld"        // 溶接する
)

// ActionOpenItemDetail は動詞タブ画面で選択中アイテムの詳細モーダルを開く
const ActionOpenItemDetail inputmapper.ActionID = "open_item_detail"

// 世界との相互作用アクション
const (
	ActionInteract inputmapper.ActionID = "interact" // 汎用的な相互作用。ワープやアイテム拾得など
)

// 生理系アクション
const (
	ActionSleep inputmapper.ActionID = "sleep"
)

// 戦闘系アクション
const (
	ActionAttack          inputmapper.ActionID = "attack"
	ActionShoot           inputmapper.ActionID = "shoot"
	ActionReload          inputmapper.ActionID = "reload"
	ActionSwitchHandSlot1 inputmapper.ActionID = "switch_hand_slot_1"
	ActionSwitchHandSlot2 inputmapper.ActionID = "switch_hand_slot_2"
	ActionSwitchHandSlot3 inputmapper.ActionID = "switch_hand_slot_3"
	ActionSwitchHandSlot4 inputmapper.ActionID = "switch_hand_slot_4"
	ActionSwitchHandSlot5 inputmapper.ActionID = "switch_hand_slot_5"
)
