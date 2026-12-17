package overworld

import (
	"math/rand/v2"
	"slices"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// streetBand は区域の中のチャンク l の北か西の帯。west が偽なら北の帯
type streetBand struct {
	l    plane.Coord[consts.Chunk]
	west bool
}

// ends は帯の両端の角を返す。角 (x, y) はチャンク (x, y) の北西の隅
func (b streetBand) ends() [2]plane.Coord[consts.Chunk] {
	if b.west {
		return [2]plane.Coord[consts.Chunk]{b.l, b.l.Add(plane.Coord[consts.Chunk]{Y: 1})}
	}
	return [2]plane.Coord[consts.Chunk]{b.l, b.l.Add(plane.Coord[consts.Chunk]{X: 1})}
}

// districtStreets は区域の中で街路にする帯。all なら全ての帯を街路にする
type districtStreets struct {
	all   bool
	bands map[streetBand]bool
}

// has は帯 b が街路かを返す
func (s districtStreets) has(b streetBand) bool {
	return s.all || s.bands[b]
}

// chunkBands はチャンク l の北西の隅に集まる4本の帯のうち、街路のものを返す
func (s districtStreets) chunkBands(l plane.Coord[consts.Chunk]) chunkStreetBands {
	return chunkStreetBands{
		north:     s.has(streetBand{l: l}),
		west:      s.has(streetBand{l: l, west: true}),
		westNorth: s.has(streetBand{l: l.Add(plane.Coord[consts.Chunk]{X: -1})}),
		northWest: s.has(streetBand{l: l.Add(plane.Coord[consts.Chunk]{Y: -1}), west: true}),
	}
}

// chunkStreetBands はチャンクの北西の隅に集まる4本の帯のうち、街路のもの
type chunkStreetBands struct {
	north     bool // このチャンクの北の帯
	west      bool // このチャンクの西の帯
	westNorth bool // 西のチャンクの北の帯。このチャンクの北西の隅へ西から来る
	northWest bool // 北のチャンクの西の帯。このチャンクの北西の隅へ北から来る
}

// allStreetBands は全ての帯を街路にする
var allStreetBands = chunkStreetBands{north: true, west: true, westNorth: true, northWest: true}

// streetsOf は区域 r の街路を、区域を埋めた区画 lots から決める。格子の並べ方なら全ての帯を街路にする。
// つなぐ並べ方では北の門の帯から始め、南の門の帯と、区画の入口の前の北の帯までを、区画の順を乱数で混ぜて
// 1つずつ網から最短でつなぐ。使わない帯は下地のまま残り、街路は格子にならない
func streetsOf(r districtSite, lots []buildingLot) districtStreets {
	if r.kind.StreetLayout == nil || *r.kind.StreetLayout != rawschema.StreetLayoutConnected {
		return districtStreets{all: true}
	}
	s := districtStreets{bands: map[streetBand]bool{}}
	owner := map[plane.Coord[consts.Chunk]]int{}
	for i, b := range lots {
		for dy := range b.h {
			for dx := range b.w {
				owner[b.anchor.Add(plane.Coord[consts.Chunk]{X: dx, Y: dy})] = i
			}
		}
	}
	// 帯は、帯を持つチャンクが区画に入り、帯の向こうが同じ区画でないときだけ使える。同じ区画の中の帯は建物の中になる
	usable := func(b streetBand) bool {
		i, ok := owner[b.l]
		if !ok {
			return false
		}
		n := b.l.Add(plane.Coord[consts.Chunk]{Y: -1})
		if b.west {
			n = b.l.Add(plane.Coord[consts.Chunk]{X: -1})
		}
		j, ok := owner[n]
		return !ok || i != j
	}
	reached := map[plane.Coord[consts.Chunk]]bool{}
	connect := func(t streetBand) {
		if !usable(t) {
			return
		}
		for _, b := range streetPath(reached, t, usable) {
			s.bands[b] = true
			for _, c := range b.ends() {
				reached[c] = true
			}
		}
	}
	north, south := gateColumns(r, lots)
	gate := streetBand{l: plane.Coord[consts.Chunk]{X: north - r.anchor.X}, west: true}
	connect(gate)
	// 北の門の街路は区域の外の道へ続く。外の帯も街路として数え、門の隅を行き止まりの歩道で塞がない
	if s.bands[gate] {
		s.bands[streetBand{l: gate.l.Add(plane.Coord[consts.Chunk]{Y: -1}), west: true}] = true
	}
	connect(streetBand{l: plane.Coord[consts.Chunk]{X: south - r.anchor.X, Y: r.h - 1}, west: true})
	// ストリーム識別子 0x4 は街路をつなぐ区画の順
	rng := rand.New(rand.NewPCG(r.seed, 0x4))
	for _, i := range rng.Perm(len(lots)) {
		connect(streetBand{l: lots[i].anchor.Add(lots[i].entrance())})
	}
	return s
}

// streetPath は網の角 reached から帯 t までを最短でつなぐ帯の列を返す。最後の帯が t になる。網がまだ空なら t だけを返し、
// つなげなければ nil を返す。角を節、使える帯を辺にして、網の角から幅優先で広げる
func streetPath(reached map[plane.Coord[consts.Chunk]]bool, t streetBand, usable func(streetBand) bool) []streetBand {
	ends := t.ends()
	if len(reached) == 0 || reached[ends[0]] || reached[ends[1]] {
		return []streetBand{t}
	}
	type step struct {
		from plane.Coord[consts.Chunk]
		band streetBand
	}
	prev := map[plane.Coord[consts.Chunk]]step{}
	queue := make([]plane.Coord[consts.Chunk], 0, len(reached))
	for c := range reached {
		queue = append(queue, c)
	}
	// map の順は揺れるので、北から、同じ行なら西から並べて経路を決める
	slices.SortFunc(queue, func(a, b plane.Coord[consts.Chunk]) int {
		if a.Y != b.Y {
			return int(a.Y - b.Y)
		}
		return int(a.X - b.X)
	})
	seen := map[plane.Coord[consts.Chunk]]bool{}
	for _, c := range queue {
		seen[c] = true
	}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		if c == ends[0] || c == ends[1] {
			path := []streetBand{t}
			for at := c; !reached[at]; at = prev[at].from {
				path = append(path, prev[at].band)
			}
			slices.Reverse(path)
			return path
		}
		for _, b := range []streetBand{
			{l: c},
			{l: c, west: true},
			{l: c.Add(plane.Coord[consts.Chunk]{X: -1})},
			{l: c.Add(plane.Coord[consts.Chunk]{Y: -1}), west: true},
		} {
			if !usable(b) {
				continue
			}
			e := b.ends()
			n := e[0]
			if n == c {
				n = e[1]
			}
			if seen[n] {
				continue
			}
			seen[n] = true
			prev[n] = step{from: c, band: b}
			queue = append(queue, n)
		}
	}
	return nil
}
