//go:build !js || !wasm

package save

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSaveDataImpl_書き込みに失敗しても既存のセーブを残す(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sm, err := NewSerializationManager(WithSaveDir(dir))
	require.NoError(t, err)
	require.NoError(t, sm.saveDataImpl("slot1", []byte("old")))

	// 一時ファイルの位置をディレクトリで塞ぎ、書き込みを失敗させる
	require.NoError(t, os.Mkdir(filepath.Join(dir, "slot1"+saveFileExt+".tmp"), 0o755))
	require.Error(t, sm.saveDataImpl("slot1", []byte("new")))

	got, err := os.ReadFile(filepath.Join(dir, "slot1"+saveFileExt))
	require.NoError(t, err)
	assert.Equal(t, "old", string(got))
}

// TestSaveDataImpl_既存の行き先がディレクトリなら置き換えに失敗する は、一時ファイルを本来の
// セーブファイル名へ差し替える os.Rename が、行き先が既存のディレクトリだと失敗することを検証する。
func TestSaveDataImpl_既存の行き先がディレクトリなら置き換えに失敗する(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sm, err := NewSerializationManager(WithSaveDir(dir))
	require.NoError(t, err)

	// 行き先にディレクトリを置き、Rename を失敗させる
	require.NoError(t, os.Mkdir(filepath.Join(dir, "slot1"+saveFileExt), 0o755))
	err = sm.saveDataImpl("slot1", []byte("data"))
	var linkErr *os.LinkError
	require.ErrorAs(t, err, &linkErr)

	// 失敗時は一時ファイルを残さず、行き先のディレクトリはそのまま残す
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.Equal(t, "slot1"+saveFileExt, entries[0].Name())
	assert.True(t, entries[0].IsDir())
}

func TestSaveDataImpl_上書きすると一時ファイルを残さない(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sm, err := NewSerializationManager(WithSaveDir(dir))
	require.NoError(t, err)
	require.NoError(t, sm.saveDataImpl("slot1", []byte("old")))
	require.NoError(t, sm.saveDataImpl("slot1", []byte("new")))

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	assert.Equal(t, []string{"slot1" + saveFileExt}, names)
	got, err := os.ReadFile(filepath.Join(dir, "slot1"+saveFileExt))
	require.NoError(t, err)
	assert.Equal(t, "new", string(got))
}

// TestListSavesImpl_ディレクトリは一覧から除く は、セーブディレクトリ内のサブディレクトリが、
// 拡張子で名前が一致しても一覧に出ないことを検証する。
func TestListSavesImpl_ディレクトリは一覧から除く(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sm, err := NewSerializationManager(WithSaveDir(dir))
	require.NoError(t, err)

	require.NoError(t, sm.saveDataImpl("good", []byte("data")))
	// 拡張子まで一致させたディレクトリを紛れ込ませる
	require.NoError(t, os.Mkdir(filepath.Join(dir, "dir_slot"+saveFileExt), 0o755))

	names, err := sm.listSavesImpl()
	require.NoError(t, err)
	assert.Equal(t, []string{"good"}, names, "拡張子が一致してもディレクトリは一覧から除く")
}
