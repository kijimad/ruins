package schedule

import (
	"context"
	"errors"
	"fmt"
	"runtime/trace"

	"github.com/hajimehoshi/ebiten/v2"
)

var (
	// ErrPassNotDeclared は宣言していない段を回したときに返す
	ErrPassNotDeclared = errors.New("pass not declared")
	// ErrPassDeclaredTwice は同じ段を2度宣言したときに返す
	ErrPassDeclaredTwice = errors.New("pass declared twice")
	// ErrEmptyPass はシステムを1つも並べない段を宣言したときに返す
	ErrEmptyPass = errors.New("pass has no systems")
	// ErrSystemListedTwice は1つの段に同じ名前のシステムを2度並べたときに返す
	ErrSystemListedTwice = errors.New("system listed twice")
	// ErrNilSystem は段に nil のシステムを並べたときに返す。interface そのものが nil のものだけを見分け、
	// 型付きの nil のポインタは見分けない
	ErrNilSystem = errors.New("nil system")
	// ErrNotBuilt は組んでいない nil の並びを回したときに返す
	ErrNotBuilt = errors.New("schedule not built")
)

// System は段に並べる更新のシステム
type System[W any] interface {
	String() string
	Update(world W) error
}

// Drawer は段に並べる描画のシステム
type Drawer[W any] interface {
	String() string
	Draw(world W, screen *ebiten.Image) error
}

// Pass は段の名前。トレースの区切りの名前の前置きに使う
type Pass interface {
	comparable
	String() string
}

// Entry は1つの段の並び
type Entry[P Pass, T interface{ String() string }] struct {
	pass    P
	systems []T
}

// Updates は更新の段の並びを作る
func Updates[W any, P Pass](pass P, systems ...System[W]) Entry[P, System[W]] {
	return Entry[P, System[W]]{pass: pass, systems: systems}
}

// Draws は描画の段の並びを作る
func Draws[W any, P Pass](pass P, drawers ...Drawer[W]) Entry[P, Drawer[W]] {
	return Entry[P, Drawer[W]]{pass: pass, systems: drawers}
}

// slot は段に並んだシステムと、トレースの区切りの名前。名前は組むときに1度だけ作り、回すたびに確保しない
type slot[T any] struct {
	sys    T
	region string
}

// Schedule は段ごとに回す更新のシステムの並びを持つ
type Schedule[W any, P Pass] struct {
	passes map[P][]slot[System[W]]
}

// New は並びを受け取り、空の段、同じ段の2度の宣言、nil のシステム、1つの段に同じ名前のシステムを2度並べたものを
// エラーにする。
// 同じ実体を別の段に並べるのは許す
func New[W any, P Pass](entries ...Entry[P, System[W]]) (*Schedule[W, P], error) {
	passes, err := collect(entries)
	if err != nil {
		return nil, err
	}
	return &Schedule[W, P]{passes: passes}, nil
}

// Run は段に並んだシステムを順に回す。組んでいない nil の並びと、宣言していない段はエラーにする
func (s *Schedule[W, P]) Run(world W, pass P) error {
	if s == nil {
		return fmt.Errorf("%w: %s", ErrNotBuilt, pass)
	}
	slots, ok := s.passes[pass]
	if !ok {
		return fmt.Errorf("%w: %s", ErrPassNotDeclared, pass)
	}
	for _, sl := range slots {
		// ループの中で End を呼ぶ。defer だと関数を抜けるまで区切りが閉じず重なる
		r := trace.StartRegion(context.Background(), sl.region)
		err := sl.sys.Update(world)
		r.End()
		if err != nil {
			return fmt.Errorf("%s: %w", sl.region, err)
		}
	}
	return nil
}

// Systems は段に並んだシステムを並びの順に返す。nil の並びと宣言していない段は空。
// 並びと、段の経路で働く実体を確かめるのに使う。返す並びは写しなので、書き換えても段に効かない
func (s *Schedule[W, P]) Systems(pass P) []System[W] {
	if s == nil {
		return nil
	}
	slots := s.passes[pass]
	systems := make([]System[W], 0, len(slots))
	for _, sl := range slots {
		systems = append(systems, sl.sys)
	}
	return systems
}

// Drawing は段ごとに回す描画のシステムの並びを持つ
type Drawing[W any, P Pass] struct {
	passes map[P][]slot[Drawer[W]]
}

// NewDrawing は並びを受け取り、New と同じ規則で確かめる
func NewDrawing[W any, P Pass](entries ...Entry[P, Drawer[W]]) (*Drawing[W, P], error) {
	passes, err := collect(entries)
	if err != nil {
		return nil, err
	}
	return &Drawing[W, P]{passes: passes}, nil
}

// Draw は段に並んだシステムで screen へ順に描く。組んでいない nil の並びと、宣言していない段はエラーにする
func (d *Drawing[W, P]) Draw(world W, screen *ebiten.Image, pass P) error {
	if d == nil {
		return fmt.Errorf("%w: %s", ErrNotBuilt, pass)
	}
	slots, ok := d.passes[pass]
	if !ok {
		return fmt.Errorf("%w: %s", ErrPassNotDeclared, pass)
	}
	for _, sl := range slots {
		r := trace.StartRegion(context.Background(), sl.region)
		err := sl.sys.Draw(world, screen)
		r.End()
		if err != nil {
			return fmt.Errorf("%s: %w", sl.region, err)
		}
	}
	return nil
}

func collect[P Pass, T interface{ String() string }](entries []Entry[P, T]) (map[P][]slot[T], error) {
	passes := make(map[P][]slot[T], len(entries))
	for _, e := range entries {
		if _, dup := passes[e.pass]; dup {
			return nil, fmt.Errorf("%w: %s", ErrPassDeclaredTwice, e.pass)
		}
		if len(e.systems) == 0 {
			return nil, fmt.Errorf("%w: %s", ErrEmptyPass, e.pass)
		}
		seen := make(map[string]bool, len(e.systems))
		slots := make([]slot[T], 0, len(e.systems))
		for _, sys := range e.systems {
			if any(sys) == nil {
				return nil, fmt.Errorf("%w: in %s", ErrNilSystem, e.pass)
			}
			name := sys.String()
			if seen[name] {
				return nil, fmt.Errorf("%w: %s in %s", ErrSystemListedTwice, name, e.pass)
			}
			seen[name] = true
			slots = append(slots, slot[T]{sys: sys, region: e.pass.String() + ":" + name})
		}
		passes[e.pass] = slots
	}
	return passes, nil
}
