package states

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// ComponentDebugState はコンポーネント数を一覧表示するデバッグ用ステート
type ComponentDebugState struct {
	es.BaseState[w.World]

	screen *menuloop.Screen[w.World, ComponentDebugProps]
}

var _ es.State[w.World] = &ComponentDebugState{}

// OnStart はステートが開始される際に呼ばれる
func (st *ComponentDebugState) OnStart(_ w.World) error {
	st.screen = menuloop.NewScreen[w.World, ComponentDebugProps](st, envOf)
	return nil
}

// Update はゲームステートの更新処理を行う
func (st *ComponentDebugState) Update(world w.World) (es.Transition[w.World], error) {
	return st.screen.Update(world)
}

// Draw はゲームステートの描画処理を行う
func (st *ComponentDebugState) Draw(_ w.World, screen *ebiten.Image) error {
	st.screen.Draw(screen)
	return nil
}

// DoAction はActionを実行する
func (st *ComponentDebugState) DoAction(_ w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel, inputmapper.ActionCloseMenu:
		return es.Transition[w.World]{Type: es.TransPop}, nil
	case inputmapper.ActionMenuSelect:
		// 閲覧専用画面。決定では何も起きない
		return es.Transition[w.World]{Type: es.TransNone}, nil
	default:
		return es.Transition[w.World]{}, fmt.Errorf("unknown action: %s", action)
	}
}

// NewComponentDebugState はコンポーネントデバッグ画面を作成する
func NewComponentDebugState() (es.State[w.World], error) {
	return &ComponentDebugState{}, nil
}

// ================
// Props
// ================

// ComponentDebugProps は画面の表示 props。menuloop.Screen の型引数として渡す
type ComponentDebugProps struct {
	Items []componentDebugItem
	Total int
}

type componentDebugItem struct {
	Name  string
	Count int
}

// Fetch は世界から表示 props を構築する。menuloop.Model の Model 部にあたる
func (st *ComponentDebugState) Fetch(world w.World) (ComponentDebugProps, error) {
	// Ark に登録された全コンポーネントを走査し、種類ごとの保有エンティティ数を集計する
	ids := ecs.ComponentIDs(world.ECS)
	items := make([]componentDebugItem, 0, len(ids))
	total := 0

	for _, id := range ids {
		info, ok := ecs.ComponentInfo(world.ECS, id)
		if !ok {
			continue
		}
		q := ecs.NewUnsafeFilter(world.ECS, id).Query()
		count := q.Count()
		// Countは反復を完了しないためワールドロックが残る。明示的に閉じる
		q.Close()

		items = append(items, componentDebugItem{
			Name:  componentTypeName(info.Type.Name()),
			Count: count,
		})
		total += count
	}

	// 数が多い順にソートする
	slices.SortFunc(items, func(a, b componentDebugItem) int {
		return cmp.Compare(b.Count, a.Count)
	})

	return ComponentDebugProps{Items: items, Total: total}, nil
}

// Menu は一覧の構成を返す。menuloop.Model の Menu 部にあたる
func (st *ComponentDebugState) Menu(props ComponentDebugProps) menuloop.MenuConfig {
	return menuloop.MenuConfig{Key: "compdbg", TabCount: 1, ItemCounts: []int{len(props.Items)}, ItemsPerPage: menuloop.ItemsPerPageAuto}
}

// ================
// view
// ================

// ViewUI はコンポーネント数の2列表をタブ帯なしのモーダルに組む。
func (st *ComponentDebugState) ViewUI(_ w.World, env menuloop.Env, props ComponentDebugProps, cursor menuloop.Selection) uicore.Drawable {
	res := env.Frame.UI
	cols := styled.Cols(styled.Name(), styled.Num())
	rows := make([]menuframe.Row, len(props.Items))
	for i, it := range props.Items {
		rows[i] = menuframe.Row{Cells: styled.TextCells(it.Name, fmt.Sprintf("%d", it.Count))}
	}
	content, pager := menuframe.RenderList(cursor.ItemIndex, rows, cols, menuframe.ListOpts{ItemsPerPage: cursor.PageSize}, res)
	return menuframe.TabScreen(env.Frame, fmt.Sprintf("Components total: %d", props.Total), nil, 0, content, keybind.HelpHint(env.Translate), pager)
}

// componentTypeName は総称の型名の型引数からパッケージのパスを外す。Source[a/b/rawschema.ItemId] を Source[rawschema.ItemId] にする
func componentTypeName(name string) string {
	open := strings.IndexByte(name, '[')
	slash := strings.LastIndexByte(name, '/')
	if open < 0 || slash < open {
		return name
	}
	return name[:open+1] + name[slash+1:]
}
