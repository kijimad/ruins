package plane

// LineOfSight は from から to まで、間のマスがどれも遮らなければ真を返す。両端は見ない。
// 間のマスをブレゼンハムの線の順に blocks へ渡し、真が返ったところで止める
func LineOfSight[T ~int](from, to Coord[T], blocks func(Coord[T]) bool) bool {
	dx := Abs(to.X - from.X)
	dy := Abs(to.Y - from.Y)
	sx, sy := T(1), T(1)
	if from.X > to.X {
		sx = -1
	}
	if from.Y > to.Y {
		sy = -1
	}
	err := dx - dy

	cur := from
	for cur != to {
		if cur != from && blocks(cur) {
			return false
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			cur.X += sx
		}
		if e2 < dx {
			err += dx
			cur.Y += sy
		}
	}
	return true
}

// FieldOfView は origin から reach マスの四角の中で、within が真のマスを順に調べ、見えるかを visit に渡す。
// 隣のマスは常に見える
func FieldOfView[T ~int](origin Coord[T], reach T, within func(Coord[T]) bool, blocks func(Coord[T]) bool, visit func(c Coord[T], visible bool)) {
	for dx := -reach; dx <= reach; dx++ {
		for dy := -reach; dy <= reach; dy++ {
			c := Coord[T]{X: origin.X + dx, Y: origin.Y + dy}
			if !within(c) {
				continue
			}
			visible := (Abs(dx) <= 1 && Abs(dy) <= 1) || LineOfSight(origin, c, blocks)
			visit(c, visible)
		}
	}
}
