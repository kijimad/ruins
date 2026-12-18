package schedule

import (
	"errors"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stage int

const (
	early stage = iota
	late
	unused
)

func (s stage) String() string { return [...]string{"early", "late", "unused"}[s] }

type recorder struct {
	name string
	log  *[]string
	err  error
}

func (r *recorder) String() string { return r.name }

func (r *recorder) Update(_ *[]string) error {
	*r.log = append(*r.log, "update:"+r.name)
	return r.err
}

func (r *recorder) Draw(_ *[]string, _ *ebiten.Image) error {
	*r.log = append(*r.log, "draw:"+r.name)
	return r.err
}

func TestSchedule_Run_段に並べた順に回す(t *testing.T) {
	t.Parallel()

	var log []string
	a := &recorder{name: "a", log: &log}
	b := &recorder{name: "b", log: &log}
	s, err := New(
		Updates[*[]string](early, b, a),
		Updates[*[]string](late, a),
	)
	require.NoError(t, err)

	require.NoError(t, s.Run(&log, early))
	require.NoError(t, s.Run(&log, late))
	assert.Equal(t, []string{"update:b", "update:a", "update:a"}, log)
	assert.Equal(t, []System[*[]string]{b, a}, s.Systems(early))

	s.Systems(early)[0] = a
	assert.Equal(t, []System[*[]string]{b, a}, s.Systems(early), "返した並びを書き換えても段は変わらない")
}

func TestSchedule_Run_エラーで止める(t *testing.T) {
	t.Parallel()

	var log []string
	boom := errors.New("boom")
	s, err := New(Updates[*[]string](early, &recorder{name: "a", log: &log, err: boom}, &recorder{name: "b", log: &log}))
	require.NoError(t, err)

	err = s.Run(&log, early)
	require.ErrorIs(t, err, boom)
	assert.Equal(t, "early:a: boom", err.Error(), "どの段のどのシステムで起きたかを付ける")
	assert.Equal(t, []string{"update:a"}, log)
}

func TestSchedule_Run_宣言していない段はエラー(t *testing.T) {
	t.Parallel()

	var log []string
	s, err := New(Updates[*[]string](early, &recorder{name: "a", log: &log}))
	require.NoError(t, err)

	require.ErrorIs(t, s.Run(&log, unused), ErrStageNotDeclared)
}

func TestSchedule_nilは何も回さない(t *testing.T) {
	t.Parallel()

	var s *Schedule[*[]string, stage]
	var d *Drawing[*[]string, stage]
	var log []string
	require.NoError(t, s.Run(&log, early))
	require.NoError(t, d.Draw(&log, nil, early))
	assert.Empty(t, s.Systems(early))
	assert.Empty(t, log)
}

func TestNew_並びの誤りをエラーにする(t *testing.T) {
	t.Parallel()

	var log []string
	a := &recorder{name: "a", log: &log}
	tests := []struct {
		name    string
		entries []Entry[stage, System[*[]string]]
		want    error
	}{
		{"空の段", []Entry[stage, System[*[]string]]{Updates[*[]string](early)}, ErrEmptyStage},
		{"同じ段の2度の宣言", []Entry[stage, System[*[]string]]{Updates[*[]string](early, a), Updates[*[]string](early, a)}, ErrStageDeclaredTwice},
		{"1つの段に同じシステム", []Entry[stage, System[*[]string]]{Updates[*[]string](early, a, &recorder{name: "a", log: &log})}, ErrSystemListedTwice},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := New(tt.entries...)
			require.ErrorIs(t, err, tt.want)
		})
	}
}

func TestDrawing_Draw_段に並べた順に描く(t *testing.T) {
	t.Parallel()

	var log []string
	d, err := NewDrawing(Draws[*[]string](late, &recorder{name: "a", log: &log}, &recorder{name: "b", log: &log}))
	require.NoError(t, err)

	require.NoError(t, d.Draw(&log, nil, late))
	assert.Equal(t, []string{"draw:a", "draw:b"}, log)
	require.ErrorIs(t, d.Draw(&log, nil, early), ErrStageNotDeclared)
}

func TestNewDrawing_空の段はエラー(t *testing.T) {
	t.Parallel()

	_, err := NewDrawing(Draws[*[]string](early))
	require.ErrorIs(t, err, ErrEmptyStage)
}
