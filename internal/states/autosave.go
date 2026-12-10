package states

import (
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/logger"
	"github.com/kijimaD/ruins/internal/save"
	w "github.com/kijimaD/ruins/internal/world"
)

// autoSaveState はセーブ中の画面でオートセーブを進め、終えたら下の画面へ戻るステートの作り方を返す。失敗したら知らせてから戻る。
// 設定でオートセーブが有効かは呼ぶ側が確かめる。テストが vrt 経由で systems と maingame を引くため、
// その2パッケージから save を import するとテスト循環になる。states は save を既に import しており循環しないので、ここに置く
func autoSaveState(world w.World) es.StateFactory[w.World] {
	m, err := save.NewSerializationManager()
	if err != nil {
		logger.New(logger.CategorySave).Error("failed to prepare the save directory", "error", err.Error())
		return newNoticeState(saveFailedNotice)
	}
	return NewJobState("Saving", m.AutoSaveJob(world), func(err error) (es.Transition[w.World], error) {
		if err != nil {
			return failedToNotice(logger.CategorySave, "failed to auto save", err, saveFailedNotice), nil
		}
		return es.Transition[w.World]{Type: es.TransPop}, nil
	})
}

// saveFailedNotice はセーブできなかったときの知らせ
const saveFailedNotice i18n.Msgid = "Could not save the game."
