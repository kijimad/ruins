package plane

// pathDirs は道を探す4方向。並びが同じ長さの道のどれを返すかを決める
var pathDirs = [...]Coord[int]{{X: 0, Y: 1}, {X: 1, Y: 0}, {X: 0, Y: -1}, {X: -1, Y: 0}}

// FindPath は4方向の幅優先で start から goal までの道を返す。道は start と goal を含む。届かなければ nil
func FindPath[T ~int](start, goal Coord[T], walkable func(Coord[T]) bool) []Coord[T] {
	if !walkable(start) || !walkable(goal) {
		return nil
	}

	parent := map[Coord[T]]Coord[T]{}
	visited := map[Coord[T]]bool{start: true}
	queue := []Coord[T]{start}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]

		if cur == goal {
			return reconstructPath(parent, start, goal)
		}

		for _, d := range pathDirs {
			next := cur.Add(Coord[T]{X: T(d.X), Y: T(d.Y)})
			if visited[next] || !walkable(next) {
				continue
			}
			visited[next] = true
			parent[next] = cur
			queue = append(queue, next)
		}
	}

	return nil
}

// reconstructPath は親をたどって start から goal の順の道を返す
func reconstructPath[T ~int](parent map[Coord[T]]Coord[T], start, goal Coord[T]) []Coord[T] {
	var path []Coord[T]
	for cur := goal; ; cur = parent[cur] {
		path = append(path, cur)
		if cur == start {
			break
		}
	}
	for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
		path[i], path[j] = path[j], path[i]
	}
	return path
}
