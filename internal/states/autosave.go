package states

import (
	"fmt"

	"github.com/kijimaD/ruins/internal/save"
	w "github.com/kijimaD/ruins/internal/world"
)

// autoSave は現在のワールドをオートセーブする。manager が nil なら既定の保存先で都度生成し、テストは
// 一時ディレクトリの manager を渡して隔離する。失敗はエラーで返す。
//
// テストが vrt 経由で systems と maingame を引くため、その2パッケージから save を import すると
// テスト循環になる。states は save を既に import しており循環しないので、ここに置く。
func autoSave(world w.World, manager *save.SerializationManager) error {
	if !autoSaveEnabled(world) {
		return nil
	}
	job, err := autoSaveJob(world, manager)
	if err != nil {
		return err
	}
	if err := job.Run(); err != nil {
		return fmt.Errorf("autosave: %w", err)
	}
	return nil
}

// autoSaveEnabled は設定でオートセーブが有効かを返す
func autoSaveEnabled(world w.World) bool {
	cfg := world.Resources.Config
	return cfg.SaveLoadEnabled && !cfg.DisableAutoSave
}

// autoSaveJob はオートセーブの手順の列を返す。有効かは呼ぶ側が autoSaveEnabled で確かめる。manager が nil なら既定の保存先を使う
func autoSaveJob(world w.World, manager *save.SerializationManager) (*save.Job, error) {
	m := manager
	if m == nil {
		var err error
		m, err = save.NewSerializationManager()
		if err != nil {
			return nil, fmt.Errorf("init save manager: %w", err)
		}
	}
	return m.AutoSaveJob(world), nil
}
