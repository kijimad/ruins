package states

import (
	"fmt"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestShootMode_unavailable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		hold     string
		magazine int
		want     i18n.Msgid
	}{
		{name: "何も持っていない", want: "No ranged weapon equipped"},
		{name: "釘バットは射撃に使えない", hold: "nail_bat", want: "No ranged weapon equipped"},
		{name: "弾の無い弓は撃てない", hold: "hunter_bow", want: "Not loaded"},
		{name: "弾のある弓は撃てる", hold: "hunter_bow", magazine: 1, want: ""},
		{name: "弾を使わない杖は弾が無くても撃てる", hold: "crystal_staff", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			require.NoError(t, lifecycle.UnequipAll(world, player))
			if tt.hold != "" {
				item, err := lifecycle.SpawnBackpackItem(world, rawschema.ItemId(tt.hold), 1)
				require.NoError(t, err)
				lifecycle.MoveToEquip(world, item, player, gc.SlotHand1)
				if world.Components.Fire.Has(item) {
					world.Components.Fire.Get(item).Magazine = tt.magazine
				}
			}
			query.GetHandSelection(world).Slot = gc.SlotHand1

			want := ""
			if tt.want != "" {
				want = query.T(world, tt.want)
			}
			assert.Equal(t, want, ShootMode{}.unavailable(world, player))
		})
	}
}

func TestShootMode_drawSource(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		hold  string
		setup func(fire *gc.Fire)
		want  func(world w.World, weapon ecs.Entity) []string
	}{
		{
			name: "装填中の弾種を残弾の横に出す",
			hold: "handgun",
			setup: func(fire *gc.Fire) {
				fire.Magazine = 3
				fire.LoadedAmmo = "9mm_hp"
			},
			want: func(world w.World, weapon ecs.Entity) []string {
				return []string{
					query.T(world, "Weapon") + ": " + query.GetEntityName(weapon, world),
					query.T(world, "Ammo") + ": 3/6 " + query.T(world, "9mm HP"),
				}
			},
		},
		{
			name: "弾を使わない武器は残量を出す",
			hold: "crystal_staff",
			want: func(world w.World, weapon ecs.Entity) []string {
				charge := world.Components.Charge.Get(weapon)
				return []string{
					query.T(world, "Weapon") + ": " + query.GetEntityName(weapon, world),
					fmt.Sprintf("%s: %d/%d", query.T(world, "Durability"), charge.Current, charge.Max),
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			require.NoError(t, lifecycle.UnequipAll(world, player))
			weapon, err := lifecycle.SpawnBackpackItem(world, rawschema.ItemId(tt.hold), 1)
			require.NoError(t, err)
			lifecycle.MoveToEquip(world, weapon, player, gc.SlotHand1)
			query.GetHandSelection(world).Slot = gc.SlotHand1
			if tt.setup != nil {
				tt.setup(world.Components.Fire.Get(weapon))
			}

			var lines []string
			ShootMode{}.drawSource(world, player, func(line string) { lines = append(lines, line) })
			assert.Equal(t, tt.want(world, weapon), lines)
		})
	}
}
