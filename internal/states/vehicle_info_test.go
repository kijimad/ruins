package states

import (
	"testing"

	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/menuloop"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestVehicleInfoState_基本タブを1つ持つ は乗り物情報メニューがいまは基本タブ1つを持つことを検証する。
// タブは後で増やす予定なので、1つであることを固定しておく。
func TestVehicleInfoState_基本タブを1つ持つ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle, err := lifecycle.SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 5, Y: 5})
	require.NoError(t, err)

	s, err := NewVehicleInfoState(vehicle)
	require.NoError(t, err)
	st, ok := s.(*VehicleInfoState)
	require.True(t, ok, "乗り物情報メニューは VehicleInfoState")

	props, err := st.Fetch(world)
	require.NoError(t, err)
	require.Len(t, props.Tabs, 1, "いまはタブ1つ")
	assert.Equal(t, "Basic", props.Tabs[0].Label, "基本タブ")
}

// TestVehicleInfoItems_展開サイズと総重量と燃料を出す は乗り物情報の基本タブが展開サイズ・総重量・燃料の
// 3行を出すことを検証する。展開サイズはモジュール未装着の基準 5x5。
func TestVehicleInfoItems_車体の大きさと総重量と燃料を出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle, err := lifecycle.SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 5, Y: 5})
	require.NoError(t, err)

	items := vehicleInfoItems(world, vehicle)
	got := make(map[string]string, len(items))
	labels := make([]string, len(items))
	for i, it := range items {
		labels[i] = it.Label
		got[it.Label] = it.Value
	}
	assert.Equal(t, []string{"Body size", "Total weight", "Fuel"}, labels, "車体の大きさ・総重量・燃料の3行")
	assert.Equal(t, "3x4", got["Body size"], "最初の車体は幅3×長さ4")
}

func TestVehicleInfoState_Menu_見出しつきの自動のページ行数を渡す(t *testing.T) {
	t.Parallel()
	st := &VehicleInfoState{}

	assert.Equal(t, menuloop.ItemsPerPageAutoHeader, st.Menu(VehicleInfoProps{}).ItemsPerPage)
}
