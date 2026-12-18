package menuloop

// Tab は一覧の1つのタブで、見出しと行を持つ。画面はこれを自分のタブの型に埋め込み、ID などを足す
type Tab[R any] struct {
	Label string
	Items []R
}

func (t Tab[R]) tab() Tab[R] { return t }

// TabOf は Tab を埋め込んだ型だけが満たす。メソッドが小文字なので、ほかのパッケージの型は埋め込み以外では満たせない
type TabOf[R any] interface {
	tab() Tab[R]
}

// ItemCounts はタブごとの行の数を返す。MenuConfig の ItemCounts に渡す
func ItemCounts[T TabOf[R], R any](tabs []T) []int {
	out := make([]int, len(tabs))
	for i, t := range tabs {
		out[i] = len(t.tab().Items)
	}
	return out
}

// TabLabels はタブの見出しを並べて返す
func TabLabels[T TabOf[R], R any](tabs []T) []string {
	out := make([]string, len(tabs))
	for i, t := range tabs {
		out[i] = t.tab().Label
	}
	return out
}

// SelectedItem は sel が指す行を返す。タブか行が範囲の外なら false を返す
func SelectedItem[T TabOf[R], R any](tabs []T, sel Selection) (R, bool) {
	var zero R
	if sel.TabIndex < 0 || sel.TabIndex >= len(tabs) {
		return zero, false
	}
	items := tabs[sel.TabIndex].tab().Items
	if sel.ItemIndex < 0 || sel.ItemIndex >= len(items) {
		return zero, false
	}
	return items[sel.ItemIndex], true
}
