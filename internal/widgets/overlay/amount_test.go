package overlay

import (
	"fmt"
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/input"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAmount_HandleAction_増減して選んだ数で決める(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		actions []inputmapper.ActionID
		want    []int
	}{
		{name: "開いたときは上限を選んでいる", actions: []inputmapper.ActionID{inputmapper.ActionMenuSelect}, want: []int{25}},
		{name: "左右で1ずつ増減し上限を超えない", actions: []inputmapper.ActionID{inputmapper.ActionMenuRight, inputmapper.ActionMenuLeft, inputmapper.ActionMenuLeft, inputmapper.ActionMenuSelect}, want: []int{23}},
		{name: "上下で10ずつ増減し1を下回らない", actions: []inputmapper.ActionID{inputmapper.ActionMenuDown, inputmapper.ActionMenuDown, inputmapper.ActionMenuDown, inputmapper.ActionMenuUp, inputmapper.ActionMenuSelect}, want: []int{11}},
		{name: "やめると決めない", actions: []inputmapper.ActionID{inputmapper.ActionMenuLeft, inputmapper.ActionMenuCancel}, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			var got []int
			var a Amount
			a.Open(25, nil, func(_ w.World, count int) error {
				got = append(got, count)
				return nil
			})

			for _, action := range tt.actions {
				require.NoError(t, a.HandleAction(world, action))
			}

			assert.Equal(t, tt.want, got)
			assert.False(t, a.Active(), "決めるかやめると閉じる")
		})
	}
}

func TestAmount_Open_上限が1未満なら開かない(t *testing.T) {
	t.Parallel()
	var a Amount

	a.Open(0, nil, func(_ w.World, _ int) error { return nil })

	assert.False(t, a.Active())
}

func TestAmount_RenderOverlay_名前と数と添える一行を出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	var a Amount
	a.Open(5, func(_ w.World, count int) string { return fmt.Sprintf("Price %d", count*3) }, func(_ w.World, _ int) error { return nil })

	tree := a.RenderOverlay(world, image.Rect(0, 0, 400, 400))

	require.NotNil(t, tree)
	labels := uicore.CollectLabels(uicore.Placeable([]uicore.Drawable{tree})[0])
	assert.Equal(t, []string{consts.IconArrowLeft + " 5 / 5 " + consts.IconArrowRight, "Price 15", keybind.HelpHint(world)}, labels)
}

func TestAmount_KeyBindings_EnterはShiftの有無を問わず決める(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		shift bool
	}{
		{name: "Enter", shift: false},
		{name: "窓を開いたのと同じ Shift+Enter", shift: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ki := input.NewMockKeyboardInput()
			ki.SetKeyPressed(ebiten.KeyShift, tt.shift)
			ki.SimulateEnterPressRelease()

			got, ok := keybind.Convert(ki, (&Amount{}).KeyBindings())

			require.True(t, ok)
			assert.Equal(t, inputmapper.ActionMenuSelect, got)
		})
	}
}
