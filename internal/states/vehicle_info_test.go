package states

import (
	"fmt"
	"testing"

	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/menuloop"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVehicleInfoState_基本タブを1つ持つ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", plane.Coord[consts.Tile]{X: 5, Y: 5})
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

func TestVehicleInfoItems_車体の大きさと総重量と性質と燃料を出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", plane.Coord[consts.Tile]{X: 5, Y: 5})
	require.NoError(t, err)

	items := vehicleInfoItems(world, vehicle)
	got := make(map[string]string, len(items))
	labels := make([]string, len(items))
	for i, it := range items {
		labels[i] = it.Label
		got[it.Label] = it.Value
	}
	assert.Equal(t, []string{"Body size", "Total weight", "Power", "Rotation", "Control", "Fuel"}, labels, "車体の大きさ・総重量・性質ごとの値・燃料")
	assert.Equal(t, "3x4", got["Body size"], "最初の車体は幅3×長さ4")
}

func TestVehicleInfoState_Menu_見出しつきの自動のページ行数を渡す(t *testing.T) {
	t.Parallel()
	st := &VehicleInfoState{}

	assert.Equal(t, menuloop.ItemsPerPageAutoHeader, st.Menu(VehicleInfoProps{}).ItemsPerPage)
}

func TestVehicleInfoItems_総重量と要る値は乗る者の体重と持ち物を足す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	at := plane.Coord[consts.Tile]{X: 5, Y: 5}
	player, err := lifecycle.SpawnPlayer(world, at, "ash")
	require.NoError(t, err)
	bike, err := lifecycle.SpawnVehicle(world, "bicycle", at)
	require.NoError(t, err)
	total := query.VehicleWeight(world, bike) + query.RiderWeight(world, player)
	need := (int(total) + consts.MilligramPerKg - 1) / consts.MilligramPerKg

	got := map[string]string{}
	for _, it := range vehicleInfoItems(world, bike) {
		got[it.Label] = it.Value
	}
	assert.Equal(t, []string{total.KgString(), fmt.Sprintf("80/%d", need)}, []string{got["Total weight"], got["Rotation"]})
}
