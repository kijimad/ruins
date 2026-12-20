package raw

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewPropSpec_見通せないPropは見通せない値を持つ(t *testing.T) {
	t.Parallel()
	str := `
[[Props]]
Name = "壁"
id = "壁"
Description = "視界を遮る壁"
Passable = {}
SeeThrough = false

[Props.SpriteRender]
SpriteSheetName = "field"
SpriteKey = "wall"
Depth = "decal"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	entitySpec, err := NewPropSpec(raws, "壁")
	require.NoError(t, err)

	assert.Equal(t, &gc.Visibility{}, entitySpec.Visibility)
}

func TestNewPropSpec_通行不可を伴わない通行コストが設定される(t *testing.T) {
	t.Parallel()
	str := `
[[Props]]
Name = "泥濘"
id = "泥濘"
Description = "移動に時間がかかる地面"
Passable = { Cost = 50 }
SeeThrough = true

[Props.SpriteRender]
SpriteSheetName = "field"
SpriteKey = "mud"
Depth = "decal"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	entitySpec, err := NewPropSpec(raws, "泥濘")
	require.NoError(t, err)

	assert.Equal(t, &gc.Passage{Passable: true, Cost: 50}, entitySpec.Passage)
}

func TestNewPropSpec_扉が設定される(t *testing.T) {
	t.Parallel()
	str := `
[[Props]]
Name = "木の扉"
id = "木の扉"
Description = "開閉できる扉"
Passable = {}
SeeThrough = true

[Props.SpriteRender]
SpriteSheetName = "field"
SpriteKey = "door"
Depth = "decal"

[Props.Door]
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	entitySpec, err := NewPropSpec(raws, "木の扉")
	require.NoError(t, err)

	require.NotNil(t, entitySpec.Door)
	assert.False(t, entitySpec.Door.IsOpen)
	assert.Equal(t, gc.DoorOrientationHorizontal, entitySpec.Door.Orientation)
	require.NotNil(t, entitySpec.Interactable)
	assert.Contains(t, entitySpec.Interactable.Interactions, gc.InteractionDoor)
}

func TestNewPropSpec_次階層ワープトリガーが設定される(t *testing.T) {
	t.Parallel()
	str := `
[[Props]]
Name = "下り階段"
id = "下り階段"
Description = "1つ下の階層へ進むポータル"
Passable = {}
SeeThrough = true

[Props.SpriteRender]
SpriteSheetName = "field"
SpriteKey = "warp_next"
Depth = "decal"

[Props.WarpNextTrigger]
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	entitySpec, err := NewPropSpec(raws, "下り階段")
	require.NoError(t, err)

	require.NotNil(t, entitySpec.Interactable)
	assert.Contains(t, entitySpec.Interactable.Interactions, gc.InteractionPortalNext)
}

func TestNewPropSpec_スポナーの欄がある置物だけスポナーになる(t *testing.T) {
	t.Parallel()
	str := `
[[Props]]
Name = "スポナー"
id = "スポナー"
Description = "敵を呼ぶ"
SeeThrough = true

[Props.SpriteRender]
SpriteSheetName = "field"
SpriteKey = "warp_next"
Depth = "decal"

[Props.EnemySpawner]
EnemyTable = "nest"
Facility = "nest"

[[Props]]
Name = "岩"
id = "岩"
Description = "ただの岩"
SeeThrough = true

[Props.SpriteRender]
SpriteSheetName = "field"
SpriteKey = "rock"
Depth = "decal"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	spawner, err := NewPropSpec(raws, "スポナー")
	require.NoError(t, err)
	rock, err := NewPropSpec(raws, "岩")
	require.NoError(t, err)

	assert.Equal(t, &gc.EnemySpawner{EnemyTable: "nest", Facility: "nest"}, spawner.EnemySpawner, "暦は置く時に決める")
	assert.Nil(t, rock.EnemySpawner)
}

func TestNewPropSpec_収納の重量表記が不正だとエラー(t *testing.T) {
	t.Parallel()
	str := `
[[Props]]
Name = "壊れた収納"
id = "壊れた収納"
Description = "重量表記が壊れている"
Passable = {}
SeeThrough = true

[Props.SpriteRender]
SpriteSheetName = "field"
SpriteKey = "broken_storage"
Depth = "decal"

[Props.Storage]
MaxWeight = "abc"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	_, err = NewPropSpec(raws, "壊れた収納")
	require.ErrorIs(t, err, consts.ErrInvalidWeight)
}

func TestNewPropSpec_耐久の有無で殴れるかが決まる(t *testing.T) {
	t.Parallel()
	hp := rawschema.HitPoints(20)
	raws := rawschema.Raws{
		Props: &[]rawschema.Prop{
			{Id: "岩", Name: "岩", SpriteRender: rawschema.SpriteRender{SpriteSheetName: "field", SpriteKey: "rock"}, Hp: &hp},
			{Id: "草", Name: "草", SpriteRender: rawschema.SpriteRender{SpriteSheetName: "field", SpriteKey: "grass"}},
		},
	}

	rock, err := NewPropSpec(raws, "岩")
	require.NoError(t, err)
	assert.Equal(t, &gc.HP{Max: 20, Current: 20}, rock.HP)
	assert.Equal(t, &gc.Interactable{Interactions: []gc.InteractionKind{gc.InteractionMelee}}, rock.Interactable)

	grass, err := NewPropSpec(raws, "草")
	require.NoError(t, err)
	assert.Nil(t, grass.HP)
	assert.Nil(t, grass.Interactable)
}

func TestNewPropSpec_未存在のPropはKeyNotFoundErrorになる(t *testing.T) {
	t.Parallel()
	raws, err := DecodeRaws("")
	require.NoError(t, err)

	_, err = NewPropSpec(raws, "存在しないProp")
	require.Error(t, err)

	var keyErr KeyNotFoundError
	require.ErrorAs(t, err, &keyErr)
	assert.Equal(t, "存在しないProp", keyErr.Key)
	assert.Equal(t, "Props", keyErr.Collection)
}
