package states

import (
	"image"
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/vrt"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApplyEquipChoice_空いた欄に候補を装着する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	sword, err := lifecycle.SpawnBackpackItem(world, "iron_sword", 1)
	require.NoError(t, err)

	// 手持ち欄2は空き。初期装備の松明が居る手持ち欄1を避ける
	err = applyEquipChoice(world, equipChoice{entity: sword}, gc.SlotHand2, player, nil)
	require.NoError(t, err)

	held := query.GetHeld(world, player)
	require.NotNil(t, held[1], "手持ち欄2が埋まる")
	assert.Equal(t, sword, *held[1], "装着したのは鉄の剣")
	assert.False(t, world.Components.LocationInBackpack.Has(sword), "装着後は持ち物から外れる")
}

func TestApplyEquipChoice_装備済みを外す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	broom, err := lifecycle.SpawnBackpackItem(world, "broom", 1)
	require.NoError(t, err)
	lifecycle.MoveToEquip(world, broom, player, gc.SlotHand1)
	held := query.GetHeld(world, player)
	require.NotNil(t, held[0], "装備した武器がある")
	equipped := *held[0]

	err = applyEquipChoice(world, equipChoice{unequip: true}, gc.SlotHand1, player, &equipped)
	require.NoError(t, err)

	assert.True(t, world.Components.LocationInBackpack.Has(equipped), "外すと装備が持ち物へ戻る")
	held = query.GetHeld(world, player)
	assert.Nil(t, held[0], "外したので手持ち欄1は空く")
}

func TestApplyEquipChoice_装備済みを候補で差し替える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	broom, err := lifecycle.SpawnBackpackItem(world, "broom", 1)
	require.NoError(t, err)
	lifecycle.MoveToEquip(world, broom, player, gc.SlotHand1)
	held := query.GetHeld(world, player)
	require.NotNil(t, held[0], "装備した武器がある")
	old := *held[0]
	fresh, err := lifecycle.SpawnBackpackItem(world, "iron_sword", 1)
	require.NoError(t, err)

	err = applyEquipChoice(world, equipChoice{entity: fresh}, gc.SlotHand1, player, &old)
	require.NoError(t, err)

	assert.True(t, world.Components.LocationInBackpack.Has(old), "旧装備が持ち物へ戻る")
	assert.False(t, world.Components.LocationInBackpack.Has(fresh), "新装備が持ち物から外れる")
	held = query.GetHeld(world, player)
	require.NotNil(t, held[0], "手持ち欄1が埋まる")
	assert.Equal(t, fresh, *held[0], "手持ち欄1は差し替え後の武器")
}

func TestApplyEquipChoice_外す対象が無ければ何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	// 外すを選んでも現装備が無ければ無害
	require.NoError(t, applyEquipChoice(world, equipChoice{unequip: true}, gc.SlotHand2, player, nil))
	held := query.GetHeld(world, player)
	assert.Nil(t, held[1], "手持ち欄2は空きのまま")
}

func TestEquipChoiceAt_装備済みは先頭が外すで候補がずれる(t *testing.T) {
	t.Parallel()
	sword := ecs.Entity{}
	prev := ecs.Entity{}

	// 空いた欄は先頭から候補が並ぶ
	empty := EquipSelectProps{Items: []ecs.Entity{sword}}
	c, ok := equipChoiceAt(empty, 0)
	require.True(t, ok)
	assert.False(t, c.unequip, "空いた欄の index0 は候補")

	// 装備済みは index0 が外す、index1 から候補
	occupied := EquipSelectProps{Items: []ecs.Entity{sword}, PreviousEquipment: &prev}
	c0, ok := equipChoiceAt(occupied, 0)
	require.True(t, ok)
	assert.True(t, c0.unequip, "装備済みの index0 は外す")
	c1, ok := equipChoiceAt(occupied, 1)
	require.True(t, ok)
	assert.False(t, c1.unequip, "装備済みの index1 は候補")

	_, ok = equipChoiceAt(occupied, 2)
	assert.False(t, ok, "候補数を超えた index は選べない")
}

// TestGolden_EquipSelect は装備選択ポップアップの見た目を固定する。候補ごとにアイテムの
// アイコンが名前の左に出ることを覆う。ポップアップは widget の見た目が主題で、背景の全画面に
// 依存させると環境差の合成ノイズで脆くなるため、内容コンテナを直接描いて決定的に撮る
func TestGolden_EquipSelect(t *testing.T) {
	t.Parallel()

	// InitReplayWorld は SpriteSheets 込みの完全な world を作る。アイコン解決にテクスチャが要る。
	// フェイスは InitReplayWorld が既にテストごと独立で持つので上書きしない
	world := vrt.InitReplayWorld(t)
	sword, err := lifecycle.SpawnBackpackItem(world, "iron_sword", 1)
	require.NoError(t, err)
	gun, err := lifecycle.SpawnBackpackItem(world, "ray_gun", 1)
	require.NoError(t, err)

	props := EquipSelectProps{Items: []ecs.Entity{sword, gun}, SlotNumber: gc.SlotHand1}
	tree := buildEquipSelectUI(world, props, menuloop.Selection{}, envOf(world))
	vrt.DrawFrame(consts.GameWidth, consts.GameHeight, func(screen *ebiten.Image) {
		tree.Draw(uicore.NewEbitenCanvas(screen))
	}).AssertGolden(t, "TestGolden_EquipSelect")
}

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
		{"キューブのモジュール", func(world w.World, items []ecs.Entity, cursor menuloop.Selection) uicore.Drawable {
			return (&CubeModuleSelectState{}).ViewUI(world, envOf(world), CubeModuleSelectProps{Candidates: items}, cursor)
		}},
		{"キューブの設備", func(world w.World, items []ecs.Entity, cursor menuloop.Selection) uicore.Drawable {
			return (&CubeFacilitySelectState{}).ViewUI(world, envOf(world), CubeFacilitySelectProps{Candidates: items}, cursor)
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

			tree := tt.view(world, items, menuloop.Selection{ItemIndex: 0, PageSize: 5})
			cv := &textCanvas{Canvas: uicore.NewEbitenCanvas(ebiten.NewImage(consts.GameWidth, consts.GameHeight))}
			tree.Draw(cv)

			drawn := 0
			for _, s := range cv.texts {
				if s == name {
					drawn++
				}
			}
			assert.Equal(t, 5, drawn, "1ページ目の5件だけを描く")
		})
	}
}
