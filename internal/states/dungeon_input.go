package states

import (
	"fmt"

	"github.com/kijimaD/ruins/internal/i18n"
	gs "github.com/kijimaD/ruins/internal/systems"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	mapplanner "github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/messagedata"
	"github.com/kijimaD/ruins/internal/raw"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// 入力・アクション・イベント処理を dungeon.go から分離する。DungeonState のメソッドはこのファイルにも置く。

// dungeonBindings はダンジョン操作の束縛表。モーダル開閉・動詞直達・移動・視点回転・待機・武器切替。
// 全行の条件は互いに素で行順に意味は無い
var dungeonBindings = []keybind.Binding{
	// モーダル開閉
	{Key: ebiten.KeyM, Action: inputmapper.ActionOpenDungeonMenu, Label: "Menu"},
	{Key: ebiten.KeySpace, Action: inputmapper.ActionOpenInteractionMenu, Label: "Interact"},
	// 視界情報表示。調べる X すなわち Shift+x へ X を譲り、フィールド情報は L に置く
	{Key: ebiten.KeyL, Action: inputmapper.ActionOpenFieldInfo, Label: "Field info"},
	{Key: ebiten.KeyN, Action: inputmapper.ActionOpenOverworldMap, Label: "Map"},
	{Key: ebiten.KeyF, Action: inputmapper.ActionShoot, Label: "Shoot"},
	{Key: ebiten.KeyS, Action: inputmapper.ActionAttack, Label: "Attack"},
	{Key: ebiten.KeyG, Shift: keybind.ShiftForbidden, Action: inputmapper.ActionPickup, Label: "Pick up"},
	// 品物が1つでも拾うメニューを開く。束から数を選ぶときはメニューで Shift+Enter を押す
	{Key: ebiten.KeyG, Shift: keybind.ShiftRequired, Action: inputmapper.ActionPickupMenu, Label: "Pickup menu"},
	// 動詞タブ画面への直達。調べる X は Shift+x で区別する
	{Key: ebiten.KeyX, Shift: keybind.ShiftRequired, Action: inputmapper.ActionVerbExamine, Label: "Inspect"},
	{Key: ebiten.KeyD, Shift: keybind.ShiftForbidden, Action: inputmapper.ActionVerbPlace, Label: "Drop"},
	{Key: ebiten.KeyD, Shift: keybind.ShiftRequired, Action: inputmapper.ActionVerbDisassemble, Label: "Disassemble"},
	{Key: ebiten.KeyE, Action: inputmapper.ActionVerbConsume, Label: "Eat"},
	{Key: ebiten.KeyR, Action: inputmapper.ActionVerbRead, Label: "Read"},
	{Key: ebiten.KeyT, Shift: keybind.ShiftForbidden, Action: inputmapper.ActionVerbUse, Label: "Use"},
	{Key: ebiten.KeyT, Shift: keybind.ShiftRequired, Action: inputmapper.ActionVerbThrow, Label: "Throw"},
	{Key: ebiten.KeyB, Action: inputmapper.ActionSleep, Label: "Sleep"},
	// 移動。WASD は動詞へ空けるため矢印キーのみを使う。斜めへは視点を回してから直進する
	{Key: ebiten.KeyUp, Press: keybind.PressRepeat, Action: inputmapper.ActionMoveNorth, Label: "Move"},
	{Key: ebiten.KeyDown, Press: keybind.PressRepeat, Action: inputmapper.ActionMoveSouth, Label: "Move"},
	{Key: ebiten.KeyLeft, Press: keybind.PressRepeat, Action: inputmapper.ActionMoveWest, Label: "Move"},
	{Key: ebiten.KeyRight, Press: keybind.PressRepeat, Action: inputmapper.ActionMoveEast, Label: "Move"},
	// 視点回転。左の Z を反時計回り、右の C を時計回りにしてキーの左右と回る向きをそろえる。
	// JIS でズレる記号は避ける
	{Key: ebiten.KeyZ, Action: inputmapper.ActionRotateLeft, Label: "Rotate"},
	{Key: ebiten.KeyC, Action: inputmapper.ActionRotateRight, Label: "Rotate"},
	// 待機・足元の相互作用
	{Key: ebiten.KeyPeriod, Press: keybind.PressRepeat, Action: inputmapper.ActionWait, Label: "Wait"},
	{Key: ebiten.KeyEnter, Action: inputmapper.ActionInteract, Label: "Use here"},
	// 手持ち欄の切り替え。同じラベルの連続行なのでヒントでは 12345 と連結される
	{Key: ebiten.Key1, Action: inputmapper.ActionSwitchHandSlot1, Label: "Hand slot"},
	{Key: ebiten.Key2, Action: inputmapper.ActionSwitchHandSlot2, Label: "Hand slot"},
	{Key: ebiten.Key3, Action: inputmapper.ActionSwitchHandSlot3, Label: "Hand slot"},
	{Key: ebiten.Key4, Action: inputmapper.ActionSwitchHandSlot4, Label: "Hand slot"},
	{Key: ebiten.Key5, Action: inputmapper.ActionSwitchHandSlot5, Label: "Hand slot"},
	// キー一覧ヘルプ
	{Key: ebiten.KeySlash, Shift: keybind.ShiftRequired, Action: inputmapper.ActionOpenKeyHelp, Label: "Help"},
}

// dungeonDebugBindings はデバッグ設定のときだけ有効なキー。本番の表とは分けて合成する。
// Slash はキー一覧ヘルプの Shift+Slash とキーを共有するので Shift 無しに限定する。
// 条件が重なれば MustMerge が構築時に拒否する
var dungeonDebugBindings = []keybind.Binding{
	{Key: ebiten.KeySlash, Shift: keybind.ShiftForbidden, Action: inputmapper.ActionOpenDebugMenu},
}

// dungeonTable と dungeonDebugTable は合成済みの束縛表。デバッグ設定で使う表ごと分け、
// 実行時に表を重ねる階層を持たない。デバッグ行との重なりも構築時に検証される
var (
	dungeonTable      = keybind.MustMerge(dungeonBindings)
	dungeonDebugTable = keybind.MustMerge(dungeonDebugBindings, dungeonBindings)
)

// readAction は1フレームのダンジョン操作を Action として読む。供給源があればそこから読み、
// 再生ドライバがメニューと同じ注入点でダンジョンも駆動できる
func (st *DungeonState) readAction(world w.World) (inputmapper.ActionID, bool) {
	if world.Resources.Config.Debug {
		return keybind.ReadInput(world, dungeonDebugTable)
	}
	return keybind.ReadInput(world, dungeonTable)
}

// moveDir は移動方向を3Dカメラの向きへ回して合わせる。
func (st *DungeonState) moveDir(world w.World, base gc.Direction) gc.Direction {
	return st.three.moveDir(world, base)
}

// DoAction はActionを実行する
//
//nolint:gocyclo // 多くのアクションを処理するためswitch文が大きくなる
func (st *DungeonState) DoAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	// UI系アクションは常に実行可能
	switch action {
	case inputmapper.ActionOpenDungeonMenu, inputmapper.ActionOpenDebugMenu, inputmapper.ActionOpenInventory, inputmapper.ActionOpenInteractionMenu, inputmapper.ActionOpenFieldInfo, inputmapper.ActionOpenOverworldMap, inputmapper.ActionOpenKeyHelp, inputmapper.ActionShoot,
		inputmapper.ActionVerbExamine, inputmapper.ActionVerbPlace, inputmapper.ActionVerbConsume, inputmapper.ActionVerbRead, inputmapper.ActionVerbUse, inputmapper.ActionVerbDisassemble, inputmapper.ActionVerbThrow,
		inputmapper.ActionRotateLeft, inputmapper.ActionRotateRight:
		// UI系と視点操作はターンを消費しないのでターンチェック不要
	default:
		// ゲーム内アクション（移動、攻撃など）はターンチェックが必要
		if !query.CanPlayerAct(world) {
			return es.Transition[w.World]{Type: es.TransNone}, nil
		}
		// プレイヤーが継続アクション中は新しいアクションを受け付けない
		if playerEntity, err := query.GetPlayerEntity(world); err == nil && query.HasActivity(world, playerEntity) {
			return es.Transition[w.World]{Type: es.TransNone}, nil
		}
	}

	switch action {
	// UI系アクション（ステート遷移）
	case inputmapper.ActionOpenDungeonMenu:
		return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{NewDungeonMenuState}}, nil
	case inputmapper.ActionOpenDebugMenu:
		return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{NewDebugMenuState}}, nil
	case inputmapper.ActionOpenInventory:
		// 所持品は動詞タブ画面の調べるタブで一覧する
		return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{NewItemActionState(verbExamine)}}, nil
	case inputmapper.ActionOpenInteractionMenu:
		return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{
			func() (es.State[w.World], error) { return NewInteractionMenuState(world) },
		}}, nil
	case inputmapper.ActionOpenFieldInfo:
		return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{
			func() (es.State[w.World], error) { return &LookAroundState{}, nil },
		}}, nil
	case inputmapper.ActionOpenKeyHelp:
		// ダンジョン文脈のキー一覧を開く。表示は束縛表から導出する
		return es.Transition[w.World]{Type: es.TransPush,
			NewStateFuncs: []es.StateFactory[w.World]{menuloop.NewKeyHelpState(dungeonTable)}}, nil
	case inputmapper.ActionOpenOverworldMap:
		// 地図は今まさにオーバーワールドにいるときだけ開く。ダンジョンやキューブ内部では
		// 帯が現ステージにないので無視する。State 属性の isSeamless でなく現ステージで判定する
		if !query.IsOnOverworld(world) {
			return es.Transition[w.World]{Type: es.TransNone}, nil
		}
		return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{
			func() (es.State[w.World], error) { return &OverworldMapState{}, nil },
		}}, nil
	case inputmapper.ActionShoot:
		return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{
			func() (es.State[w.World], error) { return NewTargetingState(ShootMode{}), nil },
		}}, nil
	case inputmapper.ActionAttack:
		return startDirectionAction(world, attackAction(world))
	case inputmapper.ActionPickup:
		return startPickup(world)
	case inputmapper.ActionPickupMenu:
		return startPickupMenu(world)
	case inputmapper.ActionSleep:
		return st.handleSleep(world)
	case inputmapper.ActionVerbExamine, inputmapper.ActionVerbPlace, inputmapper.ActionVerbConsume, inputmapper.ActionVerbRead, inputmapper.ActionVerbUse, inputmapper.ActionVerbDisassemble, inputmapper.ActionVerbThrow:
		verb, ok := verbByAction(action)
		if !ok {
			return es.Transition[w.World]{Type: es.TransNone}, nil
		}
		return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{NewItemActionState(verb)}}, nil

	// 移動系アクション
	case inputmapper.ActionMoveNorth:
		if err := activity.ExecuteMoveAction(world, st.moveDir(world, gc.DirectionUp)); err != nil {
			return es.Transition[w.World]{Type: es.TransNone}, err
		}
		return es.Transition[w.World]{Type: es.TransNone}, nil
	case inputmapper.ActionMoveSouth:
		if err := activity.ExecuteMoveAction(world, st.moveDir(world, gc.DirectionDown)); err != nil {
			return es.Transition[w.World]{Type: es.TransNone}, err
		}
		return es.Transition[w.World]{Type: es.TransNone}, nil
	case inputmapper.ActionMoveEast:
		if err := activity.ExecuteMoveAction(world, st.moveDir(world, gc.DirectionRight)); err != nil {
			return es.Transition[w.World]{Type: es.TransNone}, err
		}
		return es.Transition[w.World]{Type: es.TransNone}, nil
	case inputmapper.ActionMoveWest:
		if err := activity.ExecuteMoveAction(world, st.moveDir(world, gc.DirectionLeft)); err != nil {
			return es.Transition[w.World]{Type: es.TransNone}, err
		}
		return es.Transition[w.World]{Type: es.TransNone}, nil
	// 視点回転。回してから直進すると斜めの world 方向へ動ける
	case inputmapper.ActionRotateLeft:
		st.three.rotate(world, 1)
		return es.Transition[w.World]{Type: es.TransNone}, nil
	case inputmapper.ActionRotateRight:
		st.three.rotate(world, -1)
		return es.Transition[w.World]{Type: es.TransNone}, nil
	case inputmapper.ActionWait:
		if err := activity.ExecuteWaitAction(world); err != nil {
			return es.Transition[w.World]{Type: es.TransNone}, err
		}
		return es.Transition[w.World]{Type: es.TransNone}, nil

	// 相互作用系アクション
	case inputmapper.ActionInteract:
		actions := GetSameTileManualActions(world)
		switch len(actions) {
		case 0:
			// 何もしない
		case 1:
			playerEntity, err := query.GetPlayerEntity(world)
			if err != nil {
				return es.Transition[w.World]{Type: es.TransNone}, err
			}
			if _, err := activity.ExecuteInteraction(playerEntity, actions[0].Target, actions[0].Interaction, world); err != nil {
				return es.Transition[w.World]{Type: es.TransNone}, err
			}
		default:
			return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{
				func() (es.State[w.World], error) { return NewChoiceMenu(sameTileActionChoices), nil },
			}}, nil
		}
		return es.Transition[w.World]{Type: es.TransNone}, nil

	// 手持ち欄の切り替え系アクション
	case inputmapper.ActionSwitchHandSlot1:
		st.switchHandSlot(world, gc.SlotHand1)
		return es.Transition[w.World]{Type: es.TransNone}, nil
	case inputmapper.ActionSwitchHandSlot2:
		st.switchHandSlot(world, gc.SlotHand2)
		return es.Transition[w.World]{Type: es.TransNone}, nil
	case inputmapper.ActionSwitchHandSlot3:
		st.switchHandSlot(world, gc.SlotHand3)
		return es.Transition[w.World]{Type: es.TransNone}, nil
	case inputmapper.ActionSwitchHandSlot4:
		st.switchHandSlot(world, gc.SlotHand4)
		return es.Transition[w.World]{Type: es.TransNone}, nil
	case inputmapper.ActionSwitchHandSlot5:
		st.switchHandSlot(world, gc.SlotHand5)
		return es.Transition[w.World]{Type: es.TransNone}, nil

	default:
		return es.Transition[w.World]{}, fmt.Errorf("unknown action: %s", action)
	}
}

// ================

// handleStateChangeRequest はステート遷移リクエストを消費し、対応する遷移を返す
func (st *DungeonState) handleStateChangeRequest(world w.World) (es.Transition[w.World], error) {
	req := lifecycle.ConsumeStateChange(world)
	if req == nil {
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}

	switch p := req.Payload.(type) {
	case gc.ShowDialog:
		// SpeakerEntityからNameを取得
		if !world.Components.Name.Has(p.SpeakerEntity) {
			return es.Transition[w.World]{}, fmt.Errorf("speaker entity does not have Name component")
		}
		speakerName := query.GetEntityName(p.SpeakerEntity, world)

		if hasStock(world, p.SpeakerEntity) {
			merchant := p.SpeakerEntity
			return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{
				func() (es.State[w.World], error) { return NewMerchantDialogState(speakerName, merchant, p.MessageKey) },
			}}, nil
		}
		dialogMessage := messagedata.GetDialogue(world, p.MessageKey, speakerName)
		return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{
			func() (es.State[w.World], error) { return NewMessageState(dialogMessage) },
		}}, nil
	case gc.WarpDescend:
		// 共存方式の下り。同一 State 内で swapTo する。現階は退避され再訪で復元できる
		if err := st.descend(world); err != nil {
			return es.Transition[w.World]{}, err
		}
		return st.completeSwap(world)
	case gc.WarpAscend:
		// 上り階段に結線があればそこへ移動する。浅い階でも遺跡→地上でも同一機構。
		// 全ダンジョンはオーバーワールド入口から入り、生成時に戻り先が結線される。よって
		// handled=false は結線焼き込みの取りこぼし＝バグであり、黙って握り潰さず error で落とす
		handled, err := st.ascend(world)
		if err != nil {
			return es.Transition[w.World]{}, err
		}
		if !handled {
			return es.Transition[w.World]{}, fmt.Errorf("top floor up stairs has no return link")
		}
		return st.completeSwap(world)
	case gc.WarpDungeonEnter:
		// オーバーワールドから遺跡へ入る。同一 State 内 swapTo で帯を退避し遺跡へ切り替える。
		// プランナー名の指定があれば固定して生成する。デバッグのプランナー単位進入で使う
		if p.PlannerName != "" {
			builderType, ok := mapplanner.PlannerTypeByName(world.Resources.RawMaster, p.PlannerName)
			if !ok {
				return es.Transition[w.World]{}, fmt.Errorf("unknown planner name: %s", p.PlannerName)
			}
			// デバッグはプランナーを変えて見た目を試す用途なので、選ぶたびに作り直す
			if err := st.enterDebugPlannerFloor(world, p.DefinitionName, builderType); err != nil {
				return es.Transition[w.World]{}, err
			}
			return st.completeSwap(world)
		}
		if err := st.enterDungeon(world, p.DefinitionName); err != nil {
			return es.Transition[w.World]{}, err
		}
		return st.completeSwap(world)
	case gc.OpenStorage:
		// 収納を開ける経路は拾うメニューだけなので、その上に重ねて閉じると一覧へ戻す
		return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{
			func() (es.State[w.World], error) { return NewChoiceMenu(pickupChoices), nil },
			func() (es.State[w.World], error) { return NewStorageMenuState(p.StorageEntity) },
		}}, nil
	case gc.OpenFeedFuel:
		// 火への給油メニューを開く
		return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{
			func() (es.State[w.World], error) { return NewFeedFuelMenuState(FireFuelSink(p.FireEntity)) },
		}}, nil
	case gc.DebugJumpToDistrict:
		if st.driver == nil || !query.IsOnOverworld(world) {
			return es.Transition[w.World]{}, fmt.Errorf("jumping to a district requires the overworld")
		}
		if err := st.driver.JumpToDistrict(world, p.DistrictID); err != nil {
			return es.Transition[w.World]{}, err
		}
		// 帯を進めるとプレイヤーが動くので、カメラを合わせ直す
		if err := (&gs.CameraSystem{}).Update(world); err != nil {
			return es.Transition[w.World]{}, err
		}
		return es.Transition[w.World]{Type: es.TransNone}, nil
	case gc.Escape:
		return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{NewRunClearState}}, nil
	case gc.OpenCubeMenu:
		// 移動拠点キューブのメニューを開く
		return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{
			func() (es.State[w.World], error) { return NewCubeMenuState(p.Cube) },
		}}, nil
	default:
		// この switch で扱わない種別。未実装の scaffold もここに落ちる
		return es.Transition[w.World]{}, fmt.Errorf("unhandled StateChangeRequest: %T", req.Payload)
	}
}

// switchHandSlot は選ぶ手持ち欄を slot に切り替え、その欄の物をログに出す
func (st *DungeonState) switchHandSlot(world w.World, slot gc.EquipmentSlotNumber) {
	query.GetHandSelection(world).Slot = slot

	query.Player(world, func(playerEntity ecs.Entity) {
		if held, ok := query.SelectedHeld(world, playerEntity); ok && world.Components.Name.Has(held) {
			gamelog.New(query.GetGameLog(world)).
				Markup(query.T(world, "Readied %s.", gamelog.Tag("item", query.GetEntityName(held, world)))).
				Log()
		}
	})
}

// handleSleep は睡眠の確認プロンプトを開く。入眠可否と各条件は activity.EvaluateSleepConditions が
// 1箇所で評価し、プロンプトはそれを見せて確認を取る。実際の入眠は選択肢の Sleep で行う。
func (st *DungeonState) handleSleep(world w.World) (es.Transition[w.World], error) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return es.Transition[w.World]{Type: es.TransNone}, err
	}
	// 入眠できないときはプロンプトを開かず、妨げている最初の理由だけをログへ出す。
	// 可能なときだけ確認プロンプトを開く
	if reason, blocked := sleepBlockReason(activity.EvaluateSleepConditions(world, player)); blocked {
		gamelog.New(query.GetGameLog(world)).Markup(query.T(world, reason)).Log()
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{
		func() (es.State[w.World], error) { return NewChoiceMenu(st.sleepConfirmChoices), nil },
	}}, nil
}

// sleepBlockReason は入眠を妨げる最初の条件の理由 msgid を返す。妨げが無ければ blocked=false。
// 検査順は SleepBehavior.Validate と揃え、表示とゲートで同じ優先順位にする。
// 返す文字列は Validate が query.T へインラインで渡す msgid と同じもの
func sleepBlockReason(sc activity.SleepConditions) (msgid i18n.Msgid, blocked bool) {
	switch {
	case sc.TooTired():
		return "Not tired enough to sleep.", true
	case !sc.TemperatureOK:
		return "Too cold or hot to sleep.", true
	case !sc.AreaSafe:
		return "Cannot sleep because enemies are nearby.", true
	}
	return "", false
}

// sleepConfirmChoices は入眠可能なときだけ開く yes/no プロンプトを組む。入眠可否は handleSleep が
// 済ませ、不可の理由はログへ出しているので、ここは Sleep と Cancel の確認だけに徹する。入眠は
// Validate 済みのチェックポイントなので、入った直後にオートセーブする。
func (st *DungeonState) sleepConfirmChoices(world w.World) (string, []Choice) {
	title := query.T(world, "Sleep here?")
	return title, []Choice{
		{
			Label: query.T(world, "Sleep"),
			Run: func(world w.World) (es.Transition[w.World], error) {
				p, perr := query.GetPlayerEntity(world)
				if perr != nil {
					return es.Transition[w.World]{}, perr
				}
				res, eerr := activity.Execute(activity.NewSleepActivity(), p, world)
				if eerr != nil {
					return es.Transition[w.World]{}, eerr
				}
				// 入眠に成功したときだけ保存する。Validate 失敗は Execute が err=nil・Success=false で返すため
				if res != nil && res.Success {
					if serr := autoSave(world, nil); serr != nil {
						return es.Transition[w.World]{}, serr
					}
				}
				return es.Transition[w.World]{Type: es.TransPop}, nil
			},
		},
		{
			Label: query.T(world, "Cancel"),
			Run:   func(_ w.World) (es.Transition[w.World], error) { return es.Transition[w.World]{Type: es.TransPop}, nil },
		},
	}
}

// hasStock は entity の member の行が店の在庫を持つかを返す
func hasStock(world w.World, entity ecs.Entity) bool {
	member, err := raw.FindMember(world.Resources.RawMaster, query.GetEntityID(entity, world))
	return err == nil && len(raw.PtrSlice(member.Stock)) > 0
}
