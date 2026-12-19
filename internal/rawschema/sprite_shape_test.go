package rawschema_test

import (
	"testing"

	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
)

func TestSpriteRender_HasShape_形が一致するかを返す(t *testing.T) {
	t.Parallel()

	linked := rawschema.Linked
	assert.True(t, rawschema.SpriteRender{Shape: &linked}.HasShape(rawschema.Linked))
	assert.False(t, rawschema.SpriteRender{Shape: &linked}.HasShape(rawschema.Inset))
	assert.False(t, rawschema.SpriteRender{}.HasShape(rawschema.Linked), "形を省いた置物")
}
