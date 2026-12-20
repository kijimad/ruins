package states

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestComponentTypeName_総称の型引数はパッケージのパスを外す(t *testing.T) {
	t.Parallel()
	assert.Equal(t,
		[]string{"Source[rawschema.ItemId]", "Name", "Map[int]"},
		[]string{
			componentTypeName("Source[github.com/kijimaD/ruins/internal/rawschema.ItemId]"),
			componentTypeName("Name"),
			componentTypeName("Map[int]"),
		})
}
