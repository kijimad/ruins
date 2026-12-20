package states

import (
	"fmt"

	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/messagedata"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// MainMenuState はメインメニューのゲームステート
type MainMenuState struct {
	es.BaseState[w.World]

	screen *menuloop.Screen[w.World, MainMenuProps]
	// notice は、失敗してメインメニューへ戻ったときに知らせる文言。最初の更新で知らせのモーダルを重ねる。空なら知らせない
	notice i18n.Msgid
}

// NewMainMenuAfterLoadFailure は、セーブを読めなかったことをモーダルで知らせるメインメニューを作る
func NewMainMenuAfterLoadFailure() (es.State[w.World], error) {
	return &MainMenuState{notice: loadFailedNotice}, nil
}

// loadFailedNotice はセーブを読めなかったときの知らせ
const loadFailedNotice i18n.Msgid = "Could not load the save data."

// State interface ================

var _ es.State[w.World] = &MainMenuState{}

// OnStart はステート開始時の処理を行う。world には触れない。
// 前のゲームの後片付けは新しいゲームを始める側が world.ResetForNewGame で行う
func (st *MainMenuState) OnStart(_ w.World) error {
	st.screen = menuloop.NewScreen[w.World, MainMenuProps](st, envOf)
	return nil
}

// Update はゲームステートの更新処理を行う
func (st *MainMenuState) Update(world w.World) (es.Transition[w.World], error) {
	// 知らせの下にメニューの項目を描くため、先に画面を組んでから知らせを積む。入力による遷移があれば先に通す
	tr, err := st.screen.Update(world)
	if err != nil || st.notice == "" || tr.Type != es.TransNone {
		return tr, err
	}
	notice := st.notice
	st.notice = ""
	return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{newNoticeState(notice)}}, nil
}

// newNoticeState は notice を知らせるモーダルを作る。閉じると下の画面へ戻る
func newNoticeState(notice i18n.Msgid) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return &MessageState{build: func(world w.World) *messagedata.MessageData {
			return messagedata.NewSystemMessage(query.T(world, notice))
		}}, nil
	}
}

// Draw はスクリーンに描画する
func (st *MainMenuState) Draw(world w.World, screen *ebiten.Image) error {
	// 背景画像を描画
	bgImage, err := loadBackgroundImage(world, "title1")
	if err != nil {
		return err
	}
	screen.DrawImage(bgImage, nil)

	st.screen.Draw(screen)
	return nil
}

// DoAction はActionを実行する
func (st *MainMenuState) DoAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel, inputmapper.ActionCloseMenu:
		return es.Transition[w.World]{Type: es.TransQuit}, nil
	case inputmapper.ActionMenuSelect:
		return st.handleSelection(world)
	default:
		return es.Transition[w.World]{}, fmt.Errorf("mainMenu: unsupported action: %s", action)
	}
}

// ================
// Props
// ================

// MainMenuProps はメインメニューのProps
type MainMenuProps struct {
	Items []mainMenuItem
}

// mainMenuItem はメインメニューの項目。ResetsWorld が真の項目は遷移の前に前のゲームの
// 全実体を消す。新しいゲームを始める Start が立てる。ロードは save 側が担うので立てない
type mainMenuItem struct {
	Label       string
	Transition  es.Transition[w.World]
	ResetsWorld bool
}

// Fetch は世界から表示 props を構築する。menuloop.Model の Model 部にあたる
func (st *MainMenuState) Fetch(world w.World) (MainMenuProps, error) {
	// オープニングはキャラ作成後にゲーム画面へモーダルとして重ねる。開始スタックには積まない
	startFuncs := []es.StateFactory[w.World]{NewCharacterNamingState}

	t := func(msgid i18n.Msgid) string { return query.T(world, msgid) }
	items := []mainMenuItem{
		{Label: t("Start"), Transition: es.Transition[w.World]{Type: es.TransReplace, NewStateFuncs: startFuncs}, ResetsWorld: true},
	}
	if world.Resources.Config.SaveLoadEnabled {
		items = append(items, mainMenuItem{Label: t("Load"), Transition: es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{NewLoadMenuState}}})
	}
	items = append(items,
		mainMenuItem{Label: t("Settings"), Transition: es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{NewSettingsMenuState}}},
		mainMenuItem{Label: t("Quit"), Transition: es.Transition[w.World]{Type: es.TransQuit}},
	)
	return MainMenuProps{Items: items}, nil
}

// Menu は一覧の構成を返す。menuloop.Model の Menu 部にあたる
func (st *MainMenuState) Menu(props MainMenuProps) menuloop.MenuConfig {
	return menuloop.MenuConfig{Key: "menu", TabCount: 1, ItemCounts: []int{len(props.Items)}}
}

func (st *MainMenuState) handleSelection(world w.World) (es.Transition[w.World], error) {
	props := st.screen.Props()
	itemIndex := st.screen.Selection().ItemIndex
	if itemIndex >= len(props.Items) {
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	item := props.Items[itemIndex]
	if item.ResetsWorld {
		world.ResetForNewGame()
	}
	return item.Transition, nil
}

// ================
// View
// ================

// ViewUI はメニューと版の注記をタイトル画面の枠へ載せる。パネル背景は付けず、
// タイトル背景を透かす。Screen が本体を uicore で描く。
func (st *MainMenuState) ViewUI(_ w.World, env menuloop.Env, props MainMenuProps, cursor menuloop.Selection) uicore.Drawable {
	rows := make([]menuframe.Row, len(props.Items))
	for i, item := range props.Items {
		rows[i] = menuframe.Row{Cells: styled.TextCells(item.Label)}
	}

	// 既定値のままの項目は未設定なので出さない
	var notes []string
	if consts.AppVersion != "v0.0.0" {
		notes = append(notes, consts.AppVersion)
	}
	if consts.AppCommit != "0000000" {
		notes = append(notes, consts.AppCommit)
	}
	if consts.AppDate != "0000-00-00" {
		notes = append(notes, consts.AppDate)
	}

	return menuframe.TitleScreen(env.Frame, cursor.ItemIndex, rows, notes)
}
