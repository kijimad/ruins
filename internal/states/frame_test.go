package states

import (
	"image"
	"testing"

	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/widgets/hud"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
)

func TestFrameOf_画面の大きさとメッセージ欄の高さを渡す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	sd := world.Resources.ScreenDimensions

	f := frameOf(world)

	assert.Equal(t, image.Pt(sd.Width, sd.Height), f.Size)
	assert.Equal(t, hud.DefaultMessageAreaConfig.Height(), f.MessageAreaHeight)
	assert.Equal(t, world.Resources.UIResources, f.UI)
}

func TestEnvOf_worldの入力元と訳を渡す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	query.GetUserSettings(world).Language = "ja"
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return inputmapper.ActionMenuSelect, true }

	env := envOf(world)

	action, ok := env.Input.Source()
	assert.Equal(t, []any{inputmapper.ActionMenuSelect, true}, []any{action, ok})
	assert.Equal(t, frameOf(world), env.Frame)
	assert.Equal(t, "キー一覧", env.KeyHelpTitle)
	assert.Equal(t, "ヘルプ", env.Translate("Help"))
}
