package states

import (
	"testing"

	"github.com/kijimaD/ruins/internal/menuloop"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCubeInfoState_基本タブを1つ持つ はキューブ情報メニューがいまは基本タブ1つを持つことを検証する。
// タブは後で増やす予定なので、1つであることを固定しておく。
func TestCubeInfoState_基本タブを1つ持つ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 5, Y: 5})
	require.NoError(t, err)

	s, err := NewCubeInfoState(cube)
	require.NoError(t, err)
	st, ok := s.(*CubeInfoState)
	require.True(t, ok, "キューブ情報メニューは CubeInfoState")

	props, err := st.Fetch(world)
	require.NoError(t, err)
	require.Len(t, props.Tabs, 1, "いまはタブ1つ")
	assert.Equal(t, "Basic", props.Tabs[0].Label, "基本タブ")
}

// TestCubeInfoItems_展開サイズと総重量と燃料を出す はキューブ情報の基本タブが展開サイズ・総重量・燃料の
// 3行を出すことを検証する。展開サイズはモジュール未装着の基準 5x5。
func TestCubeInfoItems_車体の大きさと総重量と燃料を出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 5, Y: 5})
	require.NoError(t, err)
	world.Components.Charge.Get(cube).Current = 1200

	items := cubeInfoItems(world, cube)
	got := make(map[string]string, len(items))
	labels := make([]string, len(items))
	for i, it := range items {
		labels[i] = it.Label
		got[it.Label] = it.Value
	}
	assert.Equal(t, []string{"Body size", "Total weight", "Fuel"}, labels, "車体の大きさ・総重量・燃料の3行")
	assert.Equal(t, "3x4", got["Body size"], "最初の車体は幅3×長さ4")
	assert.Equal(t, consts.Heat(1200).String()+" / 3000", got["Fuel"], "現在値は熱量の印付き、上限は数だけ")
}

func TestCubeInfoState_Menu_見出しつきの自動のページ行数を渡す(t *testing.T) {
	t.Parallel()
	st := &CubeInfoState{}

	assert.Equal(t, menuloop.ItemsPerPageAutoHeader, st.Menu(CubeInfoProps{}).ItemsPerPage)
}

func TestCubeFuelSink_見出しは燃料タンクを熱量で出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 5, Y: 5})
	require.NoError(t, err)
	world.Components.Charge.Get(cube).Current = 1200

	assert.Equal(t, query.T(world, "Fuel %s", consts.Heat(1200).String()+" / 3000"), CubeFuelSink(cube).title(world))
}
