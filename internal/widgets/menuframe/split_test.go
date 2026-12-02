package menuframe

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	"github.com/kijimaD/ruins/internal/widgets/uiresource"
)

func TestSplitList_一覧を単一ページの縦積みで返す(t *testing.T) {
	t.Parallel()

	res := uiresource.UIResources{Text: &uiresource.TextResources{}}
	rows := []Row{
		{Cells: styled.TextCells("項目A")},
		{Cells: styled.TextCells("項目B")},
	}

	list := SplitList(-1, rows, res)

	assert.Equal(t, []string{"項目A", "項目B"}, uicore.CollectLabels(list))
}

func TestSplitScreen_見出し_左右_説明_ヒントの順に並べる(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t, testutil.WithUI())
	res := world.Resources.UIResources
	left := SplitList(-1, []Row{{Cells: styled.TextCells("左項目")}}, res)
	right := uicore.NewText("詳細本文", res.Text.BodyFace, theme.TextPrimary)

	root := SplitScreen(Frame{UI: res, Size: image.Pt(world.Resources.ScreenDimensions.Width, world.Resources.ScreenDimensions.Height), MessageAreaHeight: 140}, "見出し", left, right, "説明文", "ヒント文")

	assert.Equal(t, []string{"見出し", "左項目", "詳細本文", "説明文", "ヒント文"}, uicore.CollectLabels(root))
}
