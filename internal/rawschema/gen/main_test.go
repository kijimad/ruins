package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQualifiedType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		input       string
		wantType    string
		wantImports map[string]bool
	}{
		{"パスの無い型はそのまま", "int32", "int32", map[string]bool{}},
		{"パス付きの型はパッケージ名で書きパスを足す", "github.com/kijimaD/ruins/internal/consts.Minutes", "consts.Minutes", map[string]bool{"github.com/kijimaD/ruins/internal/consts": true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			imports := map[string]bool{}
			got, err := qualifiedType(tt.input, imports)
			require.NoError(t, err)
			assert.Equal(t, tt.wantType, got)
			assert.Equal(t, tt.wantImports, imports)
		})
	}
}

func TestQualifiedType_書き方の誤りはエラー(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input string
	}{
		{"パスの無いパッケージ付きの型", "time.Duration"},
		{"型の名前が無い", "github.com/kijimaD/ruins/internal/consts"},
		{"前に記号が付く", "[]github.com/kijimaD/ruins/internal/consts.Minutes"},
		{"パスの末尾が識別子でない", "gopkg.in/yaml.v3.Node"},
		{"パスの末尾がメジャーバージョン", "github.com/foo/bar/v2.Type"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			imports := map[string]bool{}
			_, err := qualifiedType(tt.input, imports)
			require.ErrorIs(t, err, errBadQualifiedType)
			assert.Equal(t, map[string]bool{}, imports)
		})
	}
}
