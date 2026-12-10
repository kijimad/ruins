package hud

import (
	"image"
	"testing"

	"github.com/kijimaD/ruins/internal/loader"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTrailingDots_無しから3つへ巡る(t *testing.T) {
	t.Parallel()

	ticks := []int64{0, dotStepFrames, dotStepFrames * 2, dotStepFrames * 3, dotStepFrames * 4, dotStepFrames*5 - 1}
	got := make([]string, 0, len(ticks))
	for _, tick := range ticks {
		got = append(got, trailingDots(tick))
	}
	assert.Equal(t, []string{"", ".", "..", "...", "", ""}, got)
}

func TestWait_末尾の点が増えても文言の位置は動かない(t *testing.T) {
	t.Parallel()

	res, err := loader.LoadUIResources()
	require.NoError(t, err)
	wt := NewWait(res.Text.BodyFace, nil)
	lastText := func(draw func(cv *fakeCanvas)) textCall {
		cv := &fakeCanvas{}
		draw(cv)
		require.NotEmpty(t, cv.texts)
		return cv.texts[len(cv.texts)-1]
	}

	badgeNone := lastText(func(cv *fakeCanvas) { wt.DrawBadge(cv, "Saving", 0, image.Pt(960, 720)) })
	badgeFull := lastText(func(cv *fakeCanvas) { wt.DrawBadge(cv, "Saving", dotStepFrames*3, image.Pt(960, 720)) })
	barNone := lastText(func(cv *fakeCanvas) { wt.DrawBar(cv, "Asleep", 0.5, 0, image.Pt(480, 240)) })
	barFull := lastText(func(cv *fakeCanvas) { wt.DrawBar(cv, "Asleep", 0.5, dotStepFrames*3, image.Pt(480, 240)) })

	assert.Equal(t, []string{"Saving", "Saving...", "Asleep", "Asleep..."}, []string{badgeNone.str, badgeFull.str, barNone.str, barFull.str})
	assert.Equal(t, badgeNone.pos, badgeFull.pos, "右下寄せの文言は点の数によらず同じ位置")
	assert.Equal(t, barNone.pos, barFull.pos, "中央寄せの文言は点の数によらず同じ位置")
}
