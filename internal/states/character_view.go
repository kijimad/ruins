package states

import (
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	"github.com/kijimaD/ruins/internal/widgets/uiresource"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// ViewUI は人物画面のタブ本体を組む。
// 装備選択の入れ子モーダルは equip overlay が ScreenRenderer として本体の上へ重ねる。
func (st *CharacterState) ViewUI(world w.World, env menuloop.Env, props CharacterProps, cursor menuloop.Selection) uicore.Drawable {
	res := env.Frame.UI
	var content []uicore.Drawable
	var pager string
	if charTabAt(cursor.TabIndex) == charTabEquip {
		content, pager = buildEquipListUI(world, props.EquipSlots, cursor, res)
	} else if infoIdx := cursor.TabIndex - charFirstInfoTab; infoIdx >= 0 && infoIdx < len(props.InfoTabs) {
		content, pager = buildInfoTableUI(world, props.InfoTabs[infoIdx], cursor, res)
	}
	return menuframe.TabScreen(env.Frame, props.TargetName, characterTabLabels(world), cursor.TabIndex, content, keybind.HelpHint(query.Translator(world)), pager)
}

// buildEquipListUI は装備4列とフッタ右端のページ表示を返す。
func buildEquipListUI(world w.World, slots []equipItemData, cursor menuloop.Selection, res uiresource.UIResources) ([]uicore.Drawable, string) {
	cols := styled.Cols(styled.Fit(), styled.Icon(), styled.Name(), styled.Num())
	rows := make([]menuframe.Row, len(slots))
	for i, slot := range slots {
		icon := styled.IconCell(nil)
		weight := ""
		if slot.Entity != nil {
			icon = itemIconCell(world, *slot.Entity)
			weight = query.GetEntityWeight(world, *slot.Entity).KgString()
		}
		rows[i] = menuframe.Row{Cells: []styled.Cell{styled.TextCell(slot.SlotLabel), icon, styled.TextCell(slot.ItemName), styled.TextCell(weight)}}
	}
	return menuframe.RenderList(cursor.ItemIndex, rows, cols, menuframe.ListOpts{EmptyText: query.T(world, "No equipment slots"), ItemsPerPage: cursor.PageSize}, res)
}
