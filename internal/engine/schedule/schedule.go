package schedule

import (
	"context"
	"errors"
	"fmt"
	"runtime/trace"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
)

var (
	// ErrStageNotDeclared は宣言していない段を回したときに返す
	ErrStageNotDeclared = errors.New("stage not declared")
	// ErrStageDeclaredTwice は同じ段を2度宣言したときに返す
	ErrStageDeclaredTwice = errors.New("stage declared twice")
	// ErrEmptyStage はシステムを1つも並べない段を宣言したときに返す
	ErrEmptyStage = errors.New("stage has no systems")
	// ErrSystemListedTwice は1つの段に同じ名前のシステムを2度並べたときに返す
	ErrSystemListedTwice = errors.New("system listed twice")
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

// Stage は段の名前。トレースの区切りの名前の前置きに使う
type Stage interface {
	comparable
	String() string
}

// Entry は1つの段の並び
type Entry[S Stage, T interface{ String() string }] struct {
	stage   S
	systems []T
}

// Updates は更新の段の並びを作る
func Updates[W any, S Stage](stage S, systems ...System[W]) Entry[S, System[W]] {
	return Entry[S, System[W]]{stage: stage, systems: systems}
}

// Draws は描画の段の並びを作る
func Draws[W any, S Stage](stage S, drawers ...Drawer[W]) Entry[S, Drawer[W]] {
	return Entry[S, Drawer[W]]{stage: stage, systems: drawers}
}

// Schedule は段ごとに回す更新のシステムの並びを持つ。nil は何も回さない
type Schedule[W any, S Stage] struct {
	stages map[S][]System[W]
}

// New は並びを受け取り、空の段、同じ段の2度の宣言、1つの段に同じ名前のシステムを2度並べたものをエラーにする
func New[W any, S Stage](entries ...Entry[S, System[W]]) (*Schedule[W, S], error) {
	stages, err := collect(entries)
	if err != nil {
		return nil, err
	}
	return &Schedule[W, S]{stages: stages}, nil
}

// Run は段に並んだシステムを順に回す。宣言していない段はエラーにする
func (s *Schedule[W, S]) Run(world W, stage S) error {
	if s == nil {
		return nil
	}
	systems, ok := s.stages[stage]
	if !ok {
		return fmt.Errorf("%w: %s", ErrStageNotDeclared, stage)
	}
	for _, sys := range systems {
		// ループの中で End を呼ぶ。defer だと関数を抜けるまで区切りが閉じず重なる
		r := trace.StartRegion(context.Background(), stage.String()+":"+sys.String())
		err := sys.Update(world)
		r.End()
		if err != nil {
			return fmt.Errorf("%s:%s: %w", stage, sys, err)
		}
	}
	return nil
}

// Systems は段に並んだシステムを並びの順に返す。宣言していない段は空。
// 並びと、段の経路で働く実体を確かめるのに使う。返す並びは写しなので、書き換えても段に効かない
func (s *Schedule[W, S]) Systems(stage S) []System[W] {
	if s == nil {
		return nil
	}
	return slices.Clone(s.stages[stage])
}

// Drawing は段ごとに回す描画のシステムの並びを持つ。nil は何も描かない
type Drawing[W any, S Stage] struct {
	stages map[S][]Drawer[W]
}

// NewDrawing は並びを受け取り、New と同じ規則で確かめる
func NewDrawing[W any, S Stage](entries ...Entry[S, Drawer[W]]) (*Drawing[W, S], error) {
	stages, err := collect(entries)
	if err != nil {
		return nil, err
	}
	return &Drawing[W, S]{stages: stages}, nil
}

// Draw は段に並んだシステムで screen へ順に描く。宣言していない段はエラーにする
func (d *Drawing[W, S]) Draw(world W, screen *ebiten.Image, stage S) error {
	if d == nil {
		return nil
	}
	drawers, ok := d.stages[stage]
	if !ok {
		return fmt.Errorf("%w: %s", ErrStageNotDeclared, stage)
	}
	for _, sys := range drawers {
		r := trace.StartRegion(context.Background(), stage.String()+":"+sys.String())
		err := sys.Draw(world, screen)
		r.End()
		if err != nil {
			return fmt.Errorf("%s:%s: %w", stage, sys, err)
		}
	}
	return nil
}

func collect[S Stage, T interface{ String() string }](entries []Entry[S, T]) (map[S][]T, error) {
	stages := make(map[S][]T, len(entries))
	for _, e := range entries {
		if _, dup := stages[e.stage]; dup {
			return nil, fmt.Errorf("%w: %s", ErrStageDeclaredTwice, e.stage)
		}
		if len(e.systems) == 0 {
			return nil, fmt.Errorf("%w: %s", ErrEmptyStage, e.stage)
		}
		seen := make(map[string]bool, len(e.systems))
		for _, sys := range e.systems {
			name := sys.String()
			if seen[name] {
				return nil, fmt.Errorf("%w: %s in %s", ErrSystemListedTwice, name, e.stage)
			}
			seen[name] = true
		}
		stages[e.stage] = e.systems
	}
	return stages, nil
}
