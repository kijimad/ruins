package states

import (
	"image"
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/vrt"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// textCanvas は描いた文字列を記録する Canvas。ほかの描画は画像へそのまま流す
type textCanvas struct {
	uicore.Canvas

	texts []string
}

func (c *textCanvas) DrawText(pos image.Point, s string, face text.Face, col color.Color) {
	c.texts = append(c.texts, s)
	c.Canvas.DrawText(pos, s, face, col)
}

func TestSelectViews_カーソルのページ件数で描く(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		view func(world w.World, items []ecs.Entity, cursor menuloop.Selection) uicore.Drawable
	}{
		{"装備の選択", func(world w.World, items []ecs.Entity, cursor menuloop.Selection) uicore.Drawable {
			return buildEquipSelectUI(world, EquipSelectProps{Items: items, SlotNumber: gc.SlotHand1}, cursor, envOf(world))
		}},
		{"乗り物のモジュール", func(world w.World, items []ecs.Entity, cursor menuloop.Selection) uicore.Drawable {
			return (&VehicleModuleSelectState{}).ViewUI(world, envOf(world), VehicleModuleSelectProps{Candidates: items}, cursor)
		}},
		{"乗り物の設備", func(world w.World, items []ecs.Entity, cursor menuloop.Selection) uicore.Drawable {
			return (&VehicleFacilitySelectState{}).ViewUI(world, envOf(world), VehicleFacilitySelectProps{Candidates: items}, cursor)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// アイコンの解決にテクスチャが要るので、SpriteSheets 込みの world を使う
			world := vrt.InitReplayWorld(t)
			items := make([]ecs.Entity, 20)
			for i := range items {
				e, err := lifecycle.SpawnBackpackItem(world, "iron_sword", 1)
				require.NoError(t, err)
				items[i] = e
			}
			name := query.GetEntityName(items[0], world)

			pages := []struct {
				itemIndex int
				wantPage  string
			}{
				{0, "1/4"},
				{7, "2/4"},
			}
			for _, p := range pages {
				tree := tt.view(world, items, menuloop.Selection{ItemIndex: p.itemIndex, PageSize: 5})
				cv := &textCanvas{Canvas: uicore.NewEbitenCanvas(ebiten.NewImage(consts.GameWidth, consts.GameHeight))}
				tree.Draw(cv)

				drawn := 0
				for _, s := range cv.texts {
					if s == name {
						drawn++
					}
				}
				assert.Equal(t, 5, drawn, "カーソルのあるページの5件だけを描く")
				assert.Contains(t, cv.texts, p.wantPage, "カーソルのあるページを示す")
			}
		})
	}
}
