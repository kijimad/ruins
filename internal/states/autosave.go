package states

import (
	"fmt"

	"github.com/kijimaD/ruins/internal/engine/job"
	es "github.com/kijimaD/ruins/internal/engine/states"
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

// autoSaveState はセーブ中の画面でオートセーブを進め、終えたら下の画面へ戻るステートの作り方を返す
func autoSaveState(world w.World) (es.StateFactory[w.World], error) {
	j, err := autoSaveJob(world, nil)
	if err != nil {
		return nil, err
	}
	return NewJobState("Saving...", j, func(err error) (es.Transition[w.World], error) {
		if err != nil {
			return es.Transition[w.World]{}, fmt.Errorf("autosave: %w", err)
		}
		return es.Transition[w.World]{Type: es.TransPop}, nil
	}), nil
}
