package plane

// distanceMapDirs は距離の地図を広げ、下る8方向
var distanceMapDirs = [...]Coord[int]{
	{X: 0, Y: -1}, {X: 0, Y: 1}, {X: -1, Y: 0}, {X: 1, Y: 0},
	{X: -1, Y: -1}, {X: 1, Y: -1}, {X: -1, Y: 1}, {X: 1, Y: 1},
}

// DistanceMap は的から各マスへの重み付きの距離。下る者は値が小さくなる隣へ進む。全員が同じ1枚を下るので、
// 1体ごとに道を探さずに済む
type DistanceMap[T ~int] struct {
	Width, Height T
	// Cost は各マスへ入る重み。添字は y*Width+x。0 は通れない。Reset と Spread の間でだけ書く
	Cost []int32
	// Blocked は通れない地形か置物のマス。斜めの角の判定に使う。Reset と Spread の間でだけ書く
	Blocked []bool
	// Built は構築済みか。偽なら次に引いたときに作る
	Built bool
	// dist は各マスの距離。届かないマスは負
	dist []int32
	// buckets は距離ごとのバケツの輪。輪の長さは重みの最大より1つ長い。作るたびに使い回す
	buckets [][]int32
}

// Reset は寸法を width と height にし、全てのマスを重み1の通れるマスに戻す。配列は使い回す
func (m *DistanceMap[T]) Reset(width, height T) {
	m.Width, m.Height = width, height
	n := int(width) * int(height)
	if cap(m.Cost) < n {
		m.Cost = make([]int32, n)
		m.Blocked = make([]bool, n)
		m.dist = make([]int32, n)
	}
	m.Cost, m.Blocked, m.dist = m.Cost[:n], m.Blocked[:n], m.dist[:n]
	for i := range m.Cost {
		m.Cost[i] = 1
		m.Blocked[i] = false
		m.dist[i] = -1
	}
}

// Index は c の添字を返す
func (m *DistanceMap[T]) Index(c Coord[T]) int {
	return int(c.Y)*int(m.Width) + int(c.X)
}

// InBounds は c が地図の中かを返す
func (m *DistanceMap[T]) InBounds(c Coord[T]) bool {
	return c.X >= 0 && c.Y >= 0 && c.X < m.Width && c.Y < m.Height
}

// Spread は書き出した重みで、的 targets から距離を広げる。斜めは縦横の隣がどちらも Blocked なら抜けない
func (m *DistanceMap[T]) Spread(targets []Coord[T]) {
	// 1歩で増える距離は重みの最大までなので、距離ごとのバケツを輪にして持てば足りる
	maxCost := int32(1)
	for _, c := range m.Cost {
		maxCost = max(maxCost, c)
	}
	if len(m.buckets) != int(maxCost)+1 {
		m.buckets = make([][]int32, maxCost+1)
	}
	for i := range m.buckets {
		m.buckets[i] = m.buckets[i][:0]
	}
	pending := 0
	for _, t := range targets {
		if !m.InBounds(t) {
			continue
		}
		i := m.Index(t)
		m.dist[i] = 0
		m.buckets[0] = append(m.buckets[0], int32(i))
		pending++
	}
	width := int(m.Width)
	for d := int32(0); pending > 0; d++ {
		slot := int(d) % len(m.buckets)
		cur := m.buckets[slot]
		pending -= len(cur)
		for _, ci := range cur {
			if m.dist[ci] != d {
				continue
			}
			cx, cy := int(ci)%width, int(ci)/width
			for _, dir := range distanceMapDirs {
				nx, ny := cx+dir.X, cy+dir.Y
				if nx < 0 || ny < 0 || nx >= width || ny >= int(m.Height) {
					continue
				}
				ni := ny*width + nx
				step := m.Cost[ni]
				if step == 0 {
					continue
				}
				if dir.X != 0 && dir.Y != 0 && m.Blocked[cy*width+nx] && m.Blocked[ny*width+cx] {
					continue
				}
				nd := d + step
				if m.dist[ni] >= 0 && m.dist[ni] <= nd {
					continue
				}
				m.dist[ni] = nd
				ns := int(nd) % len(m.buckets)
				m.buckets[ns] = append(m.buckets[ns], int32(ni))
				pending++
			}
		}
		// 広げる先は d+1 から d+maxCost で、同じ輪の位置へは積まれないので、空にして使い回す
		m.buckets[slot] = cur[:0]
	}
}

// Dist は c の距離を返す。届かないマスと地図の外は false
func (m *DistanceMap[T]) Dist(c Coord[T]) (int32, bool) {
	if !m.InBounds(c) {
		return 0, false
	}
	d := m.dist[m.Index(c)]
	return d, d >= 0
}

// Steps は from の隣のうち、距離が一番小さいマスを全て、向きの順に buf へ足して返す。from の距離は隣の
// 一番小さい値に from へ入る重さを足したものなので、from に誰もいなかったときの距離と比べれば、一番小さい隣だけが
// 残る。斜めは広げるときと同じ規則で選ぶ。下る隣が無ければ空を返す。from は通れるマスである前提で、通れないマスに
// 立つと距離の同じ隣まで返す
func (m *DistanceMap[T]) Steps(from Coord[T], buf []Coord[T]) []Coord[T] {
	steps := buf[:0]
	d, ok := m.Dist(from)
	if !ok {
		return steps
	}
	here := d - m.Cost[m.Index(from)] + 1
	for _, dir := range distanceMapDirs {
		next := from.Add(Coord[T]{X: T(dir.X), Y: T(dir.Y)})
		if d, ok := m.Dist(next); ok && d < here && m.canPassDiagonal(from, dir) {
			steps = append(steps, next)
		}
	}
	return steps
}

// canPassDiagonal は広げるときと同じく、縦横の隣がどちらも通れないマスなら斜めに抜けさせない。下る先が地図の
// 中にあるので、縦横の隣も地図の中にある
func (m *DistanceMap[T]) canPassDiagonal(from Coord[T], d Coord[int]) bool {
	if d.X == 0 || d.Y == 0 {
		return true
	}
	return !m.Blocked[m.Index(from.Add(Coord[T]{X: T(d.X)}))] || !m.Blocked[m.Index(from.Add(Coord[T]{Y: T(d.Y)}))]
}
