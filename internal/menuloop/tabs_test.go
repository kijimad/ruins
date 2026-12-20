package menuloop

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

type testTab struct {
	Tab[string]

	ID string
}

func TestItemCounts_タブごとの行の数を返す(t *testing.T) {
	t.Parallel()
	tabs := []testTab{{ID: "a", Tab: Tab[string]{Items: []string{"x", "y"}}}, {ID: "b"}}
	assert.Equal(t, []int{2, 0}, ItemCounts(tabs))
}

func TestTabLabels_見出しを並べて返す(t *testing.T) {
	t.Parallel()
	tabs := []testTab{{Tab: Tab[string]{Label: "Buy"}}, {Tab: Tab[string]{Label: "Sell"}}}
	assert.Equal(t, []string{"Buy", "Sell"}, TabLabels(tabs))
}

func TestSelectedItem(t *testing.T) {
	t.Parallel()
	tabs := []testTab{{Tab: Tab[string]{Items: []string{"x", "y"}}}, {}}
	tests := []struct {
		name   string
		sel    Selection
		want   string
		wantOK bool
	}{
		{name: "範囲の中の行を返す", sel: Selection{TabIndex: 0, ItemIndex: 1}, want: "y", wantOK: true},
		{name: "行の無いタブは false", sel: Selection{TabIndex: 1, ItemIndex: 0}},
		{name: "行の番号が範囲の外なら false", sel: Selection{TabIndex: 0, ItemIndex: 2}},
		{name: "タブの番号が範囲の外なら false", sel: Selection{TabIndex: 2, ItemIndex: 0}},
		{name: "負の番号は false", sel: Selection{TabIndex: -1, ItemIndex: -1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := SelectedItem(tabs, tt.sel)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantOK, ok)
		})
	}
}
