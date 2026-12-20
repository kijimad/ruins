package main

import (
	"strings"
	"testing"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/parser"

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

func TestGenerate_別の定義をそのまま参照する定義は新しい型にする(t *testing.T) {
	t.Parallel()

	src := `package rawschema

#TableId: string
#EntityID: string
#PropId: #EntityID
#SkillId: #TableId
#Label: #EntityID & =~"^a"
#DoorId: #PropId
`
	f, err := parser.ParseFile("schema.cue", src)
	require.NoError(t, err)
	var decls []*ast.Field
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.Field); ok {
			decls = append(decls, fd)
		}
	}
	out, err := generate(decls)
	require.NoError(t, err)

	var types []string
	for line := range strings.Lines(string(out)) {
		if strings.HasPrefix(line, "type ") {
			types = append(types, strings.TrimSpace(line))
		}
	}
	assert.Equal(t, []string{
		"type DoorId PropId",
		"type EntityID = string",
		"type Label = EntityID",
		"type PropId EntityID",
		"type SkillId TableId",
		"type TableId = string",
	}, types)
}
