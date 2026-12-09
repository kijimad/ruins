package states

import (
	"errors"
	"fmt"
	"time"

	"github.com/kijimaD/ruins/internal/activity"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/job"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/logger"
	mapplanner "github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/messagedata"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/save"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// 各ステートのファクトリー関数を集約したファイル

// NewDungeonMenuState はダンジョンメニューを選択メニューとして作る
func NewDungeonMenuState() (es.State[w.World], error) {
	return NewChoiceMenu(dungeonMenuChoices), nil
}

func dungeonMenuChoices(world w.World) (string, []Choice) {
	choices := []Choice{
		{Label: query.T(world, "Inventory"), Run: pushChoice(NewItemActionState(verbExamine))},
		{Label: query.T(world, "Character"), Run: pushChoice(NewCharacterState)},
		{Label: query.T(world, "Crafting"), Run: pushChoice(NewCraftMenuState)},
		{Label: query.T(world, "Refill"), Run: pushChoice(NewRefillMenuState)},
		{Label: query.T(world, "Statistics"), Run: pushChoice(NewRunStatsState)},
	}
	if world.Resources.Config.SaveLoadEnabled {
		choices = append(choices, Choice{Label: query.T(world, "Save game"), Run: pushChoice(NewSaveMenuState)})
	}
	choices = append(choices,
		Choice{Label: query.T(world, "Quit"), Run: func(_ w.World) (es.Transition[w.World], error) {
			return es.Transition[w.World]{Type: es.TransReplace, NewStateFuncs: []es.StateFactory[w.World]{NewMainMenuState}}, nil
		}},
		Choice{Label: query.T(world, "Close"), Run: func(_ w.World) (es.Transition[w.World], error) {
			return es.Transition[w.World]{Type: es.TransPop}, nil
		}},
	)
	return "", choices
}

// NewCraftMenuState は新しいCraftMenuStateインスタンスを作成するファクトリー関数
func NewCraftMenuState() (es.State[w.World], error) {
	return &CraftMenuState{}, nil
}

// NewCharacterState は画面タブメニューのStateを作成するファクトリー関数。主人公を表示する
func NewCharacterState() (es.State[w.World], error) {
	return &CharacterState{}, nil
}

// DungeonStateOption はDungeonStateのオプション設定関数
type DungeonStateOption func(*DungeonState)

// WithDefinitionName はダンジョン定義名を設定するオプション
func WithDefinitionName(name string) DungeonStateOption {
	return func(ds *DungeonState) {
		ds.DefinitionName = name
	}
}

// WithResume はセーブから復帰するモードにするオプション。
// マップの再生成・プレイヤー再配置を行わず、復元済みのワールドをそのまま使う
func WithResume() DungeonStateOption {
	return func(ds *DungeonState) {
		ds.Resume = true
	}
}

// NewDungeonState はDungeonStateインスタンスを作成するファクトリー関数
// デフォルトではBuilderTypeはPlannerTypeRandomになる
func NewDungeonState(depth int, opts ...DungeonStateOption) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		ds := &DungeonState{
			Depth:       depth,
			BuilderType: mapplanner.PlannerTypeRandom,
		}
		for _, opt := range opts {
			opt(ds)
		}
		return ds, nil
	}
}

// newGameOverworldState は、裏で生成を終えた帯ドライバ driver を持つ新規開始の地上の画面を作る。
// 帯形状はマスタ DungeonOverworld が持つ
func newGameOverworldState(world w.World, driver *overworld.Driver) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return &DungeonState{
			DefinitionName:      dungeon.DungeonOverworld.Name(),
			planner:             mapplanner.PlannerTypeOverworldField,
			overworldDefinition: dungeon.DungeonOverworld,
			driver:              driver,
			showOpening:         !world.Resources.Config.SkipOpening,
		}, nil
	}
}

// newGameState は世界を生成中の画面で地上を生成し、終えたら新規開始の地上へ入れ替えるステートの作り方。
// 生成は裏のゴルーチンで走り、そのあいだも画面が回ってスピナーが動く。生成のあいだに積まれているのは
// ワールドの ECS に触らない待ちの画面だけなので、生成と同時に ECS を触るものは無い。
// 街を含むオーバーワールドを都度引く RunSeed から決定的生成し、プレイヤーは街から始まる。
// オートセーブが有効なら、地上の上にセーブ中の画面を重ねて最初の復帰点を作る
func newGameState(world w.World) es.StateFactory[w.World] {
	driver := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.DungeonOverworld, &overworld.NewGameParams{
		RunSeed: world.Resources.Config.RNG.Uint64(),
	})
	generate := job.InBackground(func() error { return driver.Start(world) })
	return NewJobState("Generating world...", job.New(generate), func(err error) (es.Transition[w.World], error) {
		if err != nil {
			return es.Transition[w.World]{}, fmt.Errorf("generate world: %w", err)
		}
		funcs := []es.StateFactory[w.World]{newGameOverworldState(world, driver)}
		if autoSaveEnabled(world) {
			saving, err := autoSaveState(world)
			if err != nil {
				return es.Transition[w.World]{}, err
			}
			funcs = append(funcs, saving)
		}
		return es.Transition[w.World]{Type: es.TransReplace, NewStateFuncs: funcs}, nil
	})
}

// NewContinueState は最新のセーブから続きを始めるステートの作り方。セーブが無いときはメインメニューを作る。
// セーブがあれば読み込み中の画面で1段ずつ読み、読めないときは読めなかったことを知らせるメインメニューへ進む
func NewContinueState(world w.World, saveManager *save.SerializationManager) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		latest, err := latestSave(saveManager)
		if err != nil {
			if errors.Is(err, ErrNoContinuePoint) {
				return &MainMenuState{}, nil
			}
			logger.New(logger.CategorySave).Error("failed to continue from the latest save", "error", err.Error())
			return &MainMenuState{loadFailed: true}, nil
		}
		return loadJobState(world, saveManager, latest)()
	}
}

// NewMainMenuState は新しいMainMenuStateインスタンスを作成するファクトリー関数
func NewMainMenuState() (es.State[w.World], error) {
	return &MainMenuState{}, nil
}

// NewSettingsMenuState は新しいSettingsMenuStateインスタンスを作成するファクトリー関数
func NewSettingsMenuState() (es.State[w.World], error) {
	return &SettingsMenuState{}, nil
}

// NewGameOverMessageState はゲームオーバー用のMessageStateを作成するファクトリー関数
func NewGameOverMessageState() (es.State[w.World], error) {
	messageState := &MessageState{}

	// ゲームオーバーメッセージを作成する。翻訳は world を要するので OnStart で構築する
	messageState.build = func(world w.World) *messagedata.MessageData {
		return messagedata.NewSystemMessage(query.T(world, "You died.")).
			WithChoice(query.T(world, "Return to main menu"), func(_ w.World) error {
				messageState.SetTransition(es.Transition[w.World]{
					Type:          es.TransReplace,
					NewStateFuncs: []es.StateFactory[w.World]{NewMainMenuState}})
				return nil
			})
	}

	return messageState, nil
}

// NewSaveMenuState は手動セーブ画面を作成するファクトリー関数。
// 固定4スロットで、主人公名とタイムスタンプを表示する。
func NewSaveMenuState() (es.State[w.World], error) {
	saveManager, err := save.NewSerializationManager()
	if err != nil {
		return nil, fmt.Errorf("failed to create save manager: %w", err)
	}
	// スロットラベルはファイル IO を伴うので初回 Fetch で一度だけ組んでキャッシュする。
	// world は Fetch から渡る。保存後はキャッシュを捨て、メニューへ戻った次の Fetch で組み直す
	var choices []Choice
	return NewChoiceMenu(func(world w.World) (string, []Choice) {
		if choices == nil {
			for i := 1; i <= 4; i++ {
				slotName := fmt.Sprintf("slot%d", i)
				label, value := formatSaveSlotLabel(world, saveManager, slotName)
				choices = append(choices, Choice{Label: label, Value: value, Indent: 1, Run: func(world w.World) (es.Transition[w.World], error) {
					// 保存は重いので、メニューの上にセーブ中の画面を重ねて1段ずつ進める。終えたらスロットを読み直させて閉じる
					return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{NewJobState("Saving...", saveManager.SaveJob(world, slotName), func(err error) (es.Transition[w.World], error) {
						if err != nil {
							return es.Transition[w.World]{}, fmt.Errorf("save failed: %w", err)
						}
						choices = nil
						return es.Transition[w.World]{Type: es.TransPop}, nil
					})}}, nil
				}})
			}
			choices = append(choices, backChoice(world))
		}
		return query.T(world, "Save"), choices
	}), nil
}

// NewLoadMenuState はロード画面を作成するファクトリー関数。
// 手動4スロットとオートセーブ4スロットをセクション分けで表示する。
func NewLoadMenuState() (es.State[w.World], error) {
	saveManager, err := save.NewSerializationManager()
	if err != nil {
		return nil, fmt.Errorf("failed to create save manager: %w", err)
	}
	// ラベルはファイル IO を伴うので初回 Fetch で一度だけ組んでキャッシュする
	var choices []Choice
	return NewChoiceMenu(func(world w.World) (string, []Choice) {
		if choices == nil {
			choices = append(choices, Choice{Label: query.T(world, "Manual save"), Header: true})
			for i := 1; i <= 4; i++ {
				choices = append(choices, loadSlotChoice(world, saveManager, fmt.Sprintf("slot%d", i)))
			}
			choices = append(choices, Choice{Label: query.T(world, "Auto save"), Header: true})
			autoSaves, err := saveManager.ListAutoSaves()
			if err != nil {
				logger.New(logger.CategorySave).Error("failed to list auto saves", "error", err.Error())
				autoSaves = nil
			}
			if len(autoSaves) > 4 {
				autoSaves = autoSaves[:4]
			}
			for i := range 4 {
				if i < len(autoSaves) {
					choices = append(choices, loadSlotChoice(world, saveManager, autoSaves[i]))
				} else {
					choices = append(choices, emptySlotChoice())
				}
			}
			choices = append(choices, backChoice(world))
		}
		return query.T(world, "Load game"), choices
	}), nil
}

// backChoice は戻る選択肢を返す。選択メニューで共通に使う
func backChoice(world w.World) Choice {
	return Choice{Label: query.T(world, "Back"), Run: func(_ w.World) (es.Transition[w.World], error) {
		return es.Transition[w.World]{Type: es.TransPop}, nil
	}}
}

// emptySlotChoice は空きスロットの行を返す。選べない見出し行にしつつ、埋まったスロットと
// 同じ段へ字下げして縦に揃える
func emptySlotChoice() Choice {
	return Choice{Label: "---", Header: true, Indent: 1}
}

// loadSlotChoice はロードスロット1つ分の選択肢を返す
func loadSlotChoice(world w.World, saveManager *save.SerializationManager, slotName string) Choice {
	if !saveManager.SaveFileExists(slotName) {
		return emptySlotChoice()
	}
	label, value := formatSaveSlotLabel(world, saveManager, slotName)
	return Choice{Label: label, Value: value, Indent: 1, Run: func(world w.World) (es.Transition[w.World], error) {
		// 読み込み中の画面は次のステートへ切り替わるだけなので、下にロードのメニューを残さないよう画面を入れ替える
		return es.Transition[w.World]{Type: es.TransReplace, NewStateFuncs: []es.StateFactory[w.World]{loadJobState(world, saveManager, slotName)}}, nil
	}}
}

// loadJobState は slotName のセーブを読み込み中の画面で1段ずつ読み、その地点から続きを始めるステートの作り方。
// 読めなければ、読めなかったことを知らせるメインメニューへ進む
func loadJobState(world w.World, saveManager *save.SerializationManager, slotName string) es.StateFactory[w.World] {
	return NewJobState("Loading...", saveManager.LoadJob(world, slotName), func(err error) (es.Transition[w.World], error) {
		if err != nil {
			// ロード失敗はアプリ全体を落とさない。復元は probe で確かめてから本番へ適用するので本番ワールドは
			// 無傷なので、エラーはログに残し、読めなかったことを知らせるメインメニューへ戻る。
			// ゲームループへ返すと main の log.Fatal まで波及してプロセスごと落ちてしまう
			logger.New(logger.CategorySave).Error("failed to load save", "slot", slotName, "error", err.Error())
			return es.Transition[w.World]{Type: es.TransSwitch, NewStateFuncs: []es.StateFactory[w.World]{NewMainMenuAfterLoadFailure}}, nil
		}
		// 復元済みの現在地から再生成せずに復帰する。どの画面で復帰するかは復元したワールドから決める
		return es.Transition[w.World]{Type: es.TransSwitch, NewStateFuncs: []es.StateFactory[w.World]{newResumeStateFactory(world)}}, nil
	})
}

// newResumeStateFactory はロード復元時の復帰先ステートを保存内容から選ぶ。
// 現ステージが帯データを持つ、すなわちオーバーワールドなら OverworldState で復帰して帯を
// 再構築し、通常ダンジョンなら DungeonState で復帰する。定義名・深度から再生成はしない。
func newResumeStateFactory(world w.World) es.StateFactory[w.World] {
	if query.IsOnOverworld(world) {
		// ロード復元。帯形状は SeamlessBand から復元するので params は nil。種別はマスタを渡す
		return NewOverworldState(mapplanner.PlannerTypeOverworldField, dungeon.DungeonOverworld, nil)
	}
	d := query.GetDungeon(world)
	return NewDungeonState(d.CurrentStage.Depth, WithDefinitionName(d.CurrentStage.Name), WithResume())
}

// ErrNoContinuePoint は継続できるセーブが無いことを表す。エラーではなく、呼び出し側はこれを見て
// メニューへ退避する。復元の失敗と区別するためのセンチネル。
var ErrNoContinuePoint = errors.New("no save to continue")

// latestSave は手動と自動を混ぜた全スロットから最新のセーブを返す。読めるセーブが無ければ ErrNoContinuePoint を返す
func latestSave(saveManager *save.SerializationManager) (string, error) {
	// ListSaves はタイムスタンプ降順で返す
	saves, err := saveManager.ListSaves()
	if err != nil {
		return "", fmt.Errorf("continue: list saves: %w", err)
	}
	if len(saves) == 0 {
		return "", ErrNoContinuePoint
	}
	return saves[0], nil
}

// formatSaveSlotLabel はスロット行の左ラベルと、値のプレイ時間を返す。時間が無ければ value は空。値は右寄せ列で描く。
func formatSaveSlotLabel(world w.World, saveManager *save.SerializationManager, slotName string) (label, value string) {
	if !saveManager.SaveFileExists(slotName) {
		return "---", ""
	}

	playerName, nameErr := saveManager.GetSavePlayerName(slotName)
	playTime, ptErr := saveManager.GetSavePlayTime(slotName)

	if nameErr == nil && ptErr == nil {
		return playerName, formatPlayTime(playTime)
	}
	return query.T(world, "Has data"), ""
}

// formatPlayTime は累積プレイ実時間を時:分:秒で表す。時は無制限、分と秒は0埋め。例 101:34:07
func formatPlayTime(d time.Duration) string {
	h := int(d / time.Hour)
	m := int(d % time.Hour / time.Minute)
	s := int(d % time.Minute / time.Second)
	return fmt.Sprintf("%d:%02d:%02d", h, m, s)
}

// NewMessageState は組み立て済みメッセージから MessageState を作成する。
// 構築を build へ一本化するため、受け取った messageData を返すだけの build で包む
func NewMessageState(messageData *messagedata.MessageData) (es.State[w.World], error) {
	return &MessageState{
		build: func(_ w.World) *messagedata.MessageData { return messageData },
	}, nil
}

// NewShopMenuState は新しいShopMenuStateインスタンスを作成するファクトリー関数。
// merchant はこの店の在庫を持つ商人。売買はこの商人の収納を出し入れする
func NewShopMenuState(merchant ecs.Entity) (es.State[w.World], error) {
	return &ShopMenuState{merchant: merchant}, nil
}

// NewStorageMenuState は収納メニューStateを作成する
func NewStorageMenuState(storageEntity ecs.Entity) (es.State[w.World], error) {
	return &StorageMenuState{storageEntity: storageEntity}, nil
}

// NewInteractionMenuState はインタラクションメニューStateを作成する
func NewInteractionMenuState(world w.World) (es.State[w.World], error) {
	if len(GetInteractionActions(world)) == 0 {
		messageState := &MessageState{}
		messageState.build = func(world w.World) *messagedata.MessageData {
			return messagedata.NewSystemMessage(query.T(world, "No actions available."))
		}
		return messageState, nil
	}
	return NewChoiceMenu(interactionChoices), nil
}

// interactionActionChoices は交流アクション列を選択肢へ変換する。選ぶと実行してダンジョンへ戻る。
// キャンセルは選択肢でなく Esc で閉じる。他メニューと操作を揃える
func interactionActionChoices(actions []InteractionAction) []Choice {
	choices := make([]Choice, 0, len(actions))
	for _, action := range actions {
		choices = append(choices, Choice{Label: action.Label, Run: func(world w.World) (es.Transition[w.World], error) {
			playerEntity, err := query.GetPlayerEntity(world)
			if err != nil {
				return es.Transition[w.World]{}, fmt.Errorf("failed to get player: %w", err)
			}
			if _, err := activity.ExecuteInteraction(playerEntity, action.Target, action.Interaction, world); err != nil {
				return es.Transition[w.World]{}, fmt.Errorf("failed to execute action: %w", err)
			}
			return es.Transition[w.World]{Type: es.TransPop}, nil
		}})
	}
	return choices
}

// interactionChoices は範囲内の交流アクションを選択肢にする。交流メニューで使う
func interactionChoices(world w.World) (string, []Choice) {
	return "", interactionActionChoices(GetInteractionActions(world))
}

// sameTileActionChoices は足元タイルの手動アクションを選択肢にする。ダンジョンの相互作用キーで使う
func sameTileActionChoices(world w.World) (string, []Choice) {
	return "", interactionActionChoices(GetSameTileManualActions(world))
}

// NewFeedFuelMenuState は給油メニューを作る。くべ先は呼ぶ側が FireFuelSink・CubeFuelSink で決める。
func NewFeedFuelMenuState(sink FuelSink) (es.State[w.World], error) {
	return &FeedFuelMenuState{sink: sink}, nil
}

// NewMerchantDialogState は商人との会話ステートを作成。merchant はこの商人の実体で、店を開くとき在庫の持ち主として渡す。
// messageKey は商人の会話の行で、その最初のページに店を開く選択肢を付ける
func NewMerchantDialogState(speakerName string, merchant ecs.Entity, messageKey string) (es.State[w.World], error) {
	persistentState := &PersistentMessageState{}

	persistentState.build = func(world w.World) *messagedata.MessageData {
		return messagedata.GetDialogue(world, messageKey, speakerName).
			WithChoice(query.T(world, "Look"), func(_ w.World) error {
				persistentState.SetTransition(es.Transition[w.World]{
					Type: es.TransPush,
					NewStateFuncs: []es.StateFactory[w.World]{
						func() (es.State[w.World], error) { return NewShopMenuState(merchant) },
					},
				})
				return nil
			}).
			WithChoice(query.T(world, "No business"), func(_ w.World) error {
				persistentState.SetTransition(es.Transition[w.World]{Type: es.TransPop})
				return nil
			})
	}

	return persistentState, nil
}

// NewOpeningState はオープニングを表示するStateを作成するファクトリー関数
// 完了後はポップする。後続ステートが必要な場合は呼び出し側でスタックに積む
func NewOpeningState() (es.State[w.World], error) {
	messageState := &MessageState{}
	// 翻訳は world を要するので OnStart でページを組む
	messageState.build = func(world w.World) *messagedata.MessageData {
		// 背景キーを持たせず、土台のゲーム画面へモーダルとして重ねる
		page := &messagedata.MessageData{Speaker: ""}
		page.AddMarkup(query.T(world, "You are a space traveler. Your ship crashed\non a frozen planet. Only your cargo cube survived.\nHead <keyword>north</keyword>. A relay station may still remain.\n<keyword>Repair</keyword> the escape core and <keyword>escape</keyword> this planet."))
		return page
	}
	return messageState, nil
}
