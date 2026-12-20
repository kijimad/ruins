package gameaction

import (
	"testing"

	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/i18n"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestProfession はテスト用の職業定義を作る
func newTestProfession() rawschema.Profession {
	return rawschema.Profession{
		Id:   "test-profession",
		Name: "テスト職業",
		Abilities: rawschema.Abilities{
			Strength:  10,
			Sensation: 11,
			Dexterity: 12,
			Agility:   13,
			Vitality:  14,
			Defense:   15,
		},
		Skills: &[]rawschema.ProfessionSkill{
			{Id: "sword", Value: 5},
		},
		Items: []rawschema.ProfessionItem{
			{Name: "wooden_stick", Count: 3},
		},
		Equips: []rawschema.ProfessionEquip{
			{Name: "wooden_sword", Slot: rawschema.EquipSlotHAND1},
		},
	}
}

func TestApplyProfession(t *testing.T) {
	t.Parallel()

	t.Run("能力値スキル装備アイテムが反映される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
		require.NoError(t, err)

		prof := newTestProfession()
		err = ApplyProfession(world, player, prof)
		require.NoError(t, err)

		profComp := world.Components.Profession.Get(player)
		assert.Equal(t, rawschema.ProfessionId("test-profession"), profComp.ID, "職業IDが反映されるべき")

		abils := world.Components.Abilities.Get(player)
		assert.Equal(t, 10, abils.Strength.Base, "筋力が反映されるべき")
		assert.Equal(t, 11, abils.Sensation.Base, "感覚が反映されるべき")
		assert.Equal(t, 12, abils.Dexterity.Base, "器用さが反映されるべき")
		assert.Equal(t, 13, abils.Agility.Base, "敏捷性が反映されるべき")
		assert.Equal(t, 14, abils.Vitality.Base, "体力が反映されるべき")
		assert.Equal(t, 15, abils.Defense.Base, "防御力が反映されるべき")

		skills := world.Components.Skills.Get(player)
		assert.Equal(t, 5, skills.Get("sword").Value, "職業のスキル初期値が反映されるべき")

		item, ok := query.FindStackInInventory(world, player, "wooden_stick")
		require.True(t, ok, "初期アイテムがバックパックに生成されるべき")
		assert.Equal(t, 3, query.GetEntityCount(world, item), "指定した個数の初期アイテムが生成されるべき")

		// GetHeldは常に長さ5のスライスを返す
		weapons := query.GetHeld(world, player)
		require.NotNil(t, weapons[0], "HAND1 の欄に初期装備が装備されるべき")
		name := world.Components.Name.Get(*weapons[0])
		assert.Equal(t, i18n.Msgid("Wooden Sword"), name.Name, "指定した装備アイテムが HAND1 に装備されるべき")
	})

	t.Run("初期の灯りは点けて渡す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
		require.NoError(t, err)
		prof := newTestProfession()
		prof.Items = []rawschema.ProfessionItem{{Name: "torch", Count: 1}, {Name: "matches", Count: 1}}
		prof.Equips = nil
		require.NoError(t, ApplyProfession(world, player, prof))

		torch, ok := query.FindStackInInventory(world, player, "torch")
		require.True(t, ok)
		matches, ok := query.FindStackInInventory(world, player, "matches")
		require.True(t, ok)
		assert.Equal(t, []bool{true, false}, []bool{
			query.IsSwitchedOn(world, torch),
			world.Components.Switch.Has(matches),
		}, "松明は点いて渡り、スイッチの無いマッチはそのまま")
	})

	t.Run("再適用すると能力値と職業IDが上書きされる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
		require.NoError(t, err)

		first := newTestProfession()
		require.NoError(t, ApplyProfession(world, player, first))

		second := newTestProfession()
		second.Id = "second-profession"
		second.Abilities.Strength = 99
		second.Items = nil
		second.Equips = nil
		require.NoError(t, ApplyProfession(world, player, second))

		profComp := world.Components.Profession.Get(player)
		assert.Equal(t, rawschema.ProfessionId("second-profession"), profComp.ID, "再適用時は既存のProfessionが更新されるべき")

		abils := world.Components.Abilities.Get(player)
		assert.Equal(t, 99, abils.Strength.Base, "再適用時は能力値も新しい値で上書きされるべき")
	})

	for _, prof := range raw.PtrSlice(testutil.InitTestWorld(t).Resources.RawMaster.Professions) {
		t.Run("実データの職業を適用できる/"+string(prof.Id), func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
			require.NoError(t, err)
			require.NoError(t, ApplyProfession(world, player, prof))
		})
	}

	tests := []struct {
		name    string
		mutate  func(*rawschema.Profession)
		wantErr error
	}{
		{
			name: "存在しない初期アイテム名でエラー",
			mutate: func(p *rawschema.Profession) {
				p.Items = []rawschema.ProfessionItem{{Name: "存在しないアイテム", Count: 1}}
				p.Equips = nil
			},
			wantErr: errProfessionItem,
		},
		{
			name: "存在しない初期装備アイテム名でエラー",
			mutate: func(p *rawschema.Profession) {
				p.Items = nil
				p.Equips = []rawschema.ProfessionEquip{{Name: "存在しないアイテム", Slot: rawschema.EquipSlotHAND1}}
			},
			wantErr: errProfessionEquipment,
		},
		{
			name: "不正な装備スロット名でエラー",
			mutate: func(p *rawschema.Profession) {
				p.Items = nil
				p.Equips = []rawschema.ProfessionEquip{{Name: "wooden_sword", Slot: "BOGUS"}}
			},
			wantErr: errInvalidEquipmentSlot,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
			require.NoError(t, err)

			prof := newTestProfession()
			tt.mutate(&prof)

			err = ApplyProfession(world, player, prof)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}

	t.Run("死亡したエンティティへの適用はエラーを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
		require.NoError(t, err)
		world.ECS.RemoveEntity(player)

		err = ApplyProfession(world, player, newTestProfession())
		require.Error(t, err, "Upsertの失敗を握りつぶさずに返すべき")
	})
}
