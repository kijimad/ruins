package states

import (
	"fmt"

	"github.com/kijimaD/ruins/internal/engine/job"
	"github.com/kijimaD/ruins/internal/save"
	w "github.com/kijimaD/ruins/internal/world"
)

// autoSaveEnabled は設定でオートセーブが有効かを返す
func autoSaveEnabled(world w.World) bool {
	cfg := world.Resources.Config
	return cfg.SaveLoadEnabled && !cfg.DisableAutoSave
}

// autoSaveJob はオートセーブの手順の列を返す。有効かは呼ぶ側が autoSaveEnabled で確かめる。manager が nil なら既定の保存先で都度作り、
// テストは一時ディレクトリの manager を渡して隔離する。テストが vrt 経由で systems と maingame を引くため、
// その2パッケージから save を import するとテスト循環になる。states は save を既に import しており循環しないので、ここに置く
func autoSaveJob(world w.World, manager *save.SerializationManager) (*job.Job, error) {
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
