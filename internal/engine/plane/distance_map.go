package plane

import "fmt"

// distanceMapDirs は距離の地図を広げ、下る8方向
var distanceMapDirs = [...]Coord[int]{
	{X: 0, Y: -1}, {X: 0, Y: 1}, {X: -1, Y: 0}, {X: 1, Y: 0},
	{X: -1, Y: -1}, {X: 1, Y: -1}, {X: -1, Y: 1}, {X: 1, Y: 1},
}

// DistanceMap は的から各マスへの重み付きの距離。下る者は値が小さくなる隣へ進む。全員が同じ1枚を下るので、
// 1体ごとに道を探さずに済む。Reset で寸法を決め、Block と SetCost でマスを書き、Spread で広げてから引く。
// 距離ごとのバケツの輪で広げるので、重みは小さい正の整数を想定する。輪の長さは重みの最大で決まる
type DistanceMap[T ~int] struct {
	width, height T
	// cost は各マスへ入る重み。添字は y*width+x。0 は通れない
	cost []int32
	// blocked は塞がったマス。斜めの角を抜けられるかの判定に使い、重みとは別に持つ
	blocked []bool
	// maxCost は書いた重みの最大。Spread のバケツの輪の長さを決める
	maxCost int32
	// dist は各マスの距離。届かないマスは負
	dist []int32
	// buckets は距離ごとのバケツの輪。重みの最大より1つ長い先頭だけを使う。伸ばすだけで縮めず、作るたびに使い回す
	buckets [][]int32
}

// Reset は寸法を width と height にし、全てのマスを重み1の通れるマスに戻す。配列は使い回す
func (m *DistanceMap[T]) Reset(width, height T) {
	m.width, m.height = width, height
	n := int(width) * int(height)
	if cap(m.cost) < n {
		m.cost = make([]int32, n)
		m.blocked = make([]bool, n)
		m.dist = make([]int32, n)
	}
	m.cost, m.blocked, m.dist = m.cost[:n], m.blocked[:n], m.dist[:n]
	m.maxCost = 1
	for i := range m.cost {
		m.cost[i] = 1
		m.blocked[i] = false
		m.dist[i] = -1
	}
}

// Block は c を通れない塞がったマスにする。地図の外は無視する
func (m *DistanceMap[T]) Block(c Coord[T]) {
	if !m.inBounds(c) {
		return
	}
	m.cost[m.index(c)] = 0
	m.blocked[m.index(c)] = true
}

// SetCost は c へ入る重みを cost にする。cost は1以上で、通れなくするには Block を使う。塞がったマスに重みを
// 付けると、壊して通れるが斜めの角は塞ぐマスになる。地図の外は無視する
func (m *DistanceMap[T]) SetCost(c Coord[T], cost int32) {
	if cost < 1 {
		panic(fmt.Sprintf("distance map cost must be at least 1: %d", cost))
	}
	if !m.inBounds(c) {
		return
	}
	m.cost[m.index(c)] = cost
	m.maxCost = max(m.maxCost, cost)
}

// Blocked は c が塞がったマスかを返す。地図の外は偽
func (m *DistanceMap[T]) Blocked(c Coord[T]) bool {
	return m.inBounds(c) && m.blocked[m.index(c)]
}

func (m *DistanceMap[T]) index(c Coord[T]) int {
	return int(c.Y)*int(m.width) + int(c.X)
}

func (m *DistanceMap[T]) inBounds(c Coord[T]) bool {
	return c.X >= 0 && c.Y >= 0 && c.X < m.width && c.Y < m.height
}

// Spread は書いた重みで、的 targets から距離を広げる。斜めは縦横の隣がどちらも塞がっていれば抜けない
func (m *DistanceMap[T]) Spread(targets []Coord[T]) {
	// 1歩で増える距離は重みの最大までなので、距離ごとのバケツを輪にして持てば足りる
	ring := int(m.maxCost) + 1
	for len(m.buckets) < ring {
		m.buckets = append(m.buckets, nil)
	}
	for i := range ring {
		m.buckets[i] = m.buckets[i][:0]
	}
	pending := 0
	for _, t := range targets {
		if !m.inBounds(t) {
			continue
		}
		i := m.index(t)
		m.dist[i] = 0
		m.buckets[0] = append(m.buckets[0], int32(i))
		pending++
	}
	width := int(m.width)
	for d := int32(0); pending > 0; d++ {
		slot := int(d) % ring
		cur := m.buckets[slot]
		pending -= len(cur)
		for _, ci := range cur {
			if m.dist[ci] != d {
				continue
			}
			cx, cy := int(ci)%width, int(ci)/width
			for _, dir := range distanceMapDirs {
				nx, ny := cx+dir.X, cy+dir.Y
				if nx < 0 || ny < 0 || nx >= width || ny >= int(m.height) {
					continue
				}
				ni := ny*width + nx
				step := m.cost[ni]
				if step == 0 {
					continue
				}
				if dir.X != 0 && dir.Y != 0 && m.blocked[cy*width+nx] && m.blocked[ny*width+cx] {
					continue
				}
				nd := d + step
				if m.dist[ni] >= 0 && m.dist[ni] <= nd {
					continue
				}
				m.dist[ni] = nd
				ns := int(nd) % ring
				m.buckets[ns] = append(m.buckets[ns], int32(ni))
				pending++
			}
		}
		// 広げる先は d+1 から d+m.maxCost で、同じ輪の位置へは積まれないので、空にして使い回す
		m.buckets[slot] = cur[:0]
	}
}

// Dist は c の距離を返す。届かないマスと地図の外は false
func (m *DistanceMap[T]) Dist(c Coord[T]) (int32, bool) {
	if !m.inBounds(c) {
		return 0, false
	}
	d := m.dist[m.index(c)]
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
	here := d - m.cost[m.index(from)] + 1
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
	return !m.blocked[m.index(from.Add(Coord[T]{X: T(d.X)}))] || !m.blocked[m.index(from.Add(Coord[T]{Y: T(d.Y)}))]
}
