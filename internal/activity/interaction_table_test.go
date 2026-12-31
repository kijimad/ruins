package activity

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInteractionSpecs_全行が発動できる は、表のどの行も有効な発動範囲と発動方式と実行を持ち、
// 歩き込みで発動する行だけが歩き込みの判定を持つことを確かめる
func TestInteractionSpecs_全行が発動できる(t *testing.T) {
	t.Parallel()
	kinds := []gc.InteractionKind{
		gc.InteractionPortalNext, gc.InteractionPortalPrev, gc.InteractionDungeonEnter,
		gc.InteractionDoor, gc.InteractionTalk, gc.InteractionItem, gc.InteractionStorage, gc.InteractionMelee,
		gc.InteractionToggle, gc.InteractionOpenVehicleMenu, gc.InteractionDrive, gc.InteractionRepair,
	}
	for _, kind := range kinds {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()
			spec := InteractionSpecOf(kind)
			require.NoError(t, spec.Config.ActivationRange.Valid())
			require.NoError(t, spec.Config.ActivationWay.Valid())
			assert.NotNil(t, spec.execute)
			assert.Equal(t, spec.Config.ActivationWay == gc.ActivationWayOnCollision, spec.collides != nil)
		})
	}
}

func TestInteractionSpecOf_未知の種類は無効な設定を返す(t *testing.T) {
	t.Parallel()
	config := InteractionSpecOf(gc.InteractionKind("UNKNOWN")).Config
	require.ErrorIs(t, config.ActivationRange.Valid(), gc.ErrInvalidEnumType)
	require.ErrorIs(t, config.ActivationWay.Valid(), gc.ErrInvalidEnumType)
}
