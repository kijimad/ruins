package states

import (
	"fmt"
	"time"

	"github.com/kijimaD/ruins/internal/i18n"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	"github.com/kijimaD/ruins/internal/widgets/uiresource"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// run 統計の閲覧画面。統計を Label と Value の2列テーブルで並べる読み取り専用画面で、
// 道中の統計閲覧と、死とクリアの結果画面を共用する。値の組み立ては runStatsItems に1本化する。

const runStatsMenuKey = "run_stats"

// RunStatsState は run 統計をテーブルで見る読み取り専用画面
type RunStatsState struct {
	es.BaseState[w.World]
	headerMsgid i18n.Msgid // 見出し
	// result が真なら run の結果画面。統計だけをタブなしで出し、任意キーでメインメニューへ戻す。
	// 結果画面を開いてもプレイヤーは残りプレイ時間の時計が進むので、開いた時点の playTime を出し続ける。
	// 偽なら道中の統計画面で、統計と環境のタブを持ち、閉じると元の画面へ戻る
	result   bool
	playTime time.Duration
	screen   *menuloop.Screen[w.World, RunStatsProps]
}

// RunStatsProps は統計画面の表示 props
type RunStatsProps struct {
	Tabs []statsTab
}

// statsTab は統計画面の1タブ。見出しと2列テーブルの行を持つ
type statsTab struct {
	Label string
	Items []statusItemData
}

var _ es.State[w.World] = &RunStatsState{}

// NewRunStatsState は道中で run 統計を見る画面を作る。常時メニューから開き、閉じると元へ戻る
func NewRunStatsState() (es.State[w.World], error) {
	return &RunStatsState{headerMsgid: "Statistics"}, nil
}

// NewRunResultState は run の死の結果画面を作る
func NewRunResultState() (es.State[w.World], error) {
	return &RunStatsState{headerMsgid: "You died.", result: true}, nil
}

// NewRunClearState は run のクリアの結果画面を作る
func NewRunClearState() (es.State[w.World], error) {
	return &RunStatsState{headerMsgid: "You escaped the planet.", result: true}, nil
}

// OnStart は Screen を組み立てる。overlay は持たない読み取り専用画面
func (st *RunStatsState) OnStart(world w.World) error {
	pt := query.GetPlayTime(world)
	pt.Tick(time.Now())
	st.playTime = pt.Elapsed()
	st.screen = menuloop.NewScreen[w.World, RunStatsProps](st, envOf)
	return nil
}

// Update はステートの更新処理を Screen へ委譲する
func (st *RunStatsState) Update(world w.World) (es.Transition[w.World], error) {
	return st.screen.Update(world)
}

// Draw はステートの描画を Screen へ委譲する
func (st *RunStatsState) Draw(_ w.World, screen *ebiten.Image) error {
	st.screen.Draw(screen)
	return nil
}

// DoAction は閲覧中の Action を処理する。読み取り専用なので Cancel と Select だけ扱う
func (st *RunStatsState) DoAction(_ w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel, inputmapper.ActionCloseMenu:
		return st.exitTransition(), nil
	case inputmapper.ActionMenuSelect:
		if st.result {
			return st.exitTransition(), nil
		}
		return es.Transition[w.World]{Type: es.TransNone}, nil
	default:
		return es.Transition[w.World]{}, fmt.Errorf("unknown action: %s", action)
	}
}

// exitTransition は画面を抜ける先を返す。結果画面はメインメニューへ、道中の統計画面は元の画面へ戻る
func (st *RunStatsState) exitTransition() es.Transition[w.World] {
	if st.result {
		return es.Transition[w.World]{Type: es.TransReplace, NewStateFuncs: []es.StateFactory[w.World]{NewMainMenuState}}
	}
	return es.Transition[w.World]{Type: es.TransPop}
}

// Fetch は表示するタブと統計行を組む。結果画面は統計だけ、道中の統計画面は統計と環境の2タブを持つ
func (st *RunStatsState) Fetch(world w.World) (RunStatsProps, error) {
	summary := statsTab{Label: query.T(world, "Summary"), Items: runStatsItems(world, st.shownPlayTime(world))}
	if st.result {
		return RunStatsProps{Tabs: []statsTab{summary}}, nil
	}
	return RunStatsProps{Tabs: []statsTab{summary, {Label: query.T(world, "Environment"), Items: environmentItems(world)}}}, nil
}

// Menu は読み取り専用のタブ構成を返す。見出し行が無いのでスキップは不要
func (st *RunStatsState) Menu(props RunStatsProps) menuloop.MenuConfig {
	itemCounts := make([]int, len(props.Tabs))
	for i, tab := range props.Tabs {
		itemCounts[i] = len(tab.Items)
	}
	return menuloop.MenuConfig{Key: runStatsMenuKey, TabCount: len(props.Tabs), ItemCounts: itemCounts, ItemsPerPage: menuloop.ItemsPerPageAutoHeader}
}

// ViewUI はステータス表を組む。結果画面はタブ帯なしの枠、道中の統計画面はタブ帯つきの枠に載せる
func (st *RunStatsState) ViewUI(world w.World, env menuloop.Env, props RunStatsProps, cursor menuloop.Selection) uicore.Drawable {
	res := env.Frame.UI
	labels := make([]string, len(props.Tabs))
	for i, tab := range props.Tabs {
		labels[i] = tab.Label
	}
	tabIndex := cursor.TabIndex
	if tabIndex >= len(props.Tabs) {
		tabIndex = 0
	}
	content, pager := buildStatsTableUI(world, props.Tabs[tabIndex].Items, cursor, res)
	if st.result {
		return menuframe.PanelScreen(env.Frame, query.T(world, st.headerMsgid), content, keybind.HelpHint(env.Translate), pager)
	}
	return menuframe.TabScreen(env.Frame, query.T(world, st.headerMsgid), labels, tabIndex, content, keybind.HelpHint(env.Translate), pager)
}

// buildStatsTableUI はラベル左・値右の2列表とフッタ右端のページ表示を返す。
func buildStatsTableUI(world w.World, items []statusItemData, cursor menuloop.Selection, res uiresource.UIResources) ([]uicore.Drawable, string) {
	cols := styled.Cols(styled.Name(), styled.Num())
	rows := make([]menuframe.Row, len(items))
	for i, it := range items {
		rows[i] = menuframe.Row{Cells: styled.TextCells(it.Label, it.Value)}
	}
	return menuframe.RenderList(cursor.ItemIndex, rows, cols, menuframe.ListOpts{
		EmptyText:    query.T(world, "No entries"),
		ItemsPerPage: cursor.PageSize,
	}, res)
}

// shownPlayTime は画面に出すプレイ時間を返す
func (st *RunStatsState) shownPlayTime(world w.World) time.Duration {
	if st.result {
		return st.playTime
	}
	pt := query.GetPlayTime(world)
	pt.Tick(time.Now())
	return pt.Elapsed()
}

// runStatsItems は run 統計をテーブル行に組む。結果画面と道中の統計画面で共通。
// Label と Value の2列で、値は右寄せの数値。到達度は経過ターンで示す
func runStatsItems(world w.World, playTime time.Duration) []statusItemData {
	days, turns, kills, items, sales := runStatsFields(world)
	rows := make([]statusItemData, 0, 6)
	// 死因は決着時にだけ記録される。道中の統計画面では空なので出さない
	if s := query.GetRunStats(world); s != nil && s.Cause != "" {
		rows = append(rows, statusItemData{Label: query.T(world, "Cause of death"), Value: query.T(world, s.Cause.DisplayName())})
	}
	return append(rows,
		statusItemData{Label: query.T(world, "Play time"), Value: formatPlayTime(playTime)},
		statusItemData{Label: query.T(world, "Days"), Value: fmt.Sprintf("%d", days)},
		statusItemData{Label: query.T(world, "Turns"), Value: fmt.Sprintf("%d", turns)},
		statusItemData{Label: query.T(world, "Enemies killed"), Value: fmt.Sprintf("%d", kills)},
		statusItemData{Label: query.T(world, "Items scavenged"), Value: fmt.Sprintf("%d", items)},
		statusItemData{Label: query.T(world, "Sales"), Value: fmt.Sprintf("%d", sales)},
	)
}

// runStatsFields は現在の統計を返す。撃破・漁り・売上は RunStats、日数・ターンは GameTime から引く
func runStatsFields(world w.World) (days, turns, kills, items int, sales consts.Currency) {
	if s := query.GetRunStats(world); s != nil {
		kills = s.EnemiesKilled
		items = s.ItemsScavenged
		sales = s.SalesTotal
	}
	if gt := query.GetGameTime(world); gt != nil {
		days = int(gt.GetDayNumber())
		turns = int(gt.TotalTurns)
	}
	return
}

// environmentItems は現在地の環境情報をテーブル行に組む。周囲気温・時間帯・季節。
// 周囲気温はプレイヤーの位置から引く。プレイヤーが居ない、または座標を持たないときは0にする
func environmentItems(world w.World) []statusItemData {
	gt := query.GetGameTime(world)
	if gt == nil {
		return nil
	}

	ambient := 0
	if player, err := query.GetPlayerEntity(world); err == nil && query.AliveHas(world, world.Components.GridElement, player) {
		g := world.Components.GridElement.Get(player)
		if temp, terr := query.AmbientTemperatureAt(world, g.X, g.Y); terr == nil {
			ambient = temp
		}
	}

	return []statusItemData{
		{Label: query.T(world, "Ambient temperature"), Value: fmt.Sprintf("%d%s", ambient, consts.IconDegree)},
		{Label: query.T(world, "Time of day"), Value: query.TimeOfDayName(world, gt.GetTimeOfDay())},
		{Label: query.T(world, "Season"), Value: query.SeasonName(world, gt.GetSeason())},
	}
}
